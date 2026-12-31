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

// PembayaranVendorListModel Struct Tampilan Tabel Pembayaran Vendor
type PembayaranVendorListModel struct {
	TPayHNo         string  `json:"tpayh_no" gorm:"column:tpayh_no"`
	TPayHCBID       string  `json:"tpayh_cbid" gorm:"column:tpayh_cbid"`
	NoInvoice       string  `json:"no_invoice" gorm:"column:no_invoice"`
	NoKwitansi      string  `json:"no_kwitansi" gorm:"column:no_kwitansi"`
	TPayHTanggal    string  `json:"tpayh_tanggal" gorm:"column:tpayh_tanggal"`
	TPayHVendName   string  `json:"tpayh_vendname" gorm:"column:tpayh_vendname"`
	TotalDPP        float64 `json:"total_dpp" gorm:"column:total_dpp"`
	TotalHarusBayar float64 `json:"total_harus_bayar" gorm:"column:total_harus_bayar"`
	TPayHKeterangan string  `json:"tpayh_keterangan" gorm:"column:tpayh_keterangan"`
	TPayHDeleteYN   string  `json:"tpayh_deleteyn" gorm:"column:tpayh_deleteyn"`
	TPayHTJurHNo    string  `json:"tpayh_tjurhno" gorm:"column:tpayh_tjurhno"`
	TPayHPostingYN  string  `json:"tpayh_postingyn" gorm:"column:tpayh_postingyn"`
}

// CreatePembayaranVendorReq DTO Request Input Pembayaran Vendor
type CreatePembayaranVendorReq struct {
	TPayHNo         string                       `json:"tpayh_no"`
	TPayHCBID       string                       `json:"tpayh_cbid"`
	TPayHTanggal    string                       `json:"tpayh_tanggal" binding:"required"`
	TPayHVendID     string                       `json:"tpayh_vendid"`
	TPayHVendName   string                       `json:"tpayh_vendname" binding:"required"`
	TPayHKeterangan string                       `json:"tpayh_keterangan"`
	TotalDPP        float64                      `json:"total_dpp"`
	NilaiPPN        float64                      `json:"nilai_ppn"`
	NilaiPPH        float64                      `json:"nilai_pph"`
	Details         []PembayaranVendorDetailItem `json:"details"`
}

// VendorOptionModel Struct Dropdown Vendor
type VendorOptionModel struct {
	VendID   string `json:"vend_id" gorm:"column:vend_id"`
	VendName string `json:"vend_name" gorm:"column:vend_name"`
}

type PembayaranVendorDetailItem struct {
	InvoiceID string  `json:"invoice_id" binding:"required"`
	Nilai     float64 `json:"nilai" binding:"required"`
}

func getPembayaranVendorDB(c *gin.Context) *gorm.DB {
	ptID, _ := c.Get("pt_id")
	if database, ok := db.ResolveDB(fmt.Sprintf("%v", ptID)); ok {
		return database
	}
	return db.GetDB()
}

func normalizeCabangID(raw string) string {
	s := strings.ToUpper(strings.TrimSpace(raw))
	if s == "" || s == "ALL" || strings.Contains(s, "PUSAT") {
		return "001"
	}

	digits := ""
	for _, r := range s {
		if r >= '0' && r <= '9' {
			digits += string(r)
		}
	}

	if digits == "" {
		return "001"
	}
	if n, err := strconv.Atoi(digits); err == nil {
		return fmt.Sprintf("%03d", n)
	}
	return "001"
}

// =========================================================================
// 1. GET /api/gl/pembayaran-vendor (READ LIST PEMBAYARAN VENDOR)
// =========================================================================
func GetPembayaranVendorListHandler(c *gin.Context) {
	database := getPembayaranVendorDB(c)

	startDate := c.Query("start_date")
	endDate := c.Query("end_date")
	vendName := c.Query("vend_name")
	noPayment := c.Query("no_payment")
	noKwitansi := c.Query("no_kwitansi")
	noInvoice := c.Query("no_invoice")
	postingYN := c.Query("posting_yn")
	showDeleted := c.Query("show_deleted") // Opsional: 'Y' / 'N'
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

	query := database.Table("public.gl_t_pembayaranvendorh h").
		Select(`
			h.tpayh_no, 
			COALESCE(CAST(h.tpayh_cbid AS VARCHAR), '1') AS tpayh_cbid, 
			TO_CHAR(h.tpayh_tanggal, 'YYYY-MM-DD') AS tpayh_tanggal, 
			COALESCE(h.tpayh_vendname, '-') AS tpayh_vendname, 
			COALESCE(h.tpayh_keterangan, '-') AS tpayh_keterangan, 
			COALESCE(h.tpayh_deleteyn, 'N') AS tpayh_deleteyn, 
			COALESCE(h.tpayh_tjurhno, '-') AS tpayh_tjurhno, 
			COALESCE(h.tpayh_postingyn, 'N') AS tpayh_postingyn, 
			COALESCE(SUM(d.trectd_nilai), h.tpayh_total, 0) AS total_dpp,
			(COALESCE(SUM(d.trectd_nilai), h.tpayh_total, 0) + COALESCE(h.tpayh_ppn, 0) - COALESCE(h.tpayh_pph, 0)) AS total_harus_bayar,
			COALESCE(STRING_AGG(DISTINCT d.trectd_aptivhid, ', '), '') AS no_invoice,
			COALESCE(STRING_AGG(DISTINCT iv.aptivh_nokw, ', '), '-') AS no_kwitansi
		`).
		Joins("LEFT JOIN public.gl_t_pembayaranvendord d ON TRIM(BOTH FROM CAST(h.tpayh_no AS VARCHAR)) = TRIM(BOTH FROM CAST(d.trectd_tpayhno AS VARCHAR))").
		Joins("LEFT JOIN public.apt_t_invoicevendorh iv ON TRIM(BOTH FROM CAST(d.trectd_aptivhid AS VARCHAR)) = TRIM(BOTH FROM CAST(iv.aptivh_id AS VARCHAR))").
		Where("COALESCE(h.tpayh_no, '') <> ''")

	cbID := strings.TrimSpace(c.Query("cbid"))
	if cbID != "" && strings.ToUpper(cbID) != "ALL" {
		cbPad := normalizeCabangID(cbID)
		query = query.Where(
			"(LPAD(REGEXP_REPLACE(COALESCE(CAST(h.tpayh_cbid AS VARCHAR), ''), '[^0-9]', '', 'g'), 3, '0') = ? OR LEFT(TRIM(h.tpayh_no), 3) = ? OR LEFT(TRIM(d.trectd_aptivhid), 3) = ?)",
			cbPad, cbPad, cbPad,
		)
	}
	// 🌟 Sembunyikan transaksi BATAL / VOID secara default jika show_deleted != 'Y'
	if showDeleted != "Y" {
		query = query.Where("COALESCE(h.tpayh_deleteyn, 'N') = 'N'")
	}

	if startDate != "" && endDate != "" {
		query = query.Where("h.tpayh_tanggal BETWEEN ? AND ?", startDate+" 00:00:00", endDate+" 23:59:59")
	}
	if vendName != "" {
		query = query.Where("TRIM(h.tpayh_vendname) ILIKE ?", "%"+strings.TrimSpace(vendName)+"%")
	}
	if noPayment != "" {
		query = query.Where("h.tpayh_no ILIKE ?", "%"+noPayment+"%")
	}
	if postingYN != "" {
		query = query.Where("h.tpayh_postingyn ILIKE ?", "%"+postingYN+"%")
	}
	if noInvoice != "" {
		query = query.Where("d.trectd_aptivhid ILIKE ?", "%"+noInvoice+"%")
	}
	if noKwitansi != "" {
		query = query.Where("iv.aptivh_nokw ILIKE ?", "%"+noKwitansi+"%")
	}

	query = query.Group("h.tpayh_no, h.tpayh_cbid, h.tpayh_tanggal, h.tpayh_vendname, h.tpayh_keterangan, h.tpayh_deleteyn, h.tpayh_tjurhno, h.tpayh_postingyn, h.tpayh_total, h.tpayh_ppn, h.tpayh_pph")

	var totalRecords int64
	database.Table("(?) AS count_tbl", query).Count(&totalRecords)

	var list []PembayaranVendorListModel
	err := query.Order("h.tpayh_tanggal DESC, h.tpayh_no DESC").Limit(limit).Offset(offset).Scan(&list).Error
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

// =========================================================================
// 2. POST /api/gl/pembayaran-vendor/create (SAVE PEMBAYARAN VENDOR)
// =========================================================================
func CreatePembayaranVendorHandler(c *gin.Context) {
	database := getPembayaranVendorDB(c)
	userID, _ := c.Get("username")

	var req CreatePembayaranVendorReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
		return
	}

	if req.TPayHNo == "" {
		req.TPayHNo = fmt.Sprintf("VP%s%04d", time.Now().Format("020121"), time.Now().Unix()%10000)
	}

	// 🌟 Parsing aman Kode Cabang agar tidak menyebabkan 'numeric field overflow'
	cbIDVal := normalizeCabangID(req.TPayHCBID)

	// Cek Closing Akhir Bulan (adopsi p-gl_t_pembayaranvendor_a.asp)
	tglParsed, _ := time.Parse("2006-01-02", req.TPayHTanggal)
	var closingCount int64
	database.Table("public.glb_m_closing").
		Where("bulan = ? AND tahun = ? AND CAST(agenid AS VARCHAR) = ?", int(tglParsed.Month()), tglParsed.Year(), cbIDVal).
		Count(&closingCount)
	if closingCount > 0 {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Transaksi Untuk Periode Ini Sudah DiClosing"})
		return
	}

	insertHeader := map[string]interface{}{
		"tpayh_no":         strings.TrimSpace(req.TPayHNo),
		"tpayh_cbid":       cbIDVal,
		"tpayh_tanggal":    req.TPayHTanggal + " " + time.Now().Format("15:04:05"),
		"tpayh_vendid":     strings.TrimSpace(req.TPayHVendID), // <-- dipindah ke dalam map
		"tpayh_vendname":   strings.TrimSpace(req.TPayHVendName),
		"tpayh_total":      req.TotalDPP,
		"tpayh_ppn":        req.NilaiPPN,
		"tpayh_pph":        req.NilaiPPH,
		"tpayh_keterangan": req.TPayHKeterangan,
		"tpayh_deleteyn":   "N",
		"tpayh_postingyn":  "N",
		"tpayh_printyn":    "N",
		"tpayh_updateid":   fmt.Sprintf("%v", userID),
		"tpayh_updatetime": time.Now(),
	}

	tx := database.Begin()
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
		}
	}()

	if err := tx.Table("public.gl_t_pembayaranvendorh").Create(insertHeader).Error; err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal menyimpan Pembayaran Vendor: " + err.Error()})
		return
	}

	// Insert detail per invoice SETELAH header berhasil disimpan
	for _, item := range req.Details {
		if strings.TrimSpace(item.InvoiceID) != "" {
			if err := tx.Table("public.gl_t_pembayaranvendord").Create(map[string]interface{}{
				"trectd_tpayhno":  strings.TrimSpace(req.TPayHNo),
				"trectd_aptivhid": strings.TrimSpace(item.InvoiceID),
				"trectd_nilai":    item.Nilai,
			}).Error; err != nil {
				tx.Rollback()
				c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal menyimpan detail invoice: " + err.Error()})
				return
			}
		}
	}

	tx.Commit()
	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": "Pembayaran Vendor Berhasil Disimpan!",
	})
}

// =========================================================================
// 3. DELETE /api/gl/pembayaran-vendor/:id (SOFT DELETE / VOID PEMBAYARAN)
// =========================================================================
func DeletePembayaranVendorHandler(c *gin.Context) {
	noPayment := c.Param("id")
	database := getPembayaranVendorDB(c)

	var checkHeader struct {
		PostingYN string `gorm:"column:tpayh_postingyn"`
		TJurHNo   string `gorm:"column:tpayh_tjurhno"`
	}
	database.Table("public.gl_t_pembayaranvendorh").
		Select("COALESCE(tpayh_postingyn, 'N') AS tpayh_postingyn, COALESCE(tpayh_tjurhno, '') AS tpayh_tjurhno").
		Where("tpayh_no = ?", noPayment).
		Scan(&checkHeader)

	if checkHeader.PostingYN == "Y" || strings.TrimSpace(checkHeader.TJurHNo) != "" {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Transaksi tidak dapat dibatalkan karena sudah di-posting atau memiliki No. Jurnal!"})
		return
	}

	err := database.Table("public.gl_t_pembayaranvendorh").
		Where("tpayh_no = ?", noPayment).
		Update("tpayh_deleteyn", "Y").Error

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal membatalkan transaksi: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": fmt.Sprintf("Transaksi Pembayaran Vendor No %s berhasil dibatalkan!", noPayment),
	})
}

// =========================================================================
// 4. GET /api/gl/pembayaran-vendor/vendor-options (LIST DROPDOWN VENDOR)
// =========================================================================
func GetVendorOptionsHandler(c *gin.Context) {
	database := getPembayaranVendorDB(c)

	var list []VendorOptionModel
	err := database.Table("public.mkt_m_vendor").
		Select("COALESCE(vend_id, '') AS vend_id, TRIM(vend_name) AS vend_name").
		Where("COALESCE(vend_name, '') <> '' AND COALESCE(vend_aktifyn, 'Y') = 'Y'").
		Order("vend_name ASC").
		Scan(&list).Error

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status": "success",
		"data":   list,
	})
}

// =========================================================================
// 5. PUT /api/gl/pembayaran-vendor/update (UPDATE PEMBAYARAN VENDOR)
// =========================================================================
func UpdatePembayaranVendorHandler(c *gin.Context) {
	database := getPembayaranVendorDB(c)
	userID, _ := c.Get("username")

	var req CreatePembayaranVendorReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
		return
	}

	if strings.TrimSpace(req.TPayHNo) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Nomor Pembayaran tidak boleh kosong saat update!"})
		return
	}

	// Parsing aman Kode Cabang
	cbIDVal := normalizeCabangID(req.TPayHCBID)

	var existing struct {
		PostingYN string `gorm:"column:tpayh_postingyn"`
		DeleteYN  string `gorm:"column:tpayh_deleteyn"`
	}
	database.Table("public.gl_t_pembayaranvendorh").
		Select("COALESCE(tpayh_postingyn,'N') AS tpayh_postingyn, COALESCE(tpayh_deleteyn,'N') AS tpayh_deleteyn").
		Where("tpayh_no = ?", strings.TrimSpace(req.TPayHNo)).
		Scan(&existing)

	if existing.PostingYN == "Y" || existing.DeleteYN == "Y" {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Transaksi sudah di-posting atau dibatalkan, tidak dapat diubah!"})
		return
	}

	// 1. Update Header
	updateHeader := map[string]interface{}{
		"tpayh_cbid":       cbIDVal,
		"tpayh_tanggal":    req.TPayHTanggal + " " + time.Now().Format("15:04:05"),
		"tpayh_vendid":     strings.TrimSpace(req.TPayHVendID),
		"tpayh_vendname":   strings.TrimSpace(req.TPayHVendName),
		"tpayh_total":      req.TotalDPP,
		"tpayh_ppn":        req.NilaiPPN,
		"tpayh_pph":        req.NilaiPPH,
		"tpayh_keterangan": req.TPayHKeterangan,
		"tpayh_updateid":   fmt.Sprintf("%v", userID),
		"tpayh_updatetime": time.Now(),
	}

	err := database.Table("public.gl_t_pembayaranvendorh").
		Where("tpayh_no = ?", strings.TrimSpace(req.TPayHNo)).
		Updates(updateHeader).Error

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal mengupdate Pembayaran Vendor: " + err.Error()})
		return
	}

	// 2. Hapus detail lama & Insert ulang detail baru
	database.Table("public.gl_t_pembayaranvendord").
		Where("trectd_tpayhno = ?", strings.TrimSpace(req.TPayHNo)).
		Delete(nil)

	for _, item := range req.Details {
		if strings.TrimSpace(item.InvoiceID) != "" {
			database.Table("public.gl_t_pembayaranvendord").Create(map[string]interface{}{
				"trectd_tpayhno":  strings.TrimSpace(req.TPayHNo),
				"trectd_aptivhid": strings.TrimSpace(item.InvoiceID),
				"trectd_nilai":    item.Nilai,
			})
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": "Pembayaran Vendor Berhasil Diperbarui!",
	})
}

// 6. GET /api/gl/pembayaran-vendor/invoices (Invoice Picker)
func GetVendorInvoicesHandler(c *gin.Context) {
	database := getPembayaranVendorDB(c)
	vendID := c.Query("vend_id")
	cbID := strings.TrimSpace(c.Query("cbid"))
	startDate := c.Query("start_date")
	endDate := c.Query("end_date")
	bypassDate := c.Query("bypass_date")

	query := database.Table("public.apt_t_invoicevendorh").
		Select(`
            aptivh_id,
            TO_CHAR(aptivh_tanggal, 'YYYY-MM-DD') AS tanggal,
            COALESCE(aptivh_nokw, '-') AS no_kwitansi,
            COALESCE(aptivh_keterangan, '-') AS keterangan,
            COALESCE(aptivh_total, 0) AS total,
            COALESCE(aptivh_terbayar, 0) AS terbayar,
            (COALESCE(aptivh_total, 0) - COALESCE(aptivh_terbayar, 0)) AS sisa,
            COALESCE(aptivh_ppn, 0) AS ppn,
            COALESCE(aptivh_pph, 0) AS pph,
            COALESCE(aptivh_taxlain, 0) AS tax_lain
        `).
		Where("COALESCE(aptivh_delete, 'N') = 'N' AND (COALESCE(aptivh_total, 0) - COALESCE(aptivh_terbayar, 0)) > 0")

	if vendID != "" {
		query = query.Where("TRIM(aptivh_vendid) = ?", strings.TrimSpace(vendID))
	}
	if bypassDate != "true" && startDate != "" && endDate != "" {
		query = query.Where("aptivh_tanggal BETWEEN ? AND ?", startDate+" 00:00:00", endDate+" 23:59:59")
	}

	if cbID != "" && strings.ToUpper(cbID) != "ALL" {
		cbPad := normalizeCabangID(cbID)
		query = query.Where("LEFT(TRIM(aptivh_id), 3) = ?", cbPad)
	}

	var results []map[string]interface{}
	if err := query.Order("aptivh_tanggal DESC").Scan(&results).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "success", "data": results})
}

// 7. GET /api/gl/pembayaran-vendor/:id/print (Update PrintYN='Y' & Ambil Detail + Jurnal)
func PrintPembayaranVendorHandler(c *gin.Context) {
	database := getPembayaranVendorDB(c)
	userID, _ := c.Get("username")
	payNo := strings.TrimSpace(c.Query("no"))
	if payNo == "" {
		payNo = strings.TrimSpace(c.Param("id"))
	}

	// Update status print
	database.Table("public.gl_t_pembayaranvendorh").
		Where("tpayh_no = ?", payNo).
		Updates(map[string]interface{}{
			"tpayh_printyn":    "Y",
			"tpayh_updateid":   fmt.Sprintf("%v", userID),
			"tpayh_updatetime": time.Now(),
		})

	var header map[string]interface{}
	database.Table("public.gl_t_pembayaranvendorh").
		Where("tpayh_no = ?", payNo).
		Take(&header)

	details := make([]map[string]interface{}, 0)
	database.Table("public.gl_t_pembayaranvendord d").
		Select("d.trectd_aptivhid, d.trectd_nilai, TO_CHAR(iv.aptivh_tanggal, 'YYYY-MM-DD') AS aptivh_tanggal, iv.aptivh_keterangan, iv.aptivh_total, COALESCE(iv.aptivh_ppn,0) AS aptivh_ppn, COALESCE(iv.aptivh_pph,0) AS aptivh_pph").
		Joins("INNER JOIN public.apt_t_invoicevendorh iv ON iv.aptivh_id = d.trectd_aptivhid").
		Where("d.trectd_tpayhno = ?", payNo).
		Order("iv.aptivh_tanggal ASC").
		Scan(&details)

	jurnal := make([]map[string]interface{}, 0)
	postingYN := strings.ToUpper(strings.TrimSpace(fmt.Sprintf("%v", header["tpayh_postingyn"])))
	jurNo := strings.TrimSpace(fmt.Sprintf("%v", header["tpayh_tjurhno"]))

	if postingYN == "Y" && jurNo != "" && jurNo != "<nil>" && jurNo != "-" {
		err := database.Raw(`
			SELECT
				d.tjurd_acccode,
				COALESCE(CAST(d.tjurd_agenid AS VARCHAR), '1') AS tjurd_agenid,
				COALESCE(ca.ca_name, '') AS acc_name,
				COALESCE(d.tjurd_keterangan, '') AS tjurd_keterangan,
				COALESCE(d.tjurd_debet, 0) AS tjurd_debet,
				COALESCE(d.tjurd_kredit, 0) AS tjurd_kredit
			FROM public.gl_t_jurnald d
			LEFT JOIN public.gl_m_chartaccount ca ON TRIM(CAST(ca.ca_id AS VARCHAR)) = TRIM(CAST(d.tjurd_acccode AS VARCHAR))
			WHERE TRIM(CAST(d.tjurd_tjurhno AS VARCHAR)) = TRIM(?)
			ORDER BY d.tjurd_acccode ASC
		`, jurNo).Scan(&jurnal).Error
		if err != nil {
			fmt.Printf("[PRINT JURNAL ERROR] payNo=%s jurNo=%s err=%v\n", payNo, jurNo, err)
		}
	}
	fmt.Printf("[PRINT JURNAL] payNo=%s posting=%s jurNo=%s rows=%d\n", payNo, postingYN, jurNo, len(jurnal))

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"header":  header,
		"details": details,
		"jurnal":  jurnal,
	})
}

// 8. POST /api/gl/pembayaran-vendor/:id/posting
func PostingPembayaranVendorHandler(c *gin.Context) {
	database := getPembayaranVendorDB(c)
	userID, _ := c.Get("username")
	payNo := strings.TrimSpace(c.Param("id"))

	tx := database.Begin()
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
		}
	}()

	// 1. Ambil header + totalBayar
	var header struct {
		TPayHNo      string    `gorm:"column:tpayh_no"`
		TPayHTanggal time.Time `gorm:"column:tpayh_tanggal"`
		TPayHCBID    string    `gorm:"column:tpayh_cbid"`
		VendID       string    `gorm:"column:tpayh_vendid"`
		VendName     string    `gorm:"column:tpayh_vendname"`
		Keterangan   string    `gorm:"column:tpayh_keterangan"`
		PostingYN    string    `gorm:"column:tpayh_postingyn"`
		DeleteYN     string    `gorm:"column:tpayh_deleteyn"`
		TotalBayar   float64   `gorm:"column:total_bayar"`
	}
	if err := tx.Table("public.gl_t_pembayaranvendorh h").
		Select(`
			h.tpayh_no, h.tpayh_tanggal,
			COALESCE(CAST(h.tpayh_cbid AS VARCHAR), '1') AS tpayh_cbid,
			COALESCE(h.tpayh_vendid, '') AS tpayh_vendid,
			COALESCE(h.tpayh_vendname, '') AS tpayh_vendname,
			COALESCE(h.tpayh_keterangan, '') AS tpayh_keterangan,
			COALESCE(h.tpayh_postingyn, 'N') AS tpayh_postingyn,
			COALESCE(h.tpayh_deleteyn, 'N') AS tpayh_deleteyn,
			COALESCE(SUM(d.trectd_nilai), 0) AS total_bayar
		`).
		Joins("LEFT JOIN public.gl_t_pembayaranvendord d ON h.tpayh_no = d.trectd_tpayhno").
		Where("h.tpayh_no = ?", payNo).
		Group("h.tpayh_no, h.tpayh_tanggal, h.tpayh_cbid, h.tpayh_vendid, h.tpayh_vendname, h.tpayh_keterangan, h.tpayh_postingyn, h.tpayh_deleteyn").
		Take(&header).Error; err != nil {
		tx.Rollback()
		c.JSON(http.StatusNotFound, gin.H{"status": "error", "message": "Data pembayaran vendor tidak ditemukan"})
		return
	}

	if header.DeleteYN == "Y" {
		tx.Rollback()
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Transaksi sudah dibatalkan, tidak bisa di-posting"})
		return
	}
	if header.PostingYN == "Y" {
		tx.Rollback()
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Transaksi sudah diposting"})
		return
	}

	// 2. Cek Closing Akhir Bulan
	var closingCount int64
	tx.Table("public.glb_m_closing").
		Where("bulan = ? AND tahun = ? AND CAST(agenid AS VARCHAR) = ?",
			int(header.TPayHTanggal.Month()), header.TPayHTanggal.Year(), header.TPayHCBID).
		Count(&closingCount)
	if closingCount > 0 {
		tx.Rollback()
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Transaksi Untuk Periode Ini Sudah DiClosing"})
		return
	}

	// 3. Hitung PPh 23 (hanya untuk invoice yang belum pernah dibayar di pembayaran lain yang sudah posting)
	var pphCredit float64
	tx.Raw(`
		SELECT COALESCE(SUM((h.aptivh_pph / 100.0) * h.aptivh_total), 0)
		FROM public.gl_t_pembayaranvendord d
		INNER JOIN public.apt_t_invoicevendorh h ON h.aptivh_id = d.trectd_aptivhid
		WHERE d.trectd_tpayhno = ?
		AND NOT EXISTS (
			SELECT 1 FROM public.gl_t_pembayaranvendord d2
			INNER JOIN public.gl_t_pembayaranvendorh h2 ON h2.tpayh_no = d2.trectd_tpayhno
			WHERE d2.trectd_aptivhid = d.trectd_aptivhid
			AND h2.tpayh_postingyn = 'Y'
			AND h2.tpayh_no <> ?
		)
	`, payNo, payNo).Scan(&pphCredit)

	// 4. Generate nomor jurnal: YYMM + kdcbg (3 digit nol di depan) + "K" + 5 digit urut
	kdcbg := normalizeCabangID(header.TPayHCBID)
	tipeJur := "K"
	bl := fmt.Sprintf("%02d", int(header.TPayHTanggal.Month()))
	th := fmt.Sprintf("%02d", header.TPayHTanggal.Year()%100)

	var lastJurNo string
	tx.Table("public.gl_t_jurnalh").
		Select("tjurh_no").
		Where("SUBSTRING(tjurh_no, 5, 3) = ? AND SUBSTRING(tjurh_no, 3, 2) = ? AND LEFT(tjurh_no, 2) = ? AND SUBSTRING(tjurh_no, 8, 1) = ?",
			kdcbg, bl, th, tipeJur).
		Order("tjurh_no DESC").
		Limit(1).
		Scan(&lastJurNo)

	seq := 1
	if len(lastJurNo) >= 13 {
		if n, err := strconv.Atoi(lastJurNo[len(lastJurNo)-5:]); err == nil {
			seq = n + 1
		}
	}
	jurno := fmt.Sprintf("%s%s%s%s%05d", th, bl, kdcbg, tipeJur, seq)

	// 5. Insert GL_T_JurnalH
	ketHeader := fmt.Sprintf("Pembayaran Vendor %s %s", header.VendID, header.VendName)
	if len(ketHeader) > 100 {
		ketHeader = ketHeader[:100]
	}
	if err := tx.Table("public.gl_t_jurnalh").Create(map[string]interface{}{
		"tjurh_no":         jurno,
		"tjurh_tanggal":    header.TPayHTanggal.Format("2006-01-02"),
		"tjurh_keterangan": ketHeader,
		"tjurh_type":       tipeJur,
		"tjurh_deleteyn":   "N",
		"tjurh_postyn":     "N",
		"tjurh_susutyn":    "N",
		"tjurh_postingyn":  "N",
		"tjurh_updateid":   fmt.Sprintf("%v", userID),
		"tjurh_updatetime": time.Now(),
	}).Error; err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal insert Jurnal Header: " + err.Error()})
		return
	}

	// 6. Insert GL_T_JurnalD
	ketDetail := header.Keterangan
	if len(ketDetail) > 100 {
		ketDetail = ketDetail[:100]
	}
	cashCredit := header.TotalBayar
	apDebit := header.TotalBayar + pphCredit

	// Debit Utang Usaha (B101010100)
	if err := tx.Table("public.gl_t_jurnald").Create(map[string]interface{}{
		"tjurd_tjurhno":    jurno,
		"tjurd_acccode":    "B101010100",
		"tjurd_agenid":     kdcbg,
		"tjurd_keterangan": ketDetail,
		"tjurd_debet":      apDebit,
		"tjurd_kredit":     0,
	}).Error; err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal insert Debit Utang Usaha: " + err.Error()})
		return
	}

	// Kredit Giro BCA (A101020001)
	if err := tx.Table("public.gl_t_jurnald").Create(map[string]interface{}{
		"tjurd_tjurhno":    jurno,
		"tjurd_acccode":    "A101020001",
		"tjurd_agenid":     kdcbg,
		"tjurd_keterangan": ketDetail,
		"tjurd_debet":      0,
		"tjurd_kredit":     cashCredit,
	}).Error; err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal insert Kredit Giro BCA: " + err.Error()})
		return
	}

	// Kredit Utang PPh 23 (B102010300) jika > 0
	if pphCredit > 0 {
		if err := tx.Table("public.gl_t_jurnald").Create(map[string]interface{}{
			"tjurd_tjurhno":    jurno,
			"tjurd_acccode":    "B102010300",
			"tjurd_agenid":     kdcbg,
			"tjurd_keterangan": ketDetail,
			"tjurd_debet":      0,
			"tjurd_kredit":     pphCredit,
		}).Error; err != nil {
			tx.Rollback()
			c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal insert Kredit Utang PPh 23: " + err.Error()})
			return
		}
	}

	// 6b. Update nilai terbayar pada invoice vendor (sinkron dengan Unposting & Invoice Picker)
	var details []struct {
		InvID string  `gorm:"column:trectd_aptivhid"`
		Nilai float64 `gorm:"column:trectd_nilai"`
	}
	tx.Table("public.gl_t_pembayaranvendord").
		Select("trectd_aptivhid, COALESCE(trectd_nilai,0) AS trectd_nilai").
		Where("trectd_tpayhno = ?", payNo).
		Scan(&details)

	for _, d := range details {
		if err := tx.Exec(`
			UPDATE public.apt_t_invoicevendorh
			SET aptivh_terbayar = COALESCE(aptivh_terbayar, 0) + ?
			WHERE aptivh_id = ?`, d.Nilai, d.InvID).Error; err != nil {
			tx.Rollback()
			c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal update nilai terbayar invoice: " + err.Error()})
			return
		}
	}

	// 7. Update flag posting header
	if err := tx.Table("public.gl_t_pembayaranvendorh").
		Where("tpayh_no = ?", payNo).
		Updates(map[string]interface{}{
			"tpayh_postingyn":  "Y",
			"tpayh_tjurhno":    jurno,
			"tpayh_updateid":   fmt.Sprintf("%v", userID),
			"tpayh_updatetime": time.Now(),
		}).Error; err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal update status posting: " + err.Error()})
		return
	}

	tx.Commit()
	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": "Posting berhasil. No Jurnal: " + jurno,
		"jurno":   jurno,
	})
}

// 9. POST /api/gl/pembayaran-vendor/:id/unposting
func UnpostingPembayaranVendorHandler(c *gin.Context) {
	database := getPembayaranVendorDB(c)
	userID, _ := c.Get("username")
	payNo := strings.TrimSpace(c.Param("id"))

	tx := database.Begin()
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
		}
	}()

	var header struct {
		TPayHNo      string    `gorm:"column:tpayh_no"`
		TPayHTanggal time.Time `gorm:"column:tpayh_tanggal"`
		TPayHCBID    string    `gorm:"column:tpayh_cbid"`
		PostingYN    string    `gorm:"column:tpayh_postingyn"`
		TJurHNo      string    `gorm:"column:tpayh_tjurhno"`
	}
	if err := tx.Table("public.gl_t_pembayaranvendorh").
		Select("tpayh_no, tpayh_tanggal, CAST(tpayh_cbid AS VARCHAR) AS tpayh_cbid, COALESCE(tpayh_postingyn,'N') AS tpayh_postingyn, COALESCE(tpayh_tjurhno,'') AS tpayh_tjurhno").
		Where("tpayh_no = ?", payNo).
		Take(&header).Error; err != nil {
		tx.Rollback()
		c.JSON(http.StatusNotFound, gin.H{"status": "error", "message": "Data pembayaran vendor tidak ditemukan"})
		return
	}

	if header.PostingYN != "Y" {
		tx.Rollback()
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Transaksi belum di-posting"})
		return
	}

	// Cek Closing Akhir Bulan
	var closingCount int64
	tx.Table("public.glb_m_closing").
		Where("bulan = ? AND tahun = ? AND CAST(agenid AS VARCHAR) = ?",
			int(header.TPayHTanggal.Month()), header.TPayHTanggal.Year(), header.TPayHCBID).
		Count(&closingCount)
	if closingCount > 0 {
		tx.Rollback()
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Periode sudah di-closing, tidak dapat unposting"})
		return
	}

	// Kurangi kembali aptivh_terbayar
	var details []struct {
		InvID string  `gorm:"column:trectd_aptivhid"`
		Nilai float64 `gorm:"column:trectd_nilai"`
	}
	tx.Table("public.gl_t_pembayaranvendord").
		Select("trectd_aptivhid, COALESCE(trectd_nilai,0) AS trectd_nilai").
		Where("trectd_tpayhno = ?", payNo).
		Scan(&details)

	for _, d := range details {
		if err := tx.Exec(`
			UPDATE public.apt_t_invoicevendorh
			SET aptivh_terbayar = GREATEST(COALESCE(aptivh_terbayar, 0) - ?, 0)
			WHERE aptivh_id = ?`, d.Nilai, d.InvID).Error; err != nil {
			tx.Rollback()
			c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal rollback nilai terbayar invoice: " + err.Error()})
			return
		}
	}

	// Hapus detail jurnal jika ada
	if strings.TrimSpace(header.TJurHNo) == "" {
		tx.Rollback()
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Tidak ada nomor jurnal untuk di-unposting"})
		return
	}

	// Hapus detail jurnal
	if err := tx.Table("public.gl_t_jurnald").Where("tjurd_tjurhno = ?", header.TJurHNo).Delete(nil).Error; err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal hapus detail jurnal: " + err.Error()})
		return
	}

	// Tandai keterangan JurnalH dengan " - BATAL" (tidak dihapus)
	if err := tx.Exec(`
		UPDATE public.gl_t_jurnalh
		SET tjurh_keterangan = CASE
			WHEN RIGHT(RTRIM(tjurh_keterangan), 8) = ' - BATAL' THEN tjurh_keterangan
			ELSE RTRIM(tjurh_keterangan) || ' - BATAL'
		END,
		tjurh_updateid = ?,
		tjurh_updatetime = NOW()
		WHERE tjurh_no = ?
	`, fmt.Sprintf("%v", userID), header.TJurHNo).Error; err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal update keterangan jurnal batal: " + err.Error()})
		return
	}

	if err := tx.Table("public.gl_t_pembayaranvendorh").
		Where("tpayh_no = ?", payNo).
		Updates(map[string]interface{}{
			"tpayh_postingyn":  "N",
			"tpayh_tjurhno":    "",
			"tpayh_updateid":   fmt.Sprintf("%v", userID),
			"tpayh_updatetime": time.Now(),
		}).Error; err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal update status unposting: " + err.Error()})
		return
	}

	tx.Commit()
	c.JSON(http.StatusOK, gin.H{"status": "success", "message": "Pembayaran Vendor berhasil di-unposting!"})
}

// 10. GET /api/gl/pembayaran-vendor/:id (LOAD HEADER + DETAIL INVOICE UNTUK EDIT)
func GetPembayaranVendorDetailHandler(c *gin.Context) {
	database := getPembayaranVendorDB(c)
	payNo := strings.TrimSpace(c.Param("id"))

	var header struct {
		TPayHNo         string  `json:"tpayh_no" gorm:"column:tpayh_no"`
		TPayHCBID       string  `json:"tpayh_cbid" gorm:"column:tpayh_cbid"`
		TPayHTanggal    string  `json:"tpayh_tanggal" gorm:"column:tpayh_tanggal"`
		TPayHVendID     string  `json:"tpayh_vendid" gorm:"column:tpayh_vendid"`
		TPayHVendName   string  `json:"tpayh_vendname" gorm:"column:tpayh_vendname"`
		TPayHKeterangan string  `json:"tpayh_keterangan" gorm:"column:tpayh_keterangan"`
		TotalDPP        float64 `json:"total_dpp" gorm:"column:total_dpp"`
		NilaiPPN        float64 `json:"nilai_ppn" gorm:"column:nilai_ppn"`
		NilaiPPH        float64 `json:"nilai_pph" gorm:"column:nilai_pph"`
		TPayHPostingYN  string  `json:"tpayh_postingyn" gorm:"column:tpayh_postingyn"`
		TPayHDeleteYN   string  `json:"tpayh_deleteyn" gorm:"column:tpayh_deleteyn"`
		TPayHTJurHNo    string  `json:"tpayh_tjurhno" gorm:"column:tpayh_tjurhno"`
	}

	if err := database.Table("public.gl_t_pembayaranvendorh").
		Select(`
			tpayh_no,
			COALESCE(CAST(tpayh_cbid AS VARCHAR), '1') AS tpayh_cbid,
			TO_CHAR(tpayh_tanggal, 'YYYY-MM-DD') AS tpayh_tanggal,
			COALESCE(tpayh_vendid, '') AS tpayh_vendid,
			COALESCE(tpayh_vendname, '') AS tpayh_vendname,
			COALESCE(tpayh_keterangan, '') AS tpayh_keterangan,
			COALESCE(tpayh_total, 0) AS total_dpp,
			COALESCE(tpayh_ppn, 0) AS nilai_ppn,
			COALESCE(tpayh_pph, 0) AS nilai_pph,
			COALESCE(tpayh_postingyn, 'N') AS tpayh_postingyn,
			COALESCE(tpayh_deleteyn, 'N') AS tpayh_deleteyn,
			COALESCE(tpayh_tjurhno, '') AS tpayh_tjurhno
		`).
		Where("tpayh_no = ?", payNo).
		Take(&header).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"status": "error", "message": "Data pembayaran vendor tidak ditemukan"})
		return
	}

	details := make([]map[string]interface{}, 0)
	if err := database.Table("public.gl_t_pembayaranvendord d").
		Select(`
			iv.aptivh_id,
			TO_CHAR(iv.aptivh_tanggal, 'YYYY-MM-DD') AS tanggal,
			COALESCE(iv.aptivh_nokw, '-') AS no_kwitansi,
			COALESCE(iv.aptivh_keterangan, '-') AS keterangan,
			COALESCE(iv.aptivh_total, 0) AS total,
			COALESCE(iv.aptivh_terbayar, 0) AS terbayar,
			(COALESCE(iv.aptivh_total, 0) - COALESCE(iv.aptivh_terbayar, 0)) AS sisa,
			COALESCE(iv.aptivh_ppn, 0) AS ppn,
			COALESCE(iv.aptivh_pph, 0) AS pph,
			COALESCE(iv.aptivh_taxlain, 0) AS tax_lain,
			COALESCE(d.trectd_nilai, 0) AS nilai_bayar
		`).
		Joins("INNER JOIN public.apt_t_invoicevendorh iv ON TRIM(BOTH FROM CAST(iv.aptivh_id AS VARCHAR)) = TRIM(BOTH FROM CAST(d.trectd_aptivhid AS VARCHAR))").
		Where("TRIM(BOTH FROM CAST(d.trectd_tpayhno AS VARCHAR)) = ?", payNo).
		Order("iv.aptivh_tanggal DESC").
		Scan(&details).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"header":  header,
		"details": details,
	})
}
