package handler

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

type InvoiceVendorRow struct {
	InvoiceID    string  `json:"invoice_id" gorm:"column:aptivh_id"`
	TglInvoice   string  `json:"tgl_invoice" gorm:"column:tgl_invoice"`
	TglJT        string  `json:"tgl_jt" gorm:"column:tgl_jt"`
	VendID       string  `json:"vend_id" gorm:"column:aptivh_vendid"`
	VendName     string  `json:"vend_name" gorm:"column:aptivh_vendname"`
	TotalDPP     float64 `json:"total_dpp" gorm:"column:aptivh_total"`
	PPHRate      float64 `json:"pph_rate" gorm:"column:aptivh_pph"`
	PPNRate      float64 `json:"ppn_rate" gorm:"column:aptivh_ppn"`
	TaxLainRate  float64 `json:"tax_lain_rate" gorm:"column:aptivh_taxlain"`
	TotalTagihan float64 `json:"total_tagihan"`
	TotalBayar   float64 `json:"total_bayar" gorm:"column:total_terbayar"`
	Jenis        string  `json:"jenis" gorm:"column:aptivh_jenis"`
	Keterangan   string  `json:"keterangan" gorm:"column:aptivh_keterangan"`
	CBID         string  `json:"cb_id" gorm:"column:aptivh_cbid"`
	NoKW         string  `json:"no_kw" gorm:"column:aptivh_nokw"`
	FktPajak     string  `json:"fkt_pajak" gorm:"column:aptivh_fktpajak"`
	NoJurnal     string  `json:"no_jurnal" gorm:"column:aptivh_tjurhno"`
	PostingYN    string  `json:"posting_yn" gorm:"column:aptivh_postingyn"`
	DeleteYN     string  `json:"delete_yn" gorm:"column:aptivh_delete"`
	KdCabang     string  `json:"kd_cabang" gorm:"column:kdcbg"`
}

type InvoiceVendorDetailItem struct {
	ItemName   string  `json:"item_name" gorm:"column:aptivd_itemname"`
	Qty        float64 `json:"qty" gorm:"column:aptivd_qty"`
	Price      float64 `json:"price" gorm:"column:aptivd_price"`
	Total      float64 `json:"total" gorm:"column:aptivd_total"`
	Keterangan string  `json:"keterangan" gorm:"column:aptivd_keterangan"`
}

// GET /api/hutang/invoice-vendor/list
func GetListInvoiceVendorHandler(c *gin.Context) {
	database := getJurnalDB(c)
	if database == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Database corporate tidak terhubung"})
		return
	}

	startDate := strings.TrimSpace(c.Query("start_date"))
	endDate := strings.TrimSpace(c.Query("end_date"))
	cabang := strings.TrimSpace(c.Query("cabang"))
	vendName := strings.TrimSpace(c.Query("vendor_name"))
	noInvoice := strings.TrimSpace(c.Query("no_invoice"))
	noKW := strings.TrimSpace(c.Query("no_kw"))
	postingYN := strings.TrimSpace(c.Query("posting_yn"))

	rawQuery := `
		SELECT 
			h.aptivh_id,
			TO_CHAR(h.aptivh_tanggal, 'YYYY-MM-DD') AS tgl_invoice,
			COALESCE(TO_CHAR(h.aptivh_tanggaljt, 'YYYY-MM-DD'), '') AS tgl_jt,
			COALESCE(h.aptivh_vendid, '') AS aptivh_vendid,
			COALESCE(h.aptivh_vendname, '-') AS aptivh_vendname,
			COALESCE(h.aptivh_total, 0) AS aptivh_total,
			COALESCE(h.aptivh_pph, 0) AS aptivh_pph,
			COALESCE(h.aptivh_ppn, 0) AS aptivh_ppn,
			COALESCE(h.aptivh_taxlain, 0) AS aptivh_taxlain,
			COALESCE(h.aptivh_jenis, '1') AS aptivh_jenis,
			COALESCE(h.aptivh_keterangan, '-') AS aptivh_keterangan,
			COALESCE(h.aptivh_cbid, '') AS aptivh_cbid,
			COALESCE(h.aptivh_nokw, '-') AS aptivh_nokw,
			COALESCE(h.aptivh_fktpajak, '-') AS aptivh_fktpajak,
			COALESCE(h.aptivh_tjurhno, '') AS aptivh_tjurhno,
			COALESCE(h.aptivh_postingyn, 'N') AS aptivh_postingyn,
			COALESCE(h.aptivh_delete, 'N') AS aptivh_delete,
			LEFT(h.aptivh_id, 3) AS kdcbg,
			COALESCE(SUM(CASE WHEN ph.tpayh_postingyn = 'Y' AND COALESCE(ph.tpayh_deleteyn, 'N') <> 'Y' THEN pd.trectd_nilai ELSE 0 END), 0) AS total_terbayar
		FROM public.apt_t_invoicevendorh h
		LEFT JOIN public.gl_t_pembayaranvendord pd ON TRIM(h.aptivh_id) = TRIM(pd.trectd_aptivhid)
		LEFT JOIN public.gl_t_pembayaranvendorh ph ON TRIM(pd.trectd_tpayhno) = TRIM(ph.tpayh_no)
		WHERE 1=1
	`
	var args []interface{}

	if startDate != "" && endDate != "" {
		rawQuery += " AND h.aptivh_tanggal >= ?::date AND h.aptivh_tanggal <= (?::date + INTERVAL '1 day' - INTERVAL '1 second')"
		args = append(args, startDate, endDate)
	}

	if cabang != "" && strings.ToUpper(cabang) != "ALL" {
		if n, err := strconv.Atoi(cabang); err == nil {
			cabang = fmt.Sprintf("%03d", n)
		}
		rawQuery += " AND LEFT(h.aptivh_id, 3) = ?"
		args = append(args, cabang)
	}

	if vendName != "" {
		rawQuery += " AND LOWER(h.aptivh_vendname) LIKE LOWER(?)"
		args = append(args, "%"+vendName+"%")
	}

	if noInvoice != "" {
		rawQuery += " AND LOWER(h.aptivh_id) LIKE LOWER(?)"
		args = append(args, "%"+noInvoice+"%")
	}

	if noKW != "" {
		rawQuery += " AND LOWER(h.aptivh_nokw) LIKE LOWER(?)"
		args = append(args, "%"+noKW+"%")
	}

	if postingYN != "" && strings.ToUpper(postingYN) != "ALL" {
		rawQuery += " AND COALESCE(h.aptivh_postingyn, 'N') = ?"
		args = append(args, postingYN)
	}

	rawQuery += `
		GROUP BY h.aptivh_id, h.aptivh_tanggal, h.aptivh_tanggaljt, h.aptivh_vendid, h.aptivh_vendname,
		         h.aptivh_total, h.aptivh_pph, h.aptivh_ppn, h.aptivh_taxlain, h.aptivh_jenis,
		         h.aptivh_keterangan, h.aptivh_cbid, h.aptivh_nokw, h.aptivh_fktpajak,
		         h.aptivh_tjurhno, h.aptivh_postingyn, h.aptivh_delete
		ORDER BY h.aptivh_tanggal DESC, h.aptivh_id DESC LIMIT 500
	`

	var list []InvoiceVendorRow
	if err := database.Raw(rawQuery, args...).Scan(&list).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal membaca daftar invoice vendor: " + err.Error()})
		return
	}

	for i := range list {
		dpp := list[i].TotalDPP
		pphAmt := (dpp * list[i].PPHRate) / 100
		ppnAmt := (dpp * list[i].PPNRate) / 100
		list[i].TotalTagihan = (dpp + ppnAmt) - pphAmt
	}

	c.JSON(http.StatusOK, gin.H{"status": "success", "data": list})
}

// GET /api/hutang/invoice-vendor/detail?invoice_id=...
func GetInvoiceVendorDetailHandler(c *gin.Context) {
	database := getJurnalDB(c)
	if database == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Database corporate tidak terhubung"})
		return
	}

	invoiceID := strings.TrimSpace(c.Query("invoice_id"))
	if invoiceID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Nomor Invoice wajib diisi"})
		return
	}

	var header InvoiceVendorRow
	if err := database.Raw(`
		SELECT
			h.aptivh_id,
			TO_CHAR(h.aptivh_tanggal, 'YYYY-MM-DD') AS tgl_invoice,
			COALESCE(TO_CHAR(h.aptivh_tanggaljt, 'YYYY-MM-DD'), '') AS tgl_jt,
			COALESCE(h.aptivh_vendid, '') AS aptivh_vendid,
			COALESCE(h.aptivh_vendname, '') AS aptivh_vendname,
			COALESCE(h.aptivh_total, 0) AS aptivh_total,
			COALESCE(h.aptivh_pph, 0) AS aptivh_pph,
			COALESCE(h.aptivh_ppn, 0) AS aptivh_ppn,
			COALESCE(h.aptivh_taxlain, 0) AS aptivh_taxlain,
			COALESCE(h.aptivh_jenis, '1') AS aptivh_jenis,
			COALESCE(h.aptivh_keterangan, '') AS aptivh_keterangan,
			COALESCE(h.aptivh_cbid, '') AS aptivh_cbid,
			COALESCE(h.aptivh_nokw, '') AS aptivh_nokw,
			COALESCE(h.aptivh_fktpajak, '') AS aptivh_fktpajak,
			COALESCE(h.aptivh_tjurhno, '') AS aptivh_tjurhno,
			COALESCE(h.aptivh_postingyn, 'N') AS aptivh_postingyn,
			COALESCE(h.aptivh_delete, 'N') AS aptivh_delete,
			LEFT(h.aptivh_id, 3) AS kdcbg
		FROM public.apt_t_invoicevendorh h
		WHERE TRIM(h.aptivh_id) = TRIM(?)
	`, invoiceID).Scan(&header).Error; err != nil || header.InvoiceID == "" {
		c.JSON(http.StatusNotFound, gin.H{"status": "error", "message": "Data Invoice Vendor tidak ditemukan"})
		return
	}

	var details []InvoiceVendorDetailItem
	database.Raw(`
		SELECT
			COALESCE(aptivd_itemname, '') AS aptivd_itemname,
			COALESCE(aptivd_qty, 0) AS aptivd_qty,
			COALESCE(aptivd_price, 0) AS aptivd_price,
			COALESCE(aptivd_total, 0) AS aptivd_total,
			COALESCE(aptivd_keterangan, '') AS aptivd_keterangan
		FROM public.apt_t_invoicevendord
		WHERE TRIM(aptivd_aptivhid) = TRIM(?)
		ORDER BY aptivd_itemname ASC
	`, invoiceID).Scan(&details)

	pphAmt := (header.TotalDPP * header.PPHRate) / 100
	ppnAmt := (header.TotalDPP * header.PPNRate) / 100
	header.TotalTagihan = (header.TotalDPP + ppnAmt) - pphAmt

	// Ambil data Jurnal untuk cetak Voucher Pengeluaran Kas (jika sudah posting)
	var jurnalHeader map[string]interface{}
	var jurnalDetails []map[string]interface{}
	jurNo := strings.TrimSpace(header.NoJurnal)
	if jurNo != "" && jurNo != "-" {
		database.Raw(`
			SELECT
				tjurh_no,
				TO_CHAR(tjurh_tanggal, 'DD/MM/YYYY') AS tjurh_tanggal,
				COALESCE(tjurh_keterangan, '') AS tjurh_keterangan,
				COALESCE(tjurh_type, '') AS tjurh_type
			FROM public.gl_t_jurnalh
			WHERE TRIM(tjurh_no) = TRIM(?)
			LIMIT 1
		`, jurNo).Scan(&jurnalHeader)

		database.Raw(`
			SELECT
				d.tjurd_acccode,
				COALESCE(CAST(d.tjurd_agenid AS VARCHAR), '1') AS tjurd_agenid,
				COALESCE(ca.ca_name, '') AS acc_name,
				COALESCE(d.tjurd_keterangan, '') AS tjurd_keterangan,
				COALESCE(d.tjurd_debet, 0) AS tjurd_debet,
				COALESCE(d.tjurd_kredit, 0) AS tjurd_kredit
			FROM public.gl_t_jurnald d
			LEFT JOIN public.gl_m_chartaccount ca ON TRIM(ca.ca_id) = TRIM(d.tjurd_acccode)
			WHERE TRIM(d.tjurd_tjurhno) = TRIM(?)
			ORDER BY d.tjurd_acccode ASC, d.tjurd_agenid ASC
		`, jurNo).Scan(&jurnalDetails)
	}

	c.JSON(http.StatusOK, gin.H{
		"status":         "success",
		"header":         header,
		"details":        details,
		"jurnal_header":  jurnalHeader,
		"jurnal_details": jurnalDetails,
	})
}

// POST /api/hutang/invoice-vendor/save
func SaveInvoiceVendorHandler(c *gin.Context) {
	database := getJurnalDB(c)
	if database == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Database corporate tidak terhubung"})
		return
	}
	userID, _ := c.Get("username")

	var input struct {
		InvoiceID   string                    `json:"invoice_id"`
		KodeCabang  string                    `json:"kode_cabang"`
		Tanggal     string                    `json:"tanggal"`
		TanggalJT   string                    `json:"tanggal_jt"`
		VendID      string                    `json:"vend_id"`
		VendName    string                    `json:"vend_name"`
		TotalDPP    float64                   `json:"total_dpp"`
		PPHRate     float64                   `json:"pph_rate"`
		PPNRate     float64                   `json:"ppn_rate"`
		TaxLainRate float64                   `json:"tax_lain_rate"`
		Jenis       string                    `json:"jenis"`
		NoKW        string                    `json:"no_kw"`
		FktPajak    string                    `json:"fkt_pajak"`
		CBID        string                    `json:"cb_id"`
		Keterangan  string                    `json:"keterangan"`
		PostingYN   string                    `json:"posting_yn"`
		IsEdit      bool                      `json:"is_edit"`
		Details     []InvoiceVendorDetailItem `json:"details"`
	}

	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
		return
	}

	if input.Tanggal == "" {
		input.Tanggal = time.Now().Format("2006-01-02")
	}
	tglInv, err := time.Parse("2006-01-02", input.Tanggal)
	if err != nil {
		tglInv = time.Now()
	}

	// Default tanggal jatuh tempo +14 hari (adopsi apt_t_invoiceVendor_a.asp)
	if strings.TrimSpace(input.TanggalJT) == "" {
		input.TanggalJT = tglInv.AddDate(0, 0, 14).Format("2006-01-02")
	}

	if input.PostingYN == "" {
		input.PostingYN = "N"
	}
	if input.Jenis == "" {
		input.Jenis = "1"
	}
	if strings.TrimSpace(input.VendID) == "" || strings.TrimSpace(input.VendName) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Vendor wajib dipilih"})
		return
	}
	if strings.TrimSpace(input.NoKW) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "No. Kwitansi wajib diisi"})
		return
	}
	if strings.TrimSpace(input.CBID) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Cashbank / COA ID wajib diisi"})
		return
	}

	// Hitung ulang total DPP dari detail jika ada baris detail
	if len(input.Details) > 0 {
		sum := 0.0
		for i := range input.Details {
			sub := input.Details[i].Qty * input.Details[i].Price
			input.Details[i].Total = sub
			sum += sub
		}
		input.TotalDPP = sum
	}

	// Auto-generate Nomor Invoice jika kosong saat Tambah Baru
	input.InvoiceID = strings.TrimSpace(input.InvoiceID)
	if !input.IsEdit && input.InvoiceID == "" {
		cbNum, _ := strconv.Atoi(strings.TrimSpace(input.KodeCabang))
		if cbNum <= 0 {
			cbNum = 1
		}
		kdcbg := fmt.Sprintf("%03d", cbNum)
		bln := fmt.Sprintf("%02d", int(tglInv.Month()))
		thn := fmt.Sprintf("%04d", tglInv.Year())
		suffix := fmt.Sprintf("/%s/%s/IV", bln, thn)

		var lastID string
		database.Raw(`
			SELECT aptivh_id FROM public.apt_t_invoicevendorh
			WHERE LEFT(aptivh_id, 3) = ? AND RIGHT(TRIM(aptivh_id), ?) = ?
			ORDER BY aptivh_id DESC LIMIT 1
		`, kdcbg, len(suffix), suffix).Scan(&lastID)

		seq := 1
		if len(lastID) >= 7 {
			if n, err := strconv.Atoi(lastID[3:7]); err == nil {
				seq = n + 1
			}
		}
		input.InvoiceID = fmt.Sprintf("%s%04d%s", kdcbg, seq, suffix)
	}

	if input.InvoiceID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Nomor Invoice wajib diisi"})
		return
	}

	tx := database.Begin()
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
		}
	}()

	if !input.IsEdit {
		var count int64
		tx.Table("public.apt_t_invoicevendorh").Where("TRIM(aptivh_id) = TRIM(?)", input.InvoiceID).Count(&count)
		if count > 0 {
			tx.Rollback()
			c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Nomor Invoice sudah terdaftar"})
			return
		}

		insertQuery := `
			INSERT INTO public.apt_t_invoicevendorh
			(aptivh_id, aptivh_tanggal, aptivh_tanggaljt, aptivh_vendid, aptivh_vendname, aptivh_total,
			 aptivh_pph, aptivh_ppn, aptivh_taxlain, aptivh_jenis, aptivh_nokw, aptivh_fktpajak,
			 aptivh_cbid, aptivh_keterangan, aptivh_postingyn, aptivh_delete, aptivh_updateid, aptivh_updatetime)
			VALUES (?, ?::timestamp, ?::timestamp, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'N', 'N', ?, NOW())
		`
		if err := tx.Exec(insertQuery,
			input.InvoiceID, input.Tanggal, input.TanggalJT, input.VendID, input.VendName, input.TotalDPP,
			input.PPHRate, input.PPNRate, input.TaxLainRate, input.Jenis, input.NoKW, input.FktPajak,
			input.CBID, input.Keterangan, fmt.Sprintf("%v", userID),
		).Error; err != nil {
			tx.Rollback()
			c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal simpan invoice vendor: " + err.Error()})
			return
		}
	} else {
		var existing struct {
			PostingYN string `gorm:"column:aptivh_postingyn"`
			DeleteYN  string `gorm:"column:aptivh_delete"`
			NoJurnal  string `gorm:"column:aptivh_tjurhno"`
		}
		tx.Table("public.apt_t_invoicevendorh").
			Select("COALESCE(aptivh_postingyn,'N') AS aptivh_postingyn, COALESCE(aptivh_delete,'N') AS aptivh_delete, COALESCE(aptivh_tjurhno,'') AS aptivh_tjurhno").
			Where("TRIM(aptivh_id) = TRIM(?)", input.InvoiceID).
			Scan(&existing)

		if existing.PostingYN == "Y" || strings.TrimSpace(existing.NoJurnal) != "" || existing.DeleteYN == "Y" {
			tx.Rollback()
			c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Invoice sudah diposting atau dibatalkan, tidak dapat diubah"})
			return
		}

		updateQuery := `
			UPDATE public.apt_t_invoicevendorh
			SET aptivh_tanggal = ?::timestamp, aptivh_tanggaljt = ?::timestamp,
			    aptivh_vendid = ?, aptivh_vendname = ?, aptivh_total = ?,
			    aptivh_pph = ?, aptivh_ppn = ?, aptivh_taxlain = ?, aptivh_jenis = ?,
			    aptivh_nokw = ?, aptivh_fktpajak = ?, aptivh_cbid = ?, aptivh_keterangan = ?,
			    aptivh_updateid = ?, aptivh_updatetime = NOW()
			WHERE TRIM(aptivh_id) = TRIM(?)
		`
		if err := tx.Exec(updateQuery,
			input.Tanggal, input.TanggalJT, input.VendID, input.VendName, input.TotalDPP,
			input.PPHRate, input.PPNRate, input.TaxLainRate, input.Jenis,
			input.NoKW, input.FktPajak, input.CBID, input.Keterangan,
			fmt.Sprintf("%v", userID), input.InvoiceID,
		).Error; err != nil {
			tx.Rollback()
			c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal update invoice vendor: " + err.Error()})
			return
		}

		tx.Exec("DELETE FROM public.apt_t_invoicevendord WHERE TRIM(aptivd_aptivhid) = TRIM(?)", input.InvoiceID)
	}

	// Simpan ulang detail item
	for _, d := range input.Details {
		if strings.TrimSpace(d.ItemName) == "" {
			continue
		}
		if err := tx.Exec(`
			INSERT INTO public.apt_t_invoicevendord
			(aptivd_aptivhid, aptivd_itemname, aptivd_qty, aptivd_price, aptivd_total, aptivd_keterangan)
			VALUES (?, ?, ?, ?, ?, ?)
		`, input.InvoiceID, strings.TrimSpace(d.ItemName), d.Qty, d.Price, d.Qty*d.Price, strings.TrimSpace(d.Keterangan)).Error; err != nil {
			tx.Rollback()
			c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal simpan detail invoice: " + err.Error()})
			return
		}
	}

	tx.Commit()
	c.JSON(http.StatusOK, gin.H{
		"status":     "success",
		"invoice_id": input.InvoiceID,
		"message":    fmt.Sprintf("Invoice Vendor %s berhasil disimpan", input.InvoiceID),
	})
}

// DELETE /api/hutang/invoice-vendor/delete
func DeleteInvoiceVendorHandler(c *gin.Context) {
	database := getJurnalDB(c)
	if database == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Database corporate tidak terhubung"})
		return
	}

	invoiceID := strings.TrimSpace(c.Query("invoice_id"))
	if invoiceID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Nomor Invoice wajib diisi"})
		return
	}

	var check struct {
		PostingYN string `gorm:"column:aptivh_postingyn"`
		NoJurnal  string `gorm:"column:aptivh_tjurhno"`
	}
	database.Table("public.apt_t_invoicevendorh").
		Select("COALESCE(aptivh_postingyn,'N') AS aptivh_postingyn, COALESCE(aptivh_tjurhno,'') AS aptivh_tjurhno").
		Where("TRIM(aptivh_id) = TRIM(?)", invoiceID).
		Scan(&check)

	if check.PostingYN == "Y" || strings.TrimSpace(check.NoJurnal) != "" {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Invoice tidak dapat dibatalkan karena sudah diposting"})
		return
	}

	if err := database.Exec("UPDATE public.apt_t_invoicevendorh SET aptivh_delete = 'Y' WHERE TRIM(aptivh_id) = TRIM(?)", invoiceID).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal membatalkan invoice vendor: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "success", "message": fmt.Sprintf("Invoice Vendor %s berhasil dibatalkan", invoiceID)})
}

// POST /api/hutang/invoice-vendor/posting
func PostingInvoiceVendorHandler(c *gin.Context) {
	database := getJurnalDB(c)
	userID, _ := c.Get("username")
	var req struct {
		InvoiceID string `json:"invoice_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.InvoiceID) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Nomor Invoice wajib diisi"})
		return
	}
	invID := strings.TrimSpace(req.InvoiceID)

	tx := database.Begin()
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
		}
	}()

	var h struct {
		ID         string    `gorm:"column:aptivh_id"`
		Tanggal    time.Time `gorm:"column:aptivh_tanggal"`
		VendID     string    `gorm:"column:aptivh_vendid"`
		VendName   string    `gorm:"column:aptivh_vendname"`
		Keterangan string    `gorm:"column:aptivh_keterangan"`
		CBID       string    `gorm:"column:aptivh_cbid"`
		Total      float64   `gorm:"column:aptivh_total"`
		PPN        float64   `gorm:"column:aptivh_ppn"`
		PPH        float64   `gorm:"column:aptivh_pph"`
		PostingYN  string    `gorm:"column:aptivh_postingyn"`
		DeleteYN   string    `gorm:"column:aptivh_delete"`
		NoJurnal   string    `gorm:"column:aptivh_tjurhno"`
	}
	if err := tx.Table("public.apt_t_invoicevendorh").
		Select("aptivh_id, aptivh_tanggal, COALESCE(aptivh_vendid,'') AS aptivh_vendid, COALESCE(aptivh_vendname,'') AS aptivh_vendname, COALESCE(aptivh_keterangan,'') AS aptivh_keterangan, COALESCE(aptivh_cbid,'') AS aptivh_cbid, COALESCE(aptivh_total,0) AS aptivh_total, COALESCE(aptivh_ppn,0) AS aptivh_ppn, COALESCE(aptivh_pph,0) AS aptivh_pph, COALESCE(aptivh_postingyn,'N') AS aptivh_postingyn, COALESCE(aptivh_delete,'N') AS aptivh_delete, COALESCE(aptivh_tjurhno,'') AS aptivh_tjurhno").
		Where("TRIM(aptivh_id) = TRIM(?)", invID).
		Take(&h).Error; err != nil {
		tx.Rollback()
		c.JSON(http.StatusNotFound, gin.H{"status": "error", "message": "Invoice tidak ditemukan"})
		return
	}

	if h.DeleteYN == "Y" {
		tx.Rollback()
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Invoice sudah dibatalkan"})
		return
	}
	if h.PostingYN == "Y" || strings.TrimSpace(h.NoJurnal) != "" {
		tx.Rollback()
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Invoice sudah diposting"})
		return
	}

	kdcbg := "001"
	if len(h.ID) >= 3 {
		kdcbg = h.ID[:3]
	}

	// Cek Closing
	var closingCount int64
	tx.Table("public.glb_m_closing").
		Where("bulan = ? AND tahun = ? AND LPAD(CAST(agenid AS VARCHAR), 3, '0') = ?",
			int(h.Tanggal.Month()), h.Tanggal.Year(), kdcbg).
		Count(&closingCount)
	if closingCount > 0 {
		tx.Rollback()
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Transaksi untuk periode ini sudah di-closing"})
		return
	}

	// Generate nomor jurnal (YYMM + kdcbg + "M" + 5 digit urut)
	tipeJur := "M"
	bl := fmt.Sprintf("%02d", int(h.Tanggal.Month()))
	th := fmt.Sprintf("%02d", h.Tanggal.Year()%100)

	var lastJurNo string
	tx.Table("public.gl_t_jurnalh").
		Select("tjurh_no").
		Where("SUBSTRING(tjurh_no, 5, 3) = ? AND SUBSTRING(tjurh_no, 3, 2) = ? AND LEFT(tjurh_no, 2) = ? AND SUBSTRING(tjurh_no, 8, 1) = ?",
			kdcbg, bl, th, tipeJur).
		Order("tjurh_no DESC").Limit(1).Scan(&lastJurNo)

	seq := 1
	if len(lastJurNo) >= 13 {
		if n, err := strconv.Atoi(lastJurNo[len(lastJurNo)-5:]); err == nil {
			seq = n + 1
		}
	}
	jurno := fmt.Sprintf("%s%s%s%s%05d", th, bl, kdcbg, tipeJur, seq)

	ketHeader := fmt.Sprintf("Invoice Vendor %s %s", h.VendID, h.VendName)
	if len(ketHeader) > 100 {
		ketHeader = ketHeader[:100]
	}
	if err := tx.Table("public.gl_t_jurnalh").Create(map[string]interface{}{
		"tjurh_no":         jurno,
		"tjurh_tanggal":    h.Tanggal.Format("2006-01-02"),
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

	ppnAmt := (h.Total * h.PPN) / 100
	apCredit := h.Total + ppnAmt
	ketDetail := h.Keterangan
	if len(ketDetail) > 100 {
		ketDetail = ketDetail[:100]
	}

	// Debit Biaya (CBID)
	tx.Table("public.gl_t_jurnald").Create(map[string]interface{}{
		"tjurd_tjurhno":    jurno,
		"tjurd_acccode":    h.CBID,
		"tjurd_agenid":     kdcbg,
		"tjurd_keterangan": ketDetail,
		"tjurd_debet":      h.Total,
		"tjurd_kredit":     0,
	})

	// Debit PPN Masukan (jika ada)
	if ppnAmt > 0 {
		tx.Table("public.gl_t_jurnald").Create(map[string]interface{}{
			"tjurd_tjurhno":    jurno,
			"tjurd_acccode":    "A106010100",
			"tjurd_agenid":     kdcbg,
			"tjurd_keterangan": ketDetail,
			"tjurd_debet":      ppnAmt,
			"tjurd_kredit":     0,
		})
	}

	// Kredit Utang Usaha (B101010100)
	tx.Table("public.gl_t_jurnald").Create(map[string]interface{}{
		"tjurd_tjurhno":    jurno,
		"tjurd_acccode":    "B101010100",
		"tjurd_agenid":     kdcbg,
		"tjurd_keterangan": ketDetail,
		"tjurd_debet":      0,
		"tjurd_kredit":     apCredit,
	})

	tx.Table("public.apt_t_invoicevendorh").
		Where("TRIM(aptivh_id) = TRIM(?)", invID).
		Updates(map[string]interface{}{
			"aptivh_postingyn":  "Y",
			"aptivh_tjurhno":    jurno,
			"aptivh_updateid":   fmt.Sprintf("%v", userID),
			"aptivh_updatetime": time.Now(),
		})

	tx.Commit()
	c.JSON(http.StatusOK, gin.H{"status": "success", "message": "Posting berhasil. No Jurnal: " + jurno, "jurno": jurno})
}

// POST /api/hutang/invoice-vendor/unposting
func UnpostingInvoiceVendorHandler(c *gin.Context) {
	database := getJurnalDB(c)
	userID, _ := c.Get("username")
	var req struct {
		InvoiceID string `json:"invoice_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.InvoiceID) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Nomor Invoice wajib diisi"})
		return
	}
	invID := strings.TrimSpace(req.InvoiceID)

	tx := database.Begin()
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
		}
	}()

	var h struct {
		ID        string    `gorm:"column:aptivh_id"`
		Tanggal   time.Time `gorm:"column:aptivh_tanggal"`
		PostingYN string    `gorm:"column:aptivh_postingyn"`
		NoJurnal  string    `gorm:"column:aptivh_tjurhno"`
	}
	if err := tx.Table("public.apt_t_invoicevendorh").
		Select("aptivh_id, aptivh_tanggal, COALESCE(aptivh_postingyn,'N') AS aptivh_postingyn, COALESCE(aptivh_tjurhno,'') AS aptivh_tjurhno").
		Where("TRIM(aptivh_id) = TRIM(?)", invID).
		Take(&h).Error; err != nil {
		tx.Rollback()
		c.JSON(http.StatusNotFound, gin.H{"status": "error", "message": "Invoice tidak ditemukan"})
		return
	}

	if h.PostingYN != "Y" && strings.TrimSpace(h.NoJurnal) == "" {
		tx.Rollback()
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Invoice belum diposting"})
		return
	}

	if strings.TrimSpace(h.NoJurnal) != "" {
		tx.Table("public.gl_t_jurnald").Where("tjurd_tjurhno = ?", h.NoJurnal).Delete(nil)
		tx.Exec(`
			UPDATE public.gl_t_jurnalh
			SET tjurh_keterangan = CASE
				WHEN RIGHT(RTRIM(tjurh_keterangan), 8) = ' - BATAL' THEN tjurh_keterangan
				ELSE RTRIM(tjurh_keterangan) || ' - BATAL'
			END,
			tjurh_updateid = ?, tjurh_updatetime = NOW()
			WHERE tjurh_no = ?
		`, fmt.Sprintf("%v", userID), h.NoJurnal)
	}

	tx.Table("public.apt_t_invoicevendorh").
		Where("TRIM(aptivh_id) = TRIM(?)", invID).
		Updates(map[string]interface{}{
			"aptivh_postingyn":  "N",
			"aptivh_tjurhno":    "",
			"aptivh_updateid":   fmt.Sprintf("%v", userID),
			"aptivh_updatetime": time.Now(),
		})

	tx.Commit()
	c.JSON(http.StatusOK, gin.H{"status": "success", "message": "Unposting Invoice Vendor berhasil"})
}
