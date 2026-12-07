package handler

import (
	"dakotagroup/business-insight-be/db"
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// Mapping fallback deskripsi status Dakota jika tabel public.mkt_m_ebttstat tidak tersedia di DB
func resolveDefaultStatKeterangan(statUrut int) string {
	switch statUrut {
	case 0:
		return "Barang diterima di loket"
	case 1:
		return "Barang berangkat dari"
	case 2:
		return "Barang tiba di cabang"
	case 3:
		return "Barang transit di"
	case 4:
		return "Barang berangkat menuju tujuan dari"
	case 5:
		return "Barang tiba di cabang tujuan"
	case 6:
		return "Barang diterima di gudang"
	case 7:
		return "Barang sedang dalam proses pengantaran (Loper)"
	case 8:
		return "Pengiriman tertunda / gagal antar"
	case 9:
		return "Barang dalam pengantaran ulang"
	case 14, 15, 16, 17:
		return "Update operasional kiriman"
	case 299:
		return "Paket telah diterima oleh penerima"
	case 300:
		return "Paket telah diambil sendiri oleh penerima"
	default:
		return "Proses operasional kiriman"
	}
}

// GET /api/public/track-resi?resi=001122026C000465
func PublicTrackResiHandler(c *gin.Context) {
	rawInput := strings.ToUpper(strings.TrimSpace(c.Query("resi")))
	if rawInput == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"status":  "error",
			"message": "Nomor resi atau nomor surat jalan wajib diisi.",
		})
		return
	}

	if len(rawInput) > 30 || rawInput[0] < '0' || rawInput[0] > '9' {
		c.JSON(http.StatusBadRequest, gin.H{
			"status":  "error",
			"message": "Nomor resi yang Anda masukkan tidak valid atau tidak lengkap.",
		})
		return
	}

	// 1. Deteksi PT dari karakter ke-10 nomor resi (A = DBS, B = DLB, C = DLI)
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

	// 2. Cari BTT di database PT kandidat (BTTT_ID maupun BTTT_NoSuratJalan)
	if testDB, ok := db.ResolveDB("C"); ok && testDB != nil {
		var currentDB, currentAddr string
		testDB.Raw("SELECT current_database(), COALESCE(inet_server_addr()::text, 'localhost')").Row().Scan(&currentDB, &currentAddr)
		fmt.Printf("[DEBUG TRACKING DB C] Host=%s | Database=%s\n", currentAddr, currentDB)
	}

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
				UPPER(TRIM(COALESCE(to_jsonb(e)->>'bttt_aktifyn', 'Y'))) AS bttt_aktifyn,
				COALESCE(to_jsonb(e)->>'bttt_asalname', '-') AS asal_name,
				COALESCE(to_jsonb(e)->>'bttt_asalkota', '-') AS asal_kota,
				COALESCE(to_jsonb(e)->>'bttt_tujuannama', '-') AS tujuan_nama,
				COALESCE(to_jsonb(e)->>'bttt_tujuanalamat', '') AS tujuan_alamat,
				COALESCE(to_jsonb(e)->>'bttt_tujuankota', '') AS tujuan_kota,
				COALESCE(to_jsonb(e)->>'bttt_tujuankelurahan', '') AS tujuan_kelurahan,
				COALESCE(to_jsonb(e)->>'bttt_tujuankecamatan', '') AS tujuan_kecamatan,
				COALESCE(NULLIF(to_jsonb(e)->>'bttt_jmlunit', '')::int, 1) AS jml_unit,
				COALESCE(to_jsonb(e)->>'bttt_berat', '0') AS berat,
				COALESCE(to_jsonb(e)->>'bttt_nosuratjalan', '') AS no_surat_jalan,
				UPPER(COALESCE(to_jsonb(a)->>'agen_nama', 'DLI PUSAT')) AS agen_asal_nama,
				COALESCE(to_jsonb(a)->>'agen_phone1', to_jsonb(a)->>'agen_phone', '') AS agen_asal_phone1,
				COALESCE(to_jsonb(a)->>'agen_phone2', '') AS agen_asal_phone2,
				COALESCE(to_jsonb(a)->>'agen_phone3', '') AS agen_asal_phone3
			FROM public.mkt_t_econote e
			LEFT JOIN public.glb_m_agen a
				ON LPAD(TRIM(a.agen_id::varchar), 3, '0') = LPAD(TRIM(COALESCE(to_jsonb(e)->>'bttt_asalagenid', '')), 3, '0')
			WHERE UPPER(TRIM(e.bttt_id)) = ?
			   OR UPPER(TRIM(COALESCE(to_jsonb(e)->>'bttt_nosuratjalan', ''))) = ?
			ORDER BY CASE WHEN UPPER(TRIM(e.bttt_id)) = ? THEN 0 ELSE 1 END ASC
			LIMIT 1
		`, rawInput, rawInput, rawInput).Scan(&info).Error

		if err != nil {
			fmt.Printf("[PUBLIC-TRACKING ERROR PT %s] %v\n", pt, err)
			continue
		}
	}

	if matchedDB == nil {
		matchedDB, _ = db.ResolveDB("C")
	}

	// 3. Ambil Riwayat Perjalanan dari public.mkt_t_ehistory secara aman (cek keberadaan tabel opsional)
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
		var hasHistoryTbl *string
		_ = matchedDB.Raw("SELECT to_regclass('public.mkt_t_ehistory')").Scan(&hasHistoryTbl).Error

		if hasHistoryTbl != nil && *hasHistoryTbl != "" {
			var hasStatTbl, hasReasonTbl *string
			_ = matchedDB.Raw("SELECT to_regclass('public.mkt_m_ebttstat')").Scan(&hasStatTbl).Error
			_ = matchedDB.Raw("SELECT to_regclass('public.opr_m_reason')").Scan(&hasReasonTbl).Error

			statSelect := "'' AS stat_keterangan,"
			statJoin := ""
			if hasStatTbl != nil && *hasStatTbl != "" {
				statSelect = "COALESCE(s.stat_keterangan, '') AS stat_keterangan,"
				statJoin = "LEFT JOIN public.mkt_m_ebttstat s ON s.stat_urut = COALESCE(NULLIF(to_jsonb(h)->>'hist_staturut', '')::int, 0)"
			}

			reasonSelect := "'' AS reason_lokal"
			reasonJoin := ""
			if hasReasonTbl != nil && *hasReasonTbl != "" {
				reasonSelect = "COALESCE(r.reason_lokal, '') AS reason_lokal"
				reasonJoin = "LEFT JOIN public.opr_m_reason r ON TRIM(r.reason_id::varchar) = TRIM(COALESCE(to_jsonb(h)->>'hist_ket', ''))"
			}

			histSQL := fmt.Sprintf(`
				SELECT
					TRIM(COALESCE(to_jsonb(h)->>'hist_bttid', '')) AS hist_bttid,
					COALESCE(TO_CHAR((to_jsonb(h)->>'hist_tanggal')::timestamp, 'DD/MM/YYYY'), '') AS hist_tanggal,
					COALESCE(TO_CHAR((to_jsonb(h)->>'hist_tanggal')::timestamp, 'HH24:MI:SS'), '') AS hist_jam,
					COALESCE(NULLIF(to_jsonb(h)->>'hist_staturut', '')::int, 0) AS hist_staturut,
					%s
					COALESCE(to_jsonb(a)->>'agen_nama', '') AS agen_nama,
					COALESCE(to_jsonb(a)->>'agen_kota', '') AS agen_kota,
					COALESCE(to_jsonb(h)->>'hist_ket', '') AS hist_ket,
					%s
				FROM public.mkt_t_ehistory h
				%s
				LEFT JOIN public.glb_m_agen a
					ON LPAD(TRIM(a.agen_id::varchar), 3, '0') = LPAD(TRIM(COALESCE(to_jsonb(h)->>'hist_agenid', '')), 3, '0')
				%s
				WHERE COALESCE(NULLIF(to_jsonb(h)->>'hist_staturut', '')::int, 0) NOT BETWEEN 100 AND 101
				  AND (
					UPPER(TRIM(COALESCE(to_jsonb(h)->>'hist_bttid', ''))) = ?
					OR UPPER(TRIM(COALESCE(to_jsonb(h)->>'hist_suratjalan', to_jsonb(h)->>'hist_nosj', ''))) = ?
				  )
				ORDER BY (to_jsonb(h)->>'hist_tanggal')::timestamp DESC, COALESCE(NULLIF(to_jsonb(h)->>'hist_staturut', '')::int, 0) DESC
			`, statSelect, reasonSelect, statJoin, reasonJoin)

			if errHist := matchedDB.Raw(histSQL, resolvedResi, rawInput).Scan(&histRows).Error; errHist != nil {
				fmt.Printf("[PUBLIC-TRACKING HIST ERROR] %v\n", errHist)
			}
		}
	}

	if foundBtt == nil && len(histRows) == 0 {
		c.JSON(http.StatusNotFound, gin.H{
			"status":  "not_found",
			"message": fmt.Sprintf("Nomor resi %s tidak ditemukan dalam sistem kami. Pastikan nomor resi sudah benar.", rawInput),
		})
		return
	}

	// 4. Format setiap baris riwayat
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
		var parts []string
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
		baseStatKet := strings.TrimSpace(r.StatKeterangan)
		if baseStatKet == "" {
			baseStatKet = resolveDefaultStatKeterangan(r.HistStatUrut)
		}

		ket := baseStatKet
		posisi := strings.TrimSpace(r.AgenKota)
		isDelivered := false

		switch r.HistStatUrut {
		case 0:
			ket = strings.TrimSpace(fmt.Sprintf("%s %s, %s", baseStatKet, r.AgenNama, ptLabel))
			if alamatTujuanStr != "" {
				ket += ". Untuk Tujuan : " + alamatTujuanStr
			}
		case 1, 3, 4:
			hk := strings.TrimSpace(r.HistKet)
			if len(hk) > 15 {
				prefixKet := strings.TrimSpace(hk[:len(hk)-15])
				noSP := strings.TrimSpace(hk[len(hk)-15:])
				ket = fmt.Sprintf("%s %s, Dengan Nomor SP : %s", baseStatKet, prefixKet, noSP)
			} else if hk != "" {
				ket = fmt.Sprintf("%s %s", baseStatKet, hk)
			}
			posisi = "Dalam Perjalanan"
		case 2, 6:
			ket = strings.TrimSpace(fmt.Sprintf("%s %s", baseStatKet, r.AgenNama))
		case 7, 9:
			ket = strings.TrimSpace(fmt.Sprintf("%s %s", baseStatKet, r.HistKet))
			posisi = "Dalam Proses Pengantaran"
		case 8:
			if r.ReasonLokal != "" {
				ket = fmt.Sprintf("%s (%s)", baseStatKet, r.ReasonLokal)
			}
		case 14, 17:
			ket = baseStatKet
			posisi = r.HistKet
		case 15, 16:
			ket = baseStatKet
		case 299:
			ket = strings.TrimSpace(fmt.Sprintf("%s %s", baseStatKet, r.HistKet))
			posisi = "DITERIMA"
			isDelivered = true
		case 300:
			ket = strings.TrimSpace(fmt.Sprintf("%s %s", baseStatKet, r.HistKet))
			posisi = "DIAMBIL SENDIRI"
			isDelivered = true
		default:
			ket = strings.TrimSpace(fmt.Sprintf("%s %s %s", baseStatKet, r.AgenNama, r.HistKet))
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

	// Jika BTT baru dibuat (belum ada record di mkt_t_ehistory), tampilkan status awal dari mkt_t_econote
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
	agenAsal := ""
	isActive := true
	if foundBtt != nil {
		agenAsal = foundBtt.AgenAsalNama
		isActive = foundBtt.BtttAktifYN != "N"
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
		"is_active":   isActive,
		"agen_asal":   agenAsal,
		"agen_phones": phones,
		"summary":     foundBtt,
		"timeline":    timeline,
	})
}
