package handler

import (
	"dakotagroup/business-insight-be/db"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

// =========================================================================
// 🔍 1. ENDPOINT AJAX PREVIEW: DETEKSI DOKUMEN & MULTI-DB CHECKER (get-DetailSP.asp)
// =========================================================================
func GetDetailSPNaik(c *gin.Context) {
	ptID, _ := c.Get("pt_id")
	currentTenant := fmt.Sprintf("%v", ptID)
	if currentTenant == "<nil>" || currentTenant == "" {
		currentTenant = "C"
	}

	spID := strings.ToUpper(strings.TrimSpace(c.Query("sp_id")))
	if len(spID) < 3 {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Nomor SP tidak valid!"})
		return
	}

	// Identifikasi Database Asal via Karakter ke-2 Nomor SP (A=DBS, B=DLB, C=DLI)
	dbCode := string(spID[1])
	var targetDB string
	switch dbCode {
	case "A":
		targetDB = "A"
	case "B":
		targetDB = "B"
	case "C":
		targetDB = "C"
	default:
		targetDB = currentTenant
	}

	sourceDatabase, ok := db.ResolveDB(targetDB)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal terhubung ke database asal SP: " + targetDB})
		return
	}

	currentDatabase, _ := db.ResolveDB(currentTenant)

	// 1. Ambil Header SP Naik dari Database Asal
	var header map[string]interface{}
	sourceDatabase.Raw(`
		SELECT 
			TRIM(h.spt_eid) AS spt_eid,
			TRIM(h.spt_asalagenid) AS spt_asalagenid,
			COALESCE(a1.agen_nama, h.spt_asalagenid, '-') AS cabang_pengirim,
			TRIM(h.spt_tujuanagenid) AS spt_tujuanagenid,
			COALESCE(a2.agen_nama, h.spt_tujuanagenid, '-') AS tujuan_pengiriman,
			TO_CHAR(h.spt_tanggal::timestamp, 'YYYY-MM-DD') AS tgl_berangkat,
			COALESCE(NULLIF(TRIM(h.spt_nomobil), ''), NULLIF(TRIM(sj.sjh_kendid), ''), '-') AS spt_nomobil,
			COALESCE(
				NULLIF(TRIM(k.kry_nama), ''),
				NULLIF(TRIM(to_jsonb(h)->>'spt_namasopir'), ''),
				NULLIF(TRIM(to_jsonb(h)->>'spt_sopir1'), ''),
				'-'
			) AS spt_namasopir,
			COALESCE(NULLIF(TRIM(to_jsonb(h)->>'spt_surattugas'), ''), NULLIF(TRIM(sj.sjh_id), ''), '-') AS spt_surattugas,
			COALESCE(NULLIF(TRIM(to_jsonb(h)->>'spt_transityn'), ''), 'N') AS spt_transityn,
			COALESCE(NULLIF(TRIM(to_jsonb(h)->>'spt_boronganyn'), ''), 'N') AS spt_boronganyn
		FROM public.opr_t_esp_terima h
		LEFT JOIN public.glb_m_agen a1 ON TRIM(a1.agen_id::varchar) = TRIM(h.spt_asalagenid::varchar)
		LEFT JOIN public.glb_m_agen a2 ON TRIM(a2.agen_id::varchar) = TRIM(h.spt_tujuanagenid::varchar)
		LEFT JOIN public.opr_t_esuratjalan sj 
			ON TRIM(sj.sjh_id::varchar) = TRIM(COALESCE(to_jsonb(h)->>'spt_surattugas', to_jsonb(h)->>'spt_sjhid', ''))
		LEFT JOIN public.hrd_m_karyawan k 
			ON TRIM(k.kry_nip::varchar) = TRIM(COALESCE(
				NULLIF(to_jsonb(h)->>'spt_nipsopir', ''),
				NULLIF(to_jsonb(h)->>'spt_nipsopir1', ''),
				NULLIF(TRIM(to_jsonb(h)->>'spt_sopir1_nip'), ''),
				sj.sjh_sopir1_nip::varchar,
				''
			))
		WHERE TRIM(h.spt_eid) = TRIM(?) AND COALESCE(h.spt_aktifyn, 'Y') = 'Y'
		LIMIT 1
	`, spID).Scan(&header)

	if len(header) == 0 {
		c.JSON(http.StatusNotFound, gin.H{"status": "error", "message": fmt.Sprintf("Dokumen SP [%s] tidak ditemukan atau belum diproses!", spID)})
		return
	}

	// 2. Ambil Rincian Baris Resi BTT dari Database Asal
	var detailsBTT []map[string]interface{}
	sourceDatabase.Table("public.opr_t_esp_terimadetil").
		Select("TRIM(sptd_bttid) AS btt_id, COALESCE(sptd_jml, 1) AS jml_berangkat").
		Where("TRIM(sptd_esptid) = TRIM(?)", spID).
		Find(&detailsBTT)

	// 3. Filter Proteksi dengan Tabel BBL (opr_t_ebbl)
	var finalBTTList []map[string]interface{}
	for _, btt := range detailsBTT {
		bttID := strings.TrimSpace(fmt.Sprintf("%v", btt["btt_id"]))

		var isBBLCount int64
		currentDatabase.Table("public.opr_t_ebbl").
			Where("TRIM(bbl_bttid) = ? AND COALESCE(bbl_aktifyn, 'Y') = 'Y' AND bbl_terimayn = 'Y'", bttID).
			Count(&isBBLCount)

		if isBBLCount > 0 {
			continue
		}

		var isAlreadyTurun int64
		currentDatabase.Table("public.opr_t_esp_turun").
			Where("TRIM(sp_eid) = ? AND TRIM(sp_bttid) = ? AND COALESCE(sp_aktifyn, 'Y') = 'Y'", spID, bttID).
			Count(&isAlreadyTurun)

		btt["sudah_turun"] = isAlreadyTurun > 0
		finalBTTList = append(finalBTTList, btt)
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"header":  header,
		"details": finalBTTList,
	})
}

// =========================================================================
// 📥 2. ENDPOINT INITIAL SAVER: COPY MANIFEST KE TABEL SP TURUN (p-opr_t_sp_turun_a.asp)
// =========================================================================
func SaveInitialSPTurun(c *gin.Context) {
	ptID, _ := c.Get("pt_id")
	currentTenant := fmt.Sprintf("%v", ptID)
	if currentTenant == "<nil>" || currentTenant == "" {
		currentTenant = "C"
	}
	currentDatabase, _ := db.ResolveDB(currentTenant)

	type InitialInput struct {
		SPEID      string   `json:"sp_eid" binding:"required"`
		AgenID     string   `json:"sp_agenid"`
		TglSPTurun string   `json:"tgl_sp_turun"`
		TransitYN  string   `json:"spt_transityn"`
		DaftarBTT  []string `json:"daftar_btt" binding:"required"`
	}

	var input InitialInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
		return
	}

	username := "SYSTEM_OPERASIONAL"
	if userCtx, exists := c.Get("username"); exists && fmt.Sprintf("%v", userCtx) != "" && fmt.Sprintf("%v", userCtx) != "<nil>" {
		username = fmt.Sprintf("%v", userCtx)
	} else if claimsVal, exists := c.Get("user_data"); exists {
		if claims, ok := claimsVal.(jwt.MapClaims); ok {
			if user, ok := claims["username"].(string); ok && user != "" {
				username = user
			}
		}
	}

	agenStr := strings.TrimSpace(input.AgenID)
	if agenStr == "" || agenStr == "0" {
		agenStr = "001"
	} else if len(agenStr) < 3 {
		agenStr = fmt.Sprintf("%03s", agenStr)
	}

	loc, _ := time.LoadLocation("Asia/Jakarta")
	now := time.Now().In(loc)
	tglTurun := now
	if strings.TrimSpace(input.TglSPTurun) != "" {
		if parsed, errT := time.ParseInLocation("2006-01-02", strings.TrimSpace(input.TglSPTurun), loc); errT == nil {
			tglTurun = time.Date(parsed.Year(), parsed.Month(), parsed.Day(), now.Hour(), now.Minute(), now.Second(), 0, loc)
		}
	}

	tx := currentDatabase.Begin()

	for _, bttRaw := range input.DaftarBTT {
		bttID := strings.ToUpper(strings.TrimSpace(bttRaw))
		if bttID == "" {
			continue
		}

		// Cek Duplikasi Baris Aktif
		var existingCount int64
		tx.Table("public.opr_t_esp_turun").
			Where("TRIM(sp_eid) = TRIM(?) AND TRIM(sp_bttid) = TRIM(?) AND COALESCE(sp_aktifyn, 'Y') = 'Y'", input.SPEID, bttID).
			Count(&existingCount)

		if existingCount > 0 {
			continue
		}

		rowTurun := map[string]interface{}{
			"sp_eid":        strings.ToUpper(strings.TrimSpace(input.SPEID)),
			"sp_bttid":      bttID,
			"sp_agenid":     agenStr,
			"sp_tanggal":    tglTurun,
			"sp_aktifyn":    "Y",
			"sp_jmlterima":  0,
			"sp_keterangan": "",
			"sp_updateid":   username,
			"sp_updatetime": now,
		}

		if err := tx.Table("public.opr_t_esp_turun").Create(&rowTurun).Error; err != nil {
			tx.Rollback()
			c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal inisialisasi manifes SP Turun: " + err.Error()})
			return
		}
	}

	tx.Commit()
	c.JSON(http.StatusOK, gin.H{"status": "success", "message": "Manifes SP Turun resmi dibuka. Silakan sesuaikan jumlah koli diterima!"})
}

// =========================================================================
// ⚡ 3. ENDPOINT REAL-TIME AJAX AUTOSAVE (get-ajx-SP_Turun-jml.asp & ket.asp)
// =========================================================================
func AutoSaveRowSPTurun(c *gin.Context) {
	ptID, _ := c.Get("pt_id")
	currentTenant := fmt.Sprintf("%v", ptID)
	currentDatabase, _ := db.ResolveDB(currentTenant)

	type AutoSaveInput struct {
		SPEID        string `json:"sp_eid" binding:"required"`
		SPBTTID      string `json:"sp_bttid" binding:"required"`
		SPJmlTerima  int    `json:"sp_jmlterima"`
		SPKeterangan string `json:"sp_keterangan"`
	}

	var input AutoSaveInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
		return
	}

	username := "SYSTEM_OPERASIONAL"
	if userCtx, exists := c.Get("username"); exists && fmt.Sprintf("%v", userCtx) != "" && fmt.Sprintf("%v", userCtx) != "<nil>" {
		username = fmt.Sprintf("%v", userCtx)
	}

	errUpdate := currentDatabase.Table("public.opr_t_esp_turun").
		Where("TRIM(sp_eid) = TRIM(?) AND TRIM(sp_bttid) = TRIM(?)", input.SPEID, input.SPBTTID).
		Updates(map[string]interface{}{
			"sp_jmlterima":  input.SPJmlTerima,
			"sp_keterangan": input.SPKeterangan,
			"sp_updateid":   username,
			"sp_updatetime": time.Now(),
		}).Error

	if errUpdate != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal auto-save baris resi: " + errUpdate.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": "Row synchronized dynamically",
		"btt_id":  input.SPBTTID,
	})
}

// =========================================================================
// 🔎 4. ENDPOINT HISTORY LISTER (opr_t_sp_turun.asp)
// =========================================================================
func GetHistorySPTurun(c *gin.Context) {
	ptID, _ := c.Get("pt_id")
	currentTenant := fmt.Sprintf("%v", ptID)
	if currentTenant == "<nil>" || currentTenant == "" {
		currentTenant = "C"
	}
	currentDatabase, _ := db.ResolveDB(currentTenant)

	tglAwal := strings.TrimSpace(c.Query("tgl_awal"))
	tglAkhir := strings.TrimSpace(c.Query("tgl_akhir"))
	if tglAwal == "" {
		tglAwal = "2017-01-01"
	}
	if tglAkhir == "" {
		tglAkhir = time.Now().Format("2006-01-02")
	}

	whereExtra := ""
	args := []interface{}{tglAwal, tglAkhir}
	argIdx := 3

	if transit := strings.TrimSpace(c.Query("transit")); transit != "" {
		whereExtra += fmt.Sprintf(" AND COALESCE(h.spt_transityn, 'N') = $%d", argIdx)
		args = append(args, transit)
		argIdx++
	}
	if asalID := strings.TrimSpace(c.Query("asal_id")); asalID != "" {
		whereExtra += fmt.Sprintf(" AND TRIM(h.spt_asalagenid::text) = TRIM($%d)", argIdx)
		args = append(args, asalID)
		argIdx++
	}
	if noBtt := strings.TrimSpace(c.Query("no_btt")); noBtt != "" {
		whereExtra += fmt.Sprintf(" AND UPPER(t.sp_bttid) LIKE UPPER($%d)", argIdx)
		args = append(args, "%"+noBtt+"%")
		argIdx++
	}
	if noSp := strings.TrimSpace(c.Query("no_sp")); noSp != "" {
		whereExtra += fmt.Sprintf(" AND UPPER(t.sp_eid) LIKE UPPER($%d)", argIdx)
		args = append(args, "%"+noSp+"%")
		argIdx++
	}

	query := fmt.Sprintf(`SELECT
            TRIM(t.sp_eid) AS sp_eid,
            TO_CHAR(MAX(t.sp_tanggal::timestamp), 'YYYY-MM-DD HH24:MI:SS') AS sp_tanggal,
            COALESCE(t.sp_aktifyn, 'Y') AS sp_aktifyn,
            COUNT(DISTINCT t.sp_bttid) AS jumlah_btt,
            COALESCE(h.spt_transityn, 'N') AS spt_transityn,
            COALESCE(a_asal.agen_nama, 'CABANG ASAL') AS cabang_asal_nama,
            COALESCE(a_tuj.agen_nama, 'CABANG TUJUAN') AS cabang_tujuan_nama
         FROM public.opr_t_esp_turun AS t 
         LEFT JOIN public.opr_t_esp_terima h ON TRIM(t.sp_eid::text) = TRIM(h.spt_eid::text) 
         LEFT JOIN public.glb_m_agen a_asal ON TRIM(h.spt_asalagenid::text) = TRIM(a_asal.agen_id::text) 
         LEFT JOIN public.glb_m_agen a_tuj ON TRIM(t.sp_agenid::text) = TRIM(a_tuj.agen_id::text) 
         WHERE COALESCE(t.sp_aktifyn, 'Y') = 'Y'
           AND t.sp_tanggal::timestamp::date BETWEEN $1 AND $2 %s
         GROUP BY TRIM(t.sp_eid), COALESCE(t.sp_aktifyn, 'Y'), COALESCE(h.spt_transityn, 'N'), COALESCE(a_asal.agen_nama, 'CABANG ASAL'), COALESCE(a_tuj.agen_nama, 'CABANG TUJUAN') 
         ORDER BY MAX(t.sp_tanggal::timestamp) DESC`, whereExtra)

	var results []map[string]interface{}
	err := currentDatabase.Raw(query, args...).Scan(&results).Error

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": err.Error()})
		return
	}

	c.JSON(http.StatusOK, results)
}

// =========================================================================
// 📋 5. ENDPOINT DETAIL EDIT SP TURUN (opr_t_sp_turun_e.asp)
// =========================================================================
func GetSPTurunDetailEdit(c *gin.Context) {
	ptID, _ := c.Get("pt_id")
	currentTenant := fmt.Sprintf("%v", ptID)
	if currentTenant == "<nil>" || currentTenant == "" {
		currentTenant = "C"
	}
	currentDatabase, _ := db.ResolveDB(currentTenant)

	spID := strings.ToUpper(strings.TrimSpace(c.Query("sp_eid")))
	if spID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Parameter sp_eid wajib diisi"})
		return
	}

	targetDB := currentTenant
	if len(spID) >= 2 {
		switch string(spID[1]) {
		case "A":
			targetDB = "A"
		case "B":
			targetDB = "B"
		case "C":
			targetDB = "C"
		}
	}
	sourceDB, ok := db.ResolveDB(targetDB)
	if !ok {
		sourceDB = currentDatabase
	}

	var header map[string]interface{}
	sourceDB.Raw(`
		SELECT 
			TRIM(h.spt_eid) AS no_sp,
			COALESCE(a1.agen_nama, h.spt_asalagenid, '-') AS cabang_pengirim,
			COALESCE(a2.agen_nama, h.spt_tujuanagenid, '-') AS tujuan_pengiriman,
			TO_CHAR(h.spt_tanggal::timestamp, 'YYYY-MM-DD') AS tgl_berangkat,
			COALESCE(h.spt_transityn, 'N') AS status_transit,
			COALESCE(k.kry_nama, h.spt_namasopir, '-') AS sopir,
			COALESCE(h.spt_boronganyn, 'N') AS borongan,
			COALESCE(h.spt_nomobil, '-') AS no_kendaraan,
			COALESCE(h.spt_surattugas, '-') AS surat_tugas
		FROM public.opr_t_esp_terima h
		LEFT JOIN public.glb_m_agen a1 ON TRIM(a1.agen_id::varchar) = TRIM(h.spt_asalagenid::varchar)
		LEFT JOIN public.glb_m_agen a2 ON TRIM(a2.agen_id::varchar) = TRIM(h.spt_tujuanagenid::varchar)
		LEFT JOIN public.hrd_m_karyawan k ON TRIM(k.kry_nip::varchar) = TRIM(h.spt_nipsopir::varchar)
		WHERE TRIM(h.spt_eid) = TRIM(?)
		LIMIT 1
	`, spID).Scan(&header)

	if len(header) == 0 {
		header = map[string]interface{}{
			"no_sp":             spID,
			"cabang_pengirim":   "-",
			"tujuan_pengiriman": "-",
			"tgl_berangkat":     "-",
			"status_transit":    "N",
			"sopir":             "-",
			"borongan":          "N",
			"no_kendaraan":      "-",
			"surat_tugas":       "-",
		}
	}

	var tglSPTurun string
	currentDatabase.Raw(`
		SELECT TO_CHAR(sp_tanggal::timestamp, 'YYYY-MM-DD')
		FROM public.opr_t_esp_turun
		WHERE TRIM(sp_eid) = TRIM(?) AND COALESCE(sp_aktifyn, 'Y') = 'Y'
		ORDER BY sp_tanggal DESC LIMIT 1
	`, spID).Scan(&tglSPTurun)
	header["tgl_sp_turun"] = tglSPTurun

	type TurunRow struct {
		SpEID        string `gorm:"column:sp_eid"`
		SpBttID      string `gorm:"column:sp_bttid"`
		SpJmlTerima  int    `gorm:"column:sp_jmlterima"`
		SpKeterangan string `gorm:"column:sp_keterangan"`
	}
	var localRows []TurunRow
	currentDatabase.Raw(`
		SELECT DISTINCT
			TRIM(sp_eid) AS sp_eid,
			TRIM(sp_bttid) AS sp_bttid,
			COALESCE(sp_jmlterima, 0) AS sp_jmlterima,
			COALESCE(sp_keterangan, '') AS sp_keterangan
		FROM public.opr_t_esp_turun
		WHERE TRIM(sp_eid) = TRIM(?) AND COALESCE(sp_aktifyn, 'Y') = 'Y'
		ORDER BY sp_bttid ASC
	`, spID).Scan(&localRows)

	var items []map[string]interface{}
	for _, r := range localRows {
		isBDB := len(r.SpBttID) >= 12 && strings.ToUpper(r.SpBttID[9:12]) == "BDB"
		var bttMeta map[string]interface{}

		if isBDB {
			sourceDB.Raw(`
				SELECT 
					TO_CHAR(bdb_tanggal::timestamp, 'YYYY-MM-DD') AS tgl_btt,
					COALESCE(bdb_namapengirim, '-') AS pengirim,
					COALESCE(bdb_tujuannama, '-') || ' (' || COALESCE(bdb_up, '') || ')' AS penerima,
					COALESCE(NULLIF(bdb_jmlunit, 0), 1) AS jml_asli,
					COALESCE(NULLIF(bdb_jmlunit, 0), 1) AS jml_berangkat,
					COALESCE(bdb_ket, '') AS bdb_ket
				FROM public.mkt_t_ebdb
				WHERE TRIM(bdb_id) = TRIM(?)
				LIMIT 1
			`, r.SpBttID).Scan(&bttMeta)
		} else {
			sourceDB.Raw(`
				SELECT 
					TO_CHAR(e.bttt_tanggal::timestamp, 'YYYY-MM-DD') AS tgl_btt,
					COALESCE(NULLIF(TRIM(c.cust_name), ''), NULLIF(TRIM(e.bttt_asalname), ''), 'UMUM') AS pengirim,
					COALESCE(e.bttt_tujuannama, '-') AS penerima,
					COALESCE(NULLIF(e.bttt_jmlunit, 0), 1) AS jml_asli,
					COALESCE(d.sptd_jml, COALESCE(NULLIF(e.bttt_jmlunit, 0), 1)) AS jml_berangkat
				FROM public.mkt_t_econote e
				LEFT JOIN public.mkt_m_customer c ON TRIM(c.cust_id::varchar) = TRIM(e.bttt_asalcustid::varchar)
				LEFT JOIN public.opr_t_esp_terimadetil d ON TRIM(d.sptd_esptid) = TRIM(?) AND TRIM(d.sptd_bttid) = TRIM(e.bttt_id)
				WHERE TRIM(e.bttt_id) = TRIM(?)
				LIMIT 1
			`, spID, r.SpBttID).Scan(&bttMeta)
		}

		jmlAsli := 1
		jmlBerangkat := 1
		tglBtt := "-"
		pengirim := "-"
		penerima := "-"
		ketFinal := r.SpKeterangan
		jmlTerimaFinal := r.SpJmlTerima

		if len(bttMeta) > 0 {
			if v, ok := bttMeta["tgl_btt"]; ok && v != nil {
				tglBtt = fmt.Sprintf("%v", v)
			}
			if v, ok := bttMeta["pengirim"]; ok && v != nil {
				pengirim = fmt.Sprintf("%v", v)
			}
			if v, ok := bttMeta["penerima"]; ok && v != nil {
				penerima = fmt.Sprintf("%v", v)
			}
			if v, ok := bttMeta["jml_asli"]; ok && v != nil {
				fmt.Sscanf(fmt.Sprintf("%v", v), "%d", &jmlAsli)
			}
			if v, ok := bttMeta["jml_berangkat"]; ok && v != nil {
				fmt.Sscanf(fmt.Sprintf("%v", v), "%d", &jmlBerangkat)
			}
			if isBDB {
				jmlTerimaFinal = jmlAsli
				if v, ok := bttMeta["bdb_ket"]; ok && v != nil {
					ketFinal = fmt.Sprintf("%v", v)
				}
			}
		}

		items = append(items, map[string]interface{}{
			"no_btt":        r.SpBttID,
			"is_bdb":        isBDB,
			"tgl_btt":       tglBtt,
			"pengirim":      pengirim,
			"penerima":      penerima,
			"jml_asli":      jmlAsli,
			"jml_berangkat": jmlBerangkat,
			"jml_diterima":  jmlTerimaFinal,
			"keterangan":    ketFinal,
		})
	}

	c.JSON(http.StatusOK, gin.H{
		"status": "success",
		"header": header,
		"items":  items,
	})
}

// =========================================================================
// 🗑️ 6. ENDPOINT HAPUS / NON-AKTIFKAN SP TURUN (p-opr_t_sp_turun_h.asp)
// =========================================================================
func DeleteSPTurun(c *gin.Context) {
	ptID, _ := c.Get("pt_id")
	currentTenant := fmt.Sprintf("%v", ptID)
	currentDatabase, _ := db.ResolveDB(currentTenant)

	spID := strings.TrimSpace(c.Query("sp_eid"))
	if spID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Parameter sp_eid wajib diisi"})
		return
	}

	err := currentDatabase.Table("public.opr_t_esp_turun").
		Where("TRIM(sp_eid) = TRIM(?)", spID).
		Updates(map[string]interface{}{
			"sp_aktifyn":    "N",
			"sp_updatetime": time.Now(),
		}).Error

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal menghapus SP Turun: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "success", "message": fmt.Sprintf("SP Turun %s berhasil dinonaktifkan!", spID)})
}
