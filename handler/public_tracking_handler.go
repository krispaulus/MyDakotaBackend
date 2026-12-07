package handler

import (
	"dakotagroup/business-insight-be/db"
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// GET /api/public/track-resi?resi=001082026C002314
func PublicTrackResiHandler(c *gin.Context) {
	rawInput := strings.ToUpper(strings.TrimSpace(c.Query("resi")))
	if rawInput == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"status":  "error",
			"message": "Nomor resi atau nomor surat jalan wajib diisi.",
		})
		return
	}

	// Validasi dasar dari result.asp (minimal 2 digit awal angka & maksimal 30 karakter untuk nomor SJ/resi)
	if len(rawInput) > 30 || rawInput[0] < '0' || rawInput[0] > '9' {
		c.JSON(http.StatusBadRequest, gin.H{
			"status":  "error",
			"message": "Nomor resi yang Anda masukkan tidak valid atau tidak lengkap.",
		})
		return
	}

	// 1. Deteksi PT dari karakter ke-10 nomor resi (persis result.asp: mid(btt, 10, 1))
	// A = PT. Dakota Buana Semesta (DBS)
	// B = PT. Dakota Lintas Buana (DLB)
	// C = PT. Dakota Logistik Indonesia (DLI)
	ptCandidates := []string{"C", "A", "B"}
	if len(rawInput) >= 10 {
		code10 := string(rawInput[9])
		switch code10 {
		case "A":
			ptCandidates = []string{"A", "C", "B"}
		case "B":
			ptCandidates = []string{"B", "C", "A"}
		case "C":
			ptCandidates = []string{"C", "A", "B"}
		}
	}

	ptNameMap := map[string]string{
		"A": "PT. DAKOTA BUANA SEMESTA (DBS)",
		"B": "PT. DAKOTA LINTAS BUANA (DLB)",
		"C": "PT. DAKOTA LOGISTIK INDONESIA (DLI)",
	}

	type BttInfo struct {
		BtttID          string `gorm:"column:bttt_id"`
		BtttTanggal     string `gorm:"column:bttt_tanggal"`
		BtttAktifYN     string `gorm:"column:bttt_aktifyn"`
		AsalName        string `gorm:"column:asal_name"`
		AsalKota        string `gorm:"column:asal_kota"`
		TujuanNama      string `gorm:"column:tujuan_nama"`
		TujuanAlamat    string `gorm:"column:tujuan_alamat"`
		TujuanKota      string `gorm:"column:tujuan_kota"`
		TujuanKelurahan string `gorm:"column:tujuan_kelurahan"`
		TujuanKecamatan string `gorm:"column:tujuan_kecamatan"`
		JmlUnit         int    `gorm:"column:jml_unit"`
		Berat           string `gorm:"column:berat"`
		NoSuratJalan    string `gorm:"column:no_surat_jalan"`
		AgenAsalNama    string `gorm:"column:agen_asal_nama"`
		AgenAsalPhone1  string `gorm:"column:agen_asal_phone1"`
		AgenAsalPhone2  string `gorm:"column:agen_asal_phone2"`
		AgenAsalPhone3  string `gorm:"column:agen_asal_phone3"`
	}

	var foundBtt *BttInfo
	var matchedDB *gorm.DB
	matchedPT := "C"
	resolvedResi := rawInput

	// 2. Cari BTT di database PT kandidat (cek BTTT_ID terlebih dahulu, lalu fallback BTTT_NoSuratJalan sesuai result.asp)
	for _, pt := range ptCandidates {
		database, ok := db.ResolveDB(pt)
		if !ok || database == nil {
			continue
		}

		var info BttInfo
		err := database.Raw(`
			SELECT
				TRIM(e.bttt_id) AS bttt_id,
				COALESCE(TO_CHAR(e.bttt_tanggal, 'DD/MM/YYYY HH24:MI'), '-') AS bttt_tanggal,
				UPPER(TRIM(COALESCE(e.bttt_aktifyn, 'Y'))) AS bttt_aktifyn,
				COALESCE(e.bttt_asalname, '-') AS asal_name,
				COALESCE(e.bttt_asalkota, '-') AS asal_kota,
				COALESCE(e.bttt_tujuannama, '-') AS tujuan_nama,
				COALESCE(e.bttt_tujuanalamat, '') AS tujuan_alamat,
				COALESCE(e.bttt_tujuankota, '') AS tujuan_kota,
				COALESCE(e.bttt_tujuankelurahan, '') AS tujuan_kelurahan,
				COALESCE(e.bttt_tujuankecamatan, '') AS tujuan_kecamatan,
				COALESCE(e.bttt_jmlunit, 1) AS jml_unit,
				COALESCE(e.bttt_berat::text, '0') AS berat,
				COALESCE(e.bttt_nosuratjalan, '') AS no_surat_jalan,
				UPPER(COALESCE(a.agen_nama, 'DLI PUSAT')) AS agen_asal_nama,
				COALESCE(a.agen_phone1, '') AS agen_asal_phone1,
				COALESCE(a.agen_phone2, '') AS agen_asal_phone2,
				COALESCE(a.agen_phone3, '') AS agen_asal_phone3
			FROM public.mkt_t_econote e
			LEFT JOIN public.glb_m_agen a
				ON LPAD(TRIM(a.agen_id::varchar), 3, '0') = LPAD(TRIM(COALESCE(e.bttt_asalagenid::varchar, '')), 3, '0')
			WHERE UPPER(TRIM(e.bttt_id)) = ?
			   OR UPPER(TRIM(COALESCE(e.bttt_nosuratjalan, ''))) = ?
			ORDER BY CASE WHEN UPPER(TRIM(e.bttt_id)) = ? THEN 0 ELSE 1 END ASC
			LIMIT 1
		`, rawInput, rawInput, rawInput).Scan(&info).Error

		if err == nil && info.BtttID != "" {
			foundBtt = &info
			matchedDB = database
			matchedPT = pt
			resolvedResi = info.BtttID
			break
		}
	}

	// Jika belum ditemukan di mkt_t_econote, tetap cek langsung di mkt_t_ehistory (jika resi lama / history)
	if matchedDB == nil {
		matchedDB, _ = db.ResolveDB("C")
	}

	// 3. Ambil Riwayat Perjalanan dari public.mkt_t_ehistory (sesuai result.asp)
	type HistRow struct {
		HistBTTID      string `gorm:"column:hist_bttid"`
		HistTanggal    string `gorm:"column:hist_tanggal"`
		HistJam        string `gorm:"column:hist_jam"`
		HistStatUrut   int    `gorm:"column:hist_staturut"`
		StatKeterangan string `gorm:"column:stat_keterangan"`
		AgenNama       string `gorm:"column:agen_nama"`
		AgenKota       string `gorm:"column:agen_kota"`
		HistKet        string `gorm:"column:hist_ket"`
		ReasonLokal    string `gorm:"column:reason_lokal"`
	}

	var histRows []HistRow
	if matchedDB != nil {
		_ = matchedDB.Raw(`
			SELECT
				TRIM(h.hist_bttid) AS hist_bttid,
				TO_CHAR(h.hist_tanggal::timestamp, 'DD/MM/YYYY') AS hist_tanggal,
				TO_CHAR(h.hist_tanggal::timestamp, 'HH24:MI:SS') AS hist_jam,
				COALESCE(h.hist_staturut, 0) AS hist_staturut,
				COALESCE(s.stat_keterangan, '') AS stat_keterangan,
				COALESCE(a.agen_nama, '') AS agen_nama,
				COALESCE(a.agen_kota, '') AS agen_kota,
				COALESCE(h.hist_ket, '') AS hist_ket,
				COALESCE(r.reason_lokal, '') AS reason_lokal
			FROM public.mkt_t_ehistory h
			LEFT JOIN public.mkt_m_ebttstat s
				ON s.stat_urut = h.hist_staturut
			LEFT JOIN public.glb_m_agen a
				ON LPAD(TRIM(a.agen_id::varchar), 3, '0') = LPAD(TRIM(COALESCE(h.hist_agenid::varchar, '')), 3, '0')
			LEFT JOIN public.opr_m_reason r
				ON TRIM(r.reason_id::varchar) = TRIM(COALESCE(h.hist_ket, ''))
			WHERE COALESCE(h.hist_staturut, 0) NOT BETWEEN 100 AND 101
			  AND (
				UPPER(TRIM(h.hist_bttid)) = ?
				OR UPPER(TRIM(COALESCE(h.hist_suratjalan, ''))) = ?
			  )
			ORDER BY h.hist_tanggal DESC, h.hist_staturut DESC
		`, resolvedResi, rawInput).Scan(&histRows).Error
	}

	if foundBtt == nil && len(histRows) == 0 {
		c.JSON(http.StatusNotFound, gin.H{
			"status":  "not_found",
			"message": fmt.Sprintf("Nomor resi %s tidak ditemukan dalam sistem kami. Pastikan nomor resi sudah benar.", rawInput),
		})
		return
	}

	// 4. Format setiap baris riwayat mengikuti aturan tampilan result.asp
	type TimelineItem struct {
		Tanggal     string `json:"tanggal"`
		Jam         string `json:"jam"`
		StatUrut    int    `json:"stat_urut"`
		Keterangan  string `json:"keterangan"`
		Posisi      string `json:"posisi"`
		IsDelivered bool   `json:"is_delivered"`
	}

	ptLabel := ptNameMap[matchedPT]
	alamatTujuanStr := ""
	if foundBtt != nil {
		parts := []string{}
		if strings.TrimSpace(foundBtt.TujuanAlamat) != "" {
			parts = append(parts, strings.TrimSpace(foundBtt.TujuanAlamat))
		}
		if strings.TrimSpace(foundBtt.TujuanKota) != "" {
			parts = append(parts, strings.TrimSpace(foundBtt.TujuanKota))
		}
		if strings.TrimSpace(foundBtt.TujuanKelurahan) != "" {
			parts = append(parts, strings.TrimSpace(foundBtt.TujuanKelurahan))
		}
		alamatTujuanStr = strings.Join(parts, ", ")
	}

	var timeline []TimelineItem
	for _, r := range histRows {
		ket := strings.TrimSpace(r.StatKeterangan)
		posisi := strings.TrimSpace(r.AgenKota)
		isDelivered := false

		switch r.HistStatUrut {
		case 0:
			ket = strings.TrimSpace(fmt.Sprintf("%s %s, %s", r.StatKeterangan, r.AgenNama, ptLabel))
			if alamatTujuanStr != "" {
				ket += ". Untuk Tujuan : " + alamatTujuanStr
			}
		case 1, 3, 4:
			hk := strings.TrimSpace(r.HistKet)
			if len(hk) > 15 {
				prefixKet := strings.TrimSpace(hk[:len(hk)-15])
				noSP := strings.TrimSpace(hk[len(hk)-15:])
				ket = fmt.Sprintf("%s %s, Dengan Nomor SP : %s", r.StatKeterangan, prefixKet, noSP)
			} else if hk != "" {
				ket = fmt.Sprintf("%s %s", r.StatKeterangan, hk)
			}
			posisi = "Dalam Perjalanan"
		case 2, 6:
			ket = strings.TrimSpace(fmt.Sprintf("%s %s", r.StatKeterangan, r.AgenNama))
		case 7, 9:
			ket = strings.TrimSpace(fmt.Sprintf("%s %s", r.StatKeterangan, r.HistKet))
			posisi = "Dalam Proses Pengantaran"
		case 8:
			if r.ReasonLokal != "" {
				ket = fmt.Sprintf("%s (%s)", r.StatKeterangan, r.ReasonLokal)
			}
		case 14, 17:
			ket = r.StatKeterangan
			posisi = r.HistKet
		case 15, 16:
			ket = r.StatKeterangan
		case 299:
			ket = strings.TrimSpace(fmt.Sprintf("%s %s", r.StatKeterangan, r.HistKet))
			posisi = "DITERIMA"
			isDelivered = true
		case 300:
			ket = strings.TrimSpace(fmt.Sprintf("%s %s", r.StatKeterangan, r.HistKet))
			posisi = "DIAMBIL SENDIRI"
			isDelivered = true
		default:
			ket = strings.TrimSpace(fmt.Sprintf("%s %s %s", r.StatKeterangan, r.AgenNama, r.HistKet))
		}

		timeline = append(timeline, TimelineItem{
			Tanggal:     r.HistTanggal,
			Jam:         r.HistJam,
			StatUrut:    r.HistStatUrut,
			Keterangan:  ket,
			Posisi:      posisi,
			IsDelivered: isDelivered,
		})
	}

	// Jika BTT baru dibuat (belum masuk tabel history), tampilkan status awal dari mkt_t_econote
	if len(timeline) == 0 && foundBtt != nil {
		ketAwal := fmt.Sprintf("Barang diterima di loket %s, %s", foundBtt.AgenAsalNama, ptLabel)
		if alamatTujuanStr != "" {
			ketAwal += ". Untuk Tujuan : " + alamatTujuanStr
		}
		tglOnly := foundBtt.BtttTanggal
		jamOnly := ""
		if spParts := strings.Split(foundBtt.BtttTanggal, " "); len(spParts) == 2 {
			tglOnly = spParts[0]
			jamOnly = spParts[1]
		}
		timeline = append(timeline, TimelineItem{
			Tanggal:    tglOnly,
			Jam:        jamOnly,
			StatUrut:   0,
			Keterangan: ketAwal,
			Posisi:     foundBtt.AgenAsalNama,
		})
	}

	var phones []string
	if foundBtt != nil {
		for _, p := range []string{foundBtt.AgenAsalPhone1, foundBtt.AgenAsalPhone2, foundBtt.AgenAsalPhone3} {
			if strings.TrimSpace(p) != "" && strings.TrimSpace(p) != "-" {
				phones = append(phones, strings.TrimSpace(p))
			}
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"status":      "success",
		"resi":        resolvedResi,
		"corporate":   ptLabel,
		"is_active":   foundBtt == nil || foundBtt.BtttAktifYN != "N",
		"agen_asal":   foundBtt.AgenAsalNama,
		"agen_phones": phones,
		"summary":     foundBtt,
		"timeline":    timeline,
	})
}
