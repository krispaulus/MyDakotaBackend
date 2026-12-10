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

	var foundBtt map[string]interface{}
	var matchedDB *gorm.DB
	matchedPT := "C"
	resolvedResi := rawInput

	// 2. Cari BTT di database PT kandidat + Tarik Data Real-Time dari LOPER BTT (opr_t_eloper & opr_t_ebbl)
	for _, pt := range ptCandidates {
		database, ok := db.ResolveDB(pt)
		if !ok || database == nil {
			continue
		}

		var hasLoperTbl, hasBblTbl, hasLeadTbl, hasLiburTbl, hasServTbl *string
		_ = database.Raw("SELECT to_regclass('public.opr_t_eloper')").Scan(&hasLoperTbl).Error
		_ = database.Raw("SELECT to_regclass('public.opr_t_ebbl')").Scan(&hasBblTbl).Error
		_ = database.Raw("SELECT to_regclass('public.opr_t_transportplanningleadtime')").Scan(&hasLeadTbl).Error
		_ = database.Raw("SELECT to_regclass('public.opr_m_harilibur')").Scan(&hasLiburTbl).Error
		_ = database.Raw("SELECT to_regclass('public.mkt_m_service')").Scan(&hasServTbl).Error

		loperJoin := ""
		tglDikirimExpr := "''"
		jamDikirimExpr := "''"
		noLoperExpr := "''"
		namaSopirExpr := "''"
		noMobilExpr := "''"

		if hasLoperTbl != nil && *hasLoperTbl != "" {
			loperJoin = `
				LEFT JOIN LATERAL (
					SELECT
						TRIM(l.loper_eid) AS loper_eid,
						l.loper_tanggal,
						COALESCE(TRIM(l.loper_nomobil), '') AS loper_nomobil,
						COALESCE(TRIM(k.kry_nama), '') AS nama_sopir
					FROM public.opr_t_eloperdetail d
					INNER JOIN public.opr_t_eloper l ON TRIM(l.loper_eid) = TRIM(d.loperd_eloperid)
					LEFT JOIN public.hrd_m_karyawan k ON TRIM(k.kry_nip) = TRIM(l.loper_nipsopir)
					WHERE UPPER(TRIM(d.loperd_bttid)) = UPPER(TRIM(e.bttt_id))
					  AND COALESCE(TRIM(l.loper_aktifyn), 'Y') = 'Y'
					ORDER BY l.loper_tanggal DESC
					LIMIT 1
				) lp ON TRUE
			`
			tglDikirimExpr = `COALESCE(TO_CHAR(lp.loper_tanggal, 'DD/MM/YYYY'), '')`
			jamDikirimExpr = `COALESCE(TO_CHAR(lp.loper_tanggal, 'HH24:MI'), '')`
			noLoperExpr = `COALESCE(lp.loper_eid, '')`
			namaSopirExpr = `COALESCE(lp.nama_sopir, '')`
			noMobilExpr = `COALESCE(lp.loper_nomobil, '')`
		}

		bblJoin := ""
		statusBblExpr := "''"
		tglDiterimaExpr := "''"
		jamDiterimaExpr := "''"
		penerimaBblExpr := "''"
		ketBblExpr := "''"

		if hasBblTbl != nil && *hasBblTbl != "" {
			bblJoin = `
				LEFT JOIN LATERAL (
					SELECT
						UPPER(TRIM(COALESCE(b.bbl_terimayn, ''))) AS bbl_terimayn,
						b.bbl_tanggal,
						COALESCE(
							NULLIF(TRIM(to_jsonb(b)->>'bbl_penerima'), ''),
							NULLIF(TRIM(to_jsonb(b)->>'bbl_namapenerima'), ''),
							NULLIF(TRIM(b.bbl_updateid), ''),
							''
						) AS penerima_bbl,
						COALESCE(
							NULLIF(TRIM(to_jsonb(b)->>'bbl_keterangan'), ''),
							NULLIF(TRIM(to_jsonb(b)->>'bbl_ket'), ''),
							''
						) AS ket_bbl
					FROM public.opr_t_ebbl b
					WHERE UPPER(TRIM(b.bbl_bttid)) = UPPER(TRIM(e.bttt_id))
					  AND COALESCE(TRIM(b.bbl_aktifyn), 'Y') = 'Y'
					ORDER BY b.bbl_tanggal DESC
					LIMIT 1
				) bbl ON TRUE
			`
			statusBblExpr = `COALESCE(bbl.bbl_terimayn, '')`
			tglDiterimaExpr = `CASE WHEN bbl.bbl_terimayn = 'Y' THEN COALESCE(TO_CHAR(bbl.bbl_tanggal, 'DD/MM/YYYY'), '') ELSE '' END`
			jamDiterimaExpr = `COALESCE(TO_CHAR(bbl.bbl_tanggal, 'HH24:MI'), '')`
			penerimaBblExpr = `COALESCE(bbl.penerima_bbl, '')`
			ketBblExpr = `COALESCE(bbl.ket_bbl, '')`
		}

		servJoin := ""
		servNameExpr := "'DARAT'"
		if hasServTbl != nil && *hasServTbl != "" {
			servJoin = `LEFT JOIN public.mkt_m_service s ON s.serv_id::text = COALESCE(to_jsonb(e)->>'bttt_servid', '')`
			servNameExpr = `UPPER(COALESCE(NULLIF(TRIM(s.serv_name), ''), 'DARAT'))`
		}

		leadJoin := ""
		leadDaysExpr := "3" // Fallback default 3 hari kerja jika kota tujuan belum terdaftar di master leadtime
		if hasLeadTbl != nil && *hasLeadTbl != "" {
			custMatch := `COALESCE(NULLIF(TRIM(to_jsonb(e)->>'bttt_asalcustid'), ''), '')`
			leadJoin = fmt.Sprintf(`
				LEFT JOIN LATERAL (
					SELECT lt.darat, lt.laut, lt.udara
					FROM public.opr_t_transportplanningleadtime lt
					WHERE (lt.customer_id = %s OR %s = '')
					  AND (
						  UPPER(lt.kota_tujuan) = UPPER(COALESCE(NULLIF(TRIM(to_jsonb(e)->>'bttt_tujuankota'), ''), ''))
						  OR UPPER(lt.kabupaten) = UPPER(COALESCE(NULLIF(TRIM(to_jsonb(e)->>'bttt_tujuankota'), ''), ''))
						  OR REGEXP_REPLACE(UPPER(lt.kota_tujuan), '^(KAB\.|KABUPATEN|KOTA)\s+', '') = REGEXP_REPLACE(UPPER(COALESCE(NULLIF(TRIM(to_jsonb(e)->>'bttt_tujuankota'), ''), '')), '^(KAB\.|KABUPATEN|KOTA)\s+', '')
					  )
					ORDER BY
						CASE WHEN lt.customer_id = %s AND %s <> '' THEN 0 ELSE 1 END ASC,
						CASE WHEN UPPER(lt.kota_asal) = UPPER(COALESCE(NULLIF(TRIM(to_jsonb(e)->>'bttt_asalkota'), ''), 'BEKASI')) THEN 0 ELSE 1 END ASC
					LIMIT 1
				) lt ON TRUE
			`, custMatch, custMatch, custMatch, custMatch)

			leadDaysExpr = fmt.Sprintf(`
				CASE
					WHEN %s = 'LAUT' AND COALESCE(lt.laut, 0) > 0 THEN lt.laut
					WHEN %s = 'UDARA' AND COALESCE(lt.udara, 0) > 0 THEN lt.udara
					WHEN COALESCE(lt.darat, 0) > 0 THEN lt.darat
					ELSE GREATEST(COALESCE(lt.darat, 0), COALESCE(lt.laut, 0), COALESCE(lt.udara, 0), 3)
				END
			`, servNameExpr, servNameExpr)
		}

		liburCondition := ""
		if hasLiburTbl != nil && *hasLiburTbl != "" {
			liburCondition = `AND NOT EXISTS (SELECT 1 FROM public.opr_m_harilibur hl WHERE hl.tanggal = gs::date)`
		}

		estimasiExpr := fmt.Sprintf(`
			CASE
				WHEN e.bttt_tanggal IS NULL THEN ''
				ELSE TO_CHAR(COALESCE((
					SELECT gs::date
					FROM generate_series(
						e.bttt_tanggal::date + 1,
						e.bttt_tanggal::date + ((%s) * 3) + 15,
						'1 day'::interval
					) gs
					WHERE EXTRACT(ISODOW FROM gs) NOT IN (6, 7)
					  %s
					ORDER BY gs ASC
					OFFSET GREATEST((%s) - 1, 0)
					LIMIT 1
				), e.bttt_tanggal::date + (%s)), 'DD/MM/YYYY')
			END
		`, leadDaysExpr, liburCondition, leadDaysExpr, leadDaysExpr)

		queryBtt := fmt.Sprintf(`
			SELECT
				TRIM(e.bttt_id) AS bttt_id,
				COALESCE(TO_CHAR(e.bttt_tanggal, 'DD/MM/YYYY HH24:MI'), '-') AS bttt_tanggal,
				COALESCE(TO_CHAR(e.bttt_tanggal, 'DD/MM/YYYY'), '-') AS tgl_sampai_dakota,
				%s AS tgl_dikirim,
				%s AS jam_dikirim,
				%s AS no_loper,
				%s AS nama_sopir,
				%s AS no_mobil,
				%s AS status_bbl,
				%s AS estimasi_tiba,
				%s AS tgl_diterima,
				%s AS jam_diterima,
				%s AS nama_penerima,
				%s AS ket_bbl,
				%s AS service_name,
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
				COALESCE(NULLIF(TRIM(to_jsonb(e)->>'bttt_nosuratjalan'), ''), '') AS no_surat_jalan,
				UPPER(COALESCE(to_jsonb(a)->>'agen_nama', 'DLI PUSAT')) AS agen_asal_nama,
				COALESCE(to_jsonb(a)->>'agen_phone1', to_jsonb(a)->>'agen_phone', '') AS agen_asal_phone1,
				COALESCE(to_jsonb(a)->>'agen_phone2', '') AS agen_asal_phone2,
				COALESCE(to_jsonb(a)->>'agen_phone3', '') AS agen_asal_phone3
			FROM public.mkt_t_econote e
			LEFT JOIN public.glb_m_agen a
				ON LPAD(TRIM(a.agen_id::varchar), 3, '0') = LPAD(TRIM(COALESCE(to_jsonb(e)->>'bttt_asalagenid', '')), 3, '0')
			%s
			%s
			%s
			%s
			WHERE UPPER(TRIM(e.bttt_id)) = ?
			   OR UPPER(TRIM(COALESCE(to_jsonb(e)->>'bttt_nosuratjalan', ''))) = ?
			ORDER BY CASE WHEN UPPER(TRIM(e.bttt_id)) = ? THEN 0 ELSE 1 END ASC
			LIMIT 1
		`, tglDikirimExpr, jamDikirimExpr, noLoperExpr, namaSopirExpr, noMobilExpr,
			statusBblExpr, estimasiExpr, tglDiterimaExpr, jamDiterimaExpr, penerimaBblExpr, ketBblExpr,
			servNameExpr, loperJoin, bblJoin, servJoin, leadJoin)

		var rows []map[string]interface{}
		err := database.Raw(queryBtt, rawInput, rawInput, rawInput).Scan(&rows).Error

		if err != nil {
			continue
		}
		if len(rows) > 0 && fmt.Sprintf("%v", rows[0]["bttt_id"]) != "" {
			foundBtt = rows[0]
			matchedDB = database
			matchedPT = pt
			resolvedResi = strings.TrimSpace(fmt.Sprintf("%v", rows[0]["bttt_id"]))
			break
		}
	}

	if matchedDB == nil {
		matchedDB, _ = db.ResolveDB("C")
	}

	// 3. Ambil Riwayat Perjalanan dari public.mkt_t_ehistory secara aman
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

			_ = matchedDB.Raw(histSQL, resolvedResi, rawInput).Scan(&histRows).Error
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

	getStr := func(m map[string]interface{}, key string) string {
		if m == nil {
			return ""
		}
		if v, ok := m[key]; ok && v != nil {
			s := strings.TrimSpace(fmt.Sprintf("%v", v))
			if s != "<nil>" {
				return s
			}
		}
		return ""
	}

	ptLabel := ptNameMap[matchedPT]
	alamatTujuanStr := ""
	if foundBtt != nil {
		var parts []string
		for _, k := range []string{"tujuan_alamat", "tujuan_kota", "tujuan_kelurahan"} {
			if val := getStr(foundBtt, k); val != "" {
				parts = append(parts, val)
			}
		}
		alamatTujuanStr = strings.Join(parts, ", ")
	}

	var timeline []TimelineItem
	hasStat0 := false
	hasStatLoper := false
	hasStatDelivered := false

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
			hasStat0 = true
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
			hasStatLoper = true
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
			hasStatDelivered = true
			ket = strings.TrimSpace(fmt.Sprintf("%s %s", baseStatKet, r.HistKet))
			posisi = "DITERIMA"
			isDelivered = true
		case 300:
			hasStatDelivered = true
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

	// Lengkapi milestone real-time dari LOPER BTT (opr_t_eloper & opr_t_ebbl) jika belum tercatat di mkt_t_ehistory
	if foundBtt != nil {
		var autoItems []TimelineItem

		// 1) Milestone Real-Time dari BBL Loper (Diterima / Gagal beserta Jam Real-Time)
		statusBbl := getStr(foundBtt, "status_bbl")
		tglDiterima := getStr(foundBtt, "tgl_diterima")
		jamDiterima := getStr(foundBtt, "jam_diterima")
		penerimaBbl := getStr(foundBtt, "nama_penerima")
		ketBbl := getStr(foundBtt, "ket_bbl")

		if !hasStatDelivered && statusBbl == "Y" && tglDiterima != "" {
			ketTerima := "Paket telah diterima"
			if penerimaBbl != "" {
				ketTerima += " (Diinput / Diterima oleh: " + penerimaBbl + ")"
			}
			autoItems = append(autoItems, TimelineItem{
				Tanggal:     tglDiterima,
				Jam:         jamDiterima,
				StatUrut:    299,
				Keterangan:  ketTerima,
				Posisi:      "DITERIMA",
				IsDelivered: true,
			})
		} else if statusBbl == "N" && jamDiterima != "" {
			ketGagal := "Pengiriman tertunda / gagal loper"
			if ketBbl != "" {
				ketGagal += " (" + ketBbl + ")"
			}
			autoItems = append(autoItems, TimelineItem{
				Tanggal:    getStr(foundBtt, "tgl_dikirim"),
				Jam:        jamDiterima,
				StatUrut:   8,
				Keterangan: ketGagal,
				Posisi:     "GAGAL ANTAR",
			})
		}

		// 2) Milestone Sedang Diantar Loper (dari opr_t_eloper & opr_t_eloperdetail)
		tglDikirim := getStr(foundBtt, "tgl_dikirim")
		jamDikirim := getStr(foundBtt, "jam_dikirim")
		noLoper := getStr(foundBtt, "no_loper")
		namaSopir := getStr(foundBtt, "nama_sopir")
		noMobil := getStr(foundBtt, "no_mobil")

		if !hasStatLoper && tglDikirim != "" {
			ketLoper := "Barang sedang dalam proses pengantaran kurir (Loper)"
			var detailLoper []string
			if noLoper != "" {
				detailLoper = append(detailLoper, "No. Loper: "+noLoper)
			}
			if namaSopir != "" && namaSopir != "-" {
				detailLoper = append(detailLoper, "Sopir: "+namaSopir)
			}
			if noMobil != "" && noMobil != "-" {
				detailLoper = append(detailLoper, "Armada: "+noMobil)
			}
			if len(detailLoper) > 0 {
				ketLoper += " [" + strings.Join(detailLoper, " • ") + "]"
			}

			autoItems = append(autoItems, TimelineItem{
				Tanggal:    tglDikirim,
				Jam:        jamDikirim,
				StatUrut:   7,
				Keterangan: ketLoper,
				Posisi:     "Dalam Proses Pengantaran",
			})
		}

		// 3) Milestone Sampai / Diterima di Loket Dakota (dari mkt_t_econote)
		if !hasStat0 {
			ketAwal := fmt.Sprintf("Barang sampai & diterima di loket %s, %s", getStr(foundBtt, "agen_asal_nama"), ptLabel)
			if alamatTujuanStr != "" {
				ketAwal += ". Untuk Tujuan : " + alamatTujuanStr
			}
			btttTgl := getStr(foundBtt, "bttt_tanggal")
			tglOnly := btttTgl
			jamOnly := ""
			if spParts := strings.Split(btttTgl, " "); len(spParts) == 2 {
				tglOnly = spParts[0]
				jamOnly = spParts[1]
			}
			autoItems = append(autoItems, TimelineItem{
				Tanggal:    tglOnly,
				Jam:        jamOnly,
				StatUrut:   0,
				Keterangan: ketAwal,
				Posisi:     getStr(foundBtt, "agen_asal_nama"),
			})
		}

		// Gabungkan: status terbaru di atas, status diterima loket di paling bawah
		if len(timeline) == 0 {
			timeline = autoItems
		} else {
			for _, ai := range autoItems {
				if ai.StatUrut == 0 {
					timeline = append(timeline, ai)
				} else if ai.StatUrut == 299 {
					timeline = append([]TimelineItem{ai}, timeline...)
				} else if ai.StatUrut == 7 {
					// Sisipkan di atas status awal jika belum ada status loper
					timeline = append([]TimelineItem{ai}, timeline...)
				}
			}
		}

		// Lengkapi tgl_dikirim & tgl_diterima pada summary jika berasal dari ehistory
		if getStr(foundBtt, "tgl_dikirim") == "" {
			for _, item := range timeline {
				if item.StatUrut == 7 || item.StatUrut == 1 || item.StatUrut == 4 {
					foundBtt["tgl_dikirim"] = item.Tanggal
					break
				}
			}
		}
		if getStr(foundBtt, "tgl_diterima") == "" {
			for _, item := range timeline {
				if item.IsDelivered {
					foundBtt["tgl_diterima"] = item.Tanggal
					break
				}
			}
		}
	}

	var phones []string
	agenAsal := ""
	isActive := true
	if foundBtt != nil {
		agenAsal = getStr(foundBtt, "agen_asal_nama")
		isActive = getStr(foundBtt, "bttt_aktifyn") != "N"
		for _, k := range []string{"agen_asal_phone1", "agen_asal_phone2", "agen_asal_phone3"} {
			if p := getStr(foundBtt, k); p != "" && p != "-" {
				phones = append(phones, p)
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
