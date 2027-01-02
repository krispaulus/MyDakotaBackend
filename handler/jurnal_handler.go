package handler

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"dakotagroup/business-insight-be/db"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type JurnalListModel struct {
	TJurHNo         string  `json:"tjurh_no" gorm:"column:tjurh_no"`
	TJurHTanggal    string  `json:"tjurh_tanggal" gorm:"column:tjurh_tanggal"`
	TJurHType       string  `json:"tjurh_type" gorm:"column:tjurh_type"`
	TJurHKeterangan string  `json:"tjurh_keterangan" gorm:"column:tjurh_keterangan"`
	TJurHDeleteYN   string  `json:"tjurh_deleteyn" gorm:"column:tjurh_deleteyn"`
	TJurHPostYN     string  `json:"tjurh_postyn" gorm:"column:tjurh_postyn"`
	AgenNama        string  `json:"agen_nama" gorm:"column:agen_nama"`
	TotalAmount     float64 `json:"total_amount" gorm:"column:jml"`
}

type JurnalDetailItem struct {
	AccCode      string  `json:"tjurd_acccode" gorm:"column:tjurd_acccode"`
	AccName      string  `json:"sakun_nama" gorm:"column:sakun_nama"`
	CaName       string  `json:"ca_name" gorm:"column:ca_name"`
	AgenID       string  `json:"tjurd_agenid" gorm:"column:tjurd_agenid"`
	AgenNama     string  `json:"agen_nama" gorm:"column:agen_nama"`
	Keterangan   string  `json:"tjurd_keterangan" gorm:"column:tjurd_keterangan"`
	Debet        float64 `json:"tjurd_debet" gorm:"column:tjurd_debet"`
	Kredit       float64 `json:"tjurd_kredit" gorm:"column:tjurd_kredit"`
	IsInvalidCOA bool    `json:"is_invalid_coa" gorm:"column:is_invalid_coa"`
}

type SaveJurnalFullReq struct {
	TJurHNo         string             `json:"tjurh_no"`
	TJurHTanggal    string             `json:"tjurh_tanggal" binding:"required"`
	TJurHType       string             `json:"tjurh_type" binding:"required"`
	TJurHKeterangan string             `json:"tjurh_keterangan"`
	TJurHCBID       string             `json:"tjurh_cbid"`
	Details         []JurnalDetailItem `json:"details"`
}

func getJurnalDB(c *gin.Context) *gorm.DB {
	ptID := strings.TrimSpace(c.Query("pt_id"))
	if ptID == "" {
		if val, exists := c.Get("pt_id"); exists && val != nil {
			ptID = strings.TrimSpace(fmt.Sprintf("%v", val))
		}
	}

	if ptID != "" {
		if database, ok := db.ResolveDB(ptID); ok && database != nil {
			return database
		}
		dbMap := map[string]string{
			"c": "dli", "C": "dli", "holding": "dli", "dli": "dli",
			"b": "dbs", "B": "dbs", "dbs": "dbs",
			"l": "dlb", "L": "dlb", "dlb": "dlb",
		}
		if targetKey, found := dbMap[ptID]; found {
			if database, ok := db.ResolveDB(targetKey); ok && database != nil {
				return database
			}
		}
	}

	if dliDB, ok := db.ResolveDB("dli"); ok && dliDB != nil {
		return dliDB
	}

	if dbVal, exists := c.Get("db_corp"); exists && dbVal != nil {
		return dbVal.(*gorm.DB)
	}

	if dbVal, exists := c.Get("db"); exists && dbVal != nil {
		return dbVal.(*gorm.DB)
	}

	//return config.DB

	return db.GetDB()
}

// =========================================================================
// 1. GET /api/gl/jurnal (READ LIST JURNAL)
// =========================================================================
// GET /api/gl/jurnal (READ LIST JURNAL DENGAN QUERY TEROPTIMASI)
func GetJurnalListHandler(c *gin.Context) {
	database := getJurnalDB(c)

	startDate := strings.TrimSpace(c.Query("start_date"))
	endDate := strings.TrimSpace(c.Query("end_date"))
	cabangNama := strings.TrimSpace(c.Query("cabang_nama"))
	tipeJurnal := strings.TrimSpace(c.Query("tipe_jurnal"))
	noJurnal := strings.TrimSpace(c.Query("no_jurnal"))
	showDeleted := strings.TrimSpace(c.Query("show_deleted"))
	rawAgenID := strings.TrimSpace(c.Query("agen_id"))
	agenID := rawAgenID
	if agenID == "" {
		if tokenAgen, exists := c.Get("agen_id"); exists && tokenAgen != nil {
			agenID = strings.TrimSpace(fmt.Sprintf("%v", tokenAgen))
		}
	} else if strings.EqualFold(rawAgenID, "ALL") {
		agenID = "ALL"
	}
	pageStr := c.DefaultQuery("page", "1")
	limitStr := c.DefaultQuery("limit", "500")

	page, _ := strconv.Atoi(pageStr)
	limit, _ := strconv.Atoi(limitStr)
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 500
	}
	offset := (page - 1) * limit

	// 1. Cek status Pusat/Holding/All & kode 3 digit cabang dari public.glb_m_agen
	upperAgen := strings.ToUpper(agenID)
	isPusat := agenID == "" || agenID == "1" || agenID == "001" ||
		strings.EqualFold(agenID, "ALL") ||
		strings.Contains(upperAgen, "HOLDING") ||
		strings.Contains(upperAgen, "PUSAT")
	kodeCabang3 := ""
	if !isPusat {
		var agenInfo struct {
			Kode3     string `gorm:"column:kode3"`
			IsHolding string `gorm:"column:is_holding"`
		}
		database.Raw(`
			SELECT 
				LPAD(TRIM(COALESCE(NULLIF(TRIM(a.agen_kode), ''), a.agen_id::varchar)), 3, '0') AS kode3,
				CASE 
					WHEN UPPER(TRIM(COALESCE(a.agen_nama, ''))) LIKE '%HOLDING%'
					  OR UPPER(TRIM(COALESCE(a.agen_nama, ''))) LIKE '%PUSAT%' THEN 'Y'
					ELSE 'N'
				END AS is_holding
			FROM public.glb_m_agen a
			WHERE TRIM(a.agen_id::varchar) = TRIM(?)
			   OR TRIM(a.agen_kode::varchar) = TRIM(?)
			   OR UPPER(TRIM(a.agen_nama)) = UPPER(TRIM(?))
			LIMIT 1
		`, agenID, agenID, agenID).Scan(&agenInfo)

		if agenInfo.IsHolding == "Y" {
			isPusat = true
		} else if agenInfo.Kode3 != "" {
			kodeCabang3 = agenInfo.Kode3
		} else {
			agenNoZero := strings.TrimLeft(agenID, "0")
			kodeCabang3 = fmt.Sprintf("%03s", agenNoZero)
		}
	}

	// JOIN menggunakan LPAD 3 digit agar '001', '002', '008', dst. cocok dengan agen_id / agen_kode
	query := database.Table("public.gl_t_jurnalh jh").
		Select(`
			jh.tjurh_no, 
			TO_CHAR(jh.tjurh_tanggal, 'YYYY-MM-DD') AS tjurh_tanggal, 
			jh.tjurh_type, 
			COALESCE(jh.tjurh_keterangan, '-') AS tjurh_keterangan, 
			COALESCE(jh.tjurh_deleteyn, 'N') AS tjurh_deleteyn, 
			COALESCE(jh.tjurh_postyn, 'N') AS tjurh_postyn, 
			COALESCE(a.agen_nama, 'DLI PUSAT') AS agen_nama, 
			COALESCE((
				SELECT SUM(jd.tjurd_debet) 
				FROM public.gl_t_jurnald jd 
				WHERE TRIM(jd.tjurd_tjurhno) = TRIM(jh.tjurh_no)
			), 0) AS jml
		`).
		Joins(`LEFT JOIN public.glb_m_agen a ON 
			LPAD(TRIM(a.agen_id::varchar), 3, '0') = SUBSTRING(TRIM(jh.tjurh_no) FROM 5 FOR 3)
			OR LPAD(TRIM(COALESCE(a.agen_kode::varchar, '')), 3, '0') = SUBSTRING(TRIM(jh.tjurh_no) FROM 5 FOR 3)`).
		Where("COALESCE(jh.tjurh_no, '') <> ''")

	if showDeleted != "Y" {
		query = query.Where("COALESCE(jh.tjurh_deleteyn, 'N') = 'N'")
	}
	if startDate != "" && endDate != "" {
		query = query.Where("jh.tjurh_tanggal BETWEEN ? AND ?", startDate+" 00:00:00", endDate+" 23:59:59")
	}

	// 2. Kunci filter cabang jika bukan Pusat/Holding
	if !isPusat && kodeCabang3 != "" {
		query = query.Where(`(
			SUBSTRING(TRIM(jh.tjurh_no) FROM 5 FOR 3) = ?
			OR UPPER(TRIM(COALESCE(a.agen_nama, ''))) = UPPER(?)
		)`, kodeCabang3, cabangNama)
	} else if cabangNama != "" {
		query = query.Where("UPPER(TRIM(a.agen_nama)) = UPPER(?)", cabangNama)
	}

	if tipeJurnal != "" {
		query = query.Where("jh.tjurh_type = ?", tipeJurnal)
	}
	if noJurnal != "" {
		query = query.Where("jh.tjurh_no ILIKE ?", "%"+noJurnal+"%")
	}

	var totalRecords int64
	database.Table("(?) AS count_tbl", query).Count(&totalRecords)

	var list []JurnalListModel
	err := query.Order("jh.tjurh_tanggal DESC, jh.tjurh_no DESC").Limit(limit).Offset(offset).Scan(&list).Error
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":        "success",
		"data":          list,
		"total_records": totalRecords,
	})
}

// GET /api/gl/jurnal/detail/:id
func GetJurnalDetailHandler(c *gin.Context) {
	database := getJurnalDB(c)
	if database == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Database corporate tidak terhubung"})
		return
	}

	jurnalNo := strings.TrimSpace(c.Param("id"))

	// Siapkan format alternatif jika nomor tersimpan dalam format OTA atau 001
	jurnalNoAlt := strings.ReplaceAll(jurnalNo, "001", "OTA")
	if strings.Contains(jurnalNo, "OTA") {
		jurnalNoAlt = strings.ReplaceAll(jurnalNo, "OTA", "001")
	}

	var header struct {
		TjurhNo         string    `json:"tjurh_no" gorm:"column:tjurh_no"`
		TjurhTanggal    time.Time `json:"tjurh_tanggal" gorm:"column:tjurh_tanggal"`
		TjurhKeterangan string    `json:"tjurh_keterangan" gorm:"column:tjurh_keterangan"`
		TjurhType       string    `json:"tjurh_type" gorm:"column:tjurh_type"`
		TjurhUpdateID   string    `json:"tjurh_updateid" gorm:"column:tjurh_updateid"`
	}

	if err := database.Table("public.gl_t_jurnalh").
		Where("TRIM(tjurh_no) = TRIM(?) OR TRIM(tjurh_no) = TRIM(?)", jurnalNo, jurnalNoAlt).
		Take(&header).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"status": "error", "message": "Jurnal header tidak ditemukan: " + err.Error()})
		return
	}

	actualNo := header.TjurhNo

	// Ambil nama PT dinamis sesuai pt_id aktif
	ptID := strings.TrimSpace(c.Query("pt_id"))
	if ptID == "" {
		if val, exists := c.Get("pt_id"); exists && val != nil {
			ptID = strings.TrimSpace(fmt.Sprintf("%v", val))
		}
	}
	if ptID == "" {
		ptID = "C"
	}
	ptNama := getDynamicPTName(database, ptID)

	// Ambil informasi cabang/agen dinamis dari glb_m_agen berdasarkan kode 3 digit pada tjurh_no atau detail jurnal
	var agenInfo struct {
		PTNama     string `json:"pt_nama" gorm:"column:pt_nama"`
		AgenID     string `json:"agen_id" gorm:"column:agen_id"`
		AgenNama   string `json:"agen_nama" gorm:"column:agen_nama"`
		AgenAlamat string `json:"agen_alamat" gorm:"column:agen_alamat"`
		AgenKota   string `json:"agen_kota" gorm:"column:agen_kota"`
		AgenPhone  string `json:"agen_phone" gorm:"column:agen_phone"`
	}

	database.Raw(`
		SELECT
			? AS pt_nama,
			COALESCE(TRIM(a.agen_id::varchar), '') AS agen_id,
			COALESCE(NULLIF(TRIM(a.agen_nama), ''), '') AS agen_nama,
			COALESCE(NULLIF(TRIM(a.agen_alamat), ''), '') AS agen_alamat,
			COALESCE(NULLIF(TRIM(a.agen_kota), ''), '') AS agen_kota,
			TRIM(BOTH ' / ' FROM CONCAT_WS(' / ',
				NULLIF(TRIM(to_jsonb(a)->>'agen_phone1'), ''),
				NULLIF(TRIM(to_jsonb(a)->>'agen_phone2'), ''),
				NULLIF(TRIM(to_jsonb(a)->>'agen_telp1'), ''),
				NULLIF(TRIM(to_jsonb(a)->>'agen_telp'), '')
			)) AS agen_phone
		FROM public.glb_m_agen a
		WHERE LPAD(TRIM(a.agen_id::varchar), 3, '0') = SUBSTRING(TRIM(?) FROM 5 FOR 3)
		   OR LPAD(TRIM(COALESCE(a.agen_kode::varchar, '')), 3, '0') = SUBSTRING(TRIM(?) FROM 5 FOR 3)
		   OR LPAD(TRIM(a.agen_id::varchar), 3, '0') = (
				SELECT LPAD(TRIM(COALESCE(d.tjurd_agenid::varchar, '')), 3, '0')
				FROM public.gl_t_jurnald d
				WHERE TRIM(d.tjurd_tjurhno) = TRIM(?)
				  AND TRIM(COALESCE(d.tjurd_agenid::varchar, '')) <> ''
				LIMIT 1
		   )
		LIMIT 1
	`, ptNama, actualNo, actualNo, actualNo).Scan(&agenInfo)

	if agenInfo.PTNama == "" {
		agenInfo.PTNama = ptNama
	}

	var details []JurnalDetailItem
	query := `
		SELECT 
			TRIM(d.tjurd_acccode) AS tjurd_acccode,
			COALESCE(ca.ca_name, b.bank_name, d.tjurd_acccode) AS sakun_nama,
			COALESCE(ca.ca_name, b.bank_name, d.tjurd_acccode) AS ca_name,
			COALESCE(TRIM(d.tjurd_agenid::varchar), '1') AS tjurd_agenid,
			COALESCE(a.agen_nama, 'DLI PUSAT') AS agen_nama,
			COALESCE(d.tjurd_keterangan, '') AS tjurd_keterangan,
			COALESCE(d.tjurd_debet, 0) AS tjurd_debet,
			COALESCE(d.tjurd_kredit, 0) AS tjurd_kredit,
			CASE 
				WHEN ca.ca_id IS NULL OR COALESCE(TRIM(ca.ca_aktifyn), 'N') <> 'Y' OR COALESCE(TRIM(ca.ca_type), 'D') <> 'D' THEN true
				ELSE false
			END AS is_invalid_coa
		FROM public.gl_t_jurnald d
		LEFT JOIN public.gl_m_chartaccount ca ON TRIM(ca.ca_id) = TRIM(d.tjurd_acccode)
		LEFT JOIN public.gl_m_bank b ON TRIM(b.bank_acccode) = TRIM(d.tjurd_acccode)
		LEFT JOIN public.glb_m_agen a ON LPAD(TRIM(a.agen_id::varchar), 3, '0') = LPAD(TRIM(COALESCE(d.tjurd_agenid::varchar, '1')), 3, '0')
		WHERE TRIM(d.tjurd_tjurhno) = TRIM(?) OR TRIM(d.tjurd_tjurhno) = TRIM(?)
		ORDER BY d.tjurd_debet DESC, d.tjurd_acccode ASC
	`

	if err := database.Raw(query, actualNo, jurnalNoAlt).Scan(&details).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal ambil detail jurnal: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":    "success",
		"header":    header,
		"agen_info": agenInfo,
		"details":   details,
	})
}

// =========================================================================
// 3. GET /api/gl/chart-accounts (AUTOCOMPLETE MASTER KODE PERKIRAAN COA)
// =========================================================================
func GetChartAccountsHandler(c *gin.Context) {
	database := getJurnalDB(c)
	keyword := strings.TrimSpace(c.Query("q"))

	type COAResult struct {
		CAID   string `json:"ca_id" gorm:"column:ca_id"`
		CAName string `json:"ca_name" gorm:"column:ca_name"`
		CAType string `json:"ca_type" gorm:"column:ca_type"`
	}

	var list []COAResult
	query := database.Table("public.gl_m_chartaccount").
		Select("ca_id, ca_name, COALESCE(ca_type, 'D') AS ca_type").
		Where("COALESCE(ca_aktifyn, 'Y') = 'Y'")

	if keyword != "" {
		query = query.Where("ca_id ILIKE ? OR ca_name ILIKE ?", "%"+keyword+"%", "%"+keyword+"%")
	}

	query.Order("ca_id ASC").Limit(35).Scan(&list)

	c.JSON(http.StatusOK, gin.H{
		"status": "success",
		"data":   list,
	})
}

// =========================================================================
// 4. POST /api/gl/jurnal/create (SIMPAN JURNAL HEADER & DETAIL LENGKAP)
// =========================================================================
func CreateJurnalHandler(c *gin.Context) {
	database := getJurnalDB(c)
	userID, _ := c.Get("username")
	userAgenID, _ := c.Get("agen_id")

	var req SaveJurnalFullReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
		return
	}

	cbID := strings.TrimSpace(req.TJurHCBID)
	if cbID == "" && userAgenID != nil {
		cbID = strings.TrimSpace(fmt.Sprintf("%v", userAgenID))
	}
	if cbID == "" {
		cbID = "1"
	}

	// Normalisasi cbID (mis. "SRG009") ke agen_id numerik 3 digit (mis. "006") dari glb_m_agen
	var resolvedAgenID string
	database.Raw(`
		SELECT TRIM(num.agen_id::varchar)
		FROM public.glb_m_agen src
		JOIN public.glb_m_agen num
		  ON UPPER(TRIM(num.agen_nama)) = UPPER(TRIM(src.agen_nama))
		 AND TRIM(num.agen_id::varchar) ~ '^[0-9]+$'
		WHERE TRIM(src.agen_id::varchar) = TRIM(?)
		   OR UPPER(TRIM(COALESCE(src.agen_kode::varchar, ''))) = UPPER(TRIM(?))
		   OR UPPER(TRIM(COALESCE(src.agen_nama, ''))) = UPPER(TRIM(?))
		ORDER BY CASE WHEN TRIM(src.agen_id::varchar) = TRIM(?) THEN 1 ELSE 2 END
		LIMIT 1
	`, cbID, cbID, cbID, cbID).Scan(&resolvedAgenID)
	if resolvedAgenID != "" {
		cbID = resolvedAgenID
	}

	// Generate No Jurnal jika kosong: [YYMM][AGEN_3DIGIT][TIPE][URUTAN_5DIGIT]
	tx := database.Begin()
	defer tx.Rollback()

	// Generate No Jurnal jika kosong: [YYMM][AGEN_3DIGIT][TIPE][URUTAN_5DIGIT]
	if strings.TrimSpace(req.TJurHNo) == "" {
		tglTrans, errDate := time.Parse("2006-01-02", req.TJurHTanggal)
		if errDate != nil {
			tglTrans = time.Now()
		}
		agen3Digit := fmt.Sprintf("%03s", strings.TrimLeft(cbID, "0"))
		if agen3Digit == "000" {
			agen3Digit = "001"
		}
		if len(agen3Digit) > 3 {
			agen3Digit = agen3Digit[len(agen3Digit)-3:]
		}
		prefixJurnal := fmt.Sprintf("%s%s%s", tglTrans.Format("0601"), agen3Digit, req.TJurHType)

		// Kunci per prefix jurnal selama transaksi
		if errLock := tx.Exec("SELECT pg_advisory_xact_lock(hashtext(?))", "jurnal_"+prefixJurnal).Error; errLock != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal mengunci nomor jurnal: " + errLock.Error()})
			return
		}

		var lastJurnal string
		tx.Table("public.gl_t_jurnalh").
			Select("tjurh_no").
			Where("tjurh_no LIKE ?", prefixJurnal+"%").
			Order("tjurh_no DESC").
			Limit(1).
			Scan(&lastJurnal)

		nextUrut := 1
		if lastJurnal != "" && len(lastJurnal) >= len(prefixJurnal)+5 {
			if num, errNum := strconv.Atoi(lastJurnal[len(prefixJurnal):]); errNum == nil {
				nextUrut = num + 1
			}
		}
		req.TJurHNo = fmt.Sprintf("%s%05d", prefixJurnal, nextUrut)
	}

	// 1. Simpan Header Jurnal
	insertHeader := map[string]interface{}{
		"tjurh_no":         strings.TrimSpace(req.TJurHNo),
		"tjurh_tanggal":    req.TJurHTanggal + " " + time.Now().Format("15:04:05"),
		"tjurh_type":       req.TJurHType,
		"tjurh_keterangan": req.TJurHKeterangan,
		"tjurh_deleteyn":   "N",
		"tjurh_postyn":     "Y",
		"tjurh_updateid":   fmt.Sprintf("%v", userID),
		"tjurh_updatetime": time.Now(),
	}

	if err := tx.Table("public.gl_t_jurnalh").Create(insertHeader).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal menyimpan Header Jurnal: " + err.Error()})
		return
	}

	// 2. Simpan Baris Rincian Detail
	for _, d := range req.Details {
		agenDetail := strings.TrimSpace(d.AgenID)
		if agenDetail == "" {
			agenDetail = cbID
		} else if _, errNum := strconv.Atoi(agenDetail); errNum != nil {
			// Jika masih kode non-angka (mis. "SRG009"), pakai cbID numerik yang sudah di-resolve
			agenDetail = cbID
		}
		ketDetail := strings.TrimSpace(d.Keterangan)
		if ketDetail == "" {
			ketDetail = req.TJurHKeterangan
		}

		insertD := map[string]interface{}{
			"tjurd_tjurhno":    strings.TrimSpace(req.TJurHNo),
			"tjurd_acccode":    strings.TrimSpace(d.AccCode),
			"tjurd_agenid":     agenDetail,
			"tjurd_keterangan": ketDetail,
			"tjurd_debet":      d.Debet,
			"tjurd_kredit":     d.Kredit,
		}
		if err := tx.Table("public.gl_t_jurnald").Create(insertD).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal menyimpan Detail Jurnal: " + err.Error()})
			return
		}
	}

	if err := tx.Commit().Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal commit transaksi Jurnal: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":    "success",
		"message":   fmt.Sprintf("Jurnal Keuangan No %s Berhasil Disimpan!", req.TJurHNo),
		"no_jurnal": req.TJurHNo,
	})
}

// =========================================================================
// 5. POST /api/gl/jurnal/update (UPDATE HEADER & RINCIAN JURNAL)
// =========================================================================
func UpdateJurnalHandler(c *gin.Context) {
	database := getJurnalDB(c)
	userID, _ := c.Get("username")

	var req SaveJurnalFullReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
		return
	}

	noJurnal := strings.TrimSpace(req.TJurHNo)
	if noJurnal == "" {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Nomor Jurnal tidak boleh kosong!"})
		return
	}

	updateHeader := map[string]interface{}{
		"tjurh_tanggal":    req.TJurHTanggal + " " + time.Now().Format("15:04:05"),
		"tjurh_type":       req.TJurHType,
		"tjurh_keterangan": req.TJurHKeterangan,
		"tjurh_updateid":   fmt.Sprintf("%v", userID),
		"tjurh_updatetime": time.Now(),
	}

	if err := database.Table("public.gl_t_jurnalh").Where("tjurh_no = ?", noJurnal).Updates(updateHeader).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal update Header Jurnal: " + err.Error()})
		return
	}

	if len(req.Details) > 0 {
		database.Table("public.gl_t_jurnald").Where("TRIM(tjurd_tjurhno) = TRIM(?)", noJurnal).Delete(map[string]interface{}{})

		for _, d := range req.Details {
			agenDetail := strings.TrimSpace(d.AgenID)
			if agenDetail == "" {
				agenDetail = "1"
			} else if _, errNum := strconv.Atoi(agenDetail); errNum != nil {
				var resolvedDetail string
				database.Raw(`
					SELECT TRIM(num.agen_id::varchar)
					FROM public.glb_m_agen src
					JOIN public.glb_m_agen num
					  ON UPPER(TRIM(num.agen_nama)) = UPPER(TRIM(src.agen_nama))
					 AND TRIM(num.agen_id::varchar) ~ '^[0-9]+$'
					WHERE TRIM(src.agen_id::varchar) = TRIM(?)
					   OR UPPER(TRIM(COALESCE(src.agen_kode::varchar, ''))) = UPPER(TRIM(?))
					LIMIT 1
				`, agenDetail, agenDetail).Scan(&resolvedDetail)
				if resolvedDetail != "" {
					agenDetail = resolvedDetail
				}
			}
			ketDetail := strings.TrimSpace(d.Keterangan)
			if ketDetail == "" {
				ketDetail = req.TJurHKeterangan
			}

			insertD := map[string]interface{}{
				"tjurd_tjurhno":    noJurnal,
				"tjurd_acccode":    strings.TrimSpace(d.AccCode),
				"tjurd_agenid":     agenDetail,
				"tjurd_keterangan": ketDetail,
				"tjurd_debet":      d.Debet,
				"tjurd_kredit":     d.Kredit,
			}
			database.Table("public.gl_t_jurnald").Create(insertD)
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": fmt.Sprintf("Jurnal %s beserta rinciannya berhasil diperbarui!", noJurnal),
	})
}

// =========================================================================
// 6. DELETE /api/gl/jurnal/:id (BATALKAN JURNAL)
// =========================================================================
func DeleteJurnalHandler(c *gin.Context) {
	noJurnal := strings.TrimSpace(strings.TrimPrefix(c.Param("id"), "/"))
	database := getJurnalDB(c)

	err := database.Table("public.gl_t_jurnalh").
		Where("tjurh_no = ?", noJurnal).
		Update("tjurh_deleteyn", "Y").Error

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal membatalkan jurnal: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": fmt.Sprintf("Jurnal Nomor %s berhasil dibatalkan!", noJurnal),
	})
}

// GET /api/gl/jurnal-tidak-seimbang/export-csv
func ExportJurnalTidakSeimbangCSVHandler(c *gin.Context) {
	database := getJurnalDB(c)
	if database == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Database tidak terhubung"})
		return
	}

	exportType := strings.TrimSpace(c.Query("type")) // "coa" atau "selisih"
	tanggalStart := strings.TrimSpace(c.Query("tanggalStart"))
	tanggalEnd := strings.TrimSpace(c.Query("tanggalEnd"))
	noJurnal := strings.TrimSpace(c.Query("noJurnal"))

	var conds []string
	var args []interface{}

	conds = append(conds, "COALESCE(h.tjurh_deleteyn, 'N') = 'N'")

	if tanggalStart != "" && tanggalEnd != "" {
		conds = append(conds, "h.tjurh_tanggal BETWEEN ? AND ?")
		args = append(args, tanggalStart+" 00:00:00", tanggalEnd+" 23:59:59")
	}

	if noJurnal != "" {
		conds = append(conds, "TRIM(h.tjurh_no) ILIKE ?")
		args = append(args, "%"+noJurnal+"%")
	}

	whereClause := ""
	if len(conds) > 0 {
		whereClause = "WHERE " + strings.Join(conds, " AND ")
	}

	var csvBuffer strings.Builder

	csvBuffer.WriteString("\xef\xbb\xbfsep=;\n")

	if exportType == "coa" {
		// Header CSV Jurnal + COA
		csvBuffer.WriteString("No Jurnal;Tanggal;Type;Keterangan;Status;Posting;Total Debet;Total Kredit;Selisih\n")

		query := fmt.Sprintf(`
			SELECT 
				h.tjurh_no,
				TO_CHAR(h.tjurh_tanggal, 'YYYY-MM-DD') AS tanggal,
				COALESCE(h.tjurh_keterangan, '') AS tjurh_keterangan,
				d.tjurd_acccode,
				CASE 
					WHEN TRIM(d.tjurd_acccode) = 'A102010100' THEN 'PIUTANG USAHA'
					WHEN TRIM(d.tjurd_acccode) = 'B102010600' THEN 'UTANG PPN KELUARAN'
					WHEN TRIM(d.tjurd_acccode) = 'D101010200' THEN 'PENDAPATAN JASA ANGKUT'
					WHEN TRIM(d.tjurd_acccode) = 'D101010300' THEN 'PENDAPATAN JASA PACKING'
					ELSE d.tjurd_acccode
				END AS sakun_nama,
				COALESCE(d.tjurd_keterangan, '') AS tjurd_keterangan,
				COALESCE(d.tjurd_debet, 0) AS tjurd_debet,
				COALESCE(d.tjurd_kredit, 0) AS tjurd_kredit
			FROM public.gl_t_jurnalh h
			JOIN public.gl_t_jurnald d ON TRIM(d.tjurd_tjurhno) = TRIM(h.tjurh_no)
			%s
			AND TRIM(h.tjurh_no) IN (
				SELECT d2.tjurd_tjurhno 
				FROM public.gl_t_jurnald d2 
				GROUP BY d2.tjurd_tjurhno 
				HAVING ROUND(SUM(COALESCE(d2.tjurd_debet, 0))::numeric, 2) <> ROUND(SUM(COALESCE(d2.tjurd_kredit, 0))::numeric, 2)
			)
			ORDER BY h.tjurh_tanggal DESC, h.tjurh_no DESC, d.tjurd_acccode ASC
		`, whereClause)

		type RowCOA struct {
			TjurhNo  string  `gorm:"column:tjurh_no"`
			Tanggal  string  `gorm:"column:tanggal"`
			TjurhKet string  `gorm:"column:tjurh_keterangan"`
			AccCode  string  `gorm:"column:tjurd_acccode"`
			AccName  string  `gorm:"column:sakun_nama"`
			LineKet  string  `gorm:"column:tjurd_keterangan"`
			Debet    float64 `gorm:"column:tjurd_debet"`
			Kredit   float64 `gorm:"column:tjurd_kredit"`
		}

		var list []RowCOA
		database.Raw(query, args...).Scan(&list)

		for _, r := range list {
			ketH := strings.ReplaceAll(r.TjurhKet, ";", ",")
			ketL := strings.ReplaceAll(r.LineKet, ";", ",")
			csvBuffer.WriteString(fmt.Sprintf("%s;%s;%s;%s;%s;%s;%.2f;%.2f\n",
				r.TjurhNo, r.Tanggal, ketH, r.AccCode, r.AccName, ketL, r.Debet, r.Kredit))
		}

		filename := fmt.Sprintf("JURNAL_TIDAK_SEIMBANG_COA_%s.csv", time.Now().Format("20060102_150405"))
		c.Header("Content-Disposition", "attachment; filename="+filename)
		c.Data(http.StatusOK, "text/csv; charset=utf-8", []byte(csvBuffer.String()))
		return
	}

	// Default: Header CSV Jurnal + Selisih
	csvBuffer.WriteString("No Jurnal;Tanggal;Type;Keterangan;Status;Posting;Total Debet;Total Kredit;Selisih\n")

	querySelisih := fmt.Sprintf(`
		SELECT 
			h.tjurh_no,
			TO_CHAR(h.tjurh_tanggal, 'YYYY-MM-DD') AS tanggal,
			COALESCE(h.tjurh_type, 'M') AS tipe,
			COALESCE(h.tjurh_keterangan, '') AS keterangan,
			CASE WHEN COALESCE(h.tjurh_deleteyn, 'N') = 'Y' THEN 'BATAL' ELSE 'AKTIF' END AS status,
			CASE WHEN COALESCE(h.tjurh_postyn, 'N') = 'Y' THEN 'POSTING' ELSE 'DRAFT' END AS posting,
			SUM(COALESCE(d.tjurd_debet, 0)) AS debet,
			SUM(COALESCE(d.tjurd_kredit, 0)) AS kredit,
			ABS(SUM(COALESCE(d.tjurd_debet, 0)) - SUM(COALESCE(d.tjurd_kredit, 0))) AS selisih
		FROM public.gl_t_jurnalh h
		JOIN public.gl_t_jurnald d ON TRIM(d.tjurd_tjurhno) = TRIM(h.tjurh_no)
		%s
		GROUP BY h.tjurh_no, h.tjurh_tanggal, h.tjurh_type, h.tjurh_keterangan, h.tjurh_deleteyn, h.tjurh_postyn
		HAVING ROUND(SUM(COALESCE(d.tjurd_debet, 0))::numeric, 2) <> ROUND(SUM(COALESCE(d.tjurd_kredit, 0))::numeric, 2)
		ORDER BY h.tjurh_tanggal DESC, h.tjurh_no DESC
	`, whereClause)

	type RowSelisih struct {
		NoJurnal   string  `gorm:"column:tjurh_no"`
		Tanggal    string  `gorm:"column:tanggal"`
		Tipe       string  `gorm:"column:tipe"`
		Keterangan string  `gorm:"column:keterangan"`
		Status     string  `gorm:"column:status"`
		Posting    string  `gorm:"column:posting"`
		Debet      float64 `gorm:"column:debet"`
		Kredit     float64 `gorm:"column:kredit"`
		Selisih    float64 `gorm:"column:selisih"`
	}

	var listSelisih []RowSelisih
	database.Raw(querySelisih, args...).Scan(&listSelisih)

	for _, r := range listSelisih {
		ket := strings.ReplaceAll(r.Keterangan, ";", ",")
		csvBuffer.WriteString(fmt.Sprintf("%s;%s;%s;%s;%s;%s;%.2f;%.2f;%.2f\n",
			r.NoJurnal, r.Tanggal, r.Tipe, ket, r.Status, r.Posting, r.Debet, r.Kredit, r.Selisih))
	}

	filename := fmt.Sprintf("JURNAL_TIDAK_SEIMBANG_SELISIH_%s.csv", time.Now().Format("20060102_150405"))
	c.Header("Content-Disposition", "attachment; filename="+filename)
	c.Data(http.StatusOK, "text/csv; charset=utf-8", []byte(csvBuffer.String()))
}
