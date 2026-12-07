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

	// 2. Cari BTT di database PT kandidat + Hitung Estimasi Sampai, Tgl Sampai di Dakota, Tgl Dikirim, & Tgl Diterima
	for _, pt := range ptCandidates {
		database, ok := db.ResolveDB(pt)
		if !ok || database == nil {
			continue
		}

		var hasLspbTbl, hasLeadTbl, hasLiburTbl, hasServTbl *string
		_ = database.Raw("SELECT to_regclass('public.opr_t_transportlspb')").Scan(&hasLspbTbl).Error
		_ = database.Raw("SELECT to_regclass('public.opr_t_transportplanningleadtime')").Scan(&hasLeadTbl).Error
		_ = database.Raw("SELECT to_regclass('public.opr_m_harilibur')").Scan(&hasLiburTbl).Error
		_ = database.Raw("SELECT to_regclass('public.mkt_m_service')").Scan(&hasServTbl).Error

		lspbJoin := ""
		tglHandoverExpr := "e.bttt_tanggal::date"
		tglBerangkatExpr := "''"
		tglDiterimaExpr := "''"
		namaPenerimaExpr := "''"
		ketLspbExpr := "''"
		daftarSJExpr := "COALESCE(NULLIF(TRIM(to_jsonb(e)->>'bttt_nosuratjalan'), ''), '')"

		if hasLspbTbl != nil && *hasLspbTbl != "" {
			lspbJoin = `
				LEFT JOIN LATERAL (
					SELECT
						MAX(t.tanggal_handover) AS tanggal_handover,
						MAX(t.tanggal_berangkat) AS tanggal_berangkat,
						MAX(t.tanggal_diterima) AS tanggal_diterima,
						MAX(NULLIF(TRIM(t.nama_penerima), '')) AS nama_penerima,
						MAX(NULLIF(TRIM(t.keterangan), '')) AS keterangan,
						MAX(NULLIF(TRIM(t.customerid), '')) AS customerid,
						STRING_AGG(DISTINCT TRIM(t.dn_od_sj), ', ' ORDER BY TRIM(t.dn_od_sj))
							FILTER (WHERE NULLIF(TRIM(t.dn_od_sj), '') IS NOT NULL) AS list_sj
					FROM public.opr_t_transportlspb t
					WHERE UPPER(TRIM(COALESCE(t.nomorbtt, ''))) = UPPER(TRIM(e.bttt_id))
					   OR (COALESCE(to_jsonb(e)->>'bttt_nosuratjalan', '') <> '' AND UPPER(TRIM(COALESCE(t.dn_od_sj, ''))) = UPPER(TRIM(COALESCE(to_jsonb(e)->>'bttt_nosuratjalan', ''))))
				) l ON TRUE
			`
			tglHandoverExpr = `COALESCE(
				e.bttt_tanggal::date,
				CASE
					WHEN l.tanggal_handover::text LIKE '%/%/%' THEN TO_DATE(SPLIT_PART(l.tanggal_handover::text, ' ', 1), 'MM/DD/YYYY')
					WHEN NULLIF(SPLIT_PART(COALESCE(l.tanggal_handover::text, ''), ' ', 1), '') IS NOT NULL THEN SPLIT_PART(l.tanggal_handover::text, ' ', 1)::date
					ELSE NULL
				END
			)`
			tglBerangkatExpr = `COALESCE(
				CASE
					WHEN l.tanggal_berangkat::text LIKE '%/%/%' THEN TO_CHAR(TO_DATE(SPLIT_PART(l.tanggal_berangkat::text, ' ', 1), 'MM/DD/YYYY'), 'DD/MM/YYYY')
					WHEN NULLIF(SPLIT_PART(COALESCE(l.tanggal_berangkat::text, ''), ' ', 1), '') IS NOT NULL THEN TO_CHAR(SPLIT_PART(l.tanggal_berangkat::text, ' ', 1)::date, 'DD/MM/YYYY')
					ELSE ''
				END, ''
			)`
			tglDiterimaExpr = `COALESCE(
				CASE
					WHEN l.tanggal_diterima::text LIKE '%/%/%' THEN TO_CHAR(TO_DATE(SPLIT_PART(l.tanggal_diterima::text, ' ', 1), 'MM/DD/YYYY'), 'DD/MM/YYYY')
					WHEN NULLIF(SPLIT_PART(COALESCE(l.tanggal_diterima::text, ''), ' ', 1), '') IS NOT NULL THEN TO_CHAR(SPLIT_PART(l.tanggal_diterima::text, ' ', 1)::date, 'DD/MM/YYYY')
					ELSE ''
				END, ''
			)`
			daftarSJExpr = `COALESCE(
				NULLIF(TRIM(l.list_sj), ''),
				NULLIF(TRIM(to_jsonb(e)->>'bttt_nosuratjalan'), ''),
				''
			)`
			namaPenerimaExpr = `COALESCE(TRIM(l.nama_penerima), '')`
			ketLspbExpr = `COALESCE(TRIM(l.keterangan), '')`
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
			if lspbJoin != "" {
				custMatch = `COALESCE(NULLIF(TRIM(to_jsonb(e)->>'bttt_asalcustid'), ''), TRIM(l.customerid), '')`
			}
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
				WHEN %s IS NULL THEN ''
				ELSE TO_CHAR(COALESCE((
					SELECT gs::date
					FROM generate_series(
						%s + 1,
						%s + ((%s) * 3) + 15,
						'1 day'::interval
					) gs
					WHERE EXTRACT(ISODOW FROM gs) NOT IN (6, 7)
					  %s
					ORDER BY gs ASC
					OFFSET GREATEST((%s) - 1, 0)
					LIMIT 1
				), %s + (%s)), 'DD/MM/YYYY')
			END
		`, tglHandoverExpr, tglHandoverExpr, tglHandoverExpr, leadDaysExpr, liburCondition, leadDaysExpr, tglHandoverExpr, leadDaysExpr)

		sjWhereClause := `OR UPPER(TRIM(COALESCE(to_jsonb(e)->>'bttt_nosuratjalan', ''))) = ?`
		if lspbJoin != "" {
			sjWhereClause = `OR UPPER(TRIM(COALESCE(to_jsonb(e)->>'bttt_nosuratjalan', ''))) = ?
			   OR EXISTS (
					SELECT 1 FROM public.opr_t_transportlspb t2
					WHERE UPPER(TRIM(COALESCE(t2.nomorbtt, ''))) = UPPER(TRIM(e.bttt_id))
					  AND UPPER(TRIM(COALESCE(t2.dn_od_sj, ''))) = ?
			   )`
		}

		queryBtt := fmt.Sprintf(`
			SELECT
				TRIM(e.bttt_id) AS bttt_id,
				COALESCE(TO_CHAR(e.bttt_tanggal, 'DD/MM/YYYY HH24:MI'), '-') AS bttt_tanggal,
				COALESCE(TO_CHAR(%s, 'DD/MM/YYYY'), '-') AS tgl_sampai_dakota,
				%s AS tgl_dikirim,
				%s AS estimasi_tiba,
				%s AS tgl_diterima,
				%s AS nama_penerima,
				%s AS ket_lspb,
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
				%s AS no_surat_jalan,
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
			WHERE UPPER(TRIM(e.bttt_id)) = ?
			   %s
			ORDER BY CASE WHEN UPPER(TRIM(e.bttt_id)) = ? THEN 0 ELSE 1 END ASC
			LIMIT 1
		`, tglHandoverExpr, tglBerangkatExpr, estimasiExpr, tglDiterimaExpr, namaPenerimaExpr, ketLspbExpr, servNameExpr, daftarSJExpr, lspbJoin, servJoin, leadJoin, sjWhereClause)

		var rows []map[string]interface{}
		var err error
		if lspbJoin != "" {
			err = database.Raw(queryBtt, rawInput, rawInput, rawInput, rawInput).Scan(&rows).Error
		} else {
			err = database.Raw(queryBtt, rawInput, rawInput, rawInput).Scan(&rows).Error
		}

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
	hasStatDepart := false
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
			hasStatDepart = true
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

	// Lengkapi milestone otomatis dari econote & LSPB jika mkt_t_ehistory belum mencatat tahapan tersebut
	if foundBtt != nil {
		var autoItems []TimelineItem

		// 1) Milestone Diterima Penerima (dari opr_t_transportlspb)
		tglDiterima := getStr(foundBtt, "tgl_diterima")
		namaPenerima := getStr(foundBtt, "nama_penerima")
		if !hasStatDelivered && tglDiterima != "" {
			ketTerima := "Paket telah diterima"
			if namaPenerima != "" {
				ketTerima += " oleh " + namaPenerima
			}
			autoItems = append(autoItems, TimelineItem{
				Tanggal:     tglDiterima,
				Jam:         "",
				StatUrut:    299,
				Keterangan:  ketTerima,
				Posisi:      "DITERIMA",
				IsDelivered: true,
			})
		}

		// 2) Milestone Berangkat / Dikirim (dari opr_t_transportlspb)
		tglDikirim := getStr(foundBtt, "tgl_dikirim")
		tujuanKota := getStr(foundBtt, "tujuan_kota")
		if !hasStatDepart && tglDikirim != "" {
			ketKirim := fmt.Sprintf("Barang berangkat dikirim dari %s menuju %s", getStr(foundBtt, "agen_asal_nama"), tujuanKota)
			autoItems = append(autoItems, TimelineItem{
				Tanggal:    tglDikirim,
				Jam:        "",
				StatUrut:   4,
				Keterangan: strings.TrimSpace(ketKirim),
				Posisi:     "Dalam Perjalanan",
			})
		}

		// 3) Milestone Sampai / Diterima di Loket Dakota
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

		// Gabungkan: milestone terbaru di atas, status diterima loket di paling bawah
		if len(timeline) == 0 {
			timeline = autoItems
		} else {
			for _, ai := range autoItems {
				if ai.StatUrut == 0 {
					timeline = append(timeline, ai)
				} else if ai.StatUrut == 299 {
					timeline = append([]TimelineItem{ai}, timeline...)
				}
			}
		}

		// Isi otomatis tgl_dikirim jika kosong tapi ada di ehistory
		if getStr(foundBtt, "tgl_dikirim") == "" {
			for _, item := range timeline {
				if item.StatUrut == 1 || item.StatUrut == 4 {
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
