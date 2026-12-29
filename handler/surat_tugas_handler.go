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
	"gorm.io/gorm"
)

// 🔍 1. GET LIST SURAT TUGAS / SURAT JALAN
func GetSuratTugasList(c *gin.Context) {
	ptID, _ := c.Get("pt_id")
	database, ok := db.ResolveDB(fmt.Sprintf("%v", ptID))
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Database tidak terhubung"})
		return
	}

	tgla := strings.TrimSpace(c.Query("tgla"))
	tgle := strings.TrimSpace(c.Query("tgle"))
	cabang := strings.TrimSpace(c.Query("cabang"))
	noSt := strings.TrimSpace(c.Query("no_st"))
	noMobil := strings.TrimSpace(c.Query("no_mobil"))
	nipSopir := strings.TrimSpace(c.Query("nip_sopir"))
	sopirNama := strings.TrimSpace(c.Query("sopir_nama"))
	tugasID := strings.TrimSpace(c.Query("tugas_id"))
	trayekID := strings.TrimSpace(c.Query("trayek_id"))
	chkTgl := strings.TrimSpace(c.Query("chktgl"))

	filterClause := ""

	// Filter Cabang dinamis (mendukung format '1' maupun '001' dari glb_m_agen tanpa hardcode)
	if cabang != "" && strings.ToUpper(cabang) != "ALL" {
		cabangNoZero := strings.TrimLeft(cabang, "0")
		if cabangNoZero == "" {
			cabangNoZero = "0"
		}
		filterClause += fmt.Sprintf(` AND (
			LTRIM(TRIM(COALESCE(s.sjh_startagenid::varchar, '')), '0') = '%s'
			OR LTRIM(LEFT(TRIM(s.sjh_id), 3), '0') = '%s'
		) `, cabangNoZero, cabangNoZero)
	}

	// Jika mencari spesifik No. ST / No. Mobil / NIP Sopir, bypass filter tanggal agar jadwal berangkat besok tetap tampil
	if noSt == "" && noMobil == "" && nipSopir == "" && (chkTgl == "true" || chkTgl == "on") && tgla != "" && tgle != "" {
		filterClause += fmt.Sprintf(` AND CAST(s.sjh_tanggal AS DATE) BETWEEN '%s' AND '%s' `, tgla, tgle)
	}

	if noSt != "" {
		filterClause += fmt.Sprintf(` AND UPPER(TRIM(s.sjh_id)) LIKE UPPER('%%%s%%') `, noSt)
	}

	if noMobil != "" {
		filterClause += fmt.Sprintf(` AND UPPER(REPLACE(TRIM(s.sjh_kendid), ' ', '')) LIKE UPPER('%%%s%%') `, strings.ReplaceAll(noMobil, " ", ""))
	}

	if nipSopir != "" {
		filterClause += fmt.Sprintf(` AND (UPPER(TRIM(s.sjh_sopir1_nip)) LIKE UPPER('%%%s%%') OR UPPER(TRIM(s.sjh_sopir2_nip)) LIKE UPPER('%%%s%%')) `, nipSopir, nipSopir)
	}

	if sopirNama != "" {
		filterClause += fmt.Sprintf(` AND (UPPER(sp1.kry_nama) LIKE UPPER('%%%s%%') OR UPPER(sp2.kry_nama) LIKE UPPER('%%%s%%') OR UPPER(s.sjh_sopir1_nip) LIKE UPPER('%%%s%%')) `, sopirNama, sopirNama, sopirNama)
	}

	if tugasID != "" {
		filterClause += fmt.Sprintf(` AND TRIM(COALESCE(s.sjh_assid::varchar, '')) = '%s' `, tugasID)
	}

	if trayekID != "" {
		filterClause += fmt.Sprintf(` AND TRIM(COALESCE(s.sjh_trayekid::varchar, '')) = '%s' `, trayekID)
	}

	queryStr := fmt.Sprintf(`
		SELECT 
			COALESCE(s.sjh_id, '-') AS sjh_id,
			TO_CHAR(s.sjh_tanggal, 'YYYY-MM-DD HH24:MI:SS') AS sjh_tanggal,
			TO_CHAR(s.sjh_tanggalkembali, 'YYYY-MM-DD HH24:MI:SS') AS sjh_tanggalkembali,
			COALESCE(s.sjh_kendid, '-') AS sjh_kendid,
			COALESCE(s.sjh_sopir1_nip, '-') AS sjh_sopir1_nip,
			COALESCE(s.sjh_sopir2_nip, '-') AS sjh_sopir2_nip,
			COALESCE(sp1.kry_nama, s.sjh_sopir1_nip, '-') AS nmsopir1,
			COALESCE(sp2.kry_nama, s.sjh_sopir2_nip, '-') AS nmsopir2,
			COALESCE(s.sjh_assid, '-') AS sjh_assid,
			COALESCE(a.ass_nama, s.sjh_assid, '-') AS ass_nama,
			COALESCE(cStart.agen_nama, s.sjh_startagenid, '-') AS cbgmulai,
			COALESCE(cEnd.agen_nama, s.sjh_endagenid, '-') AS cbgselesai,
			COALESCE(s.sjh_keterangan, '-') AS sjh_keterangan,
			COALESCE(s.sjh_completeyn, 'N') AS sjh_completeyn,
			COALESCE(s.sjh_approve, '') AS sjh_approve,
			COALESCE(s.sjh_aktifyn, 'Y') AS sjh_aktifyn,
			COALESCE(r.sjr_nominalum, r.sjr_nominal, 0) AS nominal_um
		FROM public.opr_t_esuratjalan s
		LEFT OUTER JOIN public.hrd_m_karyawan sp1 ON CAST(s.sjh_sopir1_nip AS VARCHAR) = CAST(sp1.kry_nip AS VARCHAR)
		LEFT OUTER JOIN public.hrd_m_karyawan sp2 ON CAST(s.sjh_sopir2_nip AS VARCHAR) = CAST(sp2.kry_nip AS VARCHAR)
		LEFT OUTER JOIN public.glb_m_agen cStart ON CAST(s.sjh_startagenid AS VARCHAR) = CAST(cStart.agen_id AS VARCHAR)
		LEFT OUTER JOIN public.glb_m_agen cEnd ON CAST(s.sjh_endagenid AS VARCHAR) = CAST(cEnd.agen_id AS VARCHAR)
		LEFT OUTER JOIN public.opr_m_assignment a ON CAST(s.sjh_assid AS VARCHAR) = CAST(a.ass_id AS VARCHAR)
		LEFT OUTER JOIN public.opr_t_esuratjalanrealisasi r ON s.sjh_id = r.sjr_sjhid
		WHERE 1=1 %s
		ORDER BY s.sjh_tanggal DESC, s.sjh_id DESC
	`, filterClause)

	type RawResult struct {
		SJHID             string  `gorm:"column:sjh_id" json:"sjh_id"`
		SJHTanggal        string  `gorm:"column:sjh_tanggal" json:"sjh_tanggal"`
		SJHTanggalKembali string  `gorm:"column:sjh_tanggalkembali" json:"sjh_tanggalkembali"`
		SJHKendID         string  `gorm:"column:sjh_kendid" json:"sjh_kendid"`
		SJHSopir1Nip      string  `gorm:"column:sjh_sopir1_nip" json:"sjh_sopir1_nip"`
		SJHSopir2Nip      string  `gorm:"column:sjh_sopir2_nip" json:"sjh_sopir2_nip"`
		NmSopir1          string  `gorm:"column:nmsopir1" json:"nmsopir1"`
		NmSopir2          string  `gorm:"column:nmsopir2" json:"nmsopir2"`
		SJHAssID          string  `gorm:"column:sjh_assid" json:"sjh_assid"`
		AssNama           string  `gorm:"column:ass_nama" json:"ass_nama"`
		CbgMulai          string  `gorm:"column:cbgmulai" json:"cbgmulai"`
		CbgSelesai        string  `gorm:"column:cbgselesai" json:"cbgselesai"`
		SJHKeterangan     string  `gorm:"column:sjh_keterangan" json:"sjh_keterangan"`
		SJHCompleteYN     string  `gorm:"column:sjh_completeyn" json:"sjh_completeyn"`
		SJHApprove        string  `gorm:"column:sjh_approve" json:"sjh_approve"`
		SJHAktifYN        string  `gorm:"column:sjh_aktifyn" json:"sjh_aktifyn"`
		NominalUM         float64 `gorm:"column:nominal_um" json:"nominal_um"`
	}

	var rawList []RawResult
	if err := database.Raw(queryStr).Scan(&rawList).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal query Surat Tugas: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status": "success",
		"data":   rawList,
		"count":  len(rawList),
	})
}

// 💾 2. CREATE SURAT TUGAS / SURAT JALAN
// 💾 2. CREATE SURAT TUGAS / SURAT JALAN
func CreateSuratTugas(c *gin.Context) {
	ptID, _ := c.Get("pt_id")
	username, _ := c.Get("username")
	database, ok := db.ResolveDB(fmt.Sprintf("%v", ptID))
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Database tidak terhubung"})
		return
	}

	var req models.SuratTugasReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Input data tidak valid: " + err.Error()})
		return
	}

	nowTime := time.Now()
	nowStr := nowTime.Format("2006-01-02 15:04:05")

	if req.SJHTanggal == "" {
		req.SJHTanggal = nowStr
	}

	// 🌟 AUTO-GENERATE NOMOR SURAT TUGAS JIKA KOSONG DARI FORM TAMBAH
	if strings.TrimSpace(req.SJHID) == "" {
		cabangCode := resolveCabangCode3(database, req.SJHStartAgenID)

		datePrefix := nowTime.Format("20060102") // YYYYMMDD
		prefix := fmt.Sprintf("%sJC%s", cabangCode, datePrefix)

		var maxUrut int
		database.Raw(`
			SELECT COALESCE(MAX(CAST(RIGHT(TRIM(sjh_id), 4) AS INTEGER)), 0)
			FROM public.opr_t_esuratjalan
			WHERE TRIM(sjh_id) LIKE ?
			  AND RIGHT(TRIM(sjh_id), 4) ~ '^[0-9]{4}$'
		`, prefix+"%").Scan(&maxUrut)

		req.SJHID = fmt.Sprintf("%s%04d", prefix, maxUrut+1)
	}

	insertHeader := `
        INSERT INTO public.opr_t_esuratjalan (
            sjh_id, sjh_tanggal, sjh_tanggalkembali, sjh_kendid, sjh_sopir1_nip, sjh_sopir2_nip,
            sjh_assid, sjh_trayekid, sjh_startagenid, sjh_endagenid, sjh_keterangan,
            sjh_completeyn, sjh_aktifyn, sjh_updateid, sjh_updatetime
        ) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'N', 'Y', ?, ?)
    `

	if err := database.Exec(
		insertHeader,
		req.SJHID, req.SJHTanggal, req.SJHTanggalKembali, req.SJHKendID, req.SJHSopir1Nip, req.SJHSopir2Nip,
		req.SJHAssID, req.SJHTrayekID, req.SJHStartAgenID, req.SJHEndAgenID, req.SJHKeterangan,
		fmt.Sprintf("%v", username), nowStr,
	).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal menyimpan header Surat Tugas: " + err.Error()})
		return
	}

	if req.NominalUM > 0 {
		insertUM := `
            INSERT INTO public.opr_t_esuratjalanrealisasi (sjr_sjhid, sjr_ket, sjr_nominal, sjr_nominalum)
            VALUES (?, 'UANG MUKA OPERASIONAL', ?, ?)
        `
		database.Exec(insertUM, req.SJHID, req.NominalUM, req.NominalUM)
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": fmt.Sprintf("Surat Tugas nomor %s berhasil direkam!", req.SJHID),
		"sjh_id":  req.SJHID,
	})
}

// ✏️ 3. UPDATE SURAT TUGAS
func UpdateSuratTugas(c *gin.Context) {
	ptID, _ := c.Get("pt_id")
	database, ok := db.ResolveDB(fmt.Sprintf("%v", ptID))
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Database tidak terhubung"})
		return
	}

	username := "SYSTEM"
	if u, exists := c.Get("username"); exists && fmt.Sprintf("%v", u) != "" && fmt.Sprintf("%v", u) != "<nil>" {
		username = fmt.Sprintf("%v", u)
	}

	var req models.SuratTugasReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Input tidak valid: " + err.Error()})
		return
	}

	if strings.TrimSpace(req.SJHID) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Nomor Surat Tugas (sjh_id) wajib diisi"})
		return
	}

	now := time.Now().Format("2006-01-02 15:04:05")

	updateHeader := `
		UPDATE public.opr_t_esuratjalan 
		SET sjh_kendid = ?, 
		    sjh_sopir1_nip = ?, 
		    sjh_sopir2_nip = ?, 
		    sjh_assid = ?, 
		    sjh_trayekid = ?, 
		    sjh_startagenid = ?, 
		    sjh_endagenid = ?, 
		    sjh_keterangan = ?, 
		    sjh_updateid = ?, 
		    sjh_updatetime = ?
		WHERE TRIM(sjh_id) = TRIM(?)
	`

	if err := database.Exec(
		updateHeader,
		req.SJHKendID, req.SJHSopir1Nip, req.SJHSopir2Nip, req.SJHAssID, req.SJHTrayekID,
		req.SJHStartAgenID, req.SJHEndAgenID, req.SJHKeterangan,
		username, now, req.SJHID,
	).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal memperbarui Surat Tugas: " + err.Error()})
		return
	}

	database.Exec(`DELETE FROM public.opr_t_esuratjalanrealisasi WHERE TRIM(sjr_sjhid) = TRIM(?)`, req.SJHID)
	if req.NominalUM > 0 {
		insertUM := `
			INSERT INTO public.opr_t_esuratjalanrealisasi (sjr_sjhid, sjr_ket, sjr_nominal, sjr_nominalum)
			VALUES (?, 'UANG MUKA OPERASIONAL', ?, ?)
		`
		database.Exec(insertUM, req.SJHID, req.NominalUM, req.NominalUM)
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": "Surat Tugas berhasil diperbarui!",
	})
}

// 🗑️ 4. DELETE SURAT TUGAS
func DeleteSuratTugas(c *gin.Context) {
	ptID, _ := c.Get("pt_id")
	database, ok := db.ResolveDB(fmt.Sprintf("%v", ptID))
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Database tidak terhubung"})
		return
	}

	stID := c.Query("sjh_id")
	if stID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Parameter sjh_id wajib diisi"})
		return
	}

	database.Exec(`DELETE FROM public.opr_t_esuratjalandetil WHERE sjd_sjhid = ?`, stID)
	database.Exec(`DELETE FROM public.opr_t_esuratjalanrealisasi WHERE sjr_sjhid = ?`, stID)
	if err := database.Exec(`DELETE FROM public.opr_t_esuratjalan WHERE sjh_id = ?`, stID).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal menghapus Surat Tugas: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": "Surat Tugas berhasil dihapus!",
	})
}

// 🔍 5. GET SEARCH UANG MUKA (TRAYEK + RINCIAN BIAYA)
// 🔍 5. GET SEARCH UANG MUKA (TRAYEK + RINCIAN BIAYA)
func GetUangMukaList(c *gin.Context) {
	ptID, _ := c.Get("pt_id")
	database, ok := db.ResolveDB(fmt.Sprintf("%v", ptID))
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Database tidak terhubung"})
		return
	}

	search := strings.TrimSpace(c.Query("q"))

	// 1. Ambil Header Trayek Uang Muka
	queryHeader := `
		SELECT 
			RTRIM(LTRIM(trh_id)) AS trh_id, 
			RTRIM(LTRIM(trh_name)) AS trh_name 
		FROM public.opr_m_trayekh th
		WHERE th.trh_aktifyn = 'Y' 
		AND EXISTS (
			SELECT 1 FROM public.opr_m_trayekbplk tb 
			WHERE TRIM(tb.tri_hid) = TRIM(th.trh_id) 
				AND tb.tri_umyn = 'Y'
				AND COALESCE(tb.tri_nominal, 0) > 0
		)
		AND (UPPER(th.trh_id) LIKE UPPER(?) OR UPPER(th.trh_name) LIKE UPPER(?))
		ORDER BY th.trh_name ASC
		LIMIT 25
	`

	type UMRincian struct {
		NamaBiaya string  `json:"nama_biaya"`
		Nominal   float64 `json:"nominal"`
	}

	type UMHeader struct {
		KodeUangMuka string      `json:"kode_uang_muka"`
		Nama         string      `json:"nama"`
		Total        float64     `json:"total"`
		Details      []UMRincian `json:"details"`
	}

	type HeaderRow struct {
		TRHID   string `gorm:"column:trh_id" json:"trh_id"`
		TRHName string `gorm:"column:trh_name" json:"trh_name"`
	}

	var headers []HeaderRow
	likeParam := "%" + search + "%"
	if err := database.Raw(queryHeader, likeParam, likeParam).Scan(&headers).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal query uang muka: " + err.Error()})
		return
	}

	// 2. Query Detail Rincian Biaya per Trayek (Langsung ambil dari opr_m_trayekbplk tanpa join tabel lain)
	queryDetail := `
		SELECT 
			COALESCE(bu.bplku_nama, b.bplk_nama, 
				CASE 
					WHEN RIGHT(RTRIM(LTRIM(tb.tri_bplksubid)), 3) = '137' THEN 'BBM LK'
					WHEN RIGHT(RTRIM(LTRIM(tb.tri_bplksubid)), 3) = '138' THEN 'Biaya Operasional BPLK'
					WHEN RIGHT(RTRIM(LTRIM(tb.tri_bplksubid)), 3) = '140' THEN 'Biaya Tol LK'
					WHEN RIGHT(RTRIM(LTRIM(tb.tri_bplksubid)), 3) = '141' THEN 'Biaya Retribusi LK'
					WHEN RIGHT(RTRIM(LTRIM(tb.tri_bplksubid)), 3) = '142' THEN 'Biaya Penyebrangan LK'
					WHEN RIGHT(RTRIM(LTRIM(tb.tri_bplksubid)), 3) = '144' THEN 'Biaya Bongkar Muat / Parkir'
					ELSE 'BIAYA OPERASIONAL'
				END
			) AS nama_biaya,
			COALESCE(tb.tri_nominal, 0) AS nominal
		FROM public.opr_m_trayekbplk tb
		LEFT JOIN public.opr_m_bplk_urut bu ON RTRIM(LTRIM(bu.bplku_id)) = RTRIM(LTRIM(tb.tri_bplksubid))
		LEFT JOIN public.opr_m_bplk b ON RTRIM(LTRIM(b.bplk_id)) = RTRIM(LTRIM(tb.tri_bplksubid))
		WHERE RTRIM(LTRIM(tb.tri_hid)) = RTRIM(LTRIM(?)) 
		  AND tb.tri_umyn = 'Y'
		ORDER BY tb.tri_bplksubid ASC
	`

	type DetailRow struct {
		NamaBiaya string  `gorm:"column:nama_biaya"`
		Nominal   float64 `gorm:"column:nominal"`
	}

	var result []UMHeader
	for _, h := range headers {
		if h.TRHID == "" {
			continue
		}

		var details []DetailRow
		database.Raw(queryDetail, h.TRHID).Scan(&details)

		var total float64
		var detailList []UMRincian
		for _, d := range details {
			total += d.Nominal
			detailList = append(detailList, UMRincian{
				NamaBiaya: d.NamaBiaya,
				Nominal:   d.Nominal,
			})
		}

		result = append(result, UMHeader{
			KodeUangMuka: h.TRHID,
			Nama:         h.TRHName,
			Total:        total,
			Details:      detailList,
		})
	}

	c.JSON(http.StatusOK, gin.H{
		"status": "success",
		"data":   result,
	})
}

// 🖨️ 6. GET DETAIL SURAT TUGAS UNTUK CETAK (PRINT)
func GetSuratTugasDetailPrint(c *gin.Context) {
	ptID, _ := c.Get("pt_id")
	database, ok := db.ResolveDB(fmt.Sprintf("%v", ptID))
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Database tidak terhubung"})
		return
	}

	sjhID := strings.TrimSpace(c.Query("sjh_id"))
	if sjhID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Parameter sjh_id wajib disertakan"})
		return
	}

	// 1. Ambil Header Surat Tugas
	queryHeader := `
		SELECT 
			s.sjh_id,
			TO_CHAR(s.sjh_tanggal, 'DD/MM/YYYY HH24:MI:SS') AS sjh_tanggal,
			TO_CHAR(s.sjh_tanggalkembali, 'DD/MM/YYYY HH24:MI:SS') AS sjh_tanggalkembali,
			COALESCE(s.sjh_kendid, '-') AS sjh_kendid,
			COALESCE(s.sjh_sopir1_nip, '-') AS sjh_sopir1_nip,
			COALESCE(s.sjh_sopir2_nip, '-') AS sjh_sopir2_nip,
			COALESCE(sp1.kry_nama, '-') AS nmsopir1,
			COALESCE(sp2.kry_nama, '-') AS nmsopir2,
			COALESCE(a.ass_nama, '-') AS ass_nama,
			COALESCE(NULLIF(TRIM(s.sjh_keterangan), ''), a.ass_nama, '-') AS sjh_keterangan,
			COALESCE(s.sjh_trayekid, '') AS sjh_trayekid,
			COALESCE(trh.trh_name, '') AS nama_trayek,
			COALESCE(cStart.agen_nama, 'BEKASI KOTA') AS cbgmulai,
			TO_CHAR(CURRENT_DATE, 'DD TMMonth YYYY') AS tgl_cetak
		FROM public.opr_t_esuratjalan s
		LEFT JOIN public.hrd_m_karyawan sp1 ON CAST(s.sjh_sopir1_nip AS VARCHAR) = CAST(sp1.kry_nip AS VARCHAR)
		LEFT JOIN public.hrd_m_karyawan sp2 ON CAST(s.sjh_sopir2_nip AS VARCHAR) = CAST(sp2.kry_nip AS VARCHAR)
		LEFT JOIN public.glb_m_agen cStart ON CAST(s.sjh_startagenid AS VARCHAR) = CAST(cStart.agen_id AS VARCHAR)
		LEFT JOIN public.opr_m_assignment a ON CAST(s.sjh_assid AS VARCHAR) = CAST(a.ass_id AS VARCHAR)
		LEFT JOIN public.opr_m_trayekh trh ON CAST(s.sjh_trayekid AS VARCHAR) = CAST(trh.trh_id AS VARCHAR)
		WHERE s.sjh_id = ?
		LIMIT 1
	`

	var headerData map[string]interface{}
	if err := database.Raw(queryHeader, sjhID).Scan(&headerData).Error; err != nil || len(headerData) == 0 {
		c.JSON(http.StatusNotFound, gin.H{"status": "error", "message": "Data cetak tidak ditemukan"})
		return
	}

	// 2. Ambil Rincian Biaya BPLK jika sjh_trayekid ada
	trayekID := fmt.Sprintf("%v", headerData["sjh_trayekid"])
	type BiayaItem struct {
		Kode      string  `json:"kode"`
		NamaBiaya string  `json:"nama_biaya"`
		Nominal   float64 `json:"nominal"`
	}

	var rincianBiaya []BiayaItem
	var totalBPLK float64 = 0

	if trayekID != "" && trayekID != "<nil>" {
		queryBiaya := `
			SELECT 
				COALESCE(tb.tri_bplksubid, '') AS kode,
				COALESCE(bu.bplku_nama, b.bplk_nama, i.item_name, 'BIAYA OPERASIONAL') AS nama_biaya,
				COALESCE(tb.tri_nominal, 0) AS nominal
			FROM public.opr_m_trayekbplk tb
			LEFT JOIN public.opr_m_bplk_urut bu ON TRIM(bu.bplku_id) = TRIM(tb.tri_bplksubid)
			LEFT JOIN public.opr_m_bplk b ON TRIM(b.bplk_id) = TRIM(tb.tri_bplksubid)
			LEFT JOIN public.gl_m_item i ON TRIM(i.item_id) = TRIM(tb.tri_bplksubid)
			WHERE TRIM(tb.tri_hid) = TRIM(?)
			AND tb.tri_umyn = 'Y'
			ORDER BY tb.tri_bplksubid ASC
		`
		database.Raw(queryBiaya, trayekID).Scan(&rincianBiaya)

		for _, b := range rincianBiaya {
			totalBPLK += b.Nominal
		}
	}

	// Masukkan rincian dan total ke response
	headerData["rincian_biaya"] = rincianBiaya
	headerData["total_bplk"] = totalBPLK

	c.JSON(http.StatusOK, gin.H{"status": "success", "data": headerData})
}

func GetAgenList(c *gin.Context) {
	ptID, _ := c.Get("pt_id")
	database, ok := db.ResolveDB(fmt.Sprintf("%v", ptID))
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Database tidak terhubung"})
		return
	}
	query := `
        SELECT DISTINCT ON (UPPER(RTRIM(LTRIM(agen_nama))))
            RTRIM(LTRIM(agen_id)) AS agen_id, 
            RTRIM(LTRIM(agen_nama)) AS agen_nama 
        FROM public.glb_m_agen 
        WHERE agen_aktifyn = 'Y' 
          AND UPPER(agen_nama) NOT LIKE '%XXX%'
        ORDER BY 
            UPPER(RTRIM(LTRIM(agen_nama))) ASC,
            LENGTH(RTRIM(LTRIM(agen_id))) ASC,
            RTRIM(LTRIM(agen_id)) ASC
    `

	type AgenRow struct {
		AgenID   string `gorm:"column:agen_id" json:"agen_id"`
		AgenNama string `gorm:"column:agen_nama" json:"agen_nama"`
	}

	var list []AgenRow
	if err := database.Raw(query).Scan(&list).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status": "success",
		"data":   list,
	})
}

func FormatNoSuratTugasResmi(database *gorm.DB, rawNo string, agenID string, tgl time.Time) string {
	raw := strings.TrimSpace(rawNo)

	// 1. Ambil kode cabang 3 digit murni dari database
	cleanAgen := resolveCabangCode3(database, agenID)

	// 2. Ambil 4 digit urut terakhir
	digits := regexp.MustCompile(`\D`).ReplaceAllString(raw, "")
	urut := "0001"
	if len(digits) >= 4 {
		urut = digits[len(digits)-4:]
	}

	if tgl.IsZero() {
		tgl = time.Now()
	}

	return fmt.Sprintf("%sJC%s%s%s", cleanAgen, tgl.Format("2006"), tgl.Format("01"), urut)
}

func GetPublicSuratTugasDetailHandler(c *gin.Context) {
	ptID, exists := c.Get("pt_id")
	if !exists || fmt.Sprintf("%v", ptID) == "" {
		ptID = c.Query("pt_id")
		if ptID == "" {
			ptID = "C"
		}
	}

	database, ok := db.ResolveDB(fmt.Sprintf("%v", ptID))
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Database tidak terhubung"})
		return
	}

	noSuratTugas := strings.ToUpper(strings.TrimSpace(c.Query("no")))
	if noSuratTugas == "" {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Nomor surat tugas wajib diisi"})
		return
	}

	// Fallback aman jika QR memakai format 14 digit lama (tanpa tanggal DD) tetap mengunci prefix cabang + YYYYMM
	fallbackPattern := noSuratTugas
	if len(noSuratTugas) == 14 && strings.Contains(noSuratTugas, "JC") {
		fallbackPattern = noSuratTugas[:11] + "__" + noSuratTugas[11:]
	}

	query := `
		SELECT 
			s.sjh_id AS raw_sjh_id,
			s.sjh_tanggal,
			TO_CHAR(s.sjh_tanggal, 'YYYY-MM-DD HH24:MI:SS') AS tgl_berangkat,
			TO_CHAR(s.sjh_tanggalkembali, 'YYYY-MM-DD HH24:MI:SS') AS tgl_kedatangan,
			COALESCE(s.sjh_kendid, '-') AS no_kendaraan,
			COALESCE(sp1.kry_nama, s.sjh_sopir1_nip, '-') AS pengemudi,
			COALESCE(sp1.kry_nip, '-') AS nip_pengemudi,
			COALESCE(sp2.kry_nama, s.sjh_sopir2_nip, '-') AS pengemudi_2,
			COALESCE(a.ass_nama, 'LOPER') AS tugas,
			COALESCE(trh.trh_name, cEnd.agen_nama, '-') AS trayek_nama,
			COALESCE(cStart.agen_nama, '-') AS cbg_asal,
			COALESCE(s.sjh_startagenid, '') AS start_agen_id,
			COALESCE(cEnd.agen_nama, '-') AS cbg_tujuan,
			CASE 
				WHEN COALESCE(s.sjh_completeyn, 'N') = 'Y' OR s.sjh_approve = 'PROSES' THEN 'PROSES'
				ELSE 'DRAFT'
			END AS status,
			COALESCE(s.sjh_keterangan, '-') AS keterangan,
			COALESCE(r.sjr_nominalum, r.sjr_nominal, 0) AS nominal_um
		FROM public.opr_t_esuratjalan s
		LEFT JOIN public.hrd_m_karyawan sp1 ON CAST(s.sjh_sopir1_nip AS VARCHAR) = CAST(sp1.kry_nip AS VARCHAR)
		LEFT JOIN public.hrd_m_karyawan sp2 ON CAST(s.sjh_sopir2_nip AS VARCHAR) = CAST(sp2.kry_nip AS VARCHAR)
		LEFT JOIN public.glb_m_agen cStart ON LTRIM(TRIM(s.sjh_startagenid::varchar), '0') = LTRIM(TRIM(cStart.agen_id::varchar), '0')
		LEFT JOIN public.glb_m_agen cEnd ON LTRIM(TRIM(s.sjh_endagenid::varchar), '0') = LTRIM(TRIM(cEnd.agen_id::varchar), '0')
		LEFT JOIN public.opr_m_assignment a ON CAST(s.sjh_assid AS VARCHAR) = CAST(a.ass_id AS VARCHAR)
		LEFT JOIN public.opr_m_trayekh trh ON CAST(s.sjh_trayekid AS VARCHAR) = CAST(trh.trh_id AS VARCHAR)
		LEFT JOIN public.opr_t_esuratjalanrealisasi r ON s.sjh_id = r.sjr_sjhid
		WHERE UPPER(TRIM(s.sjh_id)) = ?
		   OR UPPER(TRIM(s.sjh_id)) LIKE ?
		ORDER BY 
			CASE WHEN UPPER(TRIM(s.sjh_id)) = ? THEN 0 ELSE 1 END ASC,
			s.sjh_tanggal DESC
		LIMIT 1
	`

	var detail struct {
		RawSJHID     string    `gorm:"column:raw_sjh_id"`
		SJHTanggal   time.Time `gorm:"column:sjh_tanggal"`
		TglBerangkat string    `gorm:"column:tgl_berangkat"`
		TglKembali   string    `gorm:"column:tgl_kedatangan"`
		NoKendaraan  string    `gorm:"column:no_kendaraan"`
		Pengemudi    string    `gorm:"column:pengemudi"`
		NipPengemudi string    `gorm:"column:nip_pengemudi"`
		Pengemudi2   string    `gorm:"column:pengemudi_2"`
		Tugas        string    `gorm:"column:tugas"`
		TrayekNama   string    `gorm:"column:trayek_nama"`
		CbgAsal      string    `gorm:"column:cbg_asal"`
		StartAgenID  string    `gorm:"column:start_agen_id"`
		CbgTujuan    string    `gorm:"column:cbg_tujuan"`
		Status       string    `gorm:"column:status"`
		Keterangan   string    `gorm:"column:keterangan"`
		NominalUM    float64   `gorm:"column:nominal_um"`
	}

	err := database.Raw(query, noSuratTugas, fallbackPattern, noSuratTugas).Scan(&detail).Error
	if err != nil || detail.RawSJHID == "" {
		c.JSON(http.StatusNotFound, gin.H{"status": "error", "message": "Surat tugas tidak ditemukan"})
		return
	}

	// 🌟 Ubah nomor menjadi standar resmi: 001JC2026119422
	officialNo := strings.TrimSpace(detail.RawSJHID)

	//start

	// Pastikan kolom loadh_sjhid tersedia & sinkron dengan sjh_loadhid lama
	database.Exec(`ALTER TABLE public.opr_t_loadingh ADD COLUMN IF NOT EXISTS loadh_sjhid VARCHAR(50)`)
	database.Exec(`
		UPDATE public.opr_t_loadingh lh
		SET loadh_sjhid = s.sjh_id
		FROM public.opr_t_esuratjalan s
		WHERE TRIM(lh.loadh_id) = TRIM(s.sjh_loadhid)
		  AND TRIM(s.sjh_id) = TRIM(?)
		  AND COALESCE(TRIM(lh.loadh_sjhid), '') = ''
	`, detail.RawSJHID)

	// Ambil daftar semua sesi loading milik Surat Tugas ini
	type LoadingSession struct {
		LoadingID string `gorm:"column:loadh_id" json:"loading_id"`
		Tanggal   string `gorm:"column:tanggal" json:"tanggal"`
		TotalKoli int    `gorm:"column:total_koli" json:"total_koli"`
		TotalBTT  int    `gorm:"column:total_btt" json:"total_btt"`
		ApproveYN string `gorm:"column:loadh_approveyn" json:"approve_yn"`
	}
	var loadingList []LoadingSession
	database.Raw(`
		SELECT 
			TRIM(lh.loadh_id) AS loadh_id,
			TO_CHAR(lh.loadh_tanggal, 'DD/MM/YYYY HH24:MI') AS tanggal,
			COUNT(ld.loadd_id)::int AS total_koli,
			COUNT(DISTINCT SPLIT_PART(TRIM(ld.loadd_bttkoliid), '-', 1))::int AS total_btt,
			COALESCE(lh.loadh_approveyn, 'N') AS loadh_approveyn
		FROM public.opr_t_loadingh lh
		LEFT JOIN public.opr_t_loadingd ld ON TRIM(ld.loadd_loadhid) = TRIM(lh.loadh_id)
		WHERE TRIM(lh.loadh_sjhid) = TRIM(?)
		GROUP BY lh.loadh_id, lh.loadh_tanggal, lh.loadh_approveyn
		ORDER BY lh.loadh_tanggal DESC, lh.loadh_id DESC
	`, detail.RawSJHID).Scan(&loadingList)

	// Filter BTT berdasarkan loading_id yang dipilih (jika parameter loading_id dikirim)
	selectedLoadingID := strings.TrimSpace(c.Query("loading_id"))
	loadingFilterSQL := `TRIM(lh.loadh_sjhid) = TRIM(?)`
	queryArgs := []interface{}{detail.RawSJHID}

	if selectedLoadingID != "" && selectedLoadingID != "ALL" {
		loadingFilterSQL += ` AND TRIM(lh.loadh_id) = TRIM(?)`
		queryArgs = append(queryArgs, selectedLoadingID)
	}

	queryBTT := fmt.Sprintf(`
	SELECT 
		TRIM(lh.loadh_id) AS loading_id,
		TRIM(e.bttt_id) AS nobtt,
		TRIM(COALESCE(a.agen_nama, e.bttt_tujuankota, '-')) AS tujuan,
		COALESCE(NULLIF(e.bttt_jmlunit, 0), 1) AS colly,
		COUNT(ld.loadd_id)::int AS discan,
		GREATEST(0, COALESCE(NULLIF(e.bttt_jmlunit, 0), 1) - COUNT(ld.loadd_id)::int) AS kurang,
		CASE 
			WHEN COUNT(ld.loadd_id) >= COALESCE(NULLIF(e.bttt_jmlunit, 0), 1) THEN 'SESUAI'
			ELSE 'KURANG'
		END AS keterangan
	FROM public.opr_t_loadingh lh
	INNER JOIN public.opr_t_loadingd ld ON TRIM(ld.loadd_loadhid) = TRIM(lh.loadh_id)
	INNER JOIN public.mkt_t_econote e ON TRIM(e.bttt_id) = SPLIT_PART(TRIM(ld.loadd_bttkoliid), '-', 1)
	                                  OR LEFT(TRIM(ld.loadd_bttkoliid), LENGTH(TRIM(e.bttt_id))) = TRIM(e.bttt_id)
	LEFT JOIN public.glb_m_agen a ON TRIM(a.agen_id::varchar) = TRIM(e.bttt_tujuanagenid::varchar)
	WHERE %s
	GROUP BY lh.loadh_id, e.bttt_id, a.agen_nama, e.bttt_tujuankota, e.bttt_jmlunit
	ORDER BY lh.loadh_id DESC, e.bttt_id ASC
	`, loadingFilterSQL)

	type BTTItem struct {
		LoadingID  string `gorm:"column:loading_id" json:"loading_id"`
		NoBTT      string `gorm:"column:nobtt" json:"no_btt"`
		Tujuan     string `gorm:"column:tujuan" json:"tujuan"`
		Colly      int    `gorm:"column:colly" json:"colly"`
		Discan     int    `gorm:"column:discan" json:"discan"`
		Kurang     int    `gorm:"column:kurang" json:"kurang"`
		Keterangan string `gorm:"column:keterangan" json:"keterangan"`
	}
	var listBTT []BTTItem
	database.Raw(queryBTT, queryArgs...).Scan(&listBTT)

	// end

	c.JSON(http.StatusOK, gin.H{
		"status": "success",
		"data": gin.H{
			"raw_sjh_id":     detail.RawSJHID,
			"no_surat_tugas": officialNo,
			"tgl_berangkat":  detail.TglBerangkat,
			"tgl_kedatangan": detail.TglKembali,
			"no_kendaraan":   detail.NoKendaraan,
			"pengemudi":      detail.Pengemudi,
			"nip_pengemudi":  detail.NipPengemudi,
			"pengemudi_2":    detail.Pengemudi2,
			"tugas":          detail.Tugas,
			"trayek_nama":    detail.TrayekNama,
			"cbg_asal":       detail.CbgAsal,
			"cbg_tujuan":     detail.CbgTujuan,
			"status":         detail.Status,
			"keterangan":     detail.Keterangan,
			"nominal_um":     detail.NominalUM,
			"loading_list":   loadingList,
			"btt_list":       listBTT,
			"total_btt":      len(listBTT),
		},
	})
}

func UpdateStatusProsesSuratTugasHandler(c *gin.Context) {
	ptID, exists := c.Get("pt_id")
	if !exists || fmt.Sprintf("%v", ptID) == "" {
		ptID = "C"
	}
	database, ok := db.ResolveDB(fmt.Sprintf("%v", ptID))
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Database tidak terhubung"})
		return
	}

	var req struct {
		NoSuratTugas string `json:"no_surat_tugas" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
		return
	}

	digits := regexp.MustCompile(`\D`).ReplaceAllString(req.NoSuratTugas, "")
	urut := ""
	if len(digits) >= 4 {
		urut = digits[len(digits)-4:]
	}

	userLogin, _ := c.Get("username")
	userNameStr := fmt.Sprintf("%v", userLogin)
	if userNameStr == "" || userNameStr == "<nil>" {
		userNameStr = "CHECKER"
	}

	nowStr := time.Now().Format("2006-01-02 15:04:05")

	err := database.Exec(`
        UPDATE public.opr_t_esuratjalan 
        SET sjh_completeyn = 'Y',
            sjh_approve = 'PROSES',
            sjh_updateid = ?,
            sjh_updatetime = ?
        WHERE sjh_id = ? OR sjh_id LIKE ?
    `, userNameStr, nowStr, req.NoSuratTugas, "%"+urut).Error

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal update status: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "success", "message": "Surat Tugas berhasil diproses!"})
}

// POST /operasional/surat-tugas/verify-scan
func VerifySuratTugasScan(c *gin.Context) {
	ptID, exists := c.Get("pt_id")
	if !exists || fmt.Sprintf("%v", ptID) == "" {
		ptID = "C"
	}
	database, _ := db.ResolveDB(fmt.Sprintf("%v", ptID))

	var req struct {
		NoSuratTugas string `json:"no_surat_tugas" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Nomor surat tugas wajib diisi"})
		return
	}

	cleanNo := strings.TrimSpace(req.NoSuratTugas)

	type SuratTugasDetail struct {
		NomorSuratTugas string `gorm:"column:nomor_surat_tugas" json:"nomor_surat_tugas"`
		Tugas           string `gorm:"column:tugas" json:"tugas"`
		NoPolisi        string `gorm:"column:no_polisi" json:"no_polisi"`
		NamaSupir       string `gorm:"column:nama_supir" json:"nama_supir"`
		StatusTugas     string `gorm:"column:status" json:"status_tugas"`
	}
	var data SuratTugasDetail

	// Sesuaikan nama tabel surat tugas Anda di database (misal: opr_t_surattugas)
	err := database.Raw(`
		SELECT 
			COALESCE(nosurattugas, ?) AS nomor_surat_tugas,
			COALESCE(jenistugas, 'LOPER') AS tugas,
			COALESCE(nokendaraan, '') AS no_polisi,
			COALESCE(namasupir, '') AS nama_supir,
			'VALID & TERDAFTAR' AS status
		FROM public.opr_t_surattugas
		WHERE UPPER(TRIM(nosurattugas)) = UPPER(TRIM(?))
		LIMIT 1
	`, cleanNo, cleanNo).Scan(&data).Error

	if err != nil || data.NoPolisi == "" {
		c.JSON(http.StatusNotFound, gin.H{
			"status":  "error",
			"message": fmt.Sprintf("Surat tugas %s tidak ditemukan dalam database!", cleanNo),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status": "success",
		"data":   data,
	})
}

func ExportMasterUangMukaCSVHandler(c *gin.Context) {
	database := getJurnalDB(c)
	if database == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Database tidak terhubung"})
		return
	}

	search := strings.TrimSpace(c.Query("q"))

	whereSQL := `WHERE EXISTS (
		SELECT 1 FROM public.opr_m_trayekbplk tb 
		WHERE TRIM(tb.tri_hid) = TRIM(th.trh_id) 
		  AND COALESCE(TRIM(tb.tri_bplkid), '') <> ''
	)`
	var args []interface{}
	if search != "" {
		whereSQL += " AND (th.trh_id ILIKE ? OR th.trh_name ILIKE ?)"
		args = append(args, "%"+search+"%", "%"+search+"%")
	}

	// Query rincian lengkap untuk di-export (Trayek Header + Komponen Biaya)
	query := fmt.Sprintf(`
		SELECT 
			TRIM(th.trh_id) AS kode_trayek,
			TRIM(th.trh_name) AS nama_trayek,
			COALESCE(TRIM(th.trh_jnskend::varchar), '') AS kode_kendaraan,
			COALESCE(TRIM(jk.jnskend_nama), '-') AS nama_kendaraan,
			COALESCE(TRIM(th.trh_aktifyn), 'Y') AS status_aktif,
			COALESCE(TRIM(tb.tri_bplksubid), '') AS kode_biaya,
			COALESCE(TRIM(bu.bplku_nama), 'BIAYA OPERASIONAL') AS nama_biaya,
			COALESCE(tb.tri_nominal, 0) AS nominal,
			COALESCE(TRIM(tb.tri_umyn), 'Y') AS uang_muka_yn
		FROM public.opr_m_trayekh th
		LEFT JOIN public.glb_m_jnskend jk ON TRIM(jk.jnskend_id::varchar) = TRIM(th.trh_jnskend::varchar)
		LEFT JOIN public.opr_m_trayekbplk tb ON TRIM(tb.tri_hid) = TRIM(th.trh_id)
		LEFT JOIN public.opr_m_bplk_urut bu ON TRIM(bu.bplku_id) = TRIM(tb.tri_bplksubid)
		%s
		ORDER BY th.trh_name ASC, tb.tri_bplksubid ASC
	`, whereSQL)

	type ExportRow struct {
		KodeTrayek    string  `gorm:"column:kode_trayek"`
		NamaTrayek    string  `gorm:"column:nama_trayek"`
		KodeKendaraan string  `gorm:"column:kode_kendaraan"`
		NamaKendaraan string  `gorm:"column:nama_kendaraan"`
		StatusAktif   string  `gorm:"column:status_aktif"`
		KodeBiaya     string  `gorm:"column:kode_biaya"`
		NamaBiaya     string  `gorm:"column:nama_biaya"`
		Nominal       float64 `gorm:"column:nominal"`
		UangMukaYN    string  `gorm:"column:uang_muka_yn"`
	}

	var rows []ExportRow
	if err := database.Raw(query, args...).Scan(&rows).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal export master: " + err.Error()})
		return
	}

	// Buat Header CSV Response
	fileName := fmt.Sprintf("Master_Uang_Muka_BPLK_%s.csv", time.Now().Format("20060102_150405"))
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", fileName))
	c.Header("Content-Type", "text/csv; charset=utf-8")

	writer := csv.NewWriter(c.Writer)
	defer writer.Flush()

	// Tulis Baris Header Kolom
	writer.Write([]string{
		"KODE_TRAYEK",
		"NAMA_TRAYEK",
		"KODE_KENDARAAN",
		"NAMA_KENDARAAN",
		"STATUS_AKTIF",
		"KODE_BIAYA",
		"NAMA_BIAYA",
		"NOMINAL",
		"UANG_MUKA_YN",
	})

	for _, r := range rows {
		writer.Write([]string{
			r.KodeTrayek,
			r.NamaTrayek,
			r.KodeKendaraan,
			r.NamaKendaraan,
			r.StatusAktif,
			r.KodeBiaya,
			r.NamaBiaya,
			fmt.Sprintf("%.0f", r.Nominal),
			r.UangMukaYN,
		})
	}
}

// =========================================================================
// 5. POST /api/master/uang-muka/import-csv (IMPORT & AUTO-UPSERT FILE CSV)
// =========================================================================
func ImportMasterUangMukaCSVHandler(c *gin.Context) {
	database := getJurnalDB(c)
	if database == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Database tidak terhubung"})
		return
	}

	fileHeader, err := c.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "File CSV wajib diunggah"})
		return
	}

	file, err := fileHeader.Open()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal membuka file: " + err.Error()})
		return
	}
	defer file.Close()

	// Deteksi Delimiter (koma atau titik koma)
	buf := make([]byte, 1024)
	n, _ := file.Read(buf)
	file.Seek(0, io.SeekStart)

	firstLine := string(buf[:n])
	reader := csv.NewReader(file)
	if strings.Count(firstLine, ";") > strings.Count(firstLine, ",") {
		reader.Comma = ';'
	} else {
		reader.Comma = ','
	}
	reader.LazyQuotes = true

	totalSuccessHeader := 0
	totalSuccessBiaya := 0
	userID := "IMPORT-CSV"

	tx := database.Begin()
	rowIndex := 0

	for {
		record, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			continue
		}
		rowIndex++
		if rowIndex == 1 {
			continue // Lewati Header baris 1
		}

		if len(record) < 3 {
			continue
		}

		kodeTrayek := strings.TrimSpace(record[0])
		namaTrayek := strings.TrimSpace(record[1])
		if kodeTrayek == "" || namaTrayek == "" {
			continue
		}

		kodeKendaraan := ""
		if len(record) > 2 {
			kodeKendaraan = strings.TrimSpace(record[2])
		}

		namaKendaraan := ""
		if len(record) > 3 {
			namaKendaraan = strings.TrimSpace(record[3])
		}

		// 🛡️ 1. PEMBERSIHAN NAMA KENDARAAN (jika ada angka menempel di depan, misal "1 Colt Diesel Double")
		if strings.HasPrefix(namaKendaraan, "1 ") {
			if kodeKendaraan == "" {
				kodeKendaraan = "001"
			}
			namaKendaraan = strings.TrimPrefix(namaKendaraan, "1 ")
		}

		// 🛡️ 2. JIKA KODE KENDARAAN KOSONG, CARI BERDASARKAN NAMA KENDARAAN DARI DATABASE
		if kodeKendaraan == "" && namaKendaraan != "" {
			var foundKendID string
			database.Raw(`
				SELECT TRIM(jnskend_id) 
				FROM public.glb_m_jnskend 
				WHERE UPPER(TRIM(jnskend_nama)) = UPPER(TRIM(?))
				   OR UPPER(TRIM(jnskend_nama)) LIKE UPPER(TRIM(?))
				LIMIT 1
			`, namaKendaraan, "%"+namaKendaraan+"%").Scan(&foundKendID)

			if foundKendID != "" {
				kodeKendaraan = foundKendID
			}
		}

		// 🛡️ 3. STANDARISASI FORMAT KODE KENDARAAN (misal "1" menjadi "001")
		if len(kodeKendaraan) > 0 && len(kodeKendaraan) < 3 {
			kodeKendaraan = fmt.Sprintf("%03s", kodeKendaraan)
		}

		statusAktif := "Y"
		if len(record) > 4 && strings.ToUpper(strings.TrimSpace(record[4])) == "N" {
			statusAktif = "N"
		}

		// 1. Upsert Header Trayek ke opr_m_trayekh
		upsertHeaderQuery := `
			INSERT INTO public.opr_m_trayekh (trh_id, trh_name, trh_jnskend, trh_aktifyn, trh_updateid, trh_updatetime)
			VALUES (?, ?, ?, ?, ?, CURRENT_TIMESTAMP)
			ON CONFLICT (trh_id) 
			DO UPDATE SET 
				trh_name = EXCLUDED.trh_name,
				trh_jnskend = CASE WHEN EXCLUDED.trh_jnskend <> '' THEN EXCLUDED.trh_jnskend ELSE opr_m_trayekh.trh_jnskend END,
				trh_aktifyn = EXCLUDED.trh_aktifyn,
				trh_updateid = EXCLUDED.trh_updateid,
				trh_updatetime = CURRENT_TIMESTAMP
		`
		if err := tx.Exec(upsertHeaderQuery, kodeTrayek, namaTrayek, kodeKendaraan, statusAktif, userID).Error; err != nil {
			tx.Rollback()
			c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": fmt.Sprintf("Baris %d: Gagal simpan trayek %s: %v", rowIndex, kodeTrayek, err)})
			return
		}
		totalSuccessHeader++

		// 2. Jika baris memiliki komponen biaya (Kolom 5 & 7)
		if len(record) >= 8 {
			kodeBiaya := strings.TrimSpace(record[5])

			// 🛡️ Proteksi Auto-Padding Leading Zero dari Excel (Standar Kode Biaya Dakota 12 Karakter)
			if len(kodeBiaya) > 0 && len(kodeBiaya) < 12 {
				// Ubah angka Excel seperti 8400000137 kembali utuh menjadi 084000000137
				kodeBiaya = fmt.Sprintf("%012s", kodeBiaya)
			}

			cleanNominal := strings.ReplaceAll(strings.ReplaceAll(strings.TrimSpace(record[7]), ".", ""), ",", ".")
			nominal, _ := strconv.ParseFloat(cleanNominal, 64)

			umYN := "Y"
			if len(record) > 8 && (strings.ToUpper(strings.TrimSpace(record[8])) == "N" || strings.ToUpper(strings.TrimSpace(record[8])) == "TIDAK") {
				umYN = "N"
			}

			if kodeBiaya != "" && nominal > 0 {
				upsertBiayaQuery := `
					INSERT INTO public.opr_m_trayekbplk (tri_hid, tri_bplkid, tri_bplksubid, tri_nominal, tri_umyn, tri_updateid, tri_updatetime)
					VALUES (?, '084000000029', ?, ?, ?, ?, CURRENT_TIMESTAMP)
					ON CONFLICT (tri_hid, tri_bplksubid)
					DO UPDATE SET 
						tri_nominal = EXCLUDED.tri_nominal,
						tri_umyn = EXCLUDED.tri_umyn,
						tri_updateid = EXCLUDED.tri_updateid,
						tri_updatetime = CURRENT_TIMESTAMP
				`
				if err := tx.Exec(upsertBiayaQuery, kodeTrayek, kodeBiaya, nominal, umYN, userID).Error; err != nil {
					tx.Rollback()
					c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": fmt.Sprintf("Baris %d: Gagal simpan biaya %s: %v", rowIndex, kodeBiaya, err)})
					return
				}
				totalSuccessBiaya++
			}
		}
	}

	tx.Commit()

	c.JSON(http.StatusOK, gin.H{
		"status":       "success",
		"message":      fmt.Sprintf("Import selesai! %d data trayek dan %d rincian biaya berhasil disimpan/diperbarui.", totalSuccessHeader, totalSuccessBiaya),
		"total_header": totalSuccessHeader,
		"total_biaya":  totalSuccessBiaya,
	})
}

// POST /api/master/uang-muka/update-header
func UpdateMasterUangMukaHeaderHandler(c *gin.Context) {
	database := getJurnalDB(c)
	if database == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Database tidak terhubung"})
		return
	}

	var req struct {
		TrhID      string `json:"trh_id" binding:"required"`
		TrhName    string `json:"trh_name" binding:"required"`
		TrhJnsKend string `json:"trh_jnskend" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Data tidak lengkap: " + err.Error()})
		return
	}

	trhID := strings.TrimSpace(req.TrhID)
	trhName := strings.TrimSpace(req.TrhName)

	// 🛡️ Bersihkan BOM / Karakter Kotor tersembunyi (∩╗┐ atau \ufeff)
	cleanKend := strings.TrimSpace(req.TrhJnsKend)
	cleanKend = strings.TrimPrefix(cleanKend, "\ufeff")
	cleanKend = strings.ReplaceAll(cleanKend, "∩╗┐", "")

	// Jika formatnya angka (misal "1"), jadikan 3 digit ("001")
	if len(cleanKend) > 0 && len(cleanKend) < 3 {
		cleanKend = fmt.Sprintf("%03s", cleanKend)
	}

	err := database.Exec(`
		UPDATE public.opr_m_trayekh 
		SET trh_name = ?, 
		    trh_jnskend = ?,
		    trh_updatetime = CURRENT_TIMESTAMP
		WHERE TRIM(trh_id) = TRIM(?)
	`, trhName, cleanKend, trhID).Error

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal update master trayek: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": fmt.Sprintf("Trayek %s berhasil diperbarui!", trhID),
	})
}

// =========================================================================
// 📦 1. BUAT SESI LOADING BARU PADA SURAT TUGAS (1 SURAT TUGAS = BANYAK LOADING)
// POST /operasional/surat-tugas/start-loading
// =========================================================================
func StartLoadingSuratTugasHandler(c *gin.Context) {
	ptID, exists := c.Get("pt_id")
	if !exists || fmt.Sprintf("%v", ptID) == "" {
		ptID = "C"
	}
	database, ok := db.ResolveDB(fmt.Sprintf("%v", ptID))
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Database tidak terhubung"})
		return
	}

	var req struct {
		NoSuratTugas string `json:"no_surat_tugas" binding:"required"`
		ForceNew     bool   `json:"force_new"` // true = selalu buat loading baru
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Nomor Surat Tugas wajib diisi"})
		return
	}

	userLogin, _ := c.Get("username")
	userNameStr := fmt.Sprintf("%v", userLogin)
	if userNameStr == "" || userNameStr == "<nil>" {
		userNameStr = "CHECKER"
	}

	digits := regexp.MustCompile(`\D`).ReplaceAllString(req.NoSuratTugas, "")
	urutST := ""
	if len(digits) >= 4 {
		urutST = digits[len(digits)-4:]
	}

	// Cari data Surat Tugas
	var sjhInfo struct {
		SjhID       string `gorm:"column:sjh_id"`
		SjhLoadhID  string `gorm:"column:sjh_loadhid"`
		SjhKendID   string `gorm:"column:sjh_kendid"`
		StartAgenID string `gorm:"column:sjh_startagenid"`
	}
	database.Raw(`
		SELECT sjh_id, COALESCE(sjh_loadhid, '') AS sjh_loadhid, COALESCE(sjh_kendid, '') AS sjh_kendid, COALESCE(sjh_startagenid, '001') AS sjh_startagenid
		FROM public.opr_t_esuratjalan
		WHERE TRIM(sjh_id) = TRIM(?) OR TRIM(sjh_id) LIKE ?
		ORDER BY sjh_tanggal DESC
		LIMIT 1
	`, req.NoSuratTugas, "%"+urutST).Scan(&sjhInfo)

	if sjhInfo.SjhID == "" {
		c.JSON(http.StatusNotFound, gin.H{"status": "error", "message": "Surat tugas tidak ditemukan"})
		return
	}

	now := time.Now()
	nowStr := now.Format("2006-01-02 15:04:05")

	ptCode := strings.ToUpper(strings.TrimSpace(fmt.Sprintf("%v", ptID)))
	if ptCode == "" || ptCode == "<NIL>" {
		ptCode = "C"
	}

	cabangCode := resolveCabangCode3(database, sjhInfo.StartAgenID)
	if cabangCode == "" || strings.ToUpper(cabangCode) == "PST" || strings.ToUpper(cabangCode) == "OTA" {
		cabangCode = "001"
	}
	if len(cabangCode) < 3 {
		cabangCode = fmt.Sprintf("%03s", cabangCode)
	} else if len(cabangCode) > 3 {
		cabangCode = cabangCode[:3]
	}

	// Generate Nomor Loading Baru (L + PT + Cabang + YYYYMM + 7 digit urut)
	prefix := fmt.Sprintf("L%s%s%s", ptCode, cabangCode, now.Format("200601"))
	var lastLoadID string
	database.Raw(`SELECT loadh_id FROM public.opr_t_loadingh WHERE loadh_id LIKE ? ORDER BY loadh_id DESC LIMIT 1`, prefix+"%").Scan(&lastLoadID)

	urut := 1
	if len(lastLoadID) >= len(prefix)+7 {
		fmt.Sscanf(lastLoadID[len(prefix):], "%d", &urut)
		urut++
	}
	newLoadingID := fmt.Sprintf("%s%07d", prefix, urut)

	// 1. Simpan header loading baru ke opr_t_loadingh (simpan no_surat_tugas di kolom keterangannya/relasi)
	// Pastikan kolom loadh_sjhid tersedia (auto-add jika belum ada di tabel opr_t_loadingh)
	database.Exec(`ALTER TABLE public.opr_t_loadingh ADD COLUMN IF NOT EXISTS loadh_sjhid VARCHAR(50)`)

	if err := database.Exec(`
		INSERT INTO public.opr_t_loadingh (loadh_id, loadh_sjhid, loadh_tanggal, loadh_agenid, loadh_kendid, loadh_approveyn, loadh_updateid, loadh_updatetime, created_at)
		VALUES (?, ?, ?, ?, ?, 'N', ?, ?, CURRENT_TIMESTAMP)
	`, newLoadingID, sjhInfo.SjhID, nowStr, cabangCode, sjhInfo.SjhKendID, userNameStr, nowStr).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal membuat header loading baru: " + err.Error()})
		return
	}

	// 2. Jika Surat Tugas sebelumnya sudah punya sjh_loadhid, migrasikan link-nya ke loadh_sjhid agar loading lama tetap terbaca
	if strings.TrimSpace(sjhInfo.SjhLoadhID) != "" {
		database.Exec(`
			UPDATE public.opr_t_loadingh
			SET loadh_sjhid = ?
			WHERE TRIM(loadh_id) = TRIM(?) AND COALESCE(TRIM(loadh_sjhid), '') = ''
		`, sjhInfo.SjhID, sjhInfo.SjhLoadhID)
	}

	// 3. Simpan loading terbaru sebagai active sjh_loadhid di opr_t_esuratjalan
	database.Exec(`
		UPDATE public.opr_t_esuratjalan
		SET sjh_loadhid = ?, sjh_updateid = ?, sjh_updatetime = ?
		WHERE TRIM(sjh_id) = TRIM(?)
	`, newLoadingID, userNameStr, nowStr, sjhInfo.SjhID)

	c.JSON(http.StatusOK, gin.H{
		"status":     "success",
		"loading_id": newLoadingID,
		"sjh_id":     sjhInfo.SjhID,
		"message":    fmt.Sprintf("Sesi Loading Baru (%s) berhasil dibuat!", newLoadingID),
	})
}

// =========================================================================
// 📷 2. SCAN QR / BARCODE KOLI BTT KE DALAM SURAT TUGAS
// POST /operasional/surat-tugas/scan-btt-koli
// =========================================================================
func ScanBTTKoliToSuratTugasHandler(c *gin.Context) {
	ptID, exists := c.Get("pt_id")
	if !exists || fmt.Sprintf("%v", ptID) == "" {
		ptID = "C"
	}
	database, ok := db.ResolveDB(fmt.Sprintf("%v", ptID))
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Database tidak terhubung"})
		return
	}

	var req struct {
		NoSuratTugas string `json:"no_surat_tugas" binding:"required"`
		LoadingID    string `json:"loading_id"` // Opsional: ID sesi loading spesifik yang sedang di-scan
		KodeScan     string `json:"kode_scan" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Kode barcode/QR tidak valid"})
		return
	}

	rawSJH := strings.TrimSpace(req.NoSuratTugas)
	kodeScan := strings.ToUpper(strings.TrimSpace(req.KodeScan))

	// Ekstrak Nomor BTT (mendukung format "BTT001-K01" maupun format 16/20 digit)
	noBTT := kodeScan
	if strings.Contains(kodeScan, "-") {
		noBTT = strings.Split(kodeScan, "-")[0]
	} else if len(kodeScan) == 20 {
		noBTT = kodeScan[:16]
	} else if len(kodeScan) == 16 && !regexp.MustCompile(`^\d{9}[A-Z]\d{6}$`).MatchString(kodeScan) {
		noBTT = kodeScan[:12]
	} else if len(kodeScan) > 16 {
		noBTT = kodeScan[:len(kodeScan)-4]
	}

	// 1. Validasi BTT di mkt_t_econote
	var bttInfo struct {
		BtttID  string `gorm:"column:bttt_id"`
		JmlUnit int    `gorm:"column:bttt_jmlunit"`
	}
	err := database.Table("public.mkt_t_econote").
		Select(`TRIM(bttt_id) AS bttt_id, COALESCE(NULLIF(bttt_jmlunit, 0), 1) AS bttt_jmlunit`).
		Where("TRIM(bttt_id) = ? AND COALESCE(bttt_aktifyn, 'Y') = 'Y'", noBTT).
		Take(&bttInfo).Error

	if err != nil || bttInfo.BtttID == "" {
		c.JSON(http.StatusNotFound, gin.H{
			"status":  "error",
			"message": fmt.Sprintf("Nomor BTT / Koli [%s] tidak ditemukan atau tidak aktif!", kodeScan),
		})
		return
	}

	// 2. Gunakan loading_id yang dikirim frontend; jika kosong, ambil sesi loading terbaru milik Surat Tugas
	loadhID := strings.TrimSpace(req.LoadingID)
	if loadhID == "" {
		database.Raw(`SELECT COALESCE(sjh_loadhid, '') FROM public.opr_t_esuratjalan WHERE TRIM(sjh_id) = TRIM(?) LIMIT 1`, rawSJH).Scan(&loadhID)
		loadhID = strings.TrimSpace(loadhID)
	}
	if loadhID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Sesi loading belum dimulai. Klik 'Tambah Rincian' terlebih dahulu."})
		return
	}

	// 3. Cek duplikasi kode stiker koli pada seluruh loading milik Surat Tugas ini
	var dupCount int64
	database.Raw(`
		SELECT COUNT(*) FROM public.opr_t_loadingd ld
		INNER JOIN public.opr_t_loadingh lh ON TRIM(lh.loadh_id) = TRIM(ld.loadd_loadhid)
		WHERE (TRIM(lh.loadh_sjhid) = TRIM(?) OR TRIM(lh.loadh_id) = TRIM(?))
		  AND UPPER(TRIM(ld.loadd_bttkoliid)) = ?
	`, rawSJH, loadhID, kodeScan).Scan(&dupCount)

	if dupCount > 0 {
		c.JSON(http.StatusBadRequest, gin.H{
			"status":  "warning",
			"message": fmt.Sprintf("Stiker koli [%s] sudah pernah di-scan pada surat tugas ini!", kodeScan),
		})
		return
	}

	// 4. Cek apakah total scan BTT sudah mencapai total colly-nya
	var scannedCount int64
	database.Raw(`
		SELECT COUNT(*) FROM public.opr_t_loadingd
		WHERE TRIM(loadd_loadhid) = TRIM(?) AND (TRIM(loadd_bttkoliid) = ? OR TRIM(loadd_bttkoliid) LIKE ?)
	`, loadhID, bttInfo.BtttID, bttInfo.BtttID+"%").Scan(&scannedCount)

	if int(scannedCount) >= bttInfo.JmlUnit {
		c.JSON(http.StatusBadRequest, gin.H{
			"status":  "warning",
			"message": fmt.Sprintf("Seluruh koli untuk BTT %s (%d/%d Koli) sudah selesai di-scan!", bttInfo.BtttID, scannedCount, bttInfo.JmlUnit),
		})
		return
	}

	userLogin, _ := c.Get("username")
	userNameStr := fmt.Sprintf("%v", userLogin)
	if userNameStr == "" || userNameStr == "<nil>" {
		userNameStr = "CHECKER"
	}

	// 5. Simpan ke opr_t_loadingd
	if errIns := database.Exec(`
		INSERT INTO public.opr_t_loadingd (loadd_loadhid, loadd_bttkoliid, loadd_updateid, loadd_updatetime, created_at)
		VALUES (?, ?, ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
	`, loadhID, kodeScan, userNameStr).Error; errIns != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal menyimpan scan koli: " + errIns.Error()})
		return
	}

	// Update nomor surat jalan pada mkt_t_econote
	database.Exec(`UPDATE public.mkt_t_econote SET bttt_nosuratjalan = ? WHERE TRIM(bttt_id) = TRIM(?)`, rawSJH, bttInfo.BtttID)

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": fmt.Sprintf("Koli [%s] (BTT %s) berhasil masuk surat tugas!", kodeScan, bttInfo.BtttID),
		"btt_id":  bttInfo.BtttID,
	})
}

// =========================================================================
// 🗑️ 3. HAPUS BTT DARI SURAT TUGAS (JIKA SALAH SCAN)
// DELETE /operasional/surat-tugas/remove-btt
// =========================================================================
func RemoveBTTFromSuratTugasHandler(c *gin.Context) {
	ptID, exists := c.Get("pt_id")
	if !exists || fmt.Sprintf("%v", ptID) == "" {
		ptID = "C"
	}
	database, _ := db.ResolveDB(fmt.Sprintf("%v", ptID))

	rawSJH := strings.TrimSpace(c.Query("sjh_id"))
	noBTT := strings.TrimSpace(c.Query("no_btt"))
	loadID := strings.TrimSpace(c.Query("loading_id"))

	if loadID != "" {
		database.Exec(`
			DELETE FROM public.opr_t_loadingd
			WHERE TRIM(loadd_loadhid) = TRIM(?)
			  AND (TRIM(loadd_bttkoliid) = ? OR TRIM(loadd_bttkoliid) LIKE ?)
		`, loadID, noBTT, noBTT+"%")
	} else {
		database.Exec(`
			DELETE FROM public.opr_t_loadingd
			WHERE TRIM(loadd_loadhid) IN (
				SELECT TRIM(loadh_id) FROM public.opr_t_loadingh WHERE TRIM(loadh_sjhid) = TRIM(?)
			)
			AND (TRIM(loadd_bttkoliid) = ? OR TRIM(loadd_bttkoliid) LIKE ?)
		`, rawSJH, noBTT, noBTT+"%")
	}

	database.Exec(`UPDATE public.mkt_t_econote SET bttt_nosuratjalan = NULL WHERE TRIM(bttt_id) = TRIM(?)`, noBTT)

	c.JSON(http.StatusOK, gin.H{"status": "success", "message": "BTT berhasil dikeluarkan dari sesi loading"})
}

// Helper dinamis: Ambil kode cabang 3 digit murni dari master database (tanpa hardcode PST/OTA/001)
func resolveCabangCode3(database *gorm.DB, rawAgenID string) string {
	clean := strings.TrimSpace(rawAgenID)
	if clean == "" {
		return ""
	}

	var dbCode string
	database.Raw(`
		SELECT COALESCE(
			NULLIF(RIGHT(REGEXP_REPLACE(TRIM(COALESCE(agen_kode, '')), '\D', '', 'g'), 3), ''),
			NULLIF(RIGHT(REGEXP_REPLACE(TRIM(COALESCE(agen_id::varchar, '')), '\D', '', 'g'), 3), ''),
			LEFT(UPPER(TRIM(agen_id::varchar)), 3)
		)
		FROM public.glb_m_agen
		WHERE TRIM(agen_id::varchar) = TRIM(?)
		   OR UPPER(TRIM(agen_nama)) = UPPER(TRIM(?))
		LIMIT 1
	`, clean, clean).Scan(&dbCode)

	if dbCode == "" {
		digitsOnly := regexp.MustCompile(`\D`).ReplaceAllString(clean, "")
		if digitsOnly != "" {
			dbCode = digitsOnly
		} else {
			dbCode = strings.ToUpper(clean)
		}
	}

	if len(dbCode) > 3 {
		dbCode = dbCode[len(dbCode)-3:]
	} else if len(dbCode) < 3 {
		dbCode = fmt.Sprintf("%03s", dbCode)
	}
	return dbCode
}

// 📥 EXPORT SURAT TUGAS / SURAT JALAN KE CSV
func ExportSuratTugasCSV(c *gin.Context) {
	ptID, _ := c.Get("pt_id")
	database, ok := db.ResolveDB(fmt.Sprintf("%v", ptID))
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Database tidak terhubung"})
		return
	}

	tgla := strings.TrimSpace(c.Query("tgla"))
	tgle := strings.TrimSpace(c.Query("tgle"))
	cabang := strings.TrimSpace(c.Query("cabang"))
	noSt := strings.TrimSpace(c.Query("no_st"))
	noMobil := strings.TrimSpace(c.Query("no_mobil"))
	nipSopir := strings.TrimSpace(c.Query("nip_sopir"))
	sopirNama := strings.TrimSpace(c.Query("sopir_nama"))
	tugasID := strings.TrimSpace(c.Query("tugas_id"))
	trayekID := strings.TrimSpace(c.Query("trayek_id"))

	filterClause := ""

	if cabang != "" && strings.ToUpper(cabang) != "ALL" {
		cabangNoZero := strings.TrimLeft(cabang, "0")
		if cabangNoZero == "" {
			cabangNoZero = "0"
		}
		filterClause += fmt.Sprintf(` AND (
			LTRIM(TRIM(COALESCE(s.sjh_startagenid::varchar, '')), '0') = '%s'
			OR LTRIM(LEFT(TRIM(s.sjh_id), 3), '0') = '%s'
		) `, cabangNoZero, cabangNoZero)
	}

	if noSt == "" && noMobil == "" && nipSopir == "" && tgla != "" && tgle != "" {
		filterClause += fmt.Sprintf(` AND CAST(s.sjh_tanggal AS DATE) BETWEEN '%s' AND '%s' `, tgla, tgle)
	}

	if noSt != "" {
		filterClause += fmt.Sprintf(` AND UPPER(TRIM(s.sjh_id)) LIKE UPPER('%%%s%%') `, noSt)
	}
	if noMobil != "" {
		filterClause += fmt.Sprintf(` AND UPPER(REPLACE(TRIM(s.sjh_kendid), ' ', '')) LIKE UPPER('%%%s%%') `, strings.ReplaceAll(noMobil, " ", ""))
	}
	if nipSopir != "" {
		filterClause += fmt.Sprintf(` AND (UPPER(TRIM(s.sjh_sopir1_nip)) LIKE UPPER('%%%s%%') OR UPPER(TRIM(s.sjh_sopir2_nip)) LIKE UPPER('%%%s%%')) `, nipSopir, nipSopir)
	}
	if sopirNama != "" {
		filterClause += fmt.Sprintf(` AND (UPPER(sp1.kry_nama) LIKE UPPER('%%%s%%') OR UPPER(sp2.kry_nama) LIKE UPPER('%%%s%%') OR UPPER(s.sjh_sopir1_nip) LIKE UPPER('%%%s%%')) `, sopirNama, sopirNama, sopirNama)
	}
	if tugasID != "" {
		filterClause += fmt.Sprintf(` AND TRIM(COALESCE(s.sjh_assid::varchar, '')) = '%s' `, tugasID)
	}
	if trayekID != "" {
		filterClause += fmt.Sprintf(` AND TRIM(COALESCE(s.sjh_trayekid::varchar, '')) = '%s' `, trayekID)
	}

	queryStr := fmt.Sprintf(`
		SELECT 
			COALESCE(s.sjh_id, '-') AS sjh_id,
			TO_CHAR(s.sjh_tanggal, 'YYYY-MM-DD HH24:MI:SS') AS sjh_tanggal,
			TO_CHAR(s.sjh_tanggalkembali, 'YYYY-MM-DD HH24:MI:SS') AS sjh_tanggalkembali,
			COALESCE(s.sjh_kendid, '-') AS sjh_kendid,
			COALESCE(sp1.kry_nama, s.sjh_sopir1_nip, '-') AS nmsopir1,
			COALESCE(sp2.kry_nama, s.sjh_sopir2_nip, '-') AS nmsopir2,
			COALESCE(a.ass_nama, s.sjh_assid, '-') AS ass_nama,
			COALESCE(cStart.agen_nama, s.sjh_startagenid, '-') AS cbgmulai,
			COALESCE(cEnd.agen_nama, s.sjh_endagenid, '-') AS cbgselesai,
			COALESCE(s.sjh_keterangan, '-') AS sjh_keterangan,
			CASE WHEN COALESCE(s.sjh_completeyn, 'N') = 'Y' THEN 'SELESAI' ELSE 'BERJALAN' END AS status,
			COALESCE(r.sjr_nominalum, r.sjr_nominal, 0) AS nominal_um
		FROM public.opr_t_esuratjalan s
		LEFT OUTER JOIN public.hrd_m_karyawan sp1 ON CAST(s.sjh_sopir1_nip AS VARCHAR) = CAST(sp1.kry_nip AS VARCHAR)
		LEFT OUTER JOIN public.hrd_m_karyawan sp2 ON CAST(s.sjh_sopir2_nip AS VARCHAR) = CAST(sp2.kry_nip AS VARCHAR)
		LEFT OUTER JOIN public.glb_m_agen cStart ON CAST(s.sjh_startagenid AS VARCHAR) = CAST(cStart.agen_id AS VARCHAR)
		LEFT OUTER JOIN public.glb_m_agen cEnd ON CAST(s.sjh_endagenid AS VARCHAR) = CAST(cEnd.agen_id AS VARCHAR)
		LEFT OUTER JOIN public.opr_m_assignment a ON CAST(s.sjh_assid AS VARCHAR) = CAST(a.ass_id AS VARCHAR)
		LEFT OUTER JOIN public.opr_t_esuratjalanrealisasi r ON s.sjh_id = r.sjr_sjhid
		WHERE 1=1 %s
		ORDER BY s.sjh_tanggal DESC, s.sjh_id DESC
	`, filterClause)

	type ExportRow struct {
		SJHID             string  `gorm:"column:sjh_id"`
		SJHTanggal        string  `gorm:"column:sjh_tanggal"`
		SJHTanggalKembali string  `gorm:"column:sjh_tanggalkembali"`
		SJHKendID         string  `gorm:"column:sjh_kendid"`
		NmSopir1          string  `gorm:"column:nmsopir1"`
		NmSopir2          string  `gorm:"column:nmsopir2"`
		AssNama           string  `gorm:"column:ass_nama"`
		CbgMulai          string  `gorm:"column:cbgmulai"`
		CbgSelesai        string  `gorm:"column:cbgselesai"`
		SJHKeterangan     string  `gorm:"column:sjh_keterangan"`
		Status            string  `gorm:"column:status"`
		NominalUM         float64 `gorm:"column:nominal_um"`
	}

	var rows []ExportRow
	if err := database.Raw(queryStr).Scan(&rows).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal export Surat Tugas: " + err.Error()})
		return
	}

	fileName := fmt.Sprintf("Surat_Tugas_%s_sd_%s.csv", tgla, tgle)
	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, fileName))
	c.Header("Content-Type", "text/csv; charset=utf-8")

	writer := csv.NewWriter(c.Writer)
	defer writer.Flush()

	writer.Write([]string{
		"NO. SURAT TUGAS",
		"TANGGAL BERANGKAT",
		"TANGGAL KEMBALI",
		"NO. MOBIL",
		"SOPIR 1",
		"SOPIR 2",
		"ASSIGNMENT",
		"BERANGKAT DARI",
		"PULANG KE",
		"UANG MUKA (RP)",
		"STATUS",
		"KETERANGAN",
	})

	for _, r := range rows {
		writer.Write([]string{
			r.SJHID,
			r.SJHTanggal,
			r.SJHTanggalKembali,
			r.SJHKendID,
			r.NmSopir1,
			r.NmSopir2,
			r.AssNama,
			r.CbgMulai,
			r.CbgSelesai,
			fmt.Sprintf("%.0f", r.NominalUM),
			r.Status,
			r.SJHKeterangan,
		})
	}
}
