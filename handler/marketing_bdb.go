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

func getBDBDatabase(c *gin.Context) *gorm.DB {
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
		if key, found := dbMap[ptID]; found {
			if database, ok := db.ResolveDB(key); ok && database != nil {
				return database
			}
		}
	}
	if dliDB, ok := db.ResolveDB("dli"); ok && dliDB != nil {
		return dliDB
	}
	return db.GetDB()
}

type BDBResponseDTO struct {
	BDB_ID           string  `json:"BDB_ID" gorm:"column:bdb_id"`
	BDB_Tanggal      string  `json:"BDB_Tanggal" gorm:"column:bdb_tanggal"`
	BDB_NamaPengirim string  `json:"BDB_NamaPengirim" gorm:"column:bdb_namapengirim"`
	BDB_AsalName     string  `json:"BDB_AsalName" gorm:"column:bdb_asalname"`
	BDB_AsalTelp     string  `json:"BDB_AsalTelp" gorm:"column:bdb_asaltelp"`
	BDB_TujuanAgenID string  `json:"BDB_TujuanAgenID" gorm:"column:bdb_tujuanagenid"`
	BDB_TujuanNama   string  `json:"BDB_TujuanNama" gorm:"column:bdb_tujuannama"`
	CabangTujuanNama string  `json:"CabangTujuanNama" gorm:"column:cabang_tujuan_nama"`
	BDB_Up           string  `json:"BDB_Up" gorm:"column:bdb_up"`
	BDB_NamaBarang   string  `json:"BDB_NamaBarang" gorm:"column:bdb_namabarang"`
	BDB_JmlUnit      int     `json:"BDB_JmlUnit" gorm:"column:bdb_jmlunit"`
	BDB_JmlPck       int     `json:"BDB_JmlPck" gorm:"column:bdb_jmlpck"`
	BDB_Berat        float64 `json:"BDB_Berat" gorm:"column:bdb_berat"`
	BDB_Beratvol     float64 `json:"BDB_Beratvol" gorm:"column:bdb_beratvol"`
	BDB_Ukuran       string  `json:"BDB_Ukuran" gorm:"column:bdb_ukuran"`
	BDB_Service      string  `json:"BDB_Service" gorm:"column:bdb_service"`
	BDB_Ket          string  `json:"BDB_Ket" gorm:"column:bdb_ket"`
	BDB_PostingYN    string  `json:"BDB_PostingYN" gorm:"column:bdb_postingyn"`
	BDB_AktifYN      string  `json:"BDB_AktifYN" gorm:"column:bdb_aktifyn"`
}

type CreateBDBRequest struct {
	BDB_NamaPengirim string  `json:"BDB_NamaPengirim" binding:"required"`
	BDB_AsalName     string  `json:"BDB_AsalName"`
	BDB_AsalTelp     string  `json:"BDB_AsalTelp"`
	BDB_TujuanAgenID string  `json:"BDB_TujuanAgenID" binding:"required"`
	BDB_TujuanNama   string  `json:"BDB_TujuanNama" binding:"required"`
	BDB_Up           string  `json:"BDB_Up"`
	BDB_NamaBarang   string  `json:"BDB_NamaBarang" binding:"required"`
	BDB_JmlUnit      int     `json:"BDB_JmlUnit"`
	BDB_JmlPck       int     `json:"BDB_JmlPck"`
	BDB_Berat        float64 `json:"BDB_Berat"`
	BDB_Beratvol     float64 `json:"BDB_Beratvol"`
	BDB_Ukuran       string  `json:"BDB_Ukuran"`
	BDB_Service      string  `json:"BDB_Service"`
	BDB_Ket          string  `json:"BDB_Ket"`
	AgenID           string  `json:"agen_id"`
}

// 1. GET /api/marketing/bdb/list
func GetBDBListHandler(c *gin.Context) {
	database := getBDBDatabase(c)

	startDate := strings.TrimSpace(c.Query("start_date"))
	endDate := strings.TrimSpace(c.Query("end_date"))
	bdbID := strings.TrimSpace(c.Query("bdb_id"))
	pengirim := strings.TrimSpace(c.Query("pengirim"))
	service := strings.TrimSpace(c.Query("service"))
	postingYN := strings.TrimSpace(c.Query("posting_yn"))
	limitStr := c.DefaultQuery("limit", "500")
	limit, _ := strconv.Atoi(limitStr)
	if limit <= 0 {
		limit = 500
	}

	query := database.Table("public.mkt_t_ebdb b").
		Select(`
			TRIM(b.bdb_id) AS bdb_id,
			COALESCE(TO_CHAR(b.bdb_tanggal, 'YYYY-MM-DD'), '') AS bdb_tanggal,
			COALESCE(b.bdb_namapengirim, '') AS bdb_namapengirim,
			COALESCE(b.bdb_asalname, '') AS bdb_asalname,
			COALESCE(b.bdb_asaltelp, '') AS bdb_asaltelp,
			COALESCE(b.bdb_tujuanagenid, '') AS bdb_tujuanagenid,
			COALESCE(b.bdb_tujuannama, '') AS bdb_tujuannama,
			COALESCE(ag.agen_nama, b.bdb_tujuanagenid, '-') AS cabang_tujuan_nama,
			COALESCE(b.bdb_up, '') AS bdb_up,
			COALESCE(b.bdb_namabarang, '') AS bdb_namabarang,
			COALESCE(b.bdb_jmlunit, 1) AS bdb_jmlunit,
			COALESCE(b.bdb_jmlpck, 1) AS bdb_jmlpck,
			COALESCE(b.bdb_berat, 0) AS bdb_berat,
			COALESCE(b.bdb_beratvol, 0) AS bdb_beratvol,
			COALESCE(b.bdb_ukuran, '') AS bdb_ukuran,
			COALESCE(b.bdb_service, '1') AS bdb_service,
			COALESCE(to_jsonb(b)->>'bdb_ket', '') AS bdb_ket,
			COALESCE(b.bdb_postingyn, 'N') AS bdb_postingyn,
			COALESCE(b.bdb_aktifyn, 'Y') AS bdb_aktifyn
		`).
		Joins("LEFT JOIN public.glb_m_agen ag ON LPAD(TRIM(ag.agen_id::varchar), 3, '0') = LPAD(TRIM(b.bdb_tujuanagenid::varchar), 3, '0')").
		Where("COALESCE(b.bdb_aktifyn, 'Y') = 'Y'")

	if startDate != "" && endDate != "" {
		query = query.Where("b.bdb_tanggal BETWEEN ? AND ?", startDate+" 00:00:00", endDate+" 23:59:59")
	}
	if bdbID != "" {
		query = query.Where("b.bdb_id ILIKE ?", "%"+bdbID+"%")
	}
	if pengirim != "" {
		query = query.Where("b.bdb_namapengirim ILIKE ?", "%"+pengirim+"%")
	}
	if service != "" {
		query = query.Where("TRIM(b.bdb_service) = ?", service)
	}
	if postingYN != "" {
		query = query.Where("TRIM(b.bdb_postingyn) = ?", postingYN)
	}

	var results []BDBResponseDTO
	if err := query.Order("b.bdb_tanggal DESC, b.bdb_id DESC").Limit(limit).Scan(&results).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal mengambil data BDB: " + err.Error()})
		return
	}
	if results == nil {
		results = []BDBResponseDTO{}
	}

	c.JSON(http.StatusOK, gin.H{"status": "success", "data": results})
}

// 2. POST /api/marketing/bdb/create
func CreateBDBHandler(c *gin.Context) {
	database := getBDBDatabase(c)
	username, _ := c.Get("username")
	userStr := strings.ToUpper(strings.TrimSpace(fmt.Sprintf("%v", username)))
	if userStr == "" || userStr == "<NIL>" {
		userStr = "SYSTEM"
	}

	var req CreateBDBRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Data input tidak lengkap: " + err.Error()})
		return
	}

	// Ambil kode cabang 3 digit dari payload atau token
	agenID := strings.TrimSpace(req.AgenID)
	if agenID == "" {
		if authAgen, exists := c.Get("agen_id"); exists && authAgen != nil {
			agenID = strings.TrimSpace(fmt.Sprintf("%v", authAgen))
		}
	}
	if agenID == "" {
		agenID = "001"
	}
	agenNoZero := strings.TrimLeft(agenID, "0")
	if agenNoZero == "" {
		agenNoZero = "1"
	}
	agen3Digit := fmt.Sprintf("%03s", agenNoZero)
	if len(agen3Digit) > 3 {
		agen3Digit = agen3Digit[len(agen3Digit)-3:]
	}

	// Format nomor BDB: BDB[MM][YY][URUT_4DIGIT] atau [AGEN3][MM][YY][URUT_4DIGIT]
	now := time.Now()
	prefix := fmt.Sprintf("BDB%s%s", now.Format("0106"), agen3Digit)
	var lastID string
	database.Table("public.mkt_t_ebdb").
		Select("TRIM(bdb_id)").
		Where("bdb_id LIKE ?", prefix+"%").
		Order("bdb_id DESC").
		Limit(1).
		Scan(&lastID)

	nextUrut := 1
	if len(lastID) > len(prefix) {
		if num, err := strconv.Atoi(lastID[len(prefix):]); err == nil {
			nextUrut = num + 1
		}
	}
	newBDBID := fmt.Sprintf("%s%04d", prefix, nextUrut)

	jmlUnit := req.BDB_JmlUnit
	if jmlUnit <= 0 {
		jmlUnit = 1
	}
	jmlPck := req.BDB_JmlPck
	if jmlPck <= 0 {
		jmlPck = jmlUnit
	}
	service := strings.TrimSpace(req.BDB_Service)
	if service == "" {
		service = "1"
	}

	// Pastikan kolom bdb_ket tersedia
	database.Exec(`ALTER TABLE public.mkt_t_ebdb ADD COLUMN IF NOT EXISTS bdb_ket TEXT`)

	// Resolve BDB_TujuanAgenID: prioritaskan kecocokan eksak nama cabang di BDB_TujuanNama, lalu BDB_TujuanAgenID
	rawTujuanAgen := strings.TrimSpace(req.BDB_TujuanAgenID)
	rawTujuanNama := strings.TrimSpace(req.BDB_TujuanNama)
	resolvedTujuanAgenID := rawTujuanAgen
	var matchedAgen struct {
		AgenID   string `gorm:"column:agen_id"`
		AgenNama string `gorm:"column:agen_nama"`
	}
	database.Raw(`
		SELECT TRIM(agen_id::varchar) AS agen_id, TRIM(COALESCE(agen_nama, '')) AS agen_nama
		FROM public.glb_m_agen
		WHERE UPPER(TRIM(agen_nama)) = UPPER(TRIM(?))
		   OR TRIM(agen_id::varchar) = TRIM(?)
		   OR TRIM(COALESCE(agen_kode::varchar, '')) = TRIM(?)
		   OR UPPER(TRIM(agen_nama)) = UPPER(TRIM(?))
		ORDER BY 
			CASE 
				WHEN UPPER(TRIM(agen_nama)) = UPPER(TRIM(?)) THEN 0
				WHEN TRIM(agen_id::varchar) = TRIM(?) THEN 1
				ELSE 2 
			END
		LIMIT 1
	`, rawTujuanNama, rawTujuanAgen, rawTujuanAgen, rawTujuanAgen, rawTujuanNama, rawTujuanAgen).Scan(&matchedAgen)

	if matchedAgen.AgenID != "" {
		resolvedTujuanAgenID = matchedAgen.AgenID
		if strings.TrimSpace(req.BDB_TujuanNama) == "" && matchedAgen.AgenNama != "" {
			req.BDB_TujuanNama = matchedAgen.AgenNama
		}
	}

	insertData := map[string]interface{}{
		"bdb_id":           newBDBID,
		"bdb_tanggal":      now,
		"bdb_namapengirim": strings.ToUpper(strings.TrimSpace(req.BDB_NamaPengirim)),
		"bdb_asalname":     strings.ToUpper(strings.TrimSpace(req.BDB_AsalName)),
		"bdb_asaltelp":     strings.TrimSpace(req.BDB_AsalTelp),
		"bdb_tujuanagenid": resolvedTujuanAgenID,
		"bdb_tujuannama":   strings.ToUpper(strings.TrimSpace(req.BDB_TujuanNama)),
		"bdb_up":           strings.ToUpper(strings.TrimSpace(req.BDB_Up)),
		"bdb_namabarang":   strings.ToUpper(strings.TrimSpace(req.BDB_NamaBarang)),
		"bdb_jmlunit":      jmlUnit,
		"bdb_jmlpck":       jmlPck,
		"bdb_berat":        req.BDB_Berat,
		"bdb_beratvol":     req.BDB_Beratvol,
		"bdb_ukuran":       strings.TrimSpace(req.BDB_Ukuran),
		"bdb_service":      service,
		"bdb_ket":          strings.TrimSpace(req.BDB_Ket),
		"bdb_postingyn":    "N",
		"bdb_aktifyn":      "Y",
		"bdb_updateid":     userStr,
		"bdb_updatetime":   now,
	}

	if err := database.Table("public.mkt_t_ebdb").Create(&insertData).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal menyimpan BDB ke database: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": fmt.Sprintf("Resi BDB %s berhasil dibuat!", newBDBID),
		"bdb_id":  newBDBID,
	})
}

// 3. PUT /api/marketing/bdb/update/:id
func UpdateBDBHandler(c *gin.Context) {
	database := getBDBDatabase(c)
	bdbID := strings.TrimSpace(c.Param("id"))
	if bdbID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Nomor BDB wajib diisi"})
		return
	}

	username, _ := c.Get("username")
	userStr := strings.ToUpper(strings.TrimSpace(fmt.Sprintf("%v", username)))
	if userStr == "" || userStr == "<NIL>" {
		userStr = "SYSTEM"
	}

	var req CreateBDBRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Data input tidak lengkap: " + err.Error()})
		return
	}

	rawTujuanAgen := strings.TrimSpace(req.BDB_TujuanAgenID)
	rawTujuanNama := strings.TrimSpace(req.BDB_TujuanNama)
	resolvedTujuanAgenID := rawTujuanAgen
	var matchedAgen struct {
		AgenID   string `gorm:"column:agen_id"`
		AgenNama string `gorm:"column:agen_nama"`
	}
	database.Raw(`
		SELECT TRIM(agen_id::varchar) AS agen_id, TRIM(COALESCE(agen_nama, '')) AS agen_nama
		FROM public.glb_m_agen
		WHERE UPPER(TRIM(agen_nama)) = UPPER(TRIM(?))
		   OR TRIM(agen_id::varchar) = TRIM(?)
		   OR TRIM(COALESCE(agen_kode::varchar, '')) = TRIM(?)
		   OR UPPER(TRIM(agen_nama)) = UPPER(TRIM(?))
		ORDER BY 
			CASE 
				WHEN UPPER(TRIM(agen_nama)) = UPPER(TRIM(?)) THEN 0
				WHEN TRIM(agen_id::varchar) = TRIM(?) THEN 1
				ELSE 2 
			END
		LIMIT 1
	`, rawTujuanNama, rawTujuanAgen, rawTujuanAgen, rawTujuanAgen, rawTujuanNama, rawTujuanAgen).Scan(&matchedAgen)

	if matchedAgen.AgenID != "" {
		resolvedTujuanAgenID = matchedAgen.AgenID
	}

	jmlUnit := req.BDB_JmlUnit
	if jmlUnit <= 0 {
		jmlUnit = 1
	}
	jmlPck := req.BDB_JmlPck
	if jmlPck <= 0 {
		jmlPck = jmlUnit
	}
	service := strings.TrimSpace(req.BDB_Service)
	if service == "" {
		service = "1"
	}

	updateData := map[string]interface{}{
		"bdb_namapengirim": strings.ToUpper(strings.TrimSpace(req.BDB_NamaPengirim)),
		"bdb_asalname":     strings.ToUpper(strings.TrimSpace(req.BDB_AsalName)),
		"bdb_asaltelp":     strings.TrimSpace(req.BDB_AsalTelp),
		"bdb_tujuanagenid": resolvedTujuanAgenID,
		"bdb_tujuannama":   strings.ToUpper(strings.TrimSpace(req.BDB_TujuanNama)),
		"bdb_up":           strings.ToUpper(strings.TrimSpace(req.BDB_Up)),
		"bdb_namabarang":   strings.ToUpper(strings.TrimSpace(req.BDB_NamaBarang)),
		"bdb_jmlunit":      jmlUnit,
		"bdb_jmlpck":       jmlPck,
		"bdb_berat":        req.BDB_Berat,
		"bdb_beratvol":     req.BDB_Beratvol,
		"bdb_ukuran":       strings.TrimSpace(req.BDB_Ukuran),
		"bdb_service":      service,
		"bdb_ket":          strings.TrimSpace(req.BDB_Ket),
		"bdb_updateid":     userStr,
		"bdb_updatetime":   time.Now(),
	}

	res := database.Table("public.mkt_t_ebdb").
		Where("TRIM(bdb_id) = ?", bdbID).
		Updates(updateData)

	if res.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal memperbarui data BDB: " + res.Error.Error()})
		return
	}
	if res.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"status": "error", "message": "Data BDB tidak ditemukan"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": fmt.Sprintf("Resi BDB %s berhasil diperbarui!", bdbID),
	})
}

// 4. DELETE /api/marketing/bdb/:id
func DeleteBDBHandler(c *gin.Context) {
	database := getBDBDatabase(c)
	bdbID := strings.TrimSpace(c.Param("id"))
	if bdbID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Nomor BDB wajib diisi"})
		return
	}

	username, _ := c.Get("username")
	userStr := strings.ToUpper(strings.TrimSpace(fmt.Sprintf("%v", username)))
	if userStr == "" || userStr == "<NIL>" {
		userStr = "SYSTEM"
	}

	res := database.Table("public.mkt_t_ebdb").
		Where("TRIM(bdb_id) = ?", bdbID).
		Updates(map[string]interface{}{
			"bdb_aktifyn":    "N",
			"bdb_updateid":   userStr,
			"bdb_updatetime": time.Now(),
		})

	if res.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal menghapus data BDB: " + res.Error.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": fmt.Sprintf("Resi BDB %s berhasil dihapus!", bdbID),
	})
}
