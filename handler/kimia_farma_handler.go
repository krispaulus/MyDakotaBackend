package handler

import (
	"bufio"
	"bytes"
	"dakotagroup/business-insight-be/db"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
)

func UploadKimiaFarmaCSVHandler(c *gin.Context) {
	ptID, exists := c.Get("pt_id")
	if !exists || fmt.Sprintf("%v", ptID) == "" {
		ptID = "C"
	}

	database, ok := db.ResolveDB(fmt.Sprintf("%v", ptID))
	if !ok {
		database = db.DB
	}
	if database == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Database tenant operasional tidak terhubung"})
		return
	}

	custID := strings.TrimSpace(c.PostForm("cust_id"))
	if custID == "" {
		custID = "0010000073"
	}
	custName := strings.TrimSpace(c.PostForm("cust_name"))
	if custName == "" {
		custName = "PT. KIMIA FARMA TBK - NDC"
	}

	delimiterStr := strings.TrimSpace(c.PostForm("delimiter"))
	tipe := strings.TrimSpace(c.PostForm("tipe_pengiriman"))

	file, _, err := c.Request.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "File CSV wajib diunggah"})
		return
	}
	defer file.Close()

	// Helper konversi karakter Windows-1252 / ANSI (seperti en-dash 0x96) ke UTF-8 valid
	sanitizeUTF8Line := func(raw []byte) string {
		if utf8.Valid(raw) {
			return strings.TrimSpace(string(raw))
		}
		var buf bytes.Buffer
		for _, b := range raw {
			switch b {
			case 0x91, 0x92:
				buf.WriteRune('\'')
			case 0x93, 0x94:
				buf.WriteRune('"')
			case 0x96, 0x97:
				buf.WriteRune('-')
			case 0x85:
				buf.WriteString("...")
			case 0xA0:
				buf.WriteRune(' ')
			default:
				if b < 0x80 {
					buf.WriteByte(b)
				} else {
					buf.WriteRune(rune(b))
				}
			}
		}
		return strings.TrimSpace(buf.String())
	}

	// Baca baris per baris agar aman terhadap petik ganda (") tunggal dan karakter non-UTF8
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)

	var lines []string
	for scanner.Scan() {
		line := sanitizeUTF8Line(scanner.Bytes())
		if line != "" {
			lines = append(lines, line)
		}
	}
	if err := scanner.Err(); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Gagal membaca isi file CSV: " + err.Error()})
		return
	}

	if len(lines) < 2 {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "File CSV kosong atau tidak memiliki baris data"})
		return
	}

	chosenDelimiter := ";"
	if delimiterStr == "," || (delimiterStr == "" && strings.Count(lines[0], ",") > strings.Count(lines[0], ";")) {
		chosenDelimiter = ","
	}

	rawHeaders := strings.Split(lines[0], chosenDelimiter)
	colMap := make(map[string]int)
	for idx, h := range rawHeaders {
		cleanH := strings.TrimPrefix(h, "\ufeff")
		cleanH = strings.Trim(cleanH, `" `)
		cleanHeader := strings.ToUpper(strings.ReplaceAll(cleanH, " ", ""))
		colMap[cleanHeader] = idx
	}

	// Ambil info agen asal (001) untuk keperluan cetak resi langsung (adopsi dari Transport Planning)
	var agenInfo struct {
		AgenNama   string `gorm:"column:agen_nama"`
		AgenAlamat string `gorm:"column:agen_alamat"`
		AgenKota   string `gorm:"column:agen_kota"`
		AgenTelp   string `gorm:"column:agen_telp"`
	}
	database.Raw(`
		SELECT
			COALESCE(NULLIF(TRIM(agen_nama), ''), 'DLI PUSAT') AS agen_nama,
			COALESCE(NULLIF(TRIM(agen_alamat), ''), '') AS agen_alamat,
			COALESCE(NULLIF(TRIM(agen_kota), ''), '') AS agen_kota,
			COALESCE(NULLIF(TRIM(CONCAT_WS(' / ',
				NULLIF(TRIM(COALESCE(to_jsonb(a)->>'agen_phone1', to_jsonb(a)->>'agen_telp1', to_jsonb(a)->>'agen_telp', '')), ''),
				NULLIF(TRIM(COALESCE(to_jsonb(a)->>'agen_phone2', to_jsonb(a)->>'agen_telp2', '')), '')
			)), ''), '') AS agen_telp
		FROM public.glb_m_agen a
		WHERE LPAD(TRIM(a.agen_id::varchar), 3, '0') = '001'
		LIMIT 1
	`).Scan(&agenInfo)

	tx := database.Begin()
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
		}
	}()

	totalSuccess := 0
	loc, _ := time.LoadLocation("Asia/Jakarta")
	now := time.Now().In(loc)

	var createdBttList []string
	var createdBTTs []map[string]interface{}
	lastSeqByPrefix := make(map[string]int)
	processedDNInFile := make(map[string]bool)
	var skippedDuplicateDNs []string

	nextBTTNumber := func(tgl time.Time) string {
		baseNo := GenerateNomorResiBTTStandard(tx, fmt.Sprintf("%v", ptID), "001", tgl)
		if len(baseNo) >= 16 {
			prefix := baseNo[:10]
			if lastSeq, exists := lastSeqByPrefix[prefix]; exists {
				lastSeqByPrefix[prefix] = lastSeq + 1
				return fmt.Sprintf("%s%06d", prefix, lastSeq+1)
			}
			if n, err := strconv.Atoi(baseNo[10:]); err == nil {
				lastSeqByPrefix[prefix] = n
				return fmt.Sprintf("%s%06d", prefix, n)
			}
		}
		return baseNo
	}

	for lineIdx := 1; lineIdx < len(lines); lineIdx++ {
		rec := strings.Split(lines[lineIdx], chosenDelimiter)
		if len(rec) < 5 {
			continue
		}

		getVal := func(keys ...string) string {
			for _, k := range keys {
				upperKey := strings.ToUpper(strings.ReplaceAll(k, " ", ""))
				if idx, ok := colMap[upperKey]; ok && idx < len(rec) {
					return strings.Trim(strings.TrimSpace(rec[idx]), `"`)
				}
			}
			return ""
		}

		toFloat := func(val string) float64 {
			clean := strings.TrimSpace(val)
			clean = strings.ReplaceAll(clean, ".", "")
			clean = strings.ReplaceAll(clean, ",", ".")
			f, _ := strconv.ParseFloat(clean, 64)
			return f
		}

		noDN := getVal("NoDN", "DN#", "NODN")
		if noDN == "" {
			continue
		}

		cleanNoDN := strings.ToUpper(strings.TrimSpace(noDN))

		// 🔒 PENJAGAAN 1: Cek duplikat NoDN di dalam file CSV yang sama
		if processedDNInFile[cleanNoDN] {
			skippedDuplicateDNs = append(skippedDuplicateDNs, cleanNoDN+" (double di file CSV)")
			continue
		}

		// 🔒 PENJAGAAN 2: Cek apakah NoDN sudah pernah di-upload ke database
		var existingCount int64
		tx.Table("public.mkt_t_econote").
			Where("TRIM(UPPER(COALESCE(bttt_nosuratjalan, ''))) = ? AND TRIM(COALESCE(bttt_asalcustid, '')) = ? AND COALESCE(bttt_aktifyn, 'Y') = 'Y'", cleanNoDN, custID).
			Count(&existingCount)

		if existingCount > 0 {
			skippedDuplicateDNs = append(skippedDuplicateDNs, cleanNoDN+" (sudah ada di DB)")
			continue
		}

		processedDNInFile[cleanNoDN] = true

		pengirimName := getVal("Pengirim", "Nama_Pengirim")
		if pengirimName == "" {
			pengirimName = custName
		}

		// Parsing Tanggal DD/MM/YYYY (Prioritas Utama)
		tglStr := getVal("Tanggal", "Tgl")
		tglTrans := now
		if t, errParse := time.Parse("02/01/2006", tglStr); errParse == nil {
			tglTrans = t
		} else if t, errParse := time.Parse("2006-01-02", tglStr); errParse == nil {
			tglTrans = t
		} else if t, errParse := time.Parse("01/02/2006", tglStr); errParse == nil {
			tglTrans = t
		}

		tujuanAlamat := getVal("AlamatPenerima", "Alamat_Penerima")
		propinsi := getVal("Propinsi", "Provinsi")
		if propinsi != "" && !strings.Contains(tujuanAlamat, propinsi) {
			tujuanAlamat = tujuanAlamat + ", " + propinsi
		}

		volRaw := strings.TrimSpace(getVal("Volume"))
		volClean := strings.ReplaceAll(volRaw, ",", ".")
		if volClean == "" {
			volClean = "0"
		}
		volFloat, _ := strconv.ParseFloat(volClean, 64)

		bttNoResmi := nextBTTNumber(tglTrans)
		jmlKoli := int(toFloat(getVal("Koli", "Jumlah_Koli")))
		if jmlKoli <= 0 {
			jmlKoli = 1
		}
		beratVal := toFloat(getVal("Berat"))
		beratVolVal := toFloat(getVal("BeratVol", "Berat_Volume"))
		biayaPenerusVal := toFloat(getVal("BiayaPenerus", "Biaya_Penerus"))
		biayaPackingVal := toFloat(getVal("BiayaPacking", "Biaya_Packing"))
		hargaVal := toFloat(getVal("Harga"))
		isiKirimanVal := getVal("IsiKiriman", "Isi_Kiriman")
		ketVal := getVal("Keterangan")
		servIDVal := getVal("LayananID")
		if servIDVal == "" {
			servIDVal = "1"
		}

		asalAlamatVal := getVal("AlamatPengirim", "Alamat_Pengirim")
		asalKotaVal := getVal("KotaPengirim", "Kota_Pengirim")
		asalTelpVal := getVal("TelpPengirim", "Telp_Pengirim")
		tujuanNamaVal := getVal("Penerima")
		upVal := getVal("UpPenerima", "Up_Penerima")
		tujuanKotaVal := getVal("KotaPenerima", "Kota_Kabupaten")
		tujuanKecVal := getVal("Kecamatan")
		tujuanKelVal := getVal("Kelurahan")
		tujuanKodeposVal := getVal("Kodepos")
		tujuanTelpVal := getVal("TelpPenerima", "Telp_Penerima")

		econoteRow := map[string]interface{}{
			"bttt_id":              bttNoResmi,
			"bttt_nosuratjalan":    noDN,
			"bttt_tanggal":         tglTrans,
			"bttt_spyn":            "Y",
			"bttt_aktifyn":         "Y",
			"bttt_asalagenid":      "001",
			"bttt_asalcustid":      custID,
			"bttt_asalname":        pengirimName,
			"bttt_asalalamat":      asalAlamatVal,
			"bttt_asalkota":        asalKotaVal,
			"bttt_asaltelp":        asalTelpVal,
			"bttt_tujuannama":      tujuanNamaVal,
			"bttt_up":              upVal,
			"bttt_tujuanalamat":    tujuanAlamat,
			"bttt_tujuankota":      tujuanKotaVal,
			"bttt_tujuankecamatan": tujuanKecVal,
			"bttt_tujuankelurahan": tujuanKelVal,
			"bttt_tujuankodepos":   tujuanKodeposVal,
			"bttt_tujuantelp":      tujuanTelpVal,
			"bttt_namabarang":      isiKirimanVal,
			"bttt_jmlunit":         jmlKoli,
			"bttt_berat":           beratVal,
			"bttt_beratvol":        beratVolVal,
			"bttt_ukuran":          volClean,
			"bttt_biayapenerus":    biayaPenerusVal,
			"bttt_biayapacking":    biayaPackingVal,
			"bttt_harga":           hargaVal,
			"bttt_ket":             ketVal,
			"bttt_jenisharga":      "2",
			"bttt_paketyn":         "Y",
			"bttt_servid":          servIDVal,
			"bttt_updateid":        "CSV_KIMIA_FARMA",
		}

		// 1. Simpan BTT Resmi ke mkt_t_econote
		tx.Table("public.mkt_t_econote").Where("bttt_id = ?", bttNoResmi).Delete(&map[string]interface{}{})
		if errSave := tx.Table("public.mkt_t_econote").Create(&econoteRow).Error; errSave != nil {
			tx.Rollback()
			log.Printf("❌ [Kimia Farma Insert Gagal]: %v", errSave)
			c.JSON(http.StatusInternalServerError, gin.H{
				"status":  "error",
				"message": fmt.Sprintf("Gagal menyimpan baris DN %s: %v", noDN, errSave),
			})
			return
		}

		// 2. Sinkronisasi ke opr_t_transportlspb
		tx.Table("public.opr_t_transportlspb").
			Where("UPPER(TRIM(dn_od_sj)) = UPPER(TRIM(?)) OR UPPER(TRIM(COALESCE(nomorbtt, ''))) = UPPER(TRIM(?))", noDN, bttNoResmi).
			Delete(&map[string]interface{}{})

		lspbRow := map[string]interface{}{
			"dn_od_sj":         noDN,
			"customerid":       custID,
			"tanggal_handover": tglTrans.Format("2006-01-02"),
			"nomorbtt":         bttNoResmi,
		}
		if errLSPB := tx.Table("public.opr_t_transportlspb").Create(&lspbRow).Error; errLSPB != nil {
			tx.Rollback()
			log.Printf("❌ [LSPB Insert Gagal]: %v", errLSPB)
			c.JSON(http.StatusInternalServerError, gin.H{
				"status":  "error",
				"message": fmt.Sprintf("Gagal menyimpan LSPB untuk DN %s: %v", noDN, errLSPB),
			})
			return
		}

		// 3. Sinkronisasi ke opr_t_transportlspbwithcarinoutanddatetime
		_ = tx.Exec(`
			DELETE FROM public.opr_t_transportlspbwithcarinoutanddatetime
			WHERE UPPER(TRIM(COALESCE(nodo, ''))) = UPPER(TRIM(?))
			   OR UPPER(TRIM(COALESCE(noskb, ''))) = UPPER(TRIM(?))
		`, noDN, bttNoResmi).Error

		_ = tx.Exec(`
			SELECT setval(
				pg_get_serial_sequence('public.opr_t_transportlspbwithcarinoutanddatetime', 'id'),
				COALESCE((SELECT MAX(id) FROM public.opr_t_transportlspbwithcarinoutanddatetime), 0) + 1,
				false
			)
		`).Error

		if errCar := tx.Exec(`
			INSERT INTO public.opr_t_transportlspbwithcarinoutanddatetime (nodo, noskb, kategori, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?)
			ON CONFLICT DO NOTHING
		`, noDN, bttNoResmi, tipe, tglTrans, now).Error; errCar != nil {
			tx.Rollback()
			log.Printf("❌ [LSPB Car Insert Gagal]: %v", errCar)
			c.JSON(http.StatusInternalServerError, gin.H{
				"status":  "error",
				"message": fmt.Sprintf("Gagal menyimpan LSPB Car untuk DN %s: %v", noDN, errCar),
			})
			return
		}

		// 🌟 WAJIB: Tambahkan ke daftar hasil & naikkan counter totalSuccess
		createdBttList = append(createdBttList, bttNoResmi)
		createdBTTs = append(createdBTTs, map[string]interface{}{
			"id":                   bttNoResmi,
			"bttt_id":              bttNoResmi,
			"tanggal":              tglTrans.Format("2006-01-02 15:04:05"),
			"bttt_tanggal":         tglTrans.Format("2006-01-02"),
			"customer_nama":        custName,
			"asal_custid":          custID,
			"bttt_asalcustid":      custID,
			"asal_name":            pengirimName,
			"bttt_asalname":        pengirimName,
			"asal_alamat":          asalAlamatVal,
			"bttt_asalalamat":      asalAlamatVal,
			"asal_kota":            asalKotaVal,
			"bttt_asalkota":        asalKotaVal,
			"asal_telp":            asalTelpVal,
			"bttt_asaltelp":        asalTelpVal,
			"asal_agen_id":         "001",
			"agen_nama":            agenInfo.AgenNama,
			"agen_alamat":          agenInfo.AgenAlamat,
			"agen_kota":            agenInfo.AgenKota,
			"agen_telp":            agenInfo.AgenTelp,
			"tujuan_nama":          tujuanNamaVal,
			"bttt_tujuannama":      tujuanNamaVal,
			"tujuan_alamat":        tujuanAlamat,
			"bttt_tujuanalamat":    tujuanAlamat,
			"tujuan_propinsi":      propinsi,
			"bttt_tujuanpropinsi":  propinsi,
			"tujuan_kota":          tujuanKotaVal,
			"bttt_tujuankota":      tujuanKotaVal,
			"tujuan_kecamatan":     tujuanKecVal,
			"bttt_tujuankecamatan": tujuanKecVal,
			"tujuan_kelurahan":     tujuanKelVal,
			"bttt_tujuankelurahan": tujuanKelVal,
			"tujuan_kodepos":       tujuanKodeposVal,
			"bttt_tujuankodepos":   tujuanKodeposVal,
			"tujuan_telp":          tujuanTelpVal,
			"bttt_tujuantelp":      tujuanTelpVal,
			"up":                   upVal,
			"bttt_up_penerima":     upVal,
			"no_surat_jalan":       noDN,
			"bttt_nosuratjalan":    noDN,
			"keterangan":           ketVal,
			"bttt_ket":             ketVal,
			"isi_kiriman":          isiKirimanVal,
			"bttt_isikiriman":      isiKirimanVal,
			"nama_barang":          isiKirimanVal,
			"bttt_namabarang":      isiKirimanVal,
			"jumlah_koli":          jmlKoli,
			"bttt_jmlkoli":         jmlKoli,
			"berat":                beratVal,
			"bttt_berat":           beratVal,
			"berat_volume":         beratVolVal,
			"bttt_beratvol":        beratVolVal,
			"kubikasi":             volFloat,
			"bttt_ukuran":          volFloat,
			"harga":                hargaVal,
			"bttt_harga":           hargaVal,
			"biaya_packing":        biayaPackingVal,
			"bttt_biayapacking":    biayaPackingVal,
			"biaya_penerus":        biayaPenerusVal,
			"bttt_biayapenerus":    biayaPenerusVal,
			"bttt_servid":          servIDVal,
			"bttt_paketyn":         "Y",
			"jenis_layanan":        "REGULER",
			"metode_pembayaran":    "KREDIT",
			"bttt_pembayaran":      "2",
			"bttt_jenisharga":      "2",
		})
		totalSuccess++
	}

	if totalSuccess == 0 {
		tx.Rollback()
		if len(skippedDuplicateDNs) > 0 {
			c.JSON(http.StatusConflict, gin.H{
				"status":  "error",
				"message": fmt.Sprintf("Semua No. DN dalam file ini sudah pernah di-upload sebelumnya (%s). Silakan cek/edit di menu Marketing BTT atau gunakan No. DN baru.", strings.Join(skippedDuplicateDNs, ", ")),
			})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{
			"status":  "error",
			"message": "Tidak ada baris data valid yang terbaca dari file CSV (pastikan kolom NoDN terisi dan format CSV sesuai template).",
		})
		return
	}

	if errCommit := tx.Commit().Error; errCommit != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"status":  "error",
			"message": "Gagal commit database: " + errCommit.Error(),
		})
		return
	}

	firstID := ""
	if len(createdBttList) > 0 {
		firstID = createdBttList[0]
	}

	c.JSON(http.StatusOK, gin.H{
		"status":       "success",
		"message":      fmt.Sprintf("Sukses mengimpor %d pesanan %s (%s).", totalSuccess, custName, tipe),
		"btt_list":     createdBttList,
		"created_btts": createdBTTs,
		"first_btt_id": firstID,
	})
}
