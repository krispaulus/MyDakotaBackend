package handler

import (
	"encoding/csv"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"dakotagroup/business-insight-be/db"
	"dakotagroup/business-insight-be/models"

	"github.com/gin-gonic/gin"
)

// Helper deteksi database cluster berdasarkan karakter ke-2 Nomor BTT/SP (A=DBS, B=DLB, C=DLI)
func resolveClusterByCode(code string, fallbackPT string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if len(clean) >= 10 {
		// Cek karakter ke-10 (format 001112026C...) atau karakter ke-2 (format SC...)
		ch10 := string(clean[9])
		if ch10 == "A" || ch10 == "B" || ch10 == "C" {
			return ch10
		}
	}
	if len(clean) >= 2 {
		ch2 := string(clean[1])
		if ch2 == "A" || ch2 == "B" || ch2 == "C" {
			return ch2
		}
	}
	if fallbackPT == "" || fallbackPT == "<nil>" {
		return "C"
	}
	return fallbackPT
}

// =========================================================================
// 🔍 1. LIST DATA HASIL LOPER (BBL) - SESUAI opr_t_bbl.asp
// =========================================================================
func GetHasilLoperList(c *gin.Context) {
	ptID, _ := c.Get("pt_id")
	ptStr := fmt.Sprintf("%v", ptID)
	if ptStr == "" || ptStr == "<nil>" {
		ptStr = "C"
	}
	database, ok := db.ResolveDB(ptStr)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Database tidak terhubung"})
		return
	}

	tgla := strings.TrimSpace(c.Query("tgla"))
	tgle := strings.TrimSpace(c.Query("tgle"))
	noBtt := strings.TrimSpace(c.Query("no_btt"))
	noLoper := strings.TrimSpace(c.Query("no_loper"))
	kota := strings.TrimSpace(c.Query("kota"))
	status := strings.TrimSpace(c.Query("status"))
	pengirim := strings.TrimSpace(c.Query("pengirim"))
	chkTgl := strings.TrimSpace(c.Query("chktgl"))

	var args []interface{}
	filterClause := " AND COALESCE(b.bbl_aktifyn, 'Y') = 'Y' "
	argIdx := 1

	if (chkTgl == "true" || chkTgl == "on") && tgla != "" && tgle != "" {
		filterClause += fmt.Sprintf(` AND CAST(b.bbl_tanggal AS DATE) BETWEEN $%d AND $%d `, argIdx, argIdx+1)
		args = append(args, tgla, tgle)
		argIdx += 2
	}

	if noBtt != "" {
		filterClause += fmt.Sprintf(` AND UPPER(b.bbl_bttid) LIKE UPPER($%d) `, argIdx)
		args = append(args, "%"+noBtt+"%")
		argIdx++
	}

	if noLoper != "" {
		filterClause += fmt.Sprintf(` AND UPPER(b.bbl_noloper) LIKE UPPER($%d) `, argIdx)
		args = append(args, "%"+noLoper+"%")
		argIdx++
	}

	if kota != "" {
		filterClause += fmt.Sprintf(` AND UPPER(c.bttt_asalkota) LIKE UPPER($%d) `, argIdx)
		args = append(args, "%"+kota+"%")
		argIdx++
	}

	if status != "" {
		if status == "Y" {
			filterClause += ` AND b.bbl_terimayn = 'Y' `
		} else {
			filterClause += ` AND b.bbl_terimayn <> 'Y' `
		}
	}

	if pengirim != "" {
		filterClause += fmt.Sprintf(` AND UPPER(c.bttt_asalname) LIKE UPPER($%d) `, argIdx)
		args = append(args, "%"+pengirim+"%")
		argIdx++
	}

	queryStr := fmt.Sprintf(`
		SELECT 
			COALESCE(TRIM(b.bbl_eid), '-') AS bbl_eid,
			COALESCE(TRIM(b.bbl_noloper), '-') AS bbl_noloper,
			TO_CHAR(b.bbl_tanggal, 'YYYY-MM-DD HH24:MI:SS') AS bbl_tanggal,
			COALESCE(TRIM(b.bbl_bttid), '-') AS bbl_bttid,
			COALESCE(TRIM(c.bttt_nosuratjalan), '-') AS bttt_nosuratjalan,
			COALESCE(TRIM(c.bttt_asalkota), '-') AS bttt_asalkota,
			COALESCE(TRIM(c.bttt_asalname), '-') AS bttt_asalname,
			COALESCE(TRIM(c.bttt_tujuanalamat), '-') AS bttt_tujuanalamat,
			COALESCE(TRIM(c.bttt_tujuankota), '-') AS bttt_tujuankota,
			COALESCE(c.bttt_tagihtujuan, 0) AS bttt_tagihtujuan,
			COALESCE(b.bbl_terimayn, 'Y') AS bbl_terimayn,
			CASE WHEN COALESCE(b.bbl_terimayn, 'Y') = 'Y' THEN 'Diterima' ELSE 'Gagal' END AS statusterima,
			COALESCE(CAST(NULLIF(REGEXP_REPLACE(b.bbl_reasonid::text, '[^0-9]', '', 'g'), '') AS INTEGER), 0) AS bbl_reasonid,
			COALESCE(r.reason_lokal, b.bbl_keterangan, '-') AS reason_lokal,
			COALESCE(TRIM(b.bbl_keterangan), '') AS bbl_keterangan,
			COALESCE(TRIM(b.bbl_penerima), '-') AS bbl_penerima,
			COALESCE(TRIM(b.bbl_jamditerima), '') AS bbl_jamditerima,
			COALESCE(TRIM(b.bbl_menitditerima), '') AS bbl_menitditerima,
			COALESCE(TRIM(b.bbl_latitude), '') AS bbl_latitude,
			COALESCE(TRIM(b.bbl_longitude), '') AS bbl_longitude,
			COALESCE(TRIM(b.bbl_updateid), '-') AS bbl_updateid,
			TO_CHAR(b.bbl_updatetime, 'YYYY-MM-DD HH24:MI:SS') AS bbl_updatetime,
			COALESCE(b.bbl_aktifyn, 'Y') AS bbl_aktifyn
		FROM public.opr_t_ebbl b
		LEFT OUTER JOIN public.mkt_t_econote c ON TRIM(b.bbl_bttid) = TRIM(c.bttt_id)
		LEFT OUTER JOIN public.opr_m_reason r ON CAST(NULLIF(REGEXP_REPLACE(b.bbl_reasonid::text, '[^0-9]', '', 'g'), '') AS INTEGER) = r.reason_id
		WHERE 1=1 %s
		ORDER BY b.bbl_tanggal DESC, b.bbl_eid DESC
		LIMIT 500
	`, filterClause)

	type RawResult struct {
		BBLeID         string  `gorm:"column:bbl_eid" json:"bbl_eid"`
		BBLNoLoper     string  `gorm:"column:bbl_noloper" json:"bbl_noloper"`
		BBLTanggal     string  `gorm:"column:bbl_tanggal" json:"bbl_tanggal"`
		BBLBTTID       string  `gorm:"column:bbl_bttid" json:"bbl_bttid"`
		NoSuratJalan   string  `gorm:"column:bttt_nosuratjalan" json:"bttt_nosuratjalan"`
		AsalKota       string  `gorm:"column:bttt_asalkota" json:"bttt_asalkota"`
		AsalName       string  `gorm:"column:bttt_asalname" json:"bttt_asalname"`
		TujuanAlamat   string  `gorm:"column:bttt_tujuanalamat" json:"bttt_tujuanalamat"`
		TujuanKota     string  `gorm:"column:bttt_tujuankota" json:"bttt_tujuankota"`
		TagihTujuan    float64 `gorm:"column:bttt_tagihtujuan" json:"bttt_tagihtujuan"`
		BBLTerimaYN    string  `gorm:"column:bbl_terimayn" json:"bbl_terimayn"`
		StatusTerima   string  `gorm:"column:statusterima" json:"statusterima"`
		BBLReasonID    int     `gorm:"column:bbl_reasonid" json:"bbl_reasonid"`
		ReasonLokal    string  `gorm:"column:reason_lokal" json:"reason_lokal"`
		BBLKeterangan  string  `gorm:"column:bbl_keterangan" json:"bbl_keterangan"`
		BBLPenerima    string  `gorm:"column:bbl_penerima" json:"bbl_penerima"`
		BBLJamDiterima string  `gorm:"column:bbl_jamditerima" json:"bbl_jamditerima"`
		BBLMenitTerima string  `gorm:"column:bbl_menitditerima" json:"bbl_menitditerima"`
		BBLLatitude    string  `gorm:"column:bbl_latitude" json:"bbl_latitude"`
		BBLLongitude   string  `gorm:"column:bbl_longitude" json:"bbl_longitude"`
		BBLUpdateID    string  `gorm:"column:bbl_updateid" json:"bbl_updateid"`
		BBLUpdateTime  string  `gorm:"column:bbl_updatetime" json:"bbl_updatetime"`
		BBLAktifYN     string  `gorm:"column:bbl_aktifyn" json:"bbl_aktifyn"`
	}

	var rawList []RawResult
	if err := database.Raw(queryStr, args...).Scan(&rawList).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal query hasil loper: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status": "success",
		"data":   rawList,
		"count":  len(rawList),
	})
}

// =========================================================================
// 🔍 2. LOOKUP DETAIL BTT / SP-PAD UNTUK INPUT BBL (get-BBL.asp & get-BBL-sp-Pad.asp)
// GET /operasional/hasil-loper/lookup-btt?no_btt=...&is_sp_pad=N
// =========================================================================
func LookupBTTForBBL(c *gin.Context) {
	ptID, _ := c.Get("pt_id")
	currentPT := fmt.Sprintf("%v", ptID)
	if currentPT == "" || currentPT == "<nil>" {
		currentPT = "C"
	}

	noBTT := strings.ToUpper(strings.TrimSpace(c.Query("no_btt")))
	isSpPad := strings.ToUpper(strings.TrimSpace(c.Query("is_sp_pad"))) == "Y"

	if noBTT == "" {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Nomor BTT wajib diisi"})
		return
	}

	// Jika SP-PAD (lintas PT Dakota Group), resolve DB asal berdasarkan kode PT pada resi
	targetPT := currentPT
	if isSpPad {
		targetPT = resolveClusterByCode(noBTT, currentPT)
	}

	targetDB, ok := db.ResolveDB(targetPT)
	if !ok {
		targetDB, _ = db.ResolveDB(currentPT)
	}
	localDB, _ := db.ResolveDB(currentPT)

	// 1. Cek apakah BTT sudah pernah berstatus DITERIMA ('Y') di lokal
	var alreadyDelivered int64
	localDB.Table("public.opr_t_ebbl").
		Where("TRIM(bbl_bttid) = ? AND bbl_terimayn = 'Y' AND COALESCE(bbl_aktifyn, 'Y') = 'Y'", noBTT).
		Count(&alreadyDelivered)

	if alreadyDelivered > 0 {
		c.JSON(http.StatusConflict, gin.H{
			"status":  "error",
			"message": fmt.Sprintf("BTT %s sudah berstatus DITERIMA sebelumnya!", noBTT),
		})
		return
	}

	// 2. Ambil Detail BTT dari mkt_t_econote
	var bttDetail map[string]interface{}
	targetDB.Raw(`
		SELECT 
			TRIM(bttt_id) AS bttt_id,
			TO_CHAR(bttt_tanggal, 'YYYY-MM-DD') AS bttt_tanggal,
			COALESCE(TRIM(bttt_asalname), '-') AS asal_name,
			COALESCE(TRIM(bttt_asalkota), '-') AS asal_kota,
			COALESCE(TRIM(bttt_tujuannama), '-') AS tujuan_nama,
			COALESCE(TRIM(bttt_tujuanalamat), '-') AS tujuan_alamat,
			COALESCE(TRIM(bttt_tujuankota), '-') AS tujuan_kota,
			COALESCE(TRIM(bttt_namabarang), '-') AS nama_barang,
			COALESCE(NULLIF(bttt_jmlunit, 0), 1) AS jumlah_koli,
			COALESCE(bttt_tagihtujuan, 0) AS cod_nominal,
			COALESCE(TRIM(bttt_nosuratjalan), '-') AS no_surat_jalan
		FROM public.mkt_t_econote
		WHERE TRIM(bttt_id) = ? AND COALESCE(bttt_aktifyn, 'Y') = 'Y'
		LIMIT 1
	`, noBTT).Scan(&bttDetail)

	if len(bttDetail) == 0 {
		c.JSON(http.StatusNotFound, gin.H{
			"status":  "error",
			"message": fmt.Sprintf("Nomor BTT [%s] tidak ditemukan atau tidak aktif di cluster %s!", noBTT, targetPT),
		})
		return
	}

	// 3. Cek nomor loper terakhir yang membawa BTT ini (jika ada)
	var lastNoLoper string
	localDB.Raw(`
		SELECT TRIM(loperd_eloperid)
		FROM public.opr_t_eloperdetail
		WHERE TRIM(loperd_bttid) = ?
		ORDER BY loperd_eloperid DESC LIMIT 1
	`, noBTT).Scan(&lastNoLoper)

	bttDetail["suggested_noloper"] = lastNoLoper
	bttDetail["source_cluster"] = targetPT

	c.JSON(http.StatusOK, gin.H{
		"status": "success",
		"data":   bttDetail,
	})
}

// =========================================================================
// 🚚 3. GET MANIFEST LOPER UNTUK INPUT HASIL LOPER (SESUAI opr_t_bbl_get-loper.asp)
// GET /operasional/hasil-loper/by-loper?lid=...
// =========================================================================
func GetLoperManifestForBBL(c *gin.Context) {
	ptID, _ := c.Get("pt_id")
	currentPT := fmt.Sprintf("%v", ptID)
	if currentPT == "" || currentPT == "<nil>" {
		currentPT = "C"
	}
	database, ok := db.ResolveDB(currentPT)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Database tidak terhubung"})
		return
	}

	lid := strings.ToUpper(strings.TrimSpace(c.Query("lid")))
	if lid == "" {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Nomor Loper wajib diisi"})
		return
	}

	// 1. Ambil Header Loper (opr_t_eloper)
	var header map[string]interface{}
	database.Raw(`
		SELECT 
			TRIM(l.loper_eid) AS loper_eid,
			TO_CHAR(l.loper_tanggal, 'YYYY-MM-DD') AS loper_tanggal,
			COALESCE(l.loper_aktifyn, 'Y') AS loper_aktifyn,
			COALESCE(l.loper_keraniyn, 'N') AS loper_keraniyn,
			COALESCE(TRIM(l.loper_nomobil), '-') AS no_mobil,
			COALESCE(TRIM(sp.kry_nama), TRIM(l.loper_nipsopir), '-') AS nama_sopir,
			COALESCE(TRIM(kr.kry_nama), TRIM(l.loper_nipkerani), '-') AS nama_kerani
		FROM public.opr_t_eloper l
		LEFT JOIN public.hrd_m_karyawan sp ON TRIM(l.loper_nipsopir::varchar) = TRIM(sp.kry_nip::varchar)
		LEFT JOIN public.hrd_m_karyawan kr ON TRIM(l.loper_nipkerani::varchar) = TRIM(kr.kry_nip::varchar)
		WHERE TRIM(l.loper_eid) = ?
		LIMIT 1
	`, lid).Scan(&header)

	if len(header) == 0 {
		c.JSON(http.StatusNotFound, gin.H{"status": "error", "message": fmt.Sprintf("No. Loper [%s] tidak ditemukan!", lid)})
		return
	}
	if fmt.Sprintf("%v", header["loper_aktifyn"]) == "N" {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "No. Loper ini sudah tidak aktif!"})
		return
	}

	// 2. Ambil Daftar BTT di dalam Loper yang BELUM Diterima, BELUM Ambil, dan BELUM Retur (persis logika ASP lawas)
	var items []map[string]interface{}
	database.Raw(`
		SELECT DISTINCT
			TRIM(d.loperd_bttid) AS no_btt,
			COALESCE(TRIM(e.bttt_asalname), '-') AS pengirim,
			COALESCE(TRIM(e.bttt_tujuannama), '-') AS penerima,
			COALESCE(TRIM(e.bttt_tujuanalamat), '-') AS alamat,
			COALESCE(TRIM(e.bttt_nosuratjalan), '-') AS no_surat_jalan,
			COALESCE(e.bttt_tagihtujuan, 0) AS cod
		FROM public.opr_t_eloperdetail d
		LEFT JOIN public.mkt_t_econote e ON TRIM(d.loperd_bttid) = TRIM(e.bttt_id)
		WHERE TRIM(d.loperd_eloperid) = ?
		  AND COALESCE(e.bttt_aktifyn, 'Y') = 'Y'
		  AND NOT EXISTS (
			  SELECT 1 FROM public.opr_t_ebbl b 
			  WHERE TRIM(b.bbl_bttid) = TRIM(d.loperd_bttid) 
			    AND COALESCE(b.bbl_aktifyn, 'Y') = 'Y'
			    AND (b.bbl_terimayn = 'Y' OR TRIM(b.bbl_noloper) = ?)
		  )
		  AND NOT EXISTS (
			  SELECT 1 FROM public.opr_t_eambil a 
			  WHERE TRIM(a.ambil_bttid) = TRIM(d.loperd_bttid) AND COALESCE(a.ambil_aktifyn, 'Y') = 'Y'
		  )
		  AND NOT EXISTS (
			  SELECT 1 FROM public.opr_t_ereturbttdetil r 
			  WHERE TRIM(r.rbd_bttid) = TRIM(d.loperd_bttid)
		  )
		ORDER BY no_btt ASC
	`, lid, lid).Scan(&items)

	c.JSON(http.StatusOK, gin.H{
		"status": "success",
		"header": header,
		"items":  items,
	})
}

// 📋 4. GET DROPDOWN MASTER REASON
func GetReasonList(c *gin.Context) {
	ptID, _ := c.Get("pt_id")
	database, ok := db.ResolveDB(fmt.Sprintf("%v", ptID))
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Database tidak terhubung"})
		return
	}

	var reasons []models.OprMReason
	database.Where("reason_aktifyn = 'Y'").Order("reason_lokal ASC").Find(&reasons)

	c.JSON(http.StatusOK, gin.H{
		"status": "success",
		"data":   reasons,
	})
}

// 💾 5. CREATE HASIL LOPER (DENGAN LOG TRACKING eHistory)
func CreateHasilLoper(c *gin.Context) {
	ptID, _ := c.Get("pt_id")
	username, _ := c.Get("username")
	database, ok := db.ResolveDB(fmt.Sprintf("%v", ptID))
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Database tidak terhubung"})
		return
	}

	var req struct {
		BBLeID         string `json:"bbl_eid"`
		BBLNoLoper     string `json:"bbl_noloper"`
		BBLBTTID       string `json:"bbl_bttid" binding:"required"`
		BBLPenerima    string `json:"bbl_penerima"`
		BBLTerimaYN    string `json:"bbl_terimayn"`
		BBLReasonID    int    `json:"bbl_reasonid"`
		BBLKeterangan  string `json:"bbl_keterangan"`
		BBLTanggal     string `json:"bbl_tanggal"`
		BBLJamDiterima string `json:"bbl_jamditerima"`
		BBLMenitTerima string `json:"bbl_menitditerima"`
		BBLLatitude    string `json:"bbl_latitude"`
		BBLLongitude   string `json:"bbl_longitude"`
		AgenID         string `json:"agen_id"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Input tidak valid: " + err.Error()})
		return
	}

	loc, _ := time.LoadLocation("Asia/Jakarta")
	now := time.Now().In(loc)

	jam := strings.TrimSpace(req.BBLJamDiterima)
	menit := strings.TrimSpace(req.BBLMenitTerima)
	if jam == "" {
		jam = now.Format("15")
	}
	if menit == "" {
		menit = now.Format("04")
	}

	agenKode := strings.TrimSpace(req.AgenID)
	if agenKode == "" || agenKode == "1" {
		agenKode = "001"
	} else if len(agenKode) < 3 {
		agenKode = fmt.Sprintf("%03s", agenKode)
	}

	bblID := strings.TrimSpace(req.BBLeID)
	if bblID == "" {
		// Format standar Dakota: BBL + 001 + YYYYMM + 6 digit urut murni angka
		prefixBBL := fmt.Sprintf("BBL%s%s", agenKode, now.Format("200601")) // Contoh: BBL001202612
		var maxUrut int
		database.Raw(`
			SELECT COALESCE(MAX(
				CAST(NULLIF(REGEXP_REPLACE(SUBSTR(TRIM(bbl_eid), ?), '[^0-9]', '', 'g'), '') AS BIGINT)
			), 0)
			FROM public.opr_t_ebbl
			WHERE TRIM(bbl_eid) LIKE ?
		`, len(prefixBBL)+1, prefixBBL+"%").Scan(&maxUrut)

		nextUrut := maxUrut + 1
		bblID = fmt.Sprintf("%s%06d", prefixBBL, nextUrut)

		// Guard loop anti-duplikasi
		for {
			var cnt int64
			if errCnt := database.Table("public.opr_t_ebbl").Where("TRIM(bbl_eid) = ?", bblID).Count(&cnt).Error; errCnt != nil || cnt == 0 {
				break
			}
			nextUrut++
			bblID = fmt.Sprintf("%s%06d", prefixBBL, nextUrut)
		}
	}

	userStr := fmt.Sprintf("%v", username)
	if userStr == "" || userStr == "<nil>" {
		userStr = "OPERASIONAL"
	}

	terimaYN := strings.ToUpper(strings.TrimSpace(req.BBLTerimaYN))
	if terimaYN != "N" {
		terimaYN = "Y"
	}

	reasonIDStr := ""
	if req.BBLReasonID > 0 {
		reasonIDStr = strconv.Itoa(req.BBLReasonID)
	}

	// Insert ke tabel utama public.opr_t_ebbl
	rowBBL := map[string]interface{}{
		"bbl_eid":           bblID,
		"bbl_agenid":        agenKode,
		"bbl_noloper":       strings.ToUpper(strings.TrimSpace(req.BBLNoLoper)),
		"bbl_bttid":         strings.ToUpper(strings.TrimSpace(req.BBLBTTID)),
		"bbl_tanggal":       now,
		"bbl_terimayn":      terimaYN,
		"bbl_penerima":      strings.ToUpper(strings.TrimSpace(req.BBLPenerima)),
		"bbl_jamditerima":   jam,
		"bbl_menitditerima": menit,
		"bbl_reasonid":      reasonIDStr,
		"bbl_keterangan":    strings.ToUpper(strings.TrimSpace(req.BBLKeterangan)),
		"bbl_latitude":      strings.TrimSpace(req.BBLLatitude),
		"bbl_longitude":     strings.TrimSpace(req.BBLLongitude),
		"bbl_aktifyn":       "Y",
		"bbl_updateid":      userStr,
		"bbl_updatetime":    now,
	}

	if err := database.Table("public.opr_t_ebbl").Create(&rowBBL).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal merekam Hasil Loper: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": fmt.Sprintf("Hasil Loper %s berhasil direkam!", bblID),
		"bbl_eid": bblID,
	})
}

// ✏️ 6. UPDATE HASIL LOPER (SESUAI opr_t_bbl_e.asp)
func UpdateHasilLoper(c *gin.Context) {
	ptID, _ := c.Get("pt_id")
	username, _ := c.Get("username")
	database, ok := db.ResolveDB(fmt.Sprintf("%v", ptID))
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Database tidak terhubung"})
		return
	}

	var req struct {
		BBLeID         string `json:"bbl_eid" binding:"required"`
		BBLNoLoper     string `json:"bbl_noloper"`
		BBLPenerima    string `json:"bbl_penerima"`
		BBLTerimaYN    string `json:"bbl_terimayn"`
		BBLReasonID    int    `json:"bbl_reasonid"`
		BBLKeterangan  string `json:"bbl_keterangan"`
		BBLJamDiterima string `json:"bbl_jamditerima"`
		BBLMenitTerima string `json:"bbl_menitditerima"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Input tidak valid: " + err.Error()})
		return
	}

	userStr := fmt.Sprintf("%v", username)
	if userStr == "" || userStr == "<nil>" {
		userStr = "OPERASIONAL"
	}

	reasonIDStr := ""
	if req.BBLReasonID > 0 {
		reasonIDStr = strconv.Itoa(req.BBLReasonID)
	}

	err := database.Table("public.opr_t_ebbl").
		Where("TRIM(bbl_eid) = TRIM(?)", req.BBLeID).
		Updates(map[string]interface{}{
			"bbl_noloper":       strings.ToUpper(strings.TrimSpace(req.BBLNoLoper)),
			"bbl_penerima":      strings.ToUpper(strings.TrimSpace(req.BBLPenerima)),
			"bbl_reasonid":      reasonIDStr, // ✅ String / VARCHAR
			"bbl_keterangan":    strings.ToUpper(strings.TrimSpace(req.BBLKeterangan)),
			"bbl_jamditerima":   strings.TrimSpace(req.BBLJamDiterima),
			"bbl_menitditerima": strings.TrimSpace(req.BBLMenitTerima),
			"bbl_updateid":      userStr,
			"bbl_updatetime":    time.Now(),
		}).Error

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal mengupdate Hasil Loper: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": "Hasil Loper berhasil diperbarui!",
	})
}

// 📤 7. UPLOAD CSV HASIL LOPER SUPIR (SESUAI OPR_T_BBL_uploadCSV.asp)
// POST /operasional/hasil-loper/upload-csv
func UploadCSVHasilLoper(c *gin.Context) {
	ptID, _ := c.Get("pt_id")
	username, _ := c.Get("username")
	database, ok := db.ResolveDB(fmt.Sprintf("%v", ptID))
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Database tidak terhubung"})
		return
	}

	fileHeader, err := c.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "File CSV wajib dipilih"})
		return
	}

	file, err := fileHeader.Open()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal membuka file CSV"})
		return
	}
	defer file.Close()

	buf := make([]byte, 1024)
	n, _ := file.Read(buf)
	file.Seek(0, io.SeekStart)

	reader := csv.NewReader(file)
	if strings.Count(string(buf[:n]), ";") > strings.Count(string(buf[:n]), ",") {
		reader.Comma = ';'
	} else {
		reader.Comma = ','
	}
	reader.LazyQuotes = true

	userStr := fmt.Sprintf("%v", username)
	if userStr == "" || userStr == "<nil>" {
		userStr = "UPLOAD-CSV"
	}

	now := time.Now()
	successCount := 0
	rowIdx := 0

	// Format CSV: NO_LOPER, NO_BTT, STATUS(Y/N), PENERIMA, REASON_ID, KETERANGAN
	for {
		record, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil || len(record) < 3 {
			continue
		}
		rowIdx++
		if rowIdx == 1 && strings.Contains(strings.ToUpper(record[1]), "BTT") {
			continue // Lewati header
		}

		noLoper := strings.ToUpper(strings.TrimSpace(record[0]))
		noBTT := strings.ToUpper(strings.TrimSpace(record[1]))
		statusYN := strings.ToUpper(strings.TrimSpace(record[2]))
		if noBTT == "" {
			continue
		}
		if statusYN != "N" {
			statusYN = "Y"
		}

		penerima := ""
		if len(record) > 3 {
			penerima = strings.ToUpper(strings.TrimSpace(record[3]))
		}
		reasonIDStr := ""
		if len(record) > 4 {
			reasonIDStr = regexp.MustCompile(`\D`).ReplaceAllString(record[4], "")
		}
		ket := ""
		if len(record) > 5 {
			ket = strings.ToUpper(strings.TrimSpace(record[5]))
		}

		bblID := fmt.Sprintf("BBL001%s%04d", now.Format("200601"), (int(now.Unix())+rowIdx)%10000)
		errIns := database.Table("public.opr_t_ebbl").Create(map[string]interface{}{
			"bbl_eid":           bblID,
			"bbl_agenid":        "001",
			"bbl_noloper":       noLoper,
			"bbl_bttid":         noBTT,
			"bbl_tanggal":       now,
			"bbl_terimayn":      statusYN,
			"bbl_penerima":      penerima,
			"bbl_jamditerima":   now.Format("15"),
			"bbl_menitditerima": now.Format("04"),
			"bbl_reasonid":      reasonIDStr,
			"bbl_keterangan":    ket,
			"bbl_aktifyn":       "Y",
			"bbl_updateid":      userStr,
			"bbl_updatetime":    now,
		}).Error

		if errIns == nil {
			successCount++
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": fmt.Sprintf("Berhasil mengimpor %d baris data hasil loper dari CSV!", successCount),
	})
}

// 🗑️ 8. DELETE / NON-AKTIFKAN HASIL LOPER (SOFT DELETE bbl_aktifyn = 'N')
func DeleteHasilLoper(c *gin.Context) {
	ptID, _ := c.Get("pt_id")
	database, ok := db.ResolveDB(fmt.Sprintf("%v", ptID))
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Database tidak terhubung"})
		return
	}

	bblEid := strings.TrimSpace(c.Query("bbl_eid"))
	if bblEid == "" {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Parameter bbl_eid wajib diisi"})
		return
	}

	if err := database.Table("public.opr_t_ebbl").
		Where("TRIM(bbl_eid) = TRIM(?)", bblEid).
		Updates(map[string]interface{}{
			"bbl_aktifyn":    "N",
			"bbl_updatetime": time.Now(),
		}).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal menghapus Hasil Loper: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": "Hasil Loper berhasil dinonaktifkan!",
	})
}
