package handler

import (
	"dakotagroup/business-insight-be/db"
	"dakotagroup/business-insight-be/models"
	"fmt"
	"log"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type UpdateBTTPayload struct {
	NoBTT          string `json:"no_btt" binding:"required"`
	PenerimaNama   string `json:"penerima_nama"`
	PenerimaAlamat string `json:"penerima_alamat"`
	PenerimaTelp   string `json:"penerima_telp"`
	NoSuratJalan   string `json:"no_surat_jalan"`
	Keterangan     string `json:"keterangan"`
	MetodeBayar    string `json:"metode_bayar"`

	// Field Khusus Keuangan / Tarif
	BiayaKirim     float64 `json:"biaya_kirim"`
	BiayaPenerus   float64 `json:"biaya_penerus"`
	BiayaPacking   float64 `json:"biaya_packing"`
	TotalBiaya     float64 `json:"total_biaya"`
	AlasanOverride string  `json:"alasan_override"` // Wajib jika supervisor bypass harga
}

func UpdateBTT(c *gin.Context) {
	ptID, exists := c.Get("pt_id")
	if !exists || fmt.Sprintf("%v", ptID) == "" {
		ptID = "C"
	}

	database, ok := db.ResolveDB(fmt.Sprintf("%v", ptID))
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Koneksi database gagal"})
		return
	}

	var payload map[string]interface{}
	if err := c.ShouldBindJSON(&payload); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Payload tidak valid: " + err.Error()})
		return
	}

	bttID := cleanStringVal(payload["bttt_nobtt"])
	if bttID == "" {
		bttID = cleanStringVal(payload["no_btt"])
	}
	if bttID == "" {
		bttID = cleanStringVal(payload["id"])
	}
	if bttID == "" {
		bttID = strings.TrimSpace(c.Param("id"))
	}
	if bttID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Nomor BTT tidak ditemukan dalam request"})
		return
	}

	// 🔒 PENJAGAAN MUTLAK: BTT yang sudah dibuatkan Invoice aktif tidak boleh direvisi
	var invoicedInfo struct {
		InvoiceID string `gorm:"column:artih_id"`
		NoKW      string `gorm:"column:artih_nokw"`
	}
	database.Raw(`
		SELECT 
			TRIM(h.artih_id) AS artih_id,
			COALESCE(NULLIF(TRIM(h.artih_nokw), ''), TRIM(h.artih_id)) AS artih_nokw
		FROM public.art_t_invoiced d
		INNER JOIN public.art_t_invoiceh h ON TRIM(h.artih_id) = TRIM(d.artid_artihid)
		WHERE TRIM(d.artid_bttid::varchar) = TRIM(?)
		  AND COALESCE(h.artih_delete, 'N') <> 'Y'
		LIMIT 1
	`, bttID).Scan(&invoicedInfo)

	if invoicedInfo.InvoiceID != "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"status":     "error",
			"invoiced":   true,
			"invoice_id": invoicedInfo.InvoiceID,
			"no_kw":      invoicedInfo.NoKW,
			"message":    fmt.Sprintf("BTT INI SUDAH DIBUAT INVOICE (%s)! BTT harus dikeluarkan terlebih dahulu dari Invoice sebelum dapat direvisi.", invoicedInfo.NoKW),
		})
		return
	}

	var existingBtt struct {
		BtttTanggal      time.Time `gorm:"column:bttt_tanggal"`
		BtttKet          string    `gorm:"column:bttt_ket"`
		BtttNoSuratJalan string    `gorm:"column:bttt_nosuratjalan"`
		BtttHarga        float64   `gorm:"column:bttt_harga"`
		BtttBiayaPenerus float64   `gorm:"column:bttt_biayapenerus"`
	}

	database.Table("public.mkt_t_econote").
		Select(`
			bttt_tanggal,
			COALESCE(bttt_ket, '') AS bttt_ket,
			COALESCE(bttt_nosuratjalan, '') AS bttt_nosuratjalan,
			COALESCE(bttt_harga, 0) AS bttt_harga,
			COALESCE(bttt_biayapenerus, 0) AS bttt_biayapenerus
		`).
		Where("TRIM(bttt_id) = ?", bttID).
		Scan(&existingBtt)

	userID, _ := c.Get("username")
	if userID == nil || fmt.Sprintf("%v", userID) == "" {
		userID = "SYSTEM"
	}

	toFloat := func(v interface{}) float64 {
		if v == nil {
			return 0
		}
		switch val := v.(type) {
		case float64:
			return val
		case float32:
			return float64(val)
		case int:
			return float64(val)
		case int64:
			return float64(val)
		case string:
			s := strings.TrimSpace(val)
			if s == "" || s == "<nil>" {
				return 0
			}
			if strings.Contains(s, ",") && strings.Contains(s, ".") {
				s = strings.ReplaceAll(s, ".", "")
				s = strings.ReplaceAll(s, ",", ".")
			} else {
				s = strings.ReplaceAll(s, ",", ".")
			}
			f, _ := strconv.ParseFloat(s, 64)
			return f
		default:
			return 0
		}
	}

	toInt := func(v interface{}) int {
		return int(toFloat(v))
	}

	// database.Exec(`ALTER TABLE public.mkt_t_econote ADD COLUMN IF NOT EXISTS bttt_biayapacking NUMERIC(18,2)`)

	hargaBaru := toFloat(payload["bttt_harga"])
	biayaPenerus := toFloat(payload["bttt_biayapenerus"])
	biayaPacking := toFloat(payload["bttt_biayapacking"])

	// 🔒 PROTEKSI REVISI HARGA KIRIM & BIAYA PENERUS
	hargaBerubah := math.Abs(hargaBaru-existingBtt.BtttHarga) > 0.01
	penerusBerubah := math.Abs(biayaPenerus-existingBtt.BtttBiayaPenerus) > 0.01

	if (hargaBerubah || penerusBerubah) && !isAllowedEditHargaBTT(c, database) {
		c.JSON(http.StatusForbidden, gin.H{
			"status":  "error",
			"message": "Akses Ditolak! Revisi Biaya Kirim dan Biaya Penerus hanya diizinkan untuk akun yang terdaftar di Konfigurasi Sistem / Kepala Keuangan.",
		})
		return
	}

	// 🔒 PROTEKSI KETAT: Hanya akun Anda & Kepala Keuangan yang boleh mengubah Harga Kirim & Biaya Penerus
	isHargaChanged := math.Abs(hargaBaru-existingBtt.BtttHarga) > 0.01
	isPenerusChanged := math.Abs(biayaPenerus-existingBtt.BtttBiayaPenerus) > 0.01

	if (isHargaChanged || isPenerusChanged) && !isAllowedEditHargaBTT(c, database) {
		c.JSON(http.StatusForbidden, gin.H{
			"status":  "error",
			"message": "Akses Ditolak! Perubahan Biaya Kirim dan Biaya Penerus hanya dapat dilakukan oleh akun Anda dan Kepala Keuangan.",
		})
		return
	}

	updates := map[string]interface{}{
		"bttt_harga":        hargaBaru,
		"bttt_biayapenerus": biayaPenerus,
		"bttt_biayapacking": biayaPacking,
		"bttt_updateid":     fmt.Sprintf("%v", userID),
		"bttt_updatetime":   time.Now(),
	}

	// 1. Jaga tanggal asli BTT: hanya update tanggal jika allow_edit_tanggal == true
	// if allowEditTgl, ok := payload["allow_edit_tanggal"].(bool); ok && allowEditTgl {
	// 	if v := cleanStringVal(payload["bttt_tanggal"]); v != "" {
	// 		if parsedTgl, errT := time.Parse("2006-01-02", v); errT == nil {
	// 			updates["bttt_tanggal"] = parsedTgl
	// 		}
	// 	}
	// }

	if v := cleanStringVal(payload["bttt_nosuratjalan"]); v != "" {
		existingSJ := strings.TrimSpace(existingBtt.BtttNoSuratJalan)
		isManifestCode := regexp.MustCompile(`^\d{3}(JC|SP|LSPB)\d+`).MatchString(strings.ToUpper(v))
		// Jangan timpa daftar nomor DO customer dengan kode manifest JC/SP
		if !(isManifestCode && existingSJ != "" && !regexp.MustCompile(`^\d{3}(JC|SP|LSPB)\d+`).MatchString(strings.ToUpper(existingSJ))) {
			updates["bttt_nosuratjalan"] = v
		}
	}

	// 2. Jaga keterangan asli: jangan timpa dengan default "SURAT JALAN KEMBALI"
	// Update keterangan murni sesuai input form edit
	if v := cleanStringVal(payload["bttt_ket"]); v != "" {
		updates["bttt_ket"] = v
	}

	if v := cleanStringVal(payload["bttt_tujuannama"]); v != "" {
		updates["bttt_tujuannama"] = v
	}
	if v := cleanStringVal(payload["bttt_up_penerima"]); v != "" {
		updates["bttt_up"] = v
	}

	if v := cleanStringVal(payload["bttt_tujuanalamat"]); v != "" {
		updates["bttt_tujuanalamat"] = v
	}
	if v := cleanStringVal(payload["bttt_tujuankota"]); v != "" {
		updates["bttt_tujuankota"] = v
	}
	if v := cleanStringVal(payload["bttt_tujuankecamatan"]); v != "" {
		updates["bttt_tujuankecamatan"] = v
	}
	if v := cleanStringVal(payload["bttt_tujuankelurahan"]); v != "" {
		updates["bttt_tujuankelurahan"] = v
	}
	if v := cleanStringVal(payload["bttt_tujuankodepos"]); v != "" {
		updates["bttt_tujuankodepos"] = v
	}
	if v := cleanStringVal(payload["bttt_tujuantelp"]); v != "" {
		updates["bttt_tujuantelp"] = v
	}
	if v := cleanStringVal(payload["bttt_isikiriman"]); v != "" {
		updates["bttt_namabarang"] = v
		updates["bttt_isikiriman"] = v
	}
	if v := cleanStringVal(payload["bttt_jenisharga"]); v != "" {
		updates["bttt_jenisharga"] = v
		updates["bttt_pembayaran"] = v
	}

	if v := cleanStringVal(payload["bttt_jenisharga"]); v != "" {
		updates["bttt_jenisharga"] = v
		updates["bttt_pembayaran"] = v
	}

	// ✅ SIMPAN PERUBAHAN LAYANAN SECARA DINAMIS DARI MASTER public.mkt_m_service
	layananInput := cleanStringVal(payload["bttt_layanan_nama"])
	servIDInput := cleanStringVal(payload["bttt_servid"])
	if servIDInput == "" {
		servIDInput = cleanStringVal(payload["bttt_kodelayanan"])
	}

	if layananInput != "" || servIDInput != "" {
		var svc struct {
			ServID   string `gorm:"column:serv_id"`
			ServName string `gorm:"column:serv_name"`
		}

		// Cari di master mkt_m_service berdasarkan serv_name atau serv_id (prioritaskan kecocokan nama jika user mengubah dropdown nama layanan)
		qSvc := database.Table("public.mkt_m_service").
			Select("TRIM(serv_id::varchar) AS serv_id, UPPER(TRIM(serv_name)) AS serv_name")

		if layananInput != "" && servIDInput != "" {
			qSvc = qSvc.Where("UPPER(TRIM(serv_name)) = UPPER(TRIM(?)) OR TRIM(serv_id::varchar) = TRIM(?)", layananInput, servIDInput).
				Order(gorm.Expr("CASE WHEN UPPER(TRIM(serv_name)) = UPPER(TRIM(?)) THEN 1 ELSE 2 END", layananInput))
		} else if layananInput != "" {
			qSvc = qSvc.Where("UPPER(TRIM(serv_name)) = UPPER(TRIM(?))", layananInput)
		} else {
			qSvc = qSvc.Where("TRIM(serv_id::varchar) = TRIM(?)", servIDInput)
		}

		if errSvc := qSvc.Limit(1).Scan(&svc).Error; errSvc == nil && svc.ServID != "" {
			updates["bttt_servid"] = svc.ServID
			updates["bttt_service"] = svc.ServName
		} else {
			// Fallback jika master belum terisi
			if servIDInput != "" {
				updates["bttt_servid"] = servIDInput
			}
			if layananInput != "" {
				updates["bttt_service"] = strings.ToUpper(layananInput)
			}
		}
	}

	if v := cleanStringVal(payload["bttt_paketyn"]); v != "" {
		updates["bttt_paketyn"] = v
		if v == "Y" {
			updates["bttt_charterjnskend"] = ""
		} else if kc := cleanStringVal(payload["bttt_pilihcarter"]); kc != "" {
			updates["bttt_charterjnskend"] = kc
		}
	}

	if payload["bttt_jmlkoli"] != nil {
		if koli := toInt(payload["bttt_jmlkoli"]); koli > 0 {
			updates["bttt_jmlunit"] = koli
		}
	}
	if payload["bttt_berat"] != nil {
		if brt := toFloat(payload["bttt_berat"]); brt > 0 {
			updates["bttt_berat"] = brt
		}
	}
	if payload["bttt_beratvol"] != nil {
		updates["bttt_beratvol"] = toFloat(payload["bttt_beratvol"])
	}
	if payload["bttt_ukuran"] != nil {
		updates["bttt_ukuran"] = fmt.Sprintf("%.3f", toFloat(payload["bttt_ukuran"]))
	}

	if v := cleanStringVal(payload["bttt_asalcustid"]); v != "" {
		updates["bttt_asalcustid"] = v
	}
	if v := cleanStringVal(payload["bttt_asalname"]); v != "" {
		updates["bttt_asalname"] = v
	}
	if v := cleanStringVal(payload["bttt_asalalamat"]); v != "" {
		updates["bttt_asalalamat"] = v
	}
	if v := cleanStringVal(payload["bttt_asalkota"]); v != "" {
		updates["bttt_asalkota"] = v
	}
	if v := cleanStringVal(payload["bttt_asaltelp"]); v != "" {
		updates["bttt_asaltelp"] = v
	}

	// 1. Update Tanggal BTT (dengan proteksi Invoice & Sinkronisasi ke LSPB)
	var tanggalBaruSync string
	if allowEditTgl, ok := payload["allow_edit_tanggal"].(bool); ok && allowEditTgl {
		if v := cleanStringVal(payload["bttt_tanggal"]); v != "" {
			if len(v) >= 10 {
				v = v[:10]
			}
			if parsedTgl, errT := time.Parse("2006-01-02", v); errT == nil {
				tglLamaStr := ""
				if !existingBtt.BtttTanggal.IsZero() {
					tglLamaStr = existingBtt.BtttTanggal.Format("2006-01-02")
				}

				if tglLamaStr != v {
					// Cek apakah BTT sudah dibuatkan Invoice aktif
					var invNo string
					database.Raw(`
						SELECT TRIM(h.artih_id)
						FROM public.art_t_invoiced d
						JOIN public.art_t_invoiceh h ON TRIM(h.artih_id) = TRIM(d.artid_artihid)
						WHERE TRIM(d.artid_bttid::varchar) = TRIM(?)
						  AND COALESCE(h.artih_delete, 'N') <> 'Y'
						LIMIT 1
					`, bttID).Scan(&invNo)

					if invNo != "" {
						c.JSON(http.StatusBadRequest, gin.H{
							"status":  "error",
							"message": fmt.Sprintf("Tanggal BTT tidak dapat diubah karena sudah masuk ke Invoice (%s). Keluarkan dari Invoice terlebih dahulu!", invNo),
						})
						return
					}

					// Pertahankan jam/menit/detik asli BTT
					jamAsli := time.Now()
					if !existingBtt.BtttTanggal.IsZero() {
						jamAsli = existingBtt.BtttTanggal
					}
					updates["bttt_tanggal"] = time.Date(
						parsedTgl.Year(), parsedTgl.Month(), parsedTgl.Day(),
						jamAsli.Hour(), jamAsli.Minute(), jamAsli.Second(), 0, jamAsli.Location(),
					)
					tanggalBaruSync = v
				}
			}
		}
	}

	tx := database.Begin()

	res := tx.Table("public.mkt_t_econote").
		Where("TRIM(bttt_id) = ?", bttID).
		Updates(updates)

	if res.Error != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal update BTT: " + res.Error.Error()})
		return
	}
	if res.RowsAffected == 0 {
		tx.Rollback()
		c.JSON(http.StatusNotFound, gin.H{"status": "error", "message": fmt.Sprintf("Data BTT %s tidak ditemukan di database", bttID)})
		return
	}

	// Sinkronkan tanggal ke tabel LSPB (opr_t_transportlspb) jika tanggal berubah
	if tanggalBaruSync != "" {
		var lspbExists *string
		_ = tx.Raw("SELECT to_regclass('public.opr_t_transportlspb')").Scan(&lspbExists).Error
		if lspbExists != nil && *lspbExists != "" {
			var lspbDateCols []string
			tx.Raw(`
				SELECT column_name
				FROM information_schema.columns
				WHERE table_schema = 'public'
				  AND table_name = 'opr_t_transportlspb'
				  AND column_name IN ('tanggal_btt', 'tgl_btt', 'tanggal_kirim', 'tgl_kirim', 'tanggal_do', 'tgl_do')
			`).Scan(&lspbDateCols)

			for _, col := range lspbDateCols {
				tx.Exec(
					"UPDATE public.opr_t_transportlspb SET "+col+" = ? WHERE TRIM(nomorbtt::varchar) = TRIM(?) AND "+col+" IS NOT NULL",
					tanggalBaruSync, bttID,
				)
			}
		}
	}

	tx.Commit()

	msgSukses := fmt.Sprintf("Data & harga BTT %s berhasil diperbarui!", bttID)
	if tanggalBaruSync != "" {
		msgSukses = fmt.Sprintf("Data BTT %s & tanggal LSPB berhasil diperbarui ke %s!", bttID, tanggalBaruSync)
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"btt_no":  bttID,
		"message": msgSukses,
	})

}

func GetBTT(c *gin.Context) {
	ptID, exists := c.Get("pt_id")
	if !exists || fmt.Sprintf("%v", ptID) == "" {
		ptID = "C"
	}

	database, ok := db.ResolveDB(fmt.Sprintf("%v", ptID))
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Koneksi database gagal"})
		return
	}

	// Tangkap seluruh parameter filter dari React
	agenID := strings.TrimSpace(c.Query("agen_id"))
	if strings.EqualFold(agenID, "ALL") {
		agenID = ""
	}

	isHoldingUser := agenID == ""
	if !isHoldingUser {
		var agenInfo struct {
			IsPusat string `gorm:"column:is_pusat"`
		}
		database.Raw(`
			SELECT 
				CASE 
					WHEN UPPER(TRIM(COALESCE(to_jsonb(a)->>'agen_pusatyn', ''))) = 'Y' THEN 'Y'
					WHEN UPPER(TRIM(COALESCE(a.agen_nama, ''))) LIKE '%PUSAT%' 
					     OR UPPER(TRIM(COALESCE(a.agen_nama, ''))) LIKE '%HOLDING%' THEN 'Y'
					ELSE 'N'
				END AS is_pusat
			FROM public.glb_m_agen a
			WHERE TRIM(a.agen_id::varchar) = TRIM(?)
			   OR TRIM(a.agen_kode::varchar) = TRIM(?)
			   OR UPPER(TRIM(a.agen_nama)) = UPPER(TRIM(?))
			LIMIT 1
		`, agenID, agenID, agenID).Scan(&agenInfo)

		if agenInfo.IsPusat == "Y" {
			isHoldingUser = true
		}
	}

	cabang := strings.TrimSpace(c.Query("cabang"))
	startDate := strings.TrimSpace(c.Query("start_date"))
	endDate := strings.TrimSpace(c.Query("end_date"))
	bypassTanggal := c.Query("bypass_tanggal") == "Y" || c.Query("bypass_tanggal") == "true"
	jenisBTT := strings.TrimSpace(c.Query("jenis_btt"))
	customer := strings.TrimSpace(c.Query("customer"))
	noBTT := strings.TrimSpace(c.Query("no_btt"))
	kota := strings.TrimSpace(c.Query("kota"))

	type BTTGridRow struct {
		ID          string    `json:"id" gorm:"column:id"`
		BtttID      string    `json:"bttt_id" gorm:"column:id"`
		Tanggal     time.Time `json:"tanggal" gorm:"column:tanggal"`
		BtttTanggal string    `json:"bttt_tanggal" gorm:"column:bttt_tanggal_str"`

		// Pengirim
		CustomerNama  string `json:"customer_nama" gorm:"column:customer_nama"`
		PengirimCetak string `json:"pengirim_cetak" gorm:"column:pengirim_cetak"`

		AsalCustID     string `json:"asal_custid" gorm:"column:asal_custid"`
		BtttAsalCustID string `json:"bttt_asalcustid" gorm:"column:asal_custid"`
		AsalName       string `json:"asal_name" gorm:"column:asal_name"`
		BtttAsalName   string `json:"bttt_asalname" gorm:"column:asal_name"`
		AsalAlamat     string `json:"asal_alamat" gorm:"column:asal_alamat"`
		BtttAsalAlamat string `json:"bttt_asalalamat" gorm:"column:asal_alamat"`
		AsalKota       string `json:"asal_kota" gorm:"column:asal_kota"`
		BtttAsalKota   string `json:"bttt_asalkota" gorm:"column:asal_kota"`
		AsalTelp       string `json:"asal_telp" gorm:"column:asal_telp"`
		BtttAsalTelp   string `json:"bttt_asaltelp" gorm:"column:asal_telp"`
		BtttJenisHarga string `json:"bttt_jenisharga" gorm:"column:bttt_jenisharga"`
		BtttPembayaran string `json:"bttt_pembayaran" gorm:"column:bttt_pembayaran"`
		BtttServID     string `json:"bttt_servid" gorm:"column:bttt_servid"`
		BtttVia        string `json:"bttt_via" gorm:"column:bttt_via"`

		// Penerima
		TujuanCustID     string `json:"tujuan_custid" gorm:"column:tujuan_custid"`
		BtttTujuanCustID string `json:"bttt_tujuancustid" gorm:"column:tujuan_custid"`
		TujuanNama       string `json:"tujuan_nama" gorm:"column:tujuan_nama"`
		BtttTujuanNama   string `json:"bttt_tujuannama" gorm:"column:tujuan_nama"`
		TujuanAlamat     string `json:"tujuan_alamat" gorm:"column:tujuan_alamat"`
		BtttTujuanAlamat string `json:"bttt_tujuanalamat" gorm:"column:tujuan_alamat"`
		TujuanKota       string `json:"tujuan_kota" gorm:"column:tujuan_kota"`
		BtttTujuanKota   string `json:"bttt_tujuankota" gorm:"column:tujuan_kota"`
		TujuanKecamatan  string `json:"tujuan_kecamatan" gorm:"column:tujuan_kecamatan"`
		BtttTujuanKec    string `json:"bttt_tujuankecamatan" gorm:"column:tujuan_kecamatan"`
		TujuanKelurahan  string `json:"tujuan_kelurahan" gorm:"column:tujuan_kelurahan"`
		BtttTujuanKel    string `json:"bttt_tujuankelurahan" gorm:"column:tujuan_kelurahan"`
		TujuanKodePos    string `json:"tujuan_kodepos" gorm:"column:tujuan_kodepos"`
		BtttTujuanKode   string `json:"bttt_tujuankodepos" gorm:"column:tujuan_kodepos"`
		TujuanPropinsi   string `json:"tujuan_propinsi" gorm:"column:tujuan_propinsi"`
		BtttTujuanProp   string `json:"bttt_tujuanpropinsi" gorm:"column:tujuan_propinsi"`
		TujuanTelp       string `json:"tujuan_telp" gorm:"column:tujuan_telp"`
		BtttTujuanTelp   string `json:"bttt_tujuantelp" gorm:"column:tujuan_telp"`
		UP               string `json:"up" gorm:"column:up"`
		BtttUP           string `json:"bttt_up" gorm:"column:up"`

		// Rincian Muatan & Biaya
		NamaBarang     string  `json:"nama_barang" gorm:"column:nama_barang"`
		BtttNamaBarang string  `json:"bttt_namabarang" gorm:"column:nama_barang"`
		Harga          float64 `json:"harga" gorm:"column:harga"`
		BtttHarga      float64 `json:"bttt_harga" gorm:"column:harga"`
		CreateBy       string  `json:"create_by" gorm:"column:create_by"`

		NoSuratJalan     string `json:"no_surat_jalan" gorm:"column:no_surat_jalan"`
		BtttNoSuratJalan string `json:"bttt_nosuratjalan" gorm:"column:no_surat_jalan"`
		Keterangan       string `json:"keterangan" gorm:"column:keterangan"`
		BtttKet          string `json:"bttt_ket" gorm:"column:keterangan"`
		IsiKiriman       string `json:"isi_kiriman" gorm:"column:isi_kiriman"`
		BtttIsiKiriman   string `json:"bttt_isikiriman" gorm:"column:isi_kiriman"`

		JumlahKoli       int     `json:"jumlah_koli" gorm:"column:jumlah_koli"`
		BtttJmlKoli      int     `json:"bttt_jmlkoli" gorm:"column:jumlah_koli"`
		Berat            float64 `json:"berat" gorm:"column:berat"`
		BtttBerat        float64 `json:"bttt_berat" gorm:"column:berat"`
		BeratVolume      float64 `json:"berat_volume" gorm:"column:berat_volume"`
		BtttBeratVol     float64 `json:"bttt_beratvol" gorm:"column:berat_volume"`
		Kubikasi         float64 `json:"kubikasi" gorm:"column:kubikasi"`
		BiayaPenerus     float64 `json:"biaya_penerus" gorm:"column:biaya_penerus"`
		BiayaPacking     float64 `json:"biaya_packing" gorm:"column:biaya_packing"`
		MetodePembayaran string  `json:"metode_pembayaran" gorm:"column:metode_pembayaran"`
		JenisLayanan     string  `json:"jenis_layanan" gorm:"column:jenis_layanan"`

		AgenNama   string `json:"agen_nama" gorm:"column:agen_nama"`
		AgenAlamat string `json:"agen_alamat" gorm:"column:agen_alamat"`
		AgenKota   string `json:"agen_kota" gorm:"column:agen_kota"`
		AgenTelp   string `json:"agen_telp" gorm:"column:agen_telp"`

		AsalAgenID         string `json:"asal_agen_id" gorm:"column:asal_agen_id"`
		BtttAsalAgenID     string `json:"bttt_asalagenid" gorm:"column:asal_agen_id"`
		TujuanAgenID       string `json:"tujuan_agen_id" gorm:"column:tujuan_agen_id"`
		BtttTujuanAgenID   string `json:"bttt_tujuanagenid" gorm:"column:tujuan_agen_id"`
		TujuanAgenNama     string `json:"tujuan_agen_nama" gorm:"column:tujuan_agen_nama"`
		BtttPaketYN        string `json:"bttt_paketyn" gorm:"column:bttt_paketyn"`
		BtttCharterJnsKend string `json:"bttt_charterjnskend" gorm:"column:bttt_charterjnskend"`
		StorageCode        string `json:"storagecode" gorm:"column:storagecode"`
		KetDOKembali       string `json:"ket_do_kembali" gorm:"column:ket_do_kembali"`
		AktifYN            string `json:"aktif_yn" gorm:"column:aktif_yn"`
		Status             string `json:"status" gorm:"column:status_label"`
	}

	query := database.Table("public.mkt_t_econote e").
		Select(`
			TRIM(BOTH FROM e.bttt_id::varchar) AS id,
			e.bttt_tanggal AS tanggal,
			TO_CHAR(e.bttt_tanggal, 'YYYY-MM-DD') AS bttt_tanggal_str,
			
			-- IDENTITAS CUSTOMER & PENGIRIM (Murni dari DB tanpa hardcode)
			COALESCE(NULLIF(TRIM(e.bttt_asalcustid), ''), TRIM(c.cust_id), '') AS asal_custid,
			COALESCE(NULLIF(TRIM(c.cust_name), ''), NULLIF(TRIM(e.bttt_asalname), ''), '') AS customer_nama,
			COALESCE(NULLIF(TRIM(e.bttt_asalname), ''), TRIM(c.cust_name), '') AS asal_name,
			CASE 
				WHEN TRIM(COALESCE(c.cust_name, '')) <> '' 
				     AND UPPER(TRIM(COALESCE(e.bttt_asalname, ''))) <> UPPER(TRIM(c.cust_name))
				     AND TRIM(COALESCE(e.bttt_asalname, '')) <> ''
				THEN TRIM(e.bttt_asalname) || ' (' || TRIM(c.cust_name) || ')'
				ELSE COALESCE(NULLIF(TRIM(e.bttt_asalname), ''), TRIM(c.cust_name), '')
			END AS pengirim_cetak,
			COALESCE(NULLIF(e.bttt_asalalamat, ''), c.cust_alamat1, '') AS asal_alamat,
			COALESCE(NULLIF(e.bttt_asalkota, ''), c.cust_kotaid, '') AS asal_kota,
			COALESCE(NULLIF(e.bttt_asaltelp, ''), c.cust_telp1, '') AS asal_telp,
			COALESCE(to_jsonb(e)->>'bttt_storagecode', to_jsonb(e)->>'storagecode', '') AS storagecode,
			COALESCE(to_jsonb(e)->>'ket_do_kembali', '') AS ket_do_kembali,
			COALESCE(e.bttt_tujuanagenid, '') AS tujuan_agen_id,
			COALESCE(a2.agen_nama, '') AS tujuan_agen_nama,

			-- IDENTITAS PENERIMA
			COALESCE(e.bttt_tujuancustid, '') AS tujuan_custid,
			COALESCE(e.bttt_tujuannama, '') AS tujuan_nama,
			COALESCE(e.bttt_tujuanalamat, '') AS tujuan_alamat,
			COALESCE(e.bttt_tujuankota, '') AS tujuan_kota,
			COALESCE(e.bttt_tujuankecamatan, '') AS tujuan_kecamatan,
			COALESCE(e.bttt_tujuankelurahan, '') AS tujuan_kelurahan,
			COALESCE(e.bttt_tujuankodepos, '') AS tujuan_kodepos,
			COALESCE(e.bttt_tujuanpulau, '') AS tujuan_propinsi,
			COALESCE(e.bttt_tujuantelp, '') AS tujuan_telp,
			COALESCE(NULLIF(TRIM(e.bttt_up), ''), '') AS up,
			COALESCE(e.bttt_paketyn, 'Y') AS bttt_paketyn,
			COALESCE(e.bttt_charterjnskend, '') AS bttt_charterjnskend,

			-- BARANG & TARIF (Murni dari kolom DB)
			COALESCE(
				NULLIF(TRIM(e.bttt_namabarang), ''),
				NULLIF(TRIM(to_jsonb(e)->>'bttt_isikiriman'), ''),
				NULLIF(TRIM(SUBSTRING(COALESCE(e.bttt_ket, '') FROM '^([^(]+)\(\d+\s*KOLI\)')), ''),
				''
			) AS nama_barang,
			COALESCE(e.bttt_harga, 0) AS harga,
			CASE 
				WHEN e.bttt_updateid IS NOT NULL AND e.bttt_updateid <> '' AND e.bttt_updateid !~ '^[0-9]+$' THEN e.bttt_updateid
				WHEN e.bttt_up IS NOT NULL AND e.bttt_up <> '' THEN e.bttt_up
				ELSE ''
			END AS create_by,
			COALESCE(e.bttt_nosuratjalan, '') AS no_surat_jalan,
			COALESCE(e.bttt_ket, '') AS keterangan,
			COALESCE(
				NULLIF(TRIM(to_jsonb(e)->>'bttt_isikiriman'), ''),
				NULLIF(TRIM(e.bttt_namabarang), ''),
				NULLIF(TRIM(SUBSTRING(COALESCE(e.bttt_ket, '') FROM '^([^(]+)\(\d+\s*KOLI\)')), ''),
				''
			) AS isi_kiriman,
			COALESCE(e.bttt_jmlunit, 1) AS jumlah_koli,
			COALESCE(e.bttt_berat, 0) AS berat,
			COALESCE(e.bttt_beratvol, 0) AS berat_volume,
			COALESCE(NULLIF(regexp_replace(COALESCE(e.bttt_ukuran::text, '0'), '[^0-9.]', '', 'g'), '')::numeric, 0) AS kubikasi,
			COALESCE(e.bttt_biayapenerus, 0) AS biaya_penerus,
			COALESCE(
				NULLIF(e.bttt_biayapacking, 0),
				p.pck_biaya,
				0
			) AS biaya_packing,

			-- METODE PEMBAYARAN (Murni baca nilai dari DB tanpa hardcode customer tertentu)
			CASE 
				WHEN UPPER(TRIM(COALESCE(e.bttt_pembayaran::text, ''))) IN ('0', 'TUNAI') THEN '0'
				WHEN UPPER(TRIM(COALESCE(e.bttt_pembayaran::text, ''))) IN ('2', 'KREDIT') THEN '2'
				WHEN UPPER(TRIM(COALESCE(e.bttt_pembayaran::text, ''))) IN ('1', 'TAGIH TUJUAN') THEN '1'
				ELSE TRIM(COALESCE(NULLIF(e.bttt_jenisharga::text, ''), '0'))
			END AS bttt_pembayaran,
			TRIM(COALESCE(e.bttt_jenisharga::text, '0')) AS bttt_jenisharga,
			CASE 
				WHEN UPPER(TRIM(COALESCE(NULLIF(e.bttt_pembayaran::text, ''), e.bttt_jenisharga::text))) IN ('0', 'TUNAI') THEN 'TUNAI'
				WHEN UPPER(TRIM(COALESCE(NULLIF(e.bttt_pembayaran::text, ''), e.bttt_jenisharga::text))) IN ('2', 'KREDIT') THEN 'KREDIT'
				ELSE 'TAGIH TUJUAN'
			END AS metode_pembayaran,

			CASE 
				WHEN COALESCE(TRIM(e.bttt_charterjnskend), '') <> '' OR UPPER(COALESCE(e.bttt_ket, '')) LIKE '%CARTER%' OR UPPER(COALESCE(e.bttt_ket, '')) LIKE '%CHARTER%' THEN 'CHARTER'
				WHEN e.bttt_paketyn = 'Y' THEN 'REGULER'
				ELSE 'CHARTER'
			END AS jenis_layanan,

			COALESCE(NULLIF(TRIM(a.agen_nama), ''), '') AS agen_nama,
			COALESCE(NULLIF(TRIM(a.agen_alamat), ''), '') AS agen_alamat,
			COALESCE(NULLIF(TRIM(a.agen_kota), ''), '') AS agen_kota,
			COALESCE(
				NULLIF(TRIM(CONCAT_WS(' / ',
					NULLIF(TRIM(COALESCE(
						to_jsonb(a)->>'agen_phone1',
						to_jsonb(a)->>'agen_telp1',
						to_jsonb(a)->>'agen_telp',
						to_jsonb(a)->>'agen_phone',
						''
					)), ''),
					NULLIF(TRIM(COALESCE(
						to_jsonb(a)->>'agen_phone2',
						to_jsonb(a)->>'agen_telp2',
						''
					)), '')
				)), ''),
				''
			) AS agen_telp,


			COALESCE(e.bttt_asalagenid, '') AS asal_agen_id,
			TRIM(COALESCE(e.bttt_servid::varchar, '')) AS bttt_servid,
			UPPER(TRIM(COALESCE(s.serv_name, ''))) AS bttt_via,
			COALESCE(e.bttt_tujuanagenid, '') AS tujuan_agen_id,
			UPPER(TRIM(COALESCE(e.bttt_aktifyn, 'Y'))) AS aktif_yn,
			CASE 
				WHEN UPPER(TRIM(COALESCE(e.bttt_aktifyn, 'Y'))) = 'N' THEN 'NON ACTIVE'
				ELSE 'ACTIVE'
			END AS status_label
		`).
		Joins("LEFT JOIN public.mkt_m_customer c ON TRIM(c.cust_id::varchar) = TRIM(e.bttt_asalcustid::varchar)").
		Joins("LEFT JOIN public.glb_m_agen a ON LPAD(TRIM(a.agen_id::varchar), 3, '0') = LPAD(TRIM(COALESCE(NULLIF(TRIM(e.bttt_asalagenid::varchar), ''), LEFT(TRIM(e.bttt_id::varchar), 3))), 3, '0')").
		Joins("LEFT JOIN public.glb_m_agen a2 ON TRIM(a2.agen_id::varchar) = TRIM(e.bttt_tujuanagenid::varchar)").
		Joins("LEFT JOIN public.pck_t_packing p ON TRIM(p.pck_id::varchar) = TRIM(e.bttt_packingid::varchar)").
		Joins("LEFT JOIN public.mkt_m_service s ON TRIM(s.serv_id::varchar) = TRIM(e.bttt_servid::varchar)")

	// 1. Filter Tanggal
	if !bypassTanggal && startDate != "" && endDate != "" {
		query = query.Where("e.bttt_tanggal BETWEEN ? AND ?", startDate+" 00:00:00", endDate+" 23:59:59")
	}

	// 2. Filter Cabang
	if cabang != "" && cabang != "-- SEMUA CABANG --" && cabang != "ALL" {
		cabang3 := resolveAgenKode3Digit(database, cabang)
		cabangNoZero := strings.TrimLeft(cabang3, "0")
		query = query.Where(`(
			TRIM(BOTH FROM e.bttt_asalagenid::varchar) IN (?, ?, TRIM(?))
			OR a.agen_kode = ? 
			OR a.agen_nama ILIKE ?
		)`, cabang3, cabangNoZero, cabang, cabang, "%"+cabang+"%")
	} else if !isHoldingUser && agenID != "" {
		agen3 := resolveAgenKode3Digit(database, agenID)
		agenNoZero := strings.TrimLeft(agen3, "0")
		query = query.Where(`(
			TRIM(BOTH FROM e.bttt_asalagenid::varchar) IN (?, ?, TRIM(?))
			OR a.agen_kode = ?
		)`, agen3, agenNoZero, agenID, agenID)
	}

	// 3. Filter Jenis Pembayaran
	if jenisBTT != "" {
		query = query.Where("e.bttt_jenisharga = ?", jenisBTT)
	}

	// 4. Filter Customer / Pengirim (Mencakup nama di master customer c.cust_name maupun bttt_asalname)
	if customer != "" {
		query = query.Where("(c.cust_name ILIKE ? OR e.bttt_asalname ILIKE ? OR e.bttt_asalcustid ILIKE ?)",
			"%"+customer+"%", "%"+customer+"%", "%"+customer+"%")
	}

	// 5. Filter Nomor Resi BTT
	if noBTT != "" {
		query = query.Where("e.bttt_id ILIKE ?", "%"+noBTT+"%")
	}

	// 6. Filter Kota Tujuan
	if kota != "" {
		query = query.Where("(e.bttt_tujuankota ILIKE ? OR e.bttt_tujuankecamatan ILIKE ?)", "%"+kota+"%", "%"+kota+"%")
	}

	// UNLIMITED (Tanpa .Limit)
	var list []BTTGridRow
	err := query.Order("e.bttt_tanggal DESC, e.bttt_id DESC").Scan(&list).Error
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Database error: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status": "success",
		"data":   list,
	})
}

func CheckLockBTT(c *gin.Context) {
	ptID, exists := c.Get("pt_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "PT ID tidak ditemukan di token"})
		return
	}

	agenID := strings.TrimSpace(c.Query("agen_id"))
	if agenID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Parameter agen_id wajib diisi, bro!"})
		return
	}

	database, ok := db.ResolveDB(fmt.Sprintf("%v", ptID))
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Koneksi database gagal"})
		return
	}

	// =========================================================================
	// 🛑 LAPISAN 0: PROTEKSI PUSAT DAKOTA (DENGAN BYPASS TOGGLE PARAMETER)
	// =========================================================================
	upperAgen := strings.ToUpper(agenID)
	var agenNama string
	database.Table("public.glb_m_agen").
		Select("agen_nama").
		Where("glb_agenid = ? OR agen_kode = ?", agenID, agenID).
		Scan(&agenNama)

	upperNamaDb := strings.ToUpper(agenNama)

	isPusat := agenID == "1" || agenID == "839" ||
		upperAgen == "PUSAT DAKOTA" || strings.Contains(upperAgen, "PUSAT") || strings.Contains(upperAgen, "HOLDING") ||
		strings.Contains(upperNamaDb, "PUSAT") || strings.Contains(upperNamaDb, "HOLDING")

	if isPusat {
		// Periksa apakah izin diizinkan dari menu Settings -> Aturan Operasional
		allowPusat := isPusatAllowedCreateBTT(database)
		if !allowPusat {
			c.JSON(http.StatusOK, gin.H{
				"is_locked": true,
				"layer":     0,
				"reason":    "Pusat Dakota (Holding) tidak diizinkan untuk membuat Bukti Tanda Terima (BTT)! Silakan ganti lokasi loket ke Agen / Cabang Operasional atau aktifkan izin di menu Setting Operasional.",
			})
			return
		}
	}

	loc, _ := time.LoadLocation("Asia/Jakarta")
	now := time.Now().In(loc)

	// ==========================================
	// LAPISAN 1: Lock Jam Operasional Global
	// ==========================================
	if now.Hour() >= 22 {
		c.JSON(http.StatusOK, gin.H{
			"is_locked": true,
			"layer":     1,
			"reason":    "Batas waktu input harian sudah habis (Cut-off 22:00 WIB). Silakan hubungi admin pusat.",
		})
		return
	}

	// ==========================================
	// LAPISAN 2: Lock Status Aktif Agen
	// ==========================================
	var statusAktif string
	err := database.Table("public.glb_m_agen").
		Select("glb_aktifyn").
		Where("glb_agenid = ?", agenID).
		Scan(&statusAktif).Error

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal check master agen: " + err.Error()})
		return
	}

	if statusAktif == "N" {
		c.JSON(http.StatusOK, gin.H{
			"is_locked": true,
			"layer":     2,
			"reason":    "ID Agen kamu dideaktivasi oleh sistem pusat. Tidak diizinkan membuat manifest/BTT baru.",
		})
		return
	}

	// ==========================================
	// LAPISAN 3: Proteksi Limit Kredit & Sisa Bayar Invoice
	// ==========================================
	var totalSisaBayar float64
	err = database.Table("public.art_t_invoiceh").
		Select("COALESCE(SUM(artih_sisabayar), 0)").
		Where("artih_custid = ? AND artih_delete = 'N'", agenID).
		Scan(&totalSisaBayar).Error

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal kalkulasi plafon piutang: " + err.Error()})
		return
	}

	if totalSisaBayar > 50000000 {
		c.JSON(http.StatusOK, gin.H{
			"is_locked": true,
			"layer":     3,
			"reason":    fmt.Sprintf("Plafon piutang jebol! Total tunggakan invoice kamu Rp %.2f melebihi batas limit.", totalSisaBayar),
		})
		return
	}

	// ==========================================
	// LAPISAN 4: Proteksi Periode Closing Buku
	// ==========================================
	var isClosed int
	currentPeriode := now.Format("200602") // Format: YYYYMM

	err = database.Table("public.glb_m_closing").
		Select("COUNT(1)").
		Where("closing_periode = ? AND closing_status = 'Y'", currentPeriode).
		Scan(&isClosed).Error

	if err == nil && isClosed > 0 {
		c.JSON(http.StatusOK, gin.H{
			"is_locked": true,
			"layer":     4,
			"reason":    "Periode akuntansi bulan ini sudah ditutup (Closed). Tidak bisa input transaksi baru.",
		})
		return
	}

	// ==========================================
	// SUKSES: Lolos Seluruh Proteksi Lock
	// ==========================================
	c.JSON(http.StatusOK, gin.H{
		"is_locked":   false,
		"message":     "Verifikasi lolos! Agen diizinkan melakukan input BTT.",
		"server_time": now.Format("2006-01-02 15:04:05"),
	})
}

// POST /api/btt/calculate-tarif
func CalculateTarif(c *gin.Context) {
	ptID, exists := c.Get("pt_id")
	if !exists || fmt.Sprintf("%v", ptID) == "" {
		ptID = "A"
	}
	database, ok := db.ResolveDB(fmt.Sprintf("%v", ptID))
	if !ok {
		database = db.DB
	}

	var req models.TarifRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Input data tidak valid: " + err.Error()})
		return
	}

	// cleanAgenID := strings.TrimSpace(req.AgenID)
	// if cleanAgenID == "" {
	// 	cleanAgenID = strings.TrimSpace(req.AsalKota)
	// }

	cleanAgenID := resolveAgenKode3Digit(database, req.AgenID)
	if req.AgenID == "" {
		cleanAgenID = resolveAgenKode3Digit(database, req.AsalKota)
	}

	cleanKecTujuan := strings.ToUpper(strings.TrimSpace(req.TujuanKec))

	log.Printf("🔍 [CalculateTarif] Mencari tarif mkt_m_eharga dari Agen ID: '%s' ➡️ Kecamatan: '%s'", cleanAgenID, cleanKecTujuan)

	var regulerRow map[string]interface{}
	var ekonomisRow map[string]interface{}

	// 🎯 1. Query Master Tarif Reguler dari mkt_m_eharga (servid = 1)
	_ = database.Table("public.mkt_m_eharga").
		Where("(agenid_asal = ? OR agenid_asal ILIKE ?) AND UPPER(tujuan_kecamatan) = ? AND (servid = '1' OR servid = 'R')",
			cleanAgenID, "%"+cleanAgenID+"%", cleanKecTujuan).
		First(&regulerRow).Error

	// Jika tidak ketemu exact, coba pencarian toleran (LIKE)
	if regulerRow == nil {
		_ = database.Table("public.mkt_m_eharga").
			Where("(agenid_asal = ? OR agenid_asal ILIKE ?) AND UPPER(tujuan_kecamatan) LIKE ?",
				cleanAgenID, "%"+cleanAgenID+"%", "%"+cleanKecTujuan+"%").
			First(&regulerRow).Error
	}

	// 🎯 2. Query Master Tarif Ekonomis (servid = 2 atau tabel pendukung jika ada)
	_ = database.Table("public.mkt_m_eharga").
		Where("(agenid_asal = ? OR agenid_asal ILIKE ?) AND UPPER(tujuan_kecamatan) LIKE ? AND (servid = '2' OR servid = 'E')",
			cleanAgenID, "%"+cleanAgenID+"%", "%"+cleanKecTujuan+"%").
		First(&ekonomisRow).Error

	if regulerRow == nil && ekonomisRow == nil {
		log.Printf("⚠️ [CalculateTarif] Rute tidak ditemukan di mkt_m_eharga")
		c.JSON(http.StatusNotFound, gin.H{
			"status": "error",
			"error":  fmt.Sprintf("Waduh bro, rute pengiriman kargo dari Agen ID %s ke %s belum terdaftar di database tarif!", cleanAgenID, cleanKecTujuan),
		})
		return
	}

	// 🎯 3. Hitung Berat & Biaya
	beratChargeable := req.BeratAsli
	if req.Panjang > 0 && req.Lebar > 0 && req.Tinggi > 0 {
		vol := (req.Panjang * req.Lebar * req.Tinggi) / 4000.0
		if vol > beratChargeable {
			beratChargeable = vol
		}
	}

	targetRow := regulerRow
	if strings.ToUpper(req.JenisLayanan) == "EKONOMIS" && ekonomisRow != nil {
		targetRow = ekonomisRow
	} else if regulerRow == nil && ekonomisRow != nil {
		targetRow = ekonomisRow
	}

	var hargaPerKg, minBerat, biayaPenerus float64

	// Helper konversi interface{} ke float64 aman
	toFloat := func(val interface{}) float64 {
		if val == nil {
			return 0
		}
		switch v := val.(type) {
		case float64:
			return v
		case float32:
			return float64(v)
		case int64:
			return float64(v)
		case int:
			return float64(v)
		case string:
			f, _ := strconv.ParseFloat(v, 64)
			return f
		default:
			return 0
		}
	}

	if targetRow != nil {
		hargaPerKg = toFloat(targetRow["hargapokok"])
		minBerat = toFloat(targetRow["minimalkg"])
		biayaPenerus = toFloat(targetRow["biayatambahan"])
	}

	beratFinal := beratChargeable
	if beratChargeable < minBerat {
		beratFinal = minBerat
	}

	totalHarga := beratFinal * hargaPerKg
	grandTotal := totalHarga + biayaPenerus

	c.JSON(http.StatusOK, gin.H{
		"status":           "success",
		"detected_asal":    cleanAgenID,
		"berat_chargeable": beratChargeable,
		"berat_final":      beratFinal,
		"harga_per_kg":     hargaPerKg,
		"minimum_berat":    minBerat,
		"biaya_penerus":    biayaPenerus,
		"grand_total":      grandTotal,
		"reguler_row":      regulerRow,
		"ekonomis_row":     ekonomisRow,
	})
}

func CreateBTT(c *gin.Context) {
	ptID, exists := c.Get("pt_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "PT ID tidak ditemukan di token"})
		return
	}

	// 1. Ambil identitas user pembuat BTT
	userID, _ := c.Get("username")
	if userID == nil || fmt.Sprintf("%v", userID) == "" {
		userID = "SYSTEM"
	}

	var rawPayload map[string]interface{}
	if err := c.ShouldBindJSON(&rawPayload); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Payload input form tidak valid: " + err.Error()})
		return
	}

	// 2. Resolve database sesuai tenant PT
	database, ok := db.ResolveDB(fmt.Sprintf("%v", ptID))
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Koneksi database gagal resolved"})
		return
	}

	// 3. Cek apakah asal agen tergolong PUSAT / HOLDING
	asalAgenRaw := strings.TrimSpace(fmt.Sprintf("%v", rawPayload["bttt_asalagenid"]))
	upperAsalAgen := strings.ToUpper(asalAgenRaw)
	asalKotaRaw := strings.ToUpper(strings.TrimSpace(fmt.Sprintf("%v", rawPayload["bttt_asalkota"])))

	isPusat := asalAgenRaw == "1" || asalAgenRaw == "839" ||
		upperAsalAgen == "PUSAT DAKOTA" || strings.Contains(upperAsalAgen, "PUSAT") || strings.Contains(upperAsalAgen, "HOLDING") ||
		strings.Contains(asalKotaRaw, "PUSAT") || strings.Contains(asalKotaRaw, "HOLDING")

	if isPusat {
		allowPusat := isPusatAllowedCreateBTT(database)
		if !allowPusat {
			c.JSON(http.StatusForbidden, gin.H{
				"status": "error",
				"error":  "Akses Ditolak! Pusat Dakota (Holding) tidak diizinkan membuat BTT baru. Silakan aktifkan izinnya di menu Settings -> Aturan Operasional.",
			})
			return
		}
		log.Printf("🔓 [BTT Center Bypass] Unit Pusat/Holding diizinkan menerbitkan BTT berdasarkan parameter glb_m_param.")
	}

	loc, _ := time.LoadLocation("Asia/Jakarta")
	now := time.Now().In(loc)

	// Gunakan tanggal pengiriman pilihan user di form
	tglPengiriman := now
	if rawTgl := cleanStringVal(rawPayload["bttt_tanggal"]); rawTgl != "" {
		if len(rawTgl) >= 10 {
			if parsedTgl, errTgl := time.ParseInLocation("2006-01-02", rawTgl[:10], loc); errTgl == nil {
				tglPengiriman = time.Date(
					parsedTgl.Year(), parsedTgl.Month(), parsedTgl.Day(),
					now.Hour(), now.Minute(), now.Second(), 0, loc,
				)
			}
		}
	}

	userAgenID, _ := c.Get("agen_id")

	// Generate nomor BTT dinamis berdasarkan tglPengiriman
	bttIDStr, errBttID := getUniqueBttID(database, rawPayload, ptID, userAgenID, tglPengiriman)
	if errBttID != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"status": "error",
			"error":  errBttID.Error(),
		})
		return
	}

	// =========================================================================
	// 1. RESOLVE ASAL AGEN ID DINAMIS
	// =========================================================================
	rawAgenCreate := ""
	if rawPayload["bttt_asalagenid"] != nil {
		valStr := strings.TrimSpace(fmt.Sprintf("%v", rawPayload["bttt_asalagenid"]))
		if valStr != "" && valStr != "<nil>" && !strings.EqualFold(valStr, "null") && valStr != "0" {
			rawAgenCreate = valStr
		}
	}
	if rawAgenCreate == "" && userAgenID != nil {
		valStr := strings.TrimSpace(fmt.Sprintf("%v", userAgenID))
		if valStr != "" && valStr != "<nil>" && !strings.EqualFold(valStr, "null") && valStr != "0" {
			rawAgenCreate = valStr
		}
	}
	asalAgenIDFinal := resolveAgenKode3Digit(database, rawAgenCreate)

	// =========================================================================
	// 2. RESOLVE TUJUAN AGEN ID DINAMIS
	// =========================================================================
	var tujuanAgenIDFinal string = "0"
	if rawPayload["bttt_tujuanagenid"] != nil {
		rawTujuan := strings.TrimSpace(fmt.Sprintf("%v", rawPayload["bttt_tujuanagenid"]))
		if rawTujuan != "" && rawTujuan != "<nil>" && rawTujuan != "null" && rawTujuan != "0" {
			tujuanAgenIDFinal = rawTujuan
		}
	}

	if tujuanAgenIDFinal == "0" {
		tujuanNamaRaw := strings.TrimSpace(fmt.Sprintf("%v", rawPayload["bttt_kodecabangagen"]))
		if tujuanNamaRaw == "" || tujuanNamaRaw == "<nil>" {
			tujuanNamaRaw = strings.TrimSpace(fmt.Sprintf("%v", rawPayload["bttt_tujuannama"]))
		}

		if tujuanNamaRaw != "" && tujuanNamaRaw != "<nil>" {
			type AgenLookup struct {
				AgenID   string `gorm:"column:agen_id"`
				AgenKode string `gorm:"column:agen_kode"`
			}
			var a AgenLookup

			errFind := database.Table("public.glb_m_agen").
				Select("agen_id, agen_kode").
				Where("TRIM(agen_id) = ? OR TRIM(agen_kode) = ? OR TRIM(agen_nama) = ?", tujuanNamaRaw, tujuanNamaRaw, tujuanNamaRaw).
				First(&a).Error

			if errFind != nil {
				queryPattern := "%" + strings.ReplaceAll(tujuanNamaRaw, " ", "%") + "%"
				database.Table("public.glb_m_agen").
					Select("agen_id, agen_kode").
					Where("agen_nama ILIKE ?", queryPattern).
					First(&a)
			}

			if a.AgenID != "" {
				tujuanAgenIDFinal = strings.TrimSpace(a.AgenID)
			} else if a.AgenKode != "" {
				tujuanAgenIDFinal = strings.TrimSpace(a.AgenKode)
			}
		}
	}

	// =========================================================================
	// 3. RESOLVE SERVID, ISI KIRIMAN, KOLI & ALAMAT TUJUAN
	// =========================================================================
	servIDFinal := "REGULER"
	if fmt.Sprintf("%v", rawPayload["bttt_paketyn"]) == "N" {
		servIDFinal = "EKONOMIS"
	}
	if rawPayload["bttt_servid"] != nil {
		strVal := strings.TrimSpace(fmt.Sprintf("%v", rawPayload["bttt_servid"]))
		if strVal != "" && strVal != "<nil>" {
			servIDFinal = strVal
		}
	}

	isiKirimanRaw := cleanStringVal(rawPayload["bttt_isikiriman"])
	if isiKirimanRaw == "" {
		isiKirimanRaw = "BARANG"
	}

	jmlKoliRaw := cleanStringVal(rawPayload["bttt_jmlkoli"])
	if jmlKoliRaw == "" {
		jmlKoliRaw = "1"
	}
	jmlKoliInt, errKoli := strconv.Atoi(jmlKoliRaw)
	if errKoli != nil || jmlKoliInt < 1 {
		jmlKoliInt = 1
	}

	tujuanAlamatRaw := cleanStringVal(rawPayload["bttt_tujuanalamat"])
	tujuanPropinsiRaw := cleanStringVal(rawPayload["bttt_tujuanpropinsi"])
	if tujuanPropinsiRaw != "" {
		if tujuanAlamatRaw != "" {
			tujuanAlamatRaw = tujuanAlamatRaw + ", " + tujuanPropinsiRaw
		} else {
			tujuanAlamatRaw = tujuanPropinsiRaw
		}
	}

	// =========================================================================
	// 4. PARSING NOMINAL, UP PENERIMA & KETERANGAN MURNI
	// =========================================================================
	parseDecimal := func(v interface{}) float64 {
		if v == nil {
			return 0
		}
		switch val := v.(type) {
		case float64:
			return val
		case float32:
			return float64(val)
		case int:
			return float64(val)
		case int64:
			return float64(val)
		case string:
			s := strings.TrimSpace(val)
			if s == "" || s == "<nil>" {
				return 0
			}
			if strings.Contains(s, ",") && strings.Contains(s, ".") {
				s = strings.ReplaceAll(s, ".", "")
				s = strings.ReplaceAll(s, ",", ".")
			} else {
				s = strings.ReplaceAll(s, ",", ".")
			}
			f, _ := strconv.ParseFloat(s, 64)
			return f
		default:
			return 0
		}
	}

	// UP Penerima (prioritaskan bttt_up_penerima)
	upPenerimaFinal := cleanStringVal(rawPayload["bttt_up_penerima"])
	if upPenerimaFinal == "" {
		upPenerimaFinal = cleanStringVal(rawPayload["bttt_up"])
	}

	// Keterangan murni sesuai input form
	keteranganMurni := cleanStringVal(rawPayload["bttt_ket"])

	// Biaya Packing & Biaya Penerus
	nominalPacking := parseDecimal(rawPayload["bttt_biayapacking"])
	nominalPenerus := parseDecimal(rawPayload["bttt_biayapenerus"])
	if nominalPenerus == 0 {
		nominalPenerus = parseDecimal(rawPayload["bttt_biayatambahan"])
	}

	// =========================================================================
	// 5. MAP INSERT KE DATABASE
	// =========================================================================
	dbRow := map[string]interface{}{
		"bttt_id":              cleanStringVal(bttIDStr),
		"bttt_tanggal":         tglPengiriman,
		"bttt_nosuratjalan":    cleanStringVal(rawPayload["bttt_nosuratjalan"]),
		"bttt_ket":             keteranganMurni,
		"bttt_nobttmanual":     cleanStringVal(rawPayload["bttt_nobttmanual"]),
		"bttt_dliexpryn":       cleanStringVal(rawPayload["bttt_dliexpryn"]),
		"bttt_promoid":         cleanStringVal(rawPayload["bttt_promoid"]),
		"bttt_asalcustid":      cleanStringVal(rawPayload["bttt_asalcustid"]),
		"bttt_asalname":        cleanStringVal(rawPayload["bttt_asalname"]),
		"bttt_asalalamat":      cleanStringVal(rawPayload["bttt_asalalamat"]),
		"bttt_asalkota":        cleanStringVal(rawPayload["bttt_asalkota"]),
		"bttt_asaltelp":        cleanStringVal(rawPayload["bttt_asaltelp"]),
		"bttt_tujuannama":      cleanStringVal(rawPayload["bttt_tujuannama"]),
		"bttt_up":              upPenerimaFinal,
		"bttt_tujuanalamat":    cleanStringVal(tujuanAlamatRaw),
		"bttt_tujuankota":      cleanStringVal(rawPayload["bttt_tujuankota"]),
		"bttt_tujuankelurahan": cleanStringVal(rawPayload["bttt_tujuankelurahan"]),
		"bttt_tujuankecamatan": cleanStringVal(rawPayload["bttt_tujuankecamatan"]),
		"bttt_tujuankodepos":   cleanStringVal(rawPayload["bttt_tujuankodepos"]),
		"bttt_tujuanemail":     cleanStringVal(rawPayload["bttt_tujuanemail"]),
		"bttt_tujuantelp":      cleanStringVal(rawPayload["bttt_tujuantelp"]),
		"bttt_tujuanagenid":    cleanStringVal(tujuanAgenIDFinal),
		"bttt_paketyn":         cleanStringVal(rawPayload["bttt_paketyn"]),
		"bttt_pembayaran":      cleanStringVal(rawPayload["bttt_jenisharga"]),
		"bttt_jenisharga":      cleanStringVal(rawPayload["bttt_jenisharga"]),
		"bttt_namabarang":      cleanStringVal(strings.ToUpper(isiKirimanRaw)),
		"bttt_jmlunit":         jmlKoliInt,
		"bttt_berat":           parseDecimal(rawPayload["bttt_berat"]),
		"bttt_beratvol":        parseDecimal(rawPayload["bttt_beratvol"]),
		"bttt_ukuran":          fmt.Sprintf("%.3f", parseDecimal(rawPayload["bttt_ukuran"])),
		"bttt_harga":           parseDecimal(rawPayload["bttt_harga"]),
		"bttt_biayapenerus":    nominalPenerus,
		"bttt_biayapacking":    nominalPacking,
		"bttt_spyn":            "Y",
		"bttt_aktifyn":         "Y",
		"bttt_servid":          cleanStringVal(servIDFinal),
		"bttt_asalagenid":      cleanStringVal(asalAgenIDFinal),
		"bttt_updateid":        fmt.Sprintf("%v", userID),
	}

	err := database.Table("public.mkt_t_econote").Create(&dbRow).Error
	if err != nil {
		fmt.Println("❌ [DB INSERT CRASH MELEDAK]:", err.Error())

		if strings.Contains(err.Error(), "23505") || strings.Contains(err.Error(), "duplicate key") {
			c.JSON(http.StatusConflict, gin.H{
				"status": "error",
				"error":  fmt.Sprintf("Waduh bro, nomor resi %s sudah pernah terdaftar di database! Harap refresh modal atau naikkan nomor urut manifest buntut kargo lu!", bttIDStr),
			})
			return
		}

		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal simpan ke database pusat logistik: " + err.Error()})
		return
	}

	var koliTempExists *string
	_ = database.Raw("SELECT to_regclass('public.mkt_t_econote_koli_temp')").Scan(&koliTempExists).Error
	if koliTempExists != nil && *koliTempExists != "" {
		for idx := 1; idx <= jmlKoliInt; idx++ {
			koliID := fmt.Sprintf("%s%04d", cleanStringVal(bttIDStr), idx)
			database.Table("public.mkt_t_econote_koli_temp").Create(map[string]interface{}{
				"bttt_id":     cleanStringVal(bttIDStr),
				"bttt_koliid": koliID,
			})
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": "Data Bukti Tanda Terima (BTT) Berhasil Disimpan ke Database!",
		"btt_no":  bttIDStr,
	})
}

func GetKecamatanByKota(c *gin.Context) {
	ptID, exists := c.Get("pt_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "PT ID tidak ditemukan"})
		return
	}

	namaKota := c.Query("kota")
	if namaKota == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Parameter kota wajib diisi, bro!"})
		return
	}

	database, ok := db.ResolveDB(fmt.Sprintf("%v", ptID))
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Koneksi database gagal"})
		return
	}

	type AreaKecamatan struct {
		Kecamatan string `json:"kecamatan" gorm:"column:kot_kecamatan"`
		KodePos   string `json:"kodepos" gorm:"column:kot_kodepos"`
	}
	var listKecamatan []AreaKecamatan

	err := database.Table("public.glb_m_kota").
		Select("kot_kecamatan, kot_kodepos").
		Where("kot_nama = ? AND kot_aktifyn = 'Y'", namaKota).
		Order("kot_kecamatan asc").
		Find(&listKecamatan).Error

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal fetch data kota: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status": "success",
		"data":   listKecamatan,
	})
}

func SearchAreaByKecamatan(c *gin.Context) {
	ptID, exists := c.Get("pt_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "PT ID tidak ditemukan"})
		return
	}

	searchKeyword := c.Query("search")
	if len(searchKeyword) < 3 {
		c.JSON(http.StatusOK, gin.H{"status": "success", "data": []gin.H{}})
		return
	}

	database, ok := db.ResolveDB(fmt.Sprintf("%v", ptID))
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Koneksi database gagal"})
		return
	}

	type AreaData struct {
		KodePos   string `json:"kodepos" gorm:"column:kodepos"`
		Kelurahan string `json:"desakelurahan" gorm:"column:desakelurahan"`
		Kecamatan string `json:"kecamatandistrik" gorm:"column:kecamatandistrik"`
		Kota      string `json:"kotakabupaten" gorm:"column:kotakabupaten"`
		Provinsi  string `json:"propinsi" gorm:"column:propinsi"`
	}
	var results []AreaData

	err := database.Table("public.glb_m_kodepos").
		Select("kodepos, desakelurahan, kecamatandistrik, kotakabupaten, propinsi").
		Where("kecamatandistrik ILIKE ?", "%"+searchKeyword+"%").
		Limit(15).
		Find(&results).Error

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal query data area: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status": "success",
		"data":   results,
	})
}

func ValidateBTTHandler(c *gin.Context) {
	ptID, exists := c.Get("pt_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "PT ID tidak ditemukan di token"})
		return
	}

	var req models.BttValidateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Data validasi tidak komplit: " + err.Error()})
		return
	}

	database, ok := db.ResolveDB(fmt.Sprintf("%v", ptID))
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Koneksi database gagal"})
		return
	}

	re := regexp.MustCompile(`^(08|\+628)\d{8,13}$`)

	if strings.TrimSpace(req.AsalTelp) != "" && !re.MatchString(strings.TrimSpace(req.AsalTelp)) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Format nomor telepon pengirim tidak valid! Wajib angka, minimal 10 digit, dan diawali 08 atau +62."})
		return
	}
	if strings.TrimSpace(req.TujuanTelp) != "" && !re.MatchString(strings.TrimSpace(req.TujuanTelp)) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Format nomor telepon penerima tidak valid! Wajib angka, minimal 10 digit, dan diawali 08 atau +62."})
		return
	}

	if req.CaraBayar == "1" && req.GrandTotal < 100000 {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": fmt.Sprintf("Metode Tagih Tujuan (COD) ditolak! Total biaya kargo kamu baru Rp %.2f. Syarat minimal wajib Rp 100.000, bro!", req.GrandTotal),
		})
		return
	}

	var totalTunggakan float64
	err := database.Table("public.art_t_invoiceh").
		Select("COALESCE(SUM(artih_sisabayar), 0)").
		Where("artih_custid = ? AND artih_delete = 'N'", req.AsalCustID).
		Scan(&totalTunggakan).Error

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal memverifikasi plafon piutang server: " + err.Error()})
		return
	}

	if (totalTunggakan + req.GrandTotal) > 50000000 {
		c.JSON(http.StatusForbidden, gin.H{
			"error": fmt.Sprintf("Transaksi diblokir sistem keuangan! Total piutang berjalan kamu (Rp %.2f) sudah melewati batas limit kredit 50 Juta.", totalTunggakan),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": "Validasi berlapis tingkat server sukses! Data aman untuk disimpan.",
	})
}

func GenerateCustIDUmumHandler(c *gin.Context) {
	kodeAgen := c.Query("kode_agen")
	if kodeAgen == "" {
		kodeAgen = "DKX"
	}

	now := time.Now()
	bulanStr := now.Format("01")
	tahunStr := now.Format("06")

	prefix := kodeAgen + bulanStr + tahunStr

	var count int64
	db.DB.Table("mkt_m_customer").
		Where("cust_id LIKE ?", prefix+"%").
		Count(&count)

	nextCounter := count + 1
	fiveDigitStr := fmt.Sprintf("%05d", nextCounter)

	generatedID := prefix + fiveDigitStr

	c.JSON(http.StatusOK, gin.H{
		"status":       "success",
		"generated_id": generatedID,
	})
}

// GET /api/btt/generate-custid?kode_agen=DENPASAR%20DLI%20AGEN
// GET /api/btt/generate-custid?kode_agen=...
func GenerateCustIDHandler(c *gin.Context) {
	ptID, exists := c.Get("pt_id")
	if !exists || fmt.Sprintf("%v", ptID) == "" {
		ptID = "C"
	}

	database, ok := db.ResolveDB(fmt.Sprintf("%v", ptID))
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Koneksi database tenant gagal"})
		return
	}

	inputAgenParam := strings.TrimSpace(c.Query("kode_agen"))
	prefix3, exactAgenID, _ := resolveExactAgenPrefix(database, inputAgenParam)

	// 1. Cari CUST ID 'UMUM' yang sudah terdaftar di mkt_m_customer untuk agen ini (misal: 2940000001)
	var mappedCustID string
	database.Table("public.mkt_m_customer").
		Select("TRIM(cust_id)").
		Where("(TRIM(cust_id) LIKE ? OR TRIM(cust_agenid) = ? OR TRIM(cust_kotaid) = ?)", prefix3+"%", exactAgenID, exactAgenID).
		Where("UPPER(TRIM(cust_name)) = 'UMUM'").
		Order("cust_id ASC").
		Limit(1).
		Scan(&mappedCustID)

	// 2. Fallback: ambil customer pertama milik agen tersebut jika 'UMUM' belum ada
	if mappedCustID == "" {
		database.Table("public.mkt_m_customer").
			Select("TRIM(cust_id)").
			Where("(TRIM(cust_id) LIKE ? OR TRIM(cust_agenid) = ? OR TRIM(cust_kotaid) = ?)", prefix3+"%", exactAgenID, exactAgenID).
			Order("cust_id ASC").
			Limit(1).
			Scan(&mappedCustID)
	}

	// 3. Fallback default format 10 digit jika agen masih kosong melompong
	if mappedCustID == "" {
		mappedCustID = fmt.Sprintf("%s0000001", prefix3)
	}

	c.JSON(http.StatusOK, gin.H{
		"status":       "success",
		"cust_id":      mappedCustID,
		"generated_id": mappedCustID,
	})
}

func SearchHistoryPengirimHandler(c *gin.Context) {
	keyword := c.Query("search")
	if len(keyword) < 1 {
		c.JSON(http.StatusOK, gin.H{"status": "success", "data": []gin.H{}})
		return
	}

	ptID, exists := c.Get("pt_id")
	if !exists {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "PT ID tidak ditemukan"})
		return
	}

	database, ok := db.ResolveDB(fmt.Sprintf("%v", ptID))
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Koneksi database tenant gagal"})
		return
	}

	type HistoryPengirimRes struct {
		PengirimNama   string `json:"pengirim_nama" gorm:"column:bttt_asalname"`
		PengirimAlamat string `json:"pengirim_alamat" gorm:"column:bttt_asalalamat"`
		PengirimTelp   string `json:"pengirim_telp" gorm:"column:bttt_asaltelp"`
		PengirimEmail  string `json:"pengirim_email" gorm:"column:bttt_asalemail"`
		PengirimKota   string `json:"pengirim_kota" gorm:"column:bttt_asalkota"`
	}

	var data []HistoryPengirimRes

	err := database.Table("public.mkt_t_econote").
		Select("bttt_asalname, bttt_asalalamat, bttt_asaltelp, bttt_asalemail, bttt_asalkota").
		Where("bttt_asalname ILIKE ?", "%"+keyword+"%").
		Group("bttt_asalname, bttt_asalalamat, bttt_asaltelp, bttt_asalemail, bttt_asalkota").
		Limit(5).
		Scan(&data).Error

	if err != nil {
		fmt.Println("🔥 ERROR QUERY Transaksi Econote:", err.Error())
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": err.Error()})
		return
	}

	if data == nil {
		data = []HistoryPengirimRes{}
	}

	c.JSON(http.StatusOK, gin.H{"status": "success", "data": data})
}

func cleanStringVal(val interface{}) string {
	if val == nil {
		return ""
	}
	str := strings.TrimSpace(fmt.Sprintf("%v", val))
	if str == "<nil>" {
		return ""
	}
	return str
}

func getUniqueBttID(database *gorm.DB, rawPayload map[string]interface{}, ptContext interface{}, agenContext interface{}, now time.Time) (string, error) {
	corpCode := ""
	if pt, ok := rawPayload["pt_id"]; ok && fmt.Sprintf("%v", pt) != "" && fmt.Sprintf("%v", pt) != "<nil>" {
		corpCode = strings.ToUpper(strings.TrimSpace(fmt.Sprintf("%v", pt)))
	} else if ptContext != nil && fmt.Sprintf("%v", ptContext) != "" {
		corpCode = strings.ToUpper(strings.TrimSpace(fmt.Sprintf("%v", ptContext)))
	}
	if corpCode == "" {
		corpCode = "C"
	}

	rawAgen := ""
	if asal, ok := rawPayload["bttt_asalagenid"]; ok {
		clean := strings.TrimSpace(fmt.Sprintf("%v", asal))
		if clean != "" && clean != "<nil>" && !strings.EqualFold(clean, "NULL") && clean != "0" {
			rawAgen = clean
		}
	}
	if rawAgen == "" && agenContext != nil {
		clean := strings.TrimSpace(fmt.Sprintf("%v", agenContext))
		if clean != "" && clean != "<nil>" && !strings.EqualFold(clean, "NULL") && clean != "0" {
			rawAgen = clean
		}
	}

	agenID := resolveAgenKode3Digit(database, rawAgen)
	return GenerateNomorResiBTTStandard(database, corpCode, agenID, now), nil
}

func CheckStatusClosingKemarin(c *gin.Context) {
	ptID, _ := c.Get("pt_id")
	if fmt.Sprintf("%v", ptID) == "<nil>" || fmt.Sprintf("%v", ptID) == "" {
		if altID, ok := c.Get("selected_pt"); ok {
			ptID = altID
		} else {
			ptID = "A"
		}
	}

	database, ok := db.ResolveDB(fmt.Sprintf("%v", ptID))
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Koneksi database gagal"})
		return
	}

	agenID := strings.TrimSpace(c.Query("agen_id"))
	if agenID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Parameter agen_id wajib dikirim!"})
		return
	}

	loc, _ := time.LoadLocation("Asia/Jakarta")
	hariKemarin := time.Now().In(loc).AddDate(0, 0, -1).Format("2006-01-02")

	// 1. Cek apakah ada BTT aktif kemarin
	var totalBttKemarin int64
	database.Table("public.mkt_t_econote").
		Where("(bttt_tanggal::date = ?::date OR bttt_tanggal::text LIKE ?)", hariKemarin, hariKemarin+"%").
		Where(`(
			CAST(bttt_asalagenid AS VARCHAR) = CAST(? AS VARCHAR)
			OR bttt_id ILIKE '%PUSAT DAKOTA%'
			OR bttt_id ILIKE ?
		)`, agenID, "%"+agenID+"%").
		Count(&totalBttKemarin)

	if totalBttKemarin == 0 {
		c.JSON(http.StatusOK, gin.H{"status": "allowed", "message": "Hari kemarin tidak ada transaksi BTT"})
		return
	}

	// 2. 🚀 FIX PENGECEKAN CLOSING: Cocokkan dengan PST001, kode agen, atau no closing /SB kemarin
	var countClosing int64
	cleanPattern := "%" + agenID + "%"

	database.Table("public.art_t_penjualanbtth").
		Where("(btth_tanggal::date = ?::date OR btth_tanggal::text LIKE ?)", hariKemarin, hariKemarin+"%").
		Where(`(
			CAST(btth_agenid AS VARCHAR) = CAST(? AS VARCHAR)
			OR CAST(btth_agenid AS VARCHAR) ILIKE ?
			OR btth_agenid = 'PST001'
			OR btth_id ILIKE '%/SB'
		)`, agenID, cleanPattern).
		Where("btth_activeyn = 'Y'").
		Count(&countClosing)

	// Jika ada BTT yang secara detail sudah masuk ke tabel art_t_penjualanbttd, anggap juga sudah closing
	if countClosing == 0 {
		var detailCount int64
		database.Table("public.art_t_penjualanbttd AS d").
			Joins("JOIN public.art_t_penjualanbtth AS h ON h.btth_id = d.bttd_btthid").
			Where("(h.btth_tanggal::date = ?::date OR h.btth_tanggal::text LIKE ?)", hariKemarin, hariKemarin+"%").
			Count(&detailCount)
		if detailCount > 0 {
			countClosing = detailCount
		}
	}

	if countClosing == 0 {
		c.JSON(http.StatusOK, gin.H{
			"status":  "blocked",
			"message": fmt.Sprintf("BTT kemarin (%s) belum di-closing! Selesaikan closingan terlebih dahulu untuk membuka akses transaksi BTT baru!", hariKemarin),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "allowed", "message": "Akses loket disetujui"})
}

// 🎯 1. PENCARIAN KECAMATAN (MURNI glb_m_ekodepos)
// GET /api/btt/search-geo?q=TEGALSARI
func SearchMasterGeoBtt(c *gin.Context) {
	keyword := strings.TrimSpace(c.Query("q"))
	if len(keyword) < 1 {
		c.JSON(http.StatusOK, gin.H{"status": "success", "data": []interface{}{}})
		return
	}

	ptID, exists := c.Get("pt_id")
	if !exists || fmt.Sprintf("%v", ptID) == "" {
		ptID = "A"
	}
	database, ok := db.ResolveDB(fmt.Sprintf("%v", ptID))
	if !ok {
		database = db.DB
	}

	var results []map[string]interface{}
	likeKeyword := "%" + keyword + "%"

	// 🌟 PERBAIKAN:
	// 1. DISTINCT ON kecamatan + kota agar Tegalsari Surabaya & Banyuwangi muncul keduanya
	// 2. Prioritaskan jika KECAMATAN yang cocok sama persis atau LIKE di depan (ORDER BY score)
	queryRaw := `
		SELECT 
			kodepos as id,
			COALESCE(propinsi, '') as propinsi,
			COALESCE(kotakabupaten, '') as kabupaten,
			COALESCE(kecamatandistrik, '') as kecamatan,
			COALESCE(desakelurahan, '') as kelurahan,
			COALESCE(kodepos, '') as kodepos
		FROM (
			SELECT DISTINCT ON (kecamatandistrik, kotakabupaten)
				kodepos,
				propinsi,
				kotakabupaten,
				kecamatandistrik,
				desakelurahan,
				CASE 
					WHEN UPPER(TRIM(kecamatandistrik)) = UPPER(TRIM(?)) THEN 1
					WHEN UPPER(TRIM(kecamatandistrik)) LIKE UPPER(?) THEN 2
					WHEN UPPER(TRIM(kotakabupaten)) LIKE UPPER(?) THEN 3
					WHEN UPPER(TRIM(desakelurahan)) = UPPER(TRIM(?)) THEN 4
					ELSE 5
				END AS priority_score
			FROM public.glb_m_ekodepos
			WHERE 
				TRIM(COALESCE(kecamatandistrik, '')) != '' AND 
				TRIM(COALESCE(kecamatandistrik, '')) != '-' AND
				(
					kecamatandistrik ILIKE ? OR
					kotakabupaten ILIKE ? OR
					desakelurahan ILIKE ? OR
					kodepos LIKE ?
				)
			ORDER BY kecamatandistrik, kotakabupaten, kodepos ASC
		) sub
		ORDER BY priority_score ASC, kecamatan ASC, kabupaten ASC
		LIMIT 25`

	if err := database.Raw(queryRaw, keyword, keyword+"%", keyword+"%", keyword, likeKeyword, likeKeyword, likeKeyword, likeKeyword).Scan(&results).Error; err != nil {
		log.Printf("❌ [search-geo] Gagal Scan glb_m_ekodepos: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal mencari data wilayah"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status": "success",
		"data":   results,
	})
}

// 🎯 2. LIST KELURAHAN BERDASARKAN KECAMATAN (MURNI glb_m_ekodepos)
// GET /api/btt/get-kelurahan?kecamatan=SAWANGAN
func GetKelurahanByKecamatan(c *gin.Context) {
	ptID, exists := c.Get("pt_id")
	if !exists || fmt.Sprintf("%v", ptID) == "" {
		ptID = "A"
	}
	database, ok := db.ResolveDB(fmt.Sprintf("%v", ptID))
	if !ok {
		database = db.DB
	}

	kecamatan := strings.TrimSpace(c.Query("kecamatan"))
	if kecamatan == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Parameter kecamatan wajib diisi"})
		return
	}

	type KelurahanRes struct {
		Kelurahan string `json:"kelurahan" gorm:"column:desakelurahan"`
		Kodepos   string `json:"kodepos" gorm:"column:kodepos"`
	}
	var listKelurahan []KelurahanRes

	err := database.Table("public.glb_m_ekodepos").
		Select("desakelurahan, kodepos").
		Where("UPPER(TRIM(kecamatandistrik)) = UPPER(TRIM(?))", kecamatan).
		Order("desakelurahan ASC").
		Find(&listKelurahan).Error

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status": "success",
		"data":   listKelurahan,
	})
}

// Helper Pembentuk Nomor BTT Resmi
func generateNomorBTT(database *gorm.DB, ptID string, custID string, now time.Time) string {
	// 1. Corporate Code (C = DLI, A = DBS, B = DLB)
	corpCode := strings.ToUpper(ptID)
	if corpCode == "" {
		corpCode = "C"
	}

	// 2. Format Waktu MMYY
	bulanStr := now.Format("01") // "08"
	tahunStr := now.Format("06") // "26"

	// Prefix Nomor BTT: Corporate + CustID + MM + YY (Contoh: "CDPS0010826")
	prefixBTT := fmt.Sprintf("%s%s%s%s", corpCode, custID, bulanStr, tahunStr)

	// 3. Cari Counter BTT Terakhir di tabel public.mkt_t_econote
	var lastBttID string
	database.Table("public.mkt_t_econote").
		Select("bttt_id").
		Where("bttt_id LIKE ?", prefixBTT+"%").
		Order("bttt_id DESC").
		Limit(1).
		Row().Scan(&lastBttID)

	nextUrutan := 1
	prefixLength := len(prefixBTT)

	if lastBttID != "" && len(lastBttID) > prefixLength {
		suffixUrutan := lastBttID[prefixLength:]
		var currentNo int
		fmt.Sscanf(suffixUrutan, "%d", &currentNo)
		nextUrutan = currentNo + 1
	}

	// Format Final Nomor BTT (Contoh: "CDPS001082600001")
	return fmt.Sprintf("%s%05d", prefixBTT, nextUrutan)
}

// Helper cek apakah Pusat Dakota diizinkan membuat BTT dari tabel glb_m_param
func isPusatAllowedCreateBTT(db *gorm.DB) bool {
	var val string
	err := db.Table("public.glb_m_param").
		Select("COALESCE(set_varvalue, 'N')").
		Where("TRIM(LOWER(set_varname)) = 'allow_pusat_create_btt'").
		Order("set_updatetime DESC NULLS LAST").
		Limit(1).
		Scan(&val).Error

	if err != nil {
		return false
	}
	return strings.ToUpper(strings.TrimSpace(val)) == "Y"
}

// 🌟 GENERATOR NOMOR RESI BTT STANDAR DAKOTA (Contoh: 001112026C000171)
// Format: [KODE_AGEN_3DIGIT][BULAN_2DIGIT][TAHUN_4DIGIT][KODE_PT][URUTAN_6DIGIT]
func GenerateNomorResiBTTStandard(database *gorm.DB, ptID string, agenID string, tgl time.Time) string {
	corpCode := strings.ToUpper(strings.TrimSpace(ptID))
	if corpCode == "" {
		corpCode = "C" // Default DLI
	}

	agenKode := strings.TrimSpace(agenID)
	if agenKode == "" {
		agenKode = "001"
	}
	// Pastikan kode agen 3 digit (contoh: "1" -> "001")
	if len(agenKode) < 3 {
		agenKode = fmt.Sprintf("%03s", agenKode)
	} else if len(agenKode) > 3 {
		agenKode = agenKode[:3]
	}

	bulanStr := tgl.Format("01")   // "11"
	tahunStr := tgl.Format("2006") // "2026"

	// Prefix Resi: Contoh "001112026C"
	prefixResi := fmt.Sprintf("%s%s%s%s", agenKode, bulanStr, tahunStr, corpCode)

	var lastResi string
	database.Table("public.mkt_t_econote").
		Select("bttt_id").
		Where("bttt_id LIKE ?", prefixResi+"%").
		Order("bttt_id DESC").
		Limit(1).
		Scan(&lastResi)

	nextUrut := 1
	prefixLen := len(prefixResi)
	if lastResi != "" && len(lastResi) >= prefixLen+6 {
		suffix := lastResi[prefixLen:]
		if n, errN := strconv.Atoi(suffix); errN == nil {
			nextUrut = n + 1
		}
	}

	res := fmt.Sprintf("%s%06d", prefixResi, nextUrut)

	// Guard loop anti-duplikasi race condition
	for {
		var cnt int64
		err := database.Table("public.mkt_t_econote").Where("bttt_id = ?", res).Count(&cnt).Error
		if err != nil || cnt == 0 {
			break
		}
		nextUrut++
		res = fmt.Sprintf("%s%06d", prefixResi, nextUrut)
	}

	return res
}

// =========================================================================
// 🗑️ SOFT DELETE / NON-AKTIFKAN BTT (UPDATE bttt_aktifyn = 'N')
// DELETE /api/marketing/btt/:id
// =========================================================================
func DeleteBTT(c *gin.Context) {
	ptID, exists := c.Get("pt_id")
	if !exists || fmt.Sprintf("%v", ptID) == "" {
		ptID = "C"
	}

	database, ok := db.ResolveDB(fmt.Sprintf("%v", ptID))
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Koneksi database gagal"})
		return
	}

	bttID := strings.TrimSpace(c.Param("id"))
	if bttID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Nomor BTT wajib disertakan"})
		return
	}

	userID, _ := c.Get("username")
	if userID == nil || fmt.Sprintf("%v", userID) == "" {
		userID = "SYSTEM"
	}

	// Soft delete persis seperti sistem ASP lawas (bttt_aktifyn = 'N')
	res := database.Table("public.mkt_t_econote").
		Where("TRIM(bttt_id) = ?", bttID).
		Updates(map[string]interface{}{
			"bttt_aktifyn":    "N",
			"bttt_updateid":   fmt.Sprintf("%v", userID),
			"bttt_updatetime": time.Now(),
		})

	if res.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal menonaktifkan BTT: " + res.Error.Error()})
		return
	}
	if res.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"status": "error", "message": "Nomor BTT tidak ditemukan"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": fmt.Sprintf("BTT %s berhasil dinonaktifkan / dihapus!", bttID),
	})
}

// =========================================================================
// 🏷️ GET DATA BARCODE KOLI PER BTT (UNTUK CETAK LABEL A4 / THERMAL ZEBRA)
// GET /api/marketing/btt/:id/barcode-koli?from=1&to=0
// =========================================================================
func GetBTTBarcodeKoli(c *gin.Context) {
	ptID, exists := c.Get("pt_id")
	if !exists || fmt.Sprintf("%v", ptID) == "" {
		ptID = "C"
	}

	database, ok := db.ResolveDB(fmt.Sprintf("%v", ptID))
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Koneksi database gagal"})
		return
	}

	bttID := strings.TrimSpace(c.Param("id"))
	fromKoli, _ := strconv.Atoi(c.DefaultQuery("from", "1"))
	toKoli, _ := strconv.Atoi(c.DefaultQuery("to", "0"))

	if fromKoli < 1 {
		fromKoli = 1
	}

	// Ambil data master BTT & nama agen asal/tujuan
	var bttInfo struct {
		BtttID       string `gorm:"column:bttt_id" json:"bttt_id"`
		JmlUnit      int    `gorm:"column:bttt_jmlunit" json:"bttt_jmlunit"`
		TujuanNama   string `gorm:"column:bttt_tujuannama" json:"bttt_tujuannama"`
		TujuanKota   string `gorm:"column:bttt_tujuankota" json:"bttt_tujuankota"`
		TujuanAlamat string `gorm:"column:bttt_tujuanalamat" json:"bttt_tujuanalamat"`
		AgenAsal     string `gorm:"column:agen_asal" json:"agen_asal"`
		AgenTujuan   string `gorm:"column:agen_tujuan" json:"agen_tujuan"`
		AsalAgenID   string `gorm:"column:bttt_asalagenid" json:"bttt_asalagenid"`
	}

	err := database.Table("public.mkt_t_econote e").
		Select(`
			TRIM(e.bttt_id) AS bttt_id,
			COALESCE(NULLIF(e.bttt_jmlunit, 0), 1) AS bttt_jmlunit,
			COALESCE(e.bttt_tujuannama, '') AS bttt_tujuannama,
			COALESCE(e.bttt_tujuankota, '') AS bttt_tujuankota,
			COALESCE(e.bttt_tujuanalamat, '') AS bttt_tujuanalamat,
			COALESCE(NULLIF(TRIM(e.bttt_asalagenid::varchar), ''), LEFT(TRIM(e.bttt_id::varchar), 3), '') AS bttt_asalagenid,
			COALESCE(NULLIF(TRIM(a1.agen_nama), ''), '') AS agen_asal,
			COALESCE(NULLIF(TRIM(a2.agen_nama), ''), NULLIF(TRIM(e.bttt_tujuankota), ''), '') AS agen_tujuan
		`).
		Joins(`LEFT JOIN public.glb_m_agen a1 ON 
			LPAD(TRIM(a1.agen_id::varchar), 3, '0') = LPAD(TRIM(COALESCE(NULLIF(TRIM(e.bttt_asalagenid::varchar), ''), LEFT(TRIM(e.bttt_id::varchar), 3))), 3, '0')
			OR LPAD(TRIM(COALESCE(a1.agen_kode::varchar, '')), 3, '0') = LPAD(TRIM(COALESCE(NULLIF(TRIM(e.bttt_asalagenid::varchar), ''), LEFT(TRIM(e.bttt_id::varchar), 3))), 3, '0')`).
		Joins(`LEFT JOIN public.glb_m_agen a2 ON 
			LPAD(TRIM(a2.agen_id::varchar), 3, '0') = LPAD(TRIM(COALESCE(e.bttt_tujuanagenid::varchar, '')), 3, '0')
			OR TRIM(a2.agen_id::varchar) = TRIM(e.bttt_tujuanagenid::varchar)`).
		Where("TRIM(e.bttt_id) = ?", bttID).
		Scan(&bttInfo).Error

	if err != nil || bttInfo.BtttID == "" {
		c.JSON(http.StatusNotFound, gin.H{"status": "error", "message": "Data BTT tidak ditemukan"})
		return
	}

	totalKoli := bttInfo.JmlUnit
	if totalKoli < 1 {
		totalKoli = 1
	}
	if toKoli <= 0 || toKoli > totalKoli {
		toKoli = totalKoli
	}

	// Cek apakah ada data koli di mkt_t_econote_koli_temp
	type KoliItem struct {
		KoliID     string `json:"koli_id"`
		Urutan     int    `json:"urutan"`
		TotalKoli  int    `json:"total_koli"`
		BtttID     string `json:"bttt_id"`
		AgenAsal   string `json:"agen_asal"`
		AgenTujuan string `json:"agen_tujuan"`
		TujuanNama string `json:"tujuan_nama"`
		TujuanKota string `json:"tujuan_kota"`
		ServerID   string `json:"server_id"`
	}

	var tempKoliIDs []string
	var koliTempExists *string
	_ = database.Raw("SELECT to_regclass('public.mkt_t_econote_koli_temp')").Scan(&koliTempExists).Error
	if koliTempExists != nil && *koliTempExists != "" {
		database.Table("public.mkt_t_econote_koli_temp").
			Select("TRIM(bttt_koliid)").
			Where("TRIM(bttt_id) = ?", bttID).
			Order("bttt_koliid ASC").
			Scan(&tempKoliIDs)
	}

	var items []KoliItem
	for idx := fromKoli; idx <= toKoli; idx++ {
		koliCode := fmt.Sprintf("%s%04d", bttInfo.BtttID, idx)
		if idx-1 < len(tempKoliIDs) && tempKoliIDs[idx-1] != "" {
			koliCode = tempKoliIDs[idx-1]
		}
		items = append(items, KoliItem{
			KoliID:     koliCode,
			Urutan:     idx,
			TotalKoli:  totalKoli,
			BtttID:     bttInfo.BtttID,
			AgenAsal:   bttInfo.AgenAsal,
			AgenTujuan: bttInfo.AgenTujuan,
			TujuanNama: bttInfo.TujuanNama,
			TujuanKota: bttInfo.TujuanKota,
			ServerID:   bttInfo.AsalAgenID,
		})
	}

	c.JSON(http.StatusOK, gin.H{
		"status": "success",
		"btt":    bttInfo,
		"items":  items,
	})
}

func resolveAgenKode3Digit(database *gorm.DB, rawAgen string) string {
	clean := strings.TrimSpace(rawAgen)
	if clean == "" || clean == "<nil>" || strings.EqualFold(clean, "null") || clean == "0" {
		return ""
	}

	var agenID string
	database.Table("public.glb_m_agen").
		Select("TRIM(agen_id::varchar)").
		Where("TRIM(agen_id::varchar) = ? OR UPPER(TRIM(agen_kode)) = UPPER(?) OR UPPER(TRIM(agen_nama)) = UPPER(?) OR UPPER(TRIM(agen_nama)) ILIKE ?",
			clean, clean, clean, "%"+clean+"%").
		Order("agen_id ASC").
		Limit(1).
		Scan(&agenID)

	agenID = strings.TrimSpace(agenID)
	if agenID == "" {
		agenID = clean
	}
	if len(agenID) < 3 {
		return fmt.Sprintf("%03s", agenID)
	}
	return agenID
}

// Helper: Cek apakah user boleh revisi Biaya Kirim & Biaya Penerus BTT
func isAllowedEditHargaBTT(c *gin.Context, database *gorm.DB) bool {
	username := strings.ToUpper(strings.TrimSpace(c.GetString("username")))
	userNama := strings.ToUpper(strings.TrimSpace(c.GetString("user_nama")))
	if userNama == "" {
		userNama = strings.ToUpper(strings.TrimSpace(c.GetString("nama")))
	}
	roleName := strings.ToUpper(strings.TrimSpace(c.GetString("role")))

	if username == "" && userNama == "" {
		return false
	}

	var whitelistCSV string
	database.Table("public.glb_m_param").
		Select("COALESCE(set_varvalue, '')").
		Where("TRIM(LOWER(set_varname)) = 'allow_revisi_harga_btt_users'").
		Order("set_updatetime DESC NULLS LAST").
		Limit(1).
		Scan(&whitelistCSV)

	for _, allowed := range strings.Split(whitelistCSV, ",") {
		cleanAllowed := strings.ToUpper(strings.TrimSpace(allowed))
		if cleanAllowed == "" {
			continue
		}
		if username == cleanAllowed || userNama == cleanAllowed || (userNama != "" && strings.Contains(userNama, cleanAllowed)) {
			return true
		}
	}

	var accHead string
	database.Table("public.glb_m_param").
		Select("UPPER(TRIM(COALESCE(set_varvalue, '')))").
		Where("TRIM(LOWER(set_varname)) = 'acc_head'").
		Order("set_updatetime DESC NULLS LAST").
		Limit(1).
		Scan(&accHead)

	if accHead != "" {
		if (username != "" && (username == accHead || strings.Contains(accHead, username))) ||
			(userNama != "" && (userNama == accHead || strings.Contains(accHead, userNama))) {
			return true
		}
	}

	return strings.Contains(roleName, "KEPALA KEUANGAN") || strings.Contains(roleName, "KEPALA AKUNTING")
}

// GET /api/btt/check-edit-harga-permission (Untuk kunci input UI di BttFormModal.jsx)
// GET /api/btt/check-edit-harga-permission?btt_id=...
func CheckCanEditHargaBTT(c *gin.Context) {
	ptID, exists := c.Get("pt_id")
	if !exists || fmt.Sprintf("%v", ptID) == "" {
		ptID = "C"
	}
	database, ok := db.ResolveDB(fmt.Sprintf("%v", ptID))
	if !ok {
		c.JSON(http.StatusOK, gin.H{"can_edit_harga": false})
		return
	}

	bttID := strings.TrimSpace(c.Query("btt_id"))
	isInvoiced := false
	invoiceID := ""
	noKW := ""

	if bttID != "" {
		var invInfo struct {
			InvoiceID string `gorm:"column:artih_id"`
			NoKW      string `gorm:"column:artih_nokw"`
		}
		database.Raw(`
			SELECT 
				TRIM(h.artih_id) AS artih_id,
				COALESCE(NULLIF(TRIM(h.artih_nokw), ''), TRIM(h.artih_id)) AS artih_nokw
			FROM public.art_t_invoiced d
			INNER JOIN public.art_t_invoiceh h ON TRIM(h.artih_id) = TRIM(d.artid_artihid)
			WHERE TRIM(d.artid_bttid::varchar) = TRIM(?)
			  AND COALESCE(h.artih_delete, 'N') <> 'Y'
			LIMIT 1
		`, bttID).Scan(&invInfo)

		if invInfo.InvoiceID != "" {
			isInvoiced = true
			invoiceID = invInfo.InvoiceID
			noKW = invInfo.NoKW
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"status":         "success",
		"can_edit_harga": !isInvoiced && isAllowedEditHargaBTT(c, database),
		"is_invoiced":    isInvoiced,
		"invoice_id":     invoiceID,
		"no_kw":          noKW,
	})
}
