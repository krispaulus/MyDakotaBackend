package handler

import (
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

type TukarFakturRow struct {
	InvoiceNo    string  `json:"invoice_no" gorm:"column:artitf_artihid"`
	TglInvoice   string  `json:"tgl_invoice" gorm:"column:tgl_invoice"`
	CustID       string  `json:"cust_id" gorm:"column:artih_custid"`
	CustName     string  `json:"cust_name" gorm:"column:artih_custname"`
	NoKW         string  `json:"no_kw" gorm:"column:artih_nokw"`
	FakturPajak  string  `json:"faktur_pajak" gorm:"column:artih_fktpajak"`
	TotalTagihan float64 `json:"total_tagihan" gorm:"column:artih_total"`
	DPP          float64 `json:"dpp" gorm:"column:artih_dpp"`
	PPN          float64 `json:"ppn" gorm:"column:artih_ppn"`
	TglTukar     string  `json:"tgl_tukar" gorm:"column:tgl_tukar"`
	Penerima     string  `json:"penerima" gorm:"column:artitf_nama"`
	TglJT        string  `json:"tgl_jt" gorm:"column:tgl_jt"`
}

// Helper konversi dua arah antara format /FP (0010110/11/2026/FP) dan 11-digit (00111260110)
func buildInvoiceIDVariants(raw string) []string {
	clean := strings.TrimSpace(raw)
	if clean == "" {
		return nil
	}
	variants := []string{clean}
	digits := regexp.MustCompile(`\D`).ReplaceAllString(clean, "")

	if strings.Contains(strings.ToUpper(clean), "/FP") && len(digits) >= 11 {
		// 0010110/11/2026/FP -> 001 + 11 + 26 + 0110
		alt11 := fmt.Sprintf("%s%s%s%s", digits[:3], digits[7:9], digits[11:13], digits[3:7])
		variants = append(variants, alt11)
	} else if len(digits) == 11 {
		// 00111260110 -> 001 + 0110 + / + 11 + /20 + 26 + /FP
		altFP := fmt.Sprintf("%s%s/%s/20%s/FP", digits[:3], digits[7:11], digits[3:5], digits[5:7])
		variants = append(variants, altFP)
	}
	return variants
}

// GET /api/piutang/tukar-faktur/list
func GetListTukarFakturHandler(c *gin.Context) {
	database := getJurnalDB(c)
	if database == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Database corporate tidak terhubung"})
		return
	}

	startDate := strings.TrimSpace(c.Query("start_date"))
	endDate := strings.TrimSpace(c.Query("end_date"))
	noInvoice := strings.TrimSpace(c.Query("no_invoice"))
	noKW := strings.TrimSpace(c.Query("no_kw"))
	cabangID := strings.TrimSpace(c.Query("cabang_id"))

	rawQuery := `
		SELECT 
			tf.artitf_artihid,
			TO_CHAR(ih.artih_tanggal, 'YYYY-MM-DD') AS tgl_invoice,
			COALESCE(ih.artih_custid, '') AS artih_custid,
			COALESCE(ih.artih_custname, '-') AS artih_custname,
			COALESCE(ih.artih_nokw, '-') AS artih_nokw,
			COALESCE(ih.artih_fktpajak, '-') AS artih_fktpajak,
			COALESCE(ih.artih_total, 0) AS artih_total,
			COALESCE(ih.artih_dpp, 0) AS artih_dpp,
			COALESCE(ih.artih_ppn, 0) AS artih_ppn,
			TO_CHAR(tf.artitf_tanggal, 'YYYY-MM-DD') AS tgl_tukar,
			COALESCE(tf.artitf_nama, '-') AS artitf_nama,
			TO_CHAR(tf.artitf_tgljt, 'YYYY-MM-DD') AS tgl_jt
		FROM public.art_t_invoicetf tf
		LEFT JOIN public.art_t_invoiceh ih ON (
			TRIM(LOWER(ih.artih_id)) = TRIM(LOWER(tf.artitf_artihid))
			OR (
				TRIM(tf.artitf_artihid) ~ '^[0-9]{11}$'
				AND TRIM(LOWER(ih.artih_id)) = LOWER(
					LEFT(TRIM(tf.artitf_artihid), 3) || RIGHT(TRIM(tf.artitf_artihid), 4) || '/' ||
					SUBSTRING(TRIM(tf.artitf_artihid), 4, 2) || '/20' || SUBSTRING(TRIM(tf.artitf_artihid), 6, 2) || '/FP'
				)
			)
			OR (
				TRIM(ih.artih_id) ~ '^[0-9]{11}$'
				AND TRIM(LOWER(tf.artitf_artihid)) = LOWER(
					LEFT(TRIM(ih.artih_id), 3) || RIGHT(TRIM(ih.artih_id), 4) || '/' ||
					SUBSTRING(TRIM(ih.artih_id), 4, 2) || '/20' || SUBSTRING(TRIM(ih.artih_id), 6, 2) || '/FP'
				)
			)
		)
		WHERE 1=1
	`
	var args []interface{}

	if startDate != "" && endDate != "" {
		rawQuery += " AND tf.artitf_tanggal >= ?::date AND tf.artitf_tanggal <= (?::date + INTERVAL '1 day' - INTERVAL '1 second')"
		args = append(args, startDate, endDate)
	}

	if noInvoice != "" {
		variants := buildInvoiceIDVariants(noInvoice)
		if len(variants) > 1 {
			rawQuery += " AND (LOWER(TRIM(tf.artitf_artihid)) LIKE LOWER(?) OR LOWER(TRIM(tf.artitf_artihid)) LIKE LOWER(?) OR LOWER(TRIM(COALESCE(ih.artih_id, ''))) LIKE LOWER(?))"
			args = append(args, "%"+variants[0]+"%", "%"+variants[1]+"%", "%"+variants[0]+"%")
		} else {
			rawQuery += " AND (LOWER(TRIM(tf.artitf_artihid)) LIKE LOWER(?) OR LOWER(TRIM(COALESCE(ih.artih_id, ''))) LIKE LOWER(?))"
			args = append(args, "%"+noInvoice+"%", "%"+noInvoice+"%")
		}
	}

	if noKW != "" {
		rawQuery += " AND LOWER(ih.artih_nokw) LIKE LOWER(?)"
		args = append(args, "%"+noKW+"%")
	}

	if cabangID != "" && !strings.EqualFold(cabangID, "ALL") && !strings.Contains(strings.ToUpper(cabangID), "HOLDING") {
		var matchedKode3 []string
		database.Raw(`
			SELECT DISTINCT LPAD(TRIM(agen_id::varchar), 3, '0')
			FROM public.glb_m_agen
			WHERE TRIM(agen_id::varchar) = TRIM(?)
			   OR LPAD(TRIM(agen_id::varchar), 3, '0') = LPAD(TRIM(?), 3, '0')
			   OR TRIM(COALESCE(agen_kode, '')) = TRIM(?)
			   OR UPPER(TRIM(agen_nama)) = UPPER(TRIM(?))
		`, cabangID, cabangID, cabangID, cabangID).Scan(&matchedKode3)

		if len(matchedKode3) > 0 {
			rawQuery += " AND LPAD(LEFT(TRIM(tf.artitf_artihid), 3), 3, '0') IN (?)"
			args = append(args, matchedKode3)
		} else {
			rawQuery += " AND LPAD(LEFT(TRIM(tf.artitf_artihid), 3), 3, '0') = LPAD(TRIM(?), 3, '0')"
			args = append(args, cabangID)
		}
	}
	rawQuery += " ORDER BY tf.artitf_tanggal DESC LIMIT 500"

	list := make([]TukarFakturRow, 0)
	if err := database.Raw(rawQuery, args...).Scan(&list).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal membaca daftar tukar faktur: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "success", "data": list})
}

// GET /api/piutang/tukar-faktur/available-invoices
func GetAvailableInvoicesForTFHandler(c *gin.Context) {
	database := getJurnalDB(c)
	if database == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Database corporate tidak terhubung"})
		return
	}

	search := strings.TrimSpace(c.Query("search"))
	cabangID := strings.TrimSpace(c.Query("cabang_id"))
	if cabangID == "" {
		if ctxAgen, exists := c.Get("agen_id"); exists && ctxAgen != nil {
			cabangID = strings.TrimSpace(fmt.Sprintf("%v", ctxAgen))
		}
	}

	rawQuery := `
		SELECT 
			ih.artih_id AS invoice_no,
			TO_CHAR(ih.artih_tanggal, 'YYYY-MM-DD') AS tgl_invoice,
			COALESCE(ih.artih_custid, '') AS cust_id,
			COALESCE(ih.artih_custname, '-') AS cust_name,
			COALESCE(ih.artih_total, 0) AS total_tagihan
		FROM public.art_t_invoiceh ih
		WHERE COALESCE(ih.artih_delete, 'N') = 'N'
		  AND NOT EXISTS (
			  SELECT 1 FROM public.art_t_invoicetf tf
			  WHERE TRIM(LOWER(tf.artitf_artihid)) = TRIM(LOWER(ih.artih_id))
			     OR (
			         TRIM(ih.artih_id) ~ '^[0-9]{11}$'
			         AND TRIM(LOWER(tf.artitf_artihid)) = LOWER(
			             LEFT(TRIM(ih.artih_id), 3) || RIGHT(TRIM(ih.artih_id), 4) || '/' ||
			             SUBSTRING(TRIM(ih.artih_id), 4, 2) || '/20' || SUBSTRING(TRIM(ih.artih_id), 6, 2) || '/FP'
			         )
			     )
		  )
	`
	var args []interface{}

	// Filter ketat sesuai cabang/agen yang sedang aktif (kecuali jika HOLDING / ALL)
	if cabangID != "" && !strings.EqualFold(cabangID, "ALL") && !strings.Contains(strings.ToUpper(cabangID), "HOLDING") {
		var matchedKode3 []string
		database.Raw(`
			SELECT DISTINCT LPAD(TRIM(agen_id::varchar), 3, '0')
			FROM public.glb_m_agen
			WHERE TRIM(agen_id::varchar) = TRIM(?)
			   OR LPAD(TRIM(agen_id::varchar), 3, '0') = LPAD(TRIM(?), 3, '0')
			   OR TRIM(COALESCE(agen_kode, '')) = TRIM(?)
			   OR UPPER(TRIM(agen_nama)) = UPPER(TRIM(?))
		`, cabangID, cabangID, cabangID, cabangID).Scan(&matchedKode3)

		if len(matchedKode3) > 0 {
			rawQuery += " AND LPAD(LEFT(TRIM(ih.artih_id), 3), 3, '0') IN (?)"
			args = append(args, matchedKode3)
		} else {
			rawQuery += " AND LPAD(LEFT(TRIM(ih.artih_id), 3), 3, '0') = LPAD(TRIM(?), 3, '0')"
			args = append(args, cabangID)
		}
	}

	if search != "" {
		rawQuery += " AND (LOWER(ih.artih_id) LIKE LOWER(?) OR LOWER(ih.artih_custname) LIKE LOWER(?))"
		args = append(args, "%"+search+"%", "%"+search+"%")
	}

	rawQuery += " ORDER BY ih.artih_tanggal DESC LIMIT 200"

	type InvRow struct {
		InvoiceNo    string  `json:"invoice_no" gorm:"column:invoice_no"`
		TglInvoice   string  `json:"tgl_invoice" gorm:"column:tgl_invoice"`
		CustID       string  `json:"cust_id" gorm:"column:cust_id"`
		CustName     string  `json:"cust_name" gorm:"column:cust_name"`
		TotalTagihan float64 `json:"total_tagihan" gorm:"column:total_tagihan"`
	}

	list := make([]InvRow, 0)
	database.Raw(rawQuery, args...).Scan(&list)

	c.JSON(http.StatusOK, gin.H{"status": "success", "data": list})
}

// POST /api/piutang/tukar-faktur/save
func SaveTukarFakturHandler(c *gin.Context) {
	database := getJurnalDB(c)
	if database == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Database corporate tidak terhubung"})
		return
	}

	var input struct {
		InvoiceNo string `json:"invoice_no"`
		TglTukar  string `json:"tgl_tukar"`
		Penerima  string `json:"penerima"`
		TglJT     string `json:"tgl_jt"`
		IsEdit    bool   `json:"is_edit"`
	}

	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
		return
	}

	input.InvoiceNo = strings.TrimSpace(input.InvoiceNo)
	if input.InvoiceNo == "" {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Nomor Invoice wajib ditentukan"})
		return
	}

	if input.TglTukar == "" {
		input.TglTukar = time.Now().Format("2006-01-02")
	}

	variants := buildInvoiceIDVariants(input.InvoiceNo)
	var existingID string
	database.Table("public.art_t_invoicetf").
		Select("TRIM(artitf_artihid)").
		Where("TRIM(LOWER(artitf_artihid)) IN ?", func() []string {
			out := make([]string, len(variants))
			for i, v := range variants {
				out[i] = strings.ToLower(strings.TrimSpace(v))
			}
			return out
		}()).
		Limit(1).
		Scan(&existingID)

	// 🔒 PENJAGAAN ANTI DOUBLE INPUT (Sesuai aplikasi lawas)
	if existingID != "" && !input.IsEdit {
		c.JSON(http.StatusConflict, gin.H{
			"status":  "error",
			"message": "DATA INVOICE INI SUDAH TERINPUT",
		})
		return
	}

	if existingID == "" {
		var insQuery string
		var err error
		if input.TglJT != "" {
			insQuery = `INSERT INTO public.art_t_invoicetf (artitf_artihid, artitf_tanggal, artitf_nama, artitf_tgljt) VALUES (?, ?::timestamp, ?, ?::timestamp)`
			err = database.Exec(insQuery, input.InvoiceNo, input.TglTukar, input.Penerima, input.TglJT).Error
		} else {
			insQuery = `INSERT INTO public.art_t_invoicetf (artitf_artihid, artitf_tanggal, artitf_nama, artitf_tgljt) VALUES (?, ?::timestamp, ?, NULL)`
			err = database.Exec(insQuery, input.InvoiceNo, input.TglTukar, input.Penerima).Error
		}
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal menyimpan tukar faktur: " + err.Error()})
			return
		}
	} else {
		var updQuery string
		var err error
		if input.TglJT != "" {
			updQuery = `UPDATE public.art_t_invoicetf SET artitf_tanggal = ?::timestamp, artitf_nama = ?, artitf_tgljt = ?::timestamp WHERE TRIM(artitf_artihid) = TRIM(?)`
			err = database.Exec(updQuery, input.TglTukar, input.Penerima, input.TglJT, existingID).Error
		} else {
			updQuery = `UPDATE public.art_t_invoicetf SET artitf_tanggal = ?::timestamp, artitf_nama = ?, artitf_tgljt = NULL WHERE TRIM(artitf_artihid) = TRIM(?)`
			err = database.Exec(updQuery, input.TglTukar, input.Penerima, existingID).Error
		}
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal update tukar faktur: " + err.Error()})
			return
		}
	}

	c.JSON(http.StatusOK, gin.H{"status": "success", "message": fmt.Sprintf("Data Tukar Faktur %s berhasil disimpan", input.InvoiceNo)})
}

// DELETE /api/piutang/tukar-faktur/delete
func DeleteTukarFakturHandler(c *gin.Context) {
	database := getJurnalDB(c)
	if database == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Database corporate tidak terhubung"})
		return
	}

	invoiceNo := strings.TrimSpace(c.Query("invoice_no"))
	if invoiceNo == "" {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Nomor Invoice wajib diisi"})
		return
	}

	variants := buildInvoiceIDVariants(invoiceNo)
	lowerVariants := make([]string, len(variants))
	for i, v := range variants {
		lowerVariants[i] = strings.ToLower(strings.TrimSpace(v))
	}

	if err := database.Exec("DELETE FROM public.art_t_invoicetf WHERE TRIM(LOWER(artitf_artihid)) IN ?", lowerVariants).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal menghapus status tukar faktur: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "success", "message": fmt.Sprintf("Status Tukar Faktur %s berhasil dihapus", invoiceNo)})
}
