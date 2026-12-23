package handler

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

type PenerimaanPembayaranHeaderRow struct {
	TRectHNo         string    `json:"trecth_no" gorm:"column:trecth_no"`
	TRectHTanggal    time.Time `json:"trecth_tanggal" gorm:"column:trecth_tanggal"`
	TRectHTanggalStr string    `json:"trecth_tanggal_str" gorm:"-"`
	TRectHCustID     string    `json:"trecth_custid" gorm:"column:trecth_custid"`
	TRectHCustName   string    `json:"trecth_custname" gorm:"column:trecth_custname"`
	TRectHTotal      float64   `json:"trecth_total" gorm:"column:trecth_total"`
	TRectHKeterangan string    `json:"trecth_keterangan" gorm:"column:trecth_keterangan"`
	TRectHDeleteYN   string    `json:"trecth_deleteyn" gorm:"column:trecth_deleteyn"`
	TRectHPostingYN  string    `json:"trecth_postingyn" gorm:"column:trecth_postingyn"`
	TRectHTJurHNo    string    `json:"trecth_tjurhno" gorm:"column:trecth_tjurhno"`
	AgenNama         string    `json:"agen_nama" gorm:"column:agen_nama"`
	JBayar           float64   `json:"jbayar" gorm:"column:jbayar"`
}

// Model Payment Item sesuai tabel asli art_t_receiptd
type PenerimaanPembayaranPaymentItem struct {
	TRectHNo  string  `json:"trectd_trecthno" gorm:"column:trectd_trecthno"`
	Type      string  `json:"trectd_type" gorm:"column:trectd_type"`
	NoBG      string  `json:"trectd_nobg" gorm:"column:trectd_nobg"`
	NmBank    string  `json:"trectd_nmbank" gorm:"column:trectd_nmbank"`
	TanggalJT string  `json:"trectd_tanggaljt" gorm:"column:trectd_tanggaljt"`
	Nilai     float64 `json:"trectd_nilai" gorm:"column:trectd_nilai"`
}

// Model Kurang/Lebih Bayar sesuai tabel asli art_t_hubrectd
type PenerimaanPembayaranHubItem struct {
	TRectHNo   string  `json:"thrd_trecthno" gorm:"column:thrd_trecthno"`
	CustID     string  `json:"thrd_custid" gorm:"column:thrd_custid"`
	CustName   string  `json:"thrd_custname" gorm:"column:thrd_custname"`
	CAID       string  `json:"thrd_caid" gorm:"column:thrd_caid"`
	CAName     string  `json:"ca_name" gorm:"column:ca_name"`
	Jumlah     float64 `json:"thrd_jumlah" gorm:"column:thrd_jumlah"`
	Keterangan string  `json:"thrd_keterangan" gorm:"column:thrd_keterangan"`
	Pengali    float64 `json:"thrd_pengali" gorm:"column:thrd_pengali"`
	BankYN     string  `json:"thrd_bankyn" gorm:"column:thrd_bankyn"`
	KodeLK     string  `json:"thrd_kodelk" gorm:"column:thrd_kodelk"`
}

type PenerimaanPembayaranInvoiceItem struct {
	NoFPUM     string  `json:"trectdd_nofpum" gorm:"column:trectdd_nofpum"`
	TglJT      string  `json:"trectdd_tgljt" gorm:"column:trectdd_tgljt"`
	DPP        float64 `json:"artih_dpp" gorm:"column:artih_dpp"`
	PPN        float64 `json:"artih_ppn" gorm:"column:artih_ppn"`
	HargaJual  float64 `json:"harga_jual" gorm:"column:harga_jual"`
	Total      float64 `json:"artih_total" gorm:"column:artih_total"`
	Jumlah     float64 `json:"trectdd_jumlah" gorm:"column:trectdd_jumlah"`
	Keterangan string  `json:"trectdd_keterangan" gorm:"column:trectdd_keterangan"`
}

// Membersihkan karakter UTF-8 BOM tersembunyi
func cleanUTF8BOM(s string) string {
	s = strings.TrimPrefix(s, "\ufeff")
	s = strings.ReplaceAll(s, "∩╗┐", "")
	return strings.TrimSpace(s)
}

// GET /api/piutang/penerimaan-pembayaran-kredit
// GET /api/piutang/penerimaan-pembayaran-kredit
func GetPenerimaanPembayaranKreditListHandler(c *gin.Context) {
	database := getJurnalDB(c)
	if database == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Database corporate tidak terhubung"})
		return
	}

	startDate := strings.TrimSpace(c.Query("start_date"))
	endDate := strings.TrimSpace(c.Query("end_date"))
	cabang := strings.TrimSpace(c.Query("cabang"))
	agenID := strings.TrimSpace(c.Query("agen_id"))
	if agenID == "" {
		if ctxAgen, exists := c.Get("agen_id"); exists && ctxAgen != nil {
			agenID = strings.TrimSpace(fmt.Sprintf("%v", ctxAgen))
		}
	}
	customer := strings.TrimSpace(c.Query("customer"))
	noReceipt := strings.TrimSpace(c.Query("no_receipt"))
	noKwitansi := strings.TrimSpace(c.Query("no_kwitansi"))
	postingYN := strings.TrimSpace(c.Query("posting_yn"))

	query := database.Table("public.art_t_receipth h").
		Select(`
			TRIM(h.trecth_no) AS trecth_no,
			h.trecth_tanggal,
			COALESCE(TRIM(h.trecth_custid), '') AS trecth_custid,
			COALESCE(TRIM(h.trecth_custname), '') AS trecth_custname,
			COALESCE(h.trecth_total, 0) AS trecth_total,
			COALESCE(TRIM(h.trecth_keterangan), '') AS trecth_keterangan,
			COALESCE(TRIM(h.trecth_deleteyn), 'N') AS trecth_deleteyn,
			COALESCE(TRIM(h.trecth_postingyn), 'N') AS trecth_postingyn,
			COALESCE(TRIM(h.trecth_tjurhno), '-') AS trecth_tjurhno,
			COALESCE(TRIM(a.agen_nama), '-') AS agen_nama,
			COALESCE((SELECT SUM(d.trectd_nilai) FROM public.art_t_receiptd d WHERE TRIM(d.trectd_trecthno) = TRIM(h.trecth_no)), 0) AS jbayar
		`).
		Joins("LEFT JOIN public.glb_m_agen a ON LPAD(TRIM(a.agen_id::varchar), 3, '0') = LPAD(TRIM(SUBSTRING(h.trecth_no, 1, 3)), 3, '0')")

	if startDate != "" && endDate != "" {
		query = query.Where("h.trecth_tanggal BETWEEN ? AND ?", startDate+" 00:00:00", endDate+" 23:59:59")
	}

	// Filter cabang secara dinamis berdasarkan 3 digit prefix nomor receipt (tanpa hardcode kode agen)
	targetFilterCabang := cabang
	if (targetFilterCabang == "" || strings.EqualFold(targetFilterCabang, "ALL")) && agenID != "" {
		targetFilterCabang = agenID
	}

	if targetFilterCabang != "" && !strings.EqualFold(targetFilterCabang, "ALL") && !strings.Contains(strings.ToUpper(targetFilterCabang), "HOLDING") {
		var matchedKode3 []string
		database.Raw(`
			SELECT DISTINCT LPAD(TRIM(agen_id::varchar), 3, '0')
			FROM public.glb_m_agen
			WHERE TRIM(agen_id::varchar) = TRIM(?)
			   OR LPAD(TRIM(agen_id::varchar), 3, '0') = LPAD(TRIM(?), 3, '0')
			   OR TRIM(COALESCE(agen_kode, '')) = TRIM(?)
			   OR UPPER(TRIM(agen_nama)) = UPPER(TRIM(?))
			   OR agen_nama ILIKE ?
		`, targetFilterCabang, targetFilterCabang, targetFilterCabang, targetFilterCabang, "%"+targetFilterCabang+"%").Scan(&matchedKode3)

		if len(matchedKode3) > 0 {
			query = query.Where("LPAD(TRIM(SUBSTRING(h.trecth_no, 1, 3)), 3, '0') IN (?)", matchedKode3)
		} else {
			query = query.Where("UPPER(TRIM(COALESCE(a.agen_nama, ''))) = UPPER(TRIM(?))", targetFilterCabang)
		}
	}

	if customer != "" {
		query = query.Where("(h.trecth_custname ILIKE ? OR h.trecth_custid ILIKE ?)", "%"+customer+"%", "%"+customer+"%")
	}
	if noReceipt != "" {
		query = query.Where("h.trecth_no ILIKE ?", "%"+noReceipt+"%")
	}
	if noKwitansi != "" {
		query = query.Where("EXISTS (SELECT 1 FROM public.art_t_receiptdd dd WHERE TRIM(dd.trectdd_trectdtrecthno) = TRIM(h.trecth_no) AND dd.trectdd_nofpum ILIKE ?)", "%"+noKwitansi+"%")
	}
	if postingYN != "" && postingYN != "ALL" {
		query = query.Where("COALESCE(TRIM(h.trecth_postingyn), 'N') = ?", postingYN)
	}

	list := make([]PenerimaanPembayaranHeaderRow, 0)
	err := query.Order("h.trecth_tanggal DESC, h.trecth_no DESC").
		Limit(300).
		Scan(&list).Error

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal memuat data pembayaran kredit: " + err.Error()})
		return
	}

	for i := range list {
		list[i].TRectHTanggalStr = list[i].TRectHTanggal.Format("2006-01-02")
	}

	c.JSON(http.StatusOK, gin.H{"status": "success", "data": list})
}

// GET /api/piutang/penerimaan-pembayaran-kredit/detail
func GetPenerimaanPembayaranKreditDetailHandler(c *gin.Context) {
	noReceipt := strings.TrimSpace(c.Query("no_receipt"))
	database := getJurnalDB(c)
	if database == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Database corporate tidak terhubung"})
		return
	}

	var head PenerimaanPembayaranHeaderRow
	err := database.Table("public.art_t_receipth h").
		Select(`
			TRIM(h.trecth_no) AS trecth_no,
			h.trecth_tanggal,
			COALESCE(TRIM(h.trecth_custid), '') AS trecth_custid,
			COALESCE(TRIM(h.trecth_custname), '') AS trecth_custname,
			COALESCE(h.trecth_total, 0) AS trecth_total,
			COALESCE(TRIM(h.trecth_keterangan), '') AS trecth_keterangan,
			COALESCE(TRIM(h.trecth_deleteyn), 'N') AS trecth_deleteyn,
			COALESCE(TRIM(h.trecth_postingyn), 'N') AS trecth_postingyn,
			COALESCE(TRIM(h.trecth_tjurhno), '-') AS trecth_tjurhno,
			COALESCE(TRIM(a.agen_nama), '-') AS agen_nama
		`).
		Joins("LEFT JOIN public.glb_m_agen a ON LPAD(TRIM(a.agen_id::varchar), 3, '0') = LPAD(TRIM(SUBSTRING(h.trecth_no, 1, 3)), 3, '0')").
		Where("TRIM(h.trecth_no) = TRIM(?)", noReceipt).
		Scan(&head).Error

	if err != nil || head.TRectHNo == "" {
		c.JSON(http.StatusNotFound, gin.H{"status": "error", "message": "Data bukti pembayaran tidak ditemukan"})
		return
	}

	// 1. Query Detail Pembayaran Kas/Bank dari tabel art_t_receiptd
	payments := make([]PenerimaanPembayaranPaymentItem, 0)
	database.Raw(`
		SELECT 
			TRIM(trectd_trecthno) AS trectd_trecthno,
			COALESCE(TRIM(trectd_type), '0') AS trectd_type,
			COALESCE(TRIM(trectd_nobg), '') AS trectd_nobg,
			COALESCE(TRIM(trectd_nmbank), '') AS trectd_nmbank,
			COALESCE(TO_CHAR(trectd_tanggaljt, 'YYYY-MM-DD'), '') AS trectd_tanggaljt,
			COALESCE(trectd_nilai, 0) AS trectd_nilai
		FROM public.art_t_receiptd
		WHERE TRIM(trectd_trecthno) = TRIM(?)
	`, noReceipt).Scan(&payments)

	// 2. Query Detail Invoice dari tabel art_t_receiptdd
	// 2. Query Detail Invoice dari tabel art_t_receiptdd + JOIN art_t_invoiceh untuk Harga Jual (DPP), PPN, dan Piutang Usaha
	invoices := make([]PenerimaanPembayaranInvoiceItem, 0)
	database.Raw(`
		SELECT 
			TRIM(dd.trectdd_nofpum) AS trectdd_nofpum,
			COALESCE(TO_CHAR(COALESCE(inv.artih_tanggal, dd.trectdd_tgljt), 'YYYY-MM-DD'), '') AS trectdd_tgljt,
			COALESCE(inv.harga_jual, ROUND(COALESCE(dd.trectdd_jumlah, 0) / 1.011, 2)) AS artih_dpp,
			COALESCE(inv.ppn_val, ROUND(COALESCE(dd.trectdd_jumlah, 0) - (COALESCE(dd.trectdd_jumlah, 0) / 1.011), 2)) AS artih_ppn,
			COALESCE(inv.harga_jual, ROUND(COALESCE(dd.trectdd_jumlah, 0) / 1.011, 2)) AS harga_jual,
			COALESCE(inv.piutang_usaha, dd.trectdd_jumlah, 0) AS artih_total,
			COALESCE(dd.trectdd_jumlah, 0) AS trectdd_jumlah,
			'' AS trectdd_keterangan
		FROM public.art_t_receiptdd dd
		LEFT JOIN public.art_t_receipth rh ON TRIM(rh.trecth_no) = TRIM(dd.trectdd_trectdtrecthno)
		LEFT JOIN LATERAL (
			SELECT
				h.artih_tanggal,
				CASE
					WHEN COALESCE(h.artih_dpp, 0) > 100 THEN COALESCE(h.artih_dpp, 0)
					ELSE ROUND(COALESCE(h.artih_total, 0) / 1.011, 2)
				END AS harga_jual,
				CASE
					WHEN COALESCE(h.artih_ppn, 0) > 10 THEN COALESCE(h.artih_ppn, 0)
					ELSE ROUND(COALESCE(h.artih_total, 0) - (COALESCE(h.artih_total, 0) / 1.011), 2)
				END AS ppn_val,
				CASE
					WHEN COALESCE(h.artih_dpp, 0) > 100 AND COALESCE(h.artih_ppn, 0) > 0
						 AND ABS(COALESCE(h.artih_total, 0) - COALESCE(h.artih_dpp, 0)) <= 1
					THEN COALESCE(h.artih_dpp, 0) + COALESCE(h.artih_ppn, 0)
					ELSE COALESCE(h.artih_total, 0)
				END AS piutang_usaha
			FROM public.art_t_invoiceh h
			WHERE COALESCE(TRIM(h.artih_delete), 'N') <> 'Y'
			  AND (
				TRIM(UPPER(COALESCE(h.artih_nokw, ''))) = TRIM(UPPER(dd.trectdd_nofpum))
				OR TRIM(UPPER(COALESCE(h.artih_id, ''))) = TRIM(UPPER(dd.trectdd_nofpum))
			  )
			  AND (
				TRIM(LOWER(COALESCE(h.artih_custid, ''))) = TRIM(LOWER(COALESCE(rh.trecth_custid, '')))
				OR TRIM(UPPER(COALESCE(h.artih_custname, ''))) = TRIM(UPPER(COALESCE(rh.trecth_custname, '')))
			  )
			ORDER BY h.artih_tanggal DESC
			LIMIT 1
		) inv ON TRUE
		WHERE TRIM(dd.trectdd_trectdtrecthno) = TRIM(?)
	`, noReceipt).Scan(&invoices)

	// 3. Query Kurang / Lebih Bayar dari tabel art_t_hubrectd
	kurangLebih := make([]PenerimaanPembayaranHubItem, 0)
	database.Raw(`
		SELECT 
			TRIM(th.thrd_trecthno) AS thrd_trecthno,
			COALESCE(TRIM(th.thrd_custid), '') AS thrd_custid,
			COALESCE(TRIM(th.thrd_custname), '') AS thrd_custname,
			COALESCE(TRIM(th.thrd_caid), '') AS thrd_caid,
			COALESCE(TRIM(ca.ca_name), TRIM(th.thrd_caid), '') AS ca_name,
			COALESCE(th.thrd_jumlah, 0) AS thrd_jumlah,
			COALESCE(TRIM(th.thrd_keterangan), '') AS thrd_keterangan,
			COALESCE(th.thrd_pengali, 1) AS thrd_pengali,
			COALESCE(TRIM(th.thrd_bankyn), 'N') AS thrd_bankyn,
			COALESCE(TRIM(th.thrd_kodelk), 'L') AS thrd_kodelk
		FROM public.art_t_hubrectd th
		LEFT JOIN public.gl_m_chartaccount ca ON TRIM(ca.ca_id::varchar) = TRIM(th.thrd_caid::varchar)
		WHERE TRIM(th.thrd_trecthno) = TRIM(?)
	`, noReceipt).Scan(&kurangLebih)

	c.JSON(http.StatusOK, gin.H{
		"status": "success",
		"data": gin.H{
			"header":       head,
			"payments":     payments,
			"invoices":     invoices,
			"kurang_lebih": kurangLebih,
		},
	})
}

// POST /api/piutang/penerimaan-pembayaran-kredit
func CreatePenerimaanPembayaranKreditHandler(c *gin.Context) {
	database := getJurnalDB(c)
	if database == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Database corporate tidak terhubung"})
		return
	}

	type PaymentInput struct {
		Tipe      string  `json:"tipe"`
		NoBG      string  `json:"no_bg"`
		Bank      string  `json:"bank"`
		TanggalJT string  `json:"tanggal_jt"`
		Nilai     float64 `json:"nilai"`
	}

	type InvoiceAllocInput struct {
		NoFPUM string  `json:"no_fpum"`
		Jumlah float64 `json:"jumlah"`
	}

	type KurangLebihInput struct {
		CAID       string  `json:"ca_id"`
		KodeLK     string  `json:"kodelk"`
		Jumlah     float64 `json:"jumlah"`
		Keterangan string  `json:"keterangan"`
	}

	var input struct {
		NoReceipt   string              `json:"no_receipt"`
		Tanggal     string              `json:"tanggal"`
		Cabang      string              `json:"cabang"`
		CustID      string              `json:"cust_id"`
		CustName    string              `json:"cust_name"`
		Keterangan  string              `json:"keterangan"`
		Payments    []PaymentInput      `json:"payments"`
		Invoices    []InvoiceAllocInput `json:"invoices"`
		KurangLebih []KurangLebihInput  `json:"kurang_lebih"`
	}

	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
		return
	}

	var totalBayar float64
	for _, p := range input.Payments {
		totalBayar += p.Nilai
	}

	tglParsed, err := time.Parse("2006-01-02", cleanUTF8BOM(input.Tanggal))
	if err != nil {
		tglParsed = time.Now()
	}
	yearMonth := tglParsed.Format("200601")
	waktuLengkap := fmt.Sprintf("%s %s", tglParsed.Format("2006-01-02"), time.Now().Format("15:04:05"))

	existingReceipt := cleanUTF8BOM(input.NoReceipt)
	isUpdateDraft := existingReceipt != "" && !strings.Contains(strings.ToUpper(existingReceipt), "OTOMATIS")

	var newReceiptNo string
	if isUpdateDraft {
		newReceiptNo = existingReceipt
	} else {
		var agenPrefix string
		lookupAgen3Digit := func(keyword string) string {
			clean := strings.TrimSpace(keyword)
			if clean == "" {
				return ""
			}
			var kode3 string
			database.Raw(`
				SELECT CASE
					WHEN TRIM(agen_id::varchar) ~ '^[0-9]+$' THEN LPAD(TRIM(agen_id::varchar), 3, '0')
					WHEN TRIM(COALESCE(agen_kode, '')) ~ '^[0-9]+$' THEN LPAD(TRIM(agen_kode), 3, '0')
					ELSE UPPER(TRIM(COALESCE(NULLIF(agen_kode, ''), agen_id::varchar)))
				END
				FROM public.glb_m_agen
				WHERE UPPER(TRIM(agen_nama)) = UPPER(?)
				   OR TRIM(agen_id::varchar) = ?
				   OR UPPER(TRIM(COALESCE(agen_kode, ''))) = UPPER(?)
				   OR agen_nama ILIKE ?
				ORDER BY CASE WHEN TRIM(agen_id::varchar) ~ '^[0-9]+$' THEN 0 ELSE 1 END, agen_id ASC
				LIMIT 1
			`, clean, clean, clean, "%"+clean+"%").Scan(&kode3)
			return strings.TrimSpace(kode3)
		}

		if strings.TrimSpace(input.Cabang) != "" {
			agenPrefix = lookupAgen3Digit(input.Cabang)
		}
		if agenPrefix == "" {
			if ctxAgen, exists := c.Get("agen_id"); exists && fmt.Sprintf("%v", ctxAgen) != "" {
				agenPrefix = lookupAgen3Digit(fmt.Sprintf("%v", ctxAgen))
			}
		}
		if agenPrefix == "" {
			database.Raw(`
				SELECT CASE
					WHEN TRIM(agen_id::varchar) ~ '^[0-9]+$' THEN LPAD(TRIM(agen_id::varchar), 3, '0')
					WHEN TRIM(COALESCE(agen_kode, '')) ~ '^[0-9]+$' THEN LPAD(TRIM(agen_kode), 3, '0')
					ELSE UPPER(TRIM(COALESCE(NULLIF(agen_kode, ''), agen_id::varchar)))
				END
				FROM public.glb_m_agen
				ORDER BY
					CASE WHEN COALESCE(agen_pusatyn, 'N') = 'Y' OR agen_nama ILIKE '%PUSAT%' THEN 0 ELSE 1 END,
					CASE WHEN TRIM(agen_id::varchar) ~ '^[0-9]+$' THEN 0 ELSE 1 END,
					agen_id ASC
				LIMIT 1
			`).Scan(&agenPrefix)
		}

		var maxUrut int
		database.Raw(`
			SELECT COALESCE(MAX(RIGHT(TRIM(trecth_no), 4)::int), 0)
			FROM public.art_t_receipth
			WHERE TRIM(trecth_no) LIKE ?
			  AND RIGHT(TRIM(trecth_no), 4) ~ '^[0-9]+$'
		`, agenPrefix+"/REC/"+yearMonth+"/%").Scan(&maxUrut)

		urut := maxUrut + 1
		newReceiptNo = fmt.Sprintf("%s/REC/%s/%04d", agenPrefix, yearMonth, urut)

		for {
			var existCnt int64
			database.Table("public.art_t_receipth").Where("TRIM(trecth_no) = TRIM(?)", newReceiptNo).Count(&existCnt)
			if existCnt == 0 {
				break
			}
			urut++
			newReceiptNo = fmt.Sprintf("%s/REC/%s/%04d", agenPrefix, yearMonth, urut)
		}
	}

	tx := database.Begin()

	if isUpdateDraft {
		// Update Header Draft yang sudah ada
		if err := tx.Exec(`
			UPDATE public.art_t_receipth
			SET trecth_tanggal = ?,
			    trecth_custid = ?,
			    trecth_custname = ?,
			    trecth_total = ?,
			    trecth_keterangan = ?,
			    trecth_updatetime = NOW()
			WHERE TRIM(trecth_no) = TRIM(?)
		`, waktuLengkap, cleanUTF8BOM(input.CustID), cleanUTF8BOM(input.CustName), totalBayar, cleanUTF8BOM(input.Keterangan), newReceiptNo).Error; err != nil {
			tx.Rollback()
			c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal update draft receipt: " + err.Error()})
			return
		}
	} else {
		// Insert Header Baru
		if err := tx.Exec(`
			INSERT INTO public.art_t_receipth (
				trecth_no, trecth_tanggal, trecth_custid, trecth_custname, 
				trecth_total, trecth_keterangan, trecth_postingyn, trecth_deleteyn, 
				trecth_tjurhno, trecth_updateid, trecth_updatetime
			) VALUES (?, ?, ?, ?, ?, ?, 'N', 'N', '', 'USER', NOW())
		`, newReceiptNo, waktuLengkap, cleanUTF8BOM(input.CustID), cleanUTF8BOM(input.CustName), totalBayar, cleanUTF8BOM(input.Keterangan)).Error; err != nil {
			tx.Rollback()
			c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal simpan bukti pembayaran: " + err.Error()})
			return
		}
	}

	// Bersihkan rincian lama milik nomor receipt ini agar tidak pernah bentrok primary key
	tx.Exec("DELETE FROM public.art_t_receiptd WHERE TRIM(trectd_trecthno) = TRIM(?)", newReceiptNo)
	tx.Exec("DELETE FROM public.art_t_receiptdd WHERE TRIM(trectdd_trectdtrecthno) = TRIM(?)", newReceiptNo)
	tx.Exec("DELETE FROM public.art_t_hubrectd WHERE TRIM(thrd_trecthno) = TRIM(?)", newReceiptNo)

	// 2. Simpan Pembayaran Customer (art_t_receiptd)
	pQuery := `
		INSERT INTO public.art_t_receiptd (
			trectd_trecthno, trectd_type, trectd_nobg, trectd_nmbank, trectd_tanggaljt, trectd_nilai
		) VALUES (?, ?, ?, ?, ?, ?)
	`
	for _, p := range input.Payments {
		tipeCode := "0"
		tStr := strings.ToUpper(strings.TrimSpace(p.Tipe))
		if tStr == "GIRO" || tStr == "1" {
			tipeCode = "1"
		} else if tStr == "BANK" || tStr == "TRANSFER" || tStr == "2" {
			tipeCode = "2"
		}

		tglJT := cleanUTF8BOM(p.TanggalJT)
		if tglJT == "" {
			tglJT = tglParsed.Format("2006-01-02")
		}

		noBG := cleanUTF8BOM(p.NoBG)
		nmBank := cleanUTF8BOM(p.Bank)
		if nmBank == "" && tipeCode == "2" {
			nmBank = "BANK"
		}

		if err := tx.Exec(pQuery, newReceiptNo, tipeCode, noBG, nmBank, tglJT, p.Nilai).Error; err != nil {
			tx.Rollback()
			c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal simpan rincian pembayaran: " + err.Error()})
			return
		}

		if tipeCode == "1" {
			tx.Exec(`
				INSERT INTO public.art_t_giro (
					tg_type, tg_no, tg_trecthno, tg_bankname, tg_bankid, 
					tg_tgljt, tg_nilai, tg_postingyn, tg_deleteyn, tg_updateid, tg_updatetime, tg_tjurhno
				) VALUES ('1', ?, ?, ?, '0', ?, ?, 'N', 'N', 'USER', NOW(), '')
			`, noBG, newReceiptNo, nmBank, tglJT, p.Nilai)
		}
	}

	// 3. Simpan Alokasi Invoice (art_t_receiptdd)
	tx.Exec(`
		DO $$
		DECLARE
			seq_name text;
			pk_col text;
		BEGIN
			SELECT a.attname INTO pk_col
			FROM pg_index i
			JOIN pg_attribute a ON a.attrelid = i.indrelid AND a.attnum = ANY(i.indkey)
			WHERE i.indrelid = 'public.art_t_receiptdd'::regclass AND i.indisprimary
			LIMIT 1;

			IF pk_col IS NOT NULL THEN
				seq_name := pg_get_serial_sequence('public.art_t_receiptdd', pk_col);
				IF seq_name IS NOT NULL THEN
					EXECUTE format(
						'SELECT setval(%L, COALESCE((SELECT MAX(%I) FROM public.art_t_receiptdd), 0) + 1, false)',
						seq_name, pk_col
					);
				END IF;
			END IF;
		END $$;
	`)

	for _, inv := range input.Invoices {
		noFP := cleanUTF8BOM(inv.NoFPUM)
		if noFP == "" {
			continue
		}
		jmlBulat := bulatkanRupiah(inv.Jumlah)

		tx.Exec(`
			DELETE FROM public.art_t_receiptdd
			WHERE TRIM(trectdd_nofpum) = TRIM(?)
			  AND (
				  TRIM(trectdd_trectdtrecthno) = TRIM(?)
				  OR NOT EXISTS (
					  SELECT 1 FROM public.art_t_receipth h
					  WHERE TRIM(h.trecth_no) = TRIM(trectdd_trectdtrecthno)
					    AND COALESCE(h.trecth_deleteyn, 'N') <> 'Y'
				  )
			  )
		`, noFP, newReceiptNo)

		if err := tx.Exec(`
			INSERT INTO public.art_t_receiptdd (
				trectdd_trectdtrecthno, trectdd_nofpum, trectdd_tgljt, trectdd_jumlah
			) VALUES (?, ?, ?, ?)
			ON CONFLICT ON CONSTRAINT art_t_receiptdd_pkey
			DO UPDATE SET
				trectdd_trectdtrecthno = EXCLUDED.trectdd_trectdtrecthno,
				trectdd_tgljt = EXCLUDED.trectdd_tgljt,
				trectdd_jumlah = EXCLUDED.trectdd_jumlah
		`, newReceiptNo, noFP, tglParsed.Format("2006-01-02"), jmlBulat).Error; err != nil {
			tx.Rollback()
			c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal simpan alokasi invoice: " + err.Error()})
			return
		}
	}

	// 4. Simpan Kurang / Lebih Bayar (art_t_hubrectd)
	hubQuery := `
		INSERT INTO public.art_t_hubrectd (
			thrd_trecthno, thrd_custid, thrd_custname, thrd_caid, 
			thrd_jumlah, thrd_keterangan, thrd_pengali, thrd_bankyn, thrd_kodelk
		) VALUES (?, ?, ?, ?, ?, ?, ?, 'N', ?)
	`
	for _, h := range input.KurangLebih {
		if strings.TrimSpace(h.CAID) == "" || h.Jumlah == 0 {
			continue
		}
		kodelk := strings.ToUpper(strings.TrimSpace(h.KodeLK))
		pengali := 1.0
		if kodelk == "K" {
			pengali = -1.0
		}
		tx.Exec(hubQuery,
			newReceiptNo,
			cleanUTF8BOM(input.CustID),
			cleanUTF8BOM(input.CustName),
			cleanUTF8BOM(h.CAID),
			h.Jumlah,
			cleanUTF8BOM(h.Keterangan),
			pengali,
			kodelk,
		)
	}

	tx.Commit()
	c.JSON(http.StatusOK, gin.H{
		"status":     "success",
		"message":    "Penerimaan pembayaran kredit berhasil disimpan",
		"no_receipt": newReceiptNo,
	})
}

// PUT /api/piutang/penerimaan-pembayaran-kredit/batal
func CancelPenerimaanPembayaranKreditHandler(c *gin.Context) {
	noReceipt := strings.TrimSpace(c.Query("no_receipt"))
	database := getJurnalDB(c)
	if database == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Database corporate tidak terhubung"})
		return
	}

	err := database.Table("public.art_t_receipth").
		Where("TRIM(trecth_no) = TRIM(?)", noReceipt).
		Update("trecth_deleteyn", "Y").Error

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal membatalkan pembayaran: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "success", "message": "Dokumen penerimaan pembayaran berhasil dibatalkan"})
}

// GET /api/akun/kas-bank-dropdown
func GetKasBankAccountsHandler(c *gin.Context) {
	database := getJurnalDB(c)
	if database == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Database corporate tidak terhubung"})
		return
	}

	type AccountOpt struct {
		CAID   string `json:"ca_id" gorm:"column:ca_id"`
		CANama string `json:"ca_nama" gorm:"column:ca_nama"`
	}

	accounts := make([]AccountOpt, 0)

	var columns []string
	database.Raw(`
		SELECT column_name 
		FROM information_schema.columns 
		WHERE table_schema = 'public' AND table_name = 'gl_m_chartaccount'
	`).Scan(&columns)

	hasNameCol := ""
	for _, col := range columns {
		colLower := strings.ToLower(col)
		if colLower == "ca_name" || colLower == "ca_nama" || colLower == "ca_deskripsi" || colLower == "ca_keterangan" {
			hasNameCol = col
			break
		}
	}

	query := database.Table("public.gl_m_chartaccount")
	if hasNameCol != "" {
		query = query.Select(fmt.Sprintf("TRIM(ca_id) AS ca_id, COALESCE(TRIM(%s), TRIM(ca_id)) AS ca_nama", hasNameCol))
	} else {
		query = query.Select("TRIM(ca_id) AS ca_id, TRIM(ca_id) AS ca_nama")
	}

	if err := query.Order("ca_id ASC").Scan(&accounts).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal query akun: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "success", "data": accounts})
}

// 1. GET /api/piutang/penerimaan-pembayaran-kredit/unpaid-invoices
func GetUnpaidInvoicesHandler(c *gin.Context) {
	database := getJurnalDB(c)
	if database == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Database tidak terhubung"})
		return
	}

	custID := strings.TrimSpace(c.Query("cust_id"))
	tipe := strings.ToUpper(strings.TrimSpace(c.Query("tipe"))) // ALL, INVOICE, ORDER JEMPUT, PACKING, ASURANSI
	q := strings.TrimSpace(c.Query("q"))

	if custID == "" {
		c.JSON(http.StatusOK, gin.H{"status": "success", "data": []interface{}{}})
		return
	}

	type UnpaidItem struct {
		Tipe          string    `json:"tipe"`
		NoKwitansi    string    `json:"no_kwitansi"`
		NoInvoice     string    `json:"no_invoice"`
		Tanggal       time.Time `json:"tanggal"`
		TanggalStr    string    `json:"tanggal_str"`
		HargaJual     float64   `json:"harga_jual"`
		JumlahTagihan float64   `json:"jumlah_tagihan"`
		DPP           float64   `json:"dpp"`
		PPN           float64   `json:"ppn"`
	}

	var list []UnpaidItem

	query := `
		WITH target_cust AS (
			SELECT TRIM(UPPER(COALESCE(cust_name, ''))) AS cname
			FROM public.mkt_m_customer
			WHERE TRIM(LOWER(cust_id)) = TRIM(LOWER(?))
			LIMIT 1
		),
		valid_cust_ids AS (
			SELECT TRIM(LOWER(cust_id)) AS cid
			FROM public.mkt_m_customer
			WHERE TRIM(LOWER(cust_id)) = TRIM(LOWER(?))
			   OR (
					(SELECT cname FROM target_cust) <> ''
					AND TRIM(UPPER(COALESCE(cust_name, ''))) = (SELECT cname FROM target_cust)
			   )
		),
		inv_base AS (
			SELECT 
				h.*,
				CASE 
					WHEN TRIM(COALESCE(h.artih_id, '')) ~ '^[0-9]{11}$' THEN
						SUBSTRING(TRIM(h.artih_id), 1, 3) || RIGHT(TRIM(h.artih_id), 4) || '/' || TO_CHAR(h.artih_tanggal, 'MM/YYYY') || '/FP'
					ELSE COALESCE(TRIM(h.artih_id), TRIM(h.artih_nokw))
				END AS fmt_fp,
				CASE 
					WHEN TRIM(COALESCE(h.artih_id, '')) ~ '^[0-9]{3}[0-9]{4}/[0-9]{2}/[0-9]{4}/FP$' THEN
						SUBSTRING(TRIM(h.artih_id), 1, 3) || SUBSTRING(TRIM(h.artih_id), 9, 2) || SUBSTRING(TRIM(h.artih_id), 14, 2) || SUBSTRING(TRIM(h.artih_id), 4, 4)
					ELSE TRIM(COALESCE(h.artih_id, ''))
				END AS fmt_11digit,
				CASE
					WHEN COALESCE(h.artih_dpp, 0) > 100 AND COALESCE(h.artih_ppn, 0) > 0
						 AND ABS(COALESCE(h.artih_total, 0) - COALESCE(h.artih_dpp, 0)) <= 1
					THEN COALESCE(h.artih_dpp, 0) + COALESCE(h.artih_ppn, 0)
					ELSE COALESCE(h.artih_total, 0)
				END AS true_total
			FROM public.art_t_invoiceh h
			WHERE (
				TRIM(LOWER(COALESCE(h.artih_custid, ''))) IN (SELECT cid FROM valid_cust_ids)
				OR (
					(SELECT cname FROM target_cust) <> ''
					AND TRIM(UPPER(COALESCE(h.artih_custname, ''))) = (SELECT cname FROM target_cust)
				)
			)
			  AND COALESCE(TRIM(h.artih_delete), 'N') <> 'Y'
			  AND COALESCE(TRIM(h.artih_postingyn), 'N') = 'Y'
			  AND COALESCE(UPPER(TRIM(h.artih_terbayar)), 'N') <> 'Y'
		)
		SELECT 
			CASE 
				WHEN RIGHT(TRIM(COALESCE(NULLIF(h.artih_nokw, ''), h.artih_id)), 3) = '/OJ' THEN 'Order Jemput'
				WHEN RIGHT(TRIM(COALESCE(NULLIF(h.artih_nokw, ''), h.artih_id)), 3) = 'PCK' THEN 'Packing'
				WHEN RIGHT(TRIM(COALESCE(NULLIF(h.artih_nokw, ''), h.artih_id)), 3) = 'ASR' THEN 'Asuransi'
				ELSE 'Invoice'
			END AS tipe,
			COALESCE(NULLIF(TRIM(h.artih_nokw), ''), TRIM(h.artih_id)) AS no_kwitansi,
			h.fmt_fp AS no_invoice,
			h.artih_tanggal AS tanggal,
			CASE 
				WHEN COALESCE(h.artih_dpp, 0) > 100 THEN h.artih_dpp
				ELSE ROUND(h.true_total / 1.011, 2)
			END AS dpp,
			CASE 
				WHEN COALESCE(h.artih_ppn, 0) > 10 THEN h.artih_ppn
				ELSE ROUND(h.true_total - (h.true_total / 1.011), 2)
			END AS ppn,
			CASE 
				WHEN COALESCE(h.artih_dpp, 0) > 100 THEN h.artih_dpp
				ELSE ROUND(h.true_total / 1.011, 2)
			END AS harga_jual,
			GREATEST(
				h.true_total - GREATEST(
					-- Hitung seluruh pembayaran di art_t_receiptdd (baik masih DRAFT maupun sudah POSTED, selama tidak batal)
					COALESCE((
						SELECT SUM(dd.trectdd_jumlah)
						FROM public.art_t_receiptdd dd
						JOIN public.art_t_receipth rh ON TRIM(rh.trecth_no) = TRIM(dd.trectdd_trectdtrecthno)
						WHERE TRIM(UPPER(dd.trectdd_nofpum)) IN (
							TRIM(UPPER(COALESCE(h.artih_nokw, ''))),
							TRIM(UPPER(COALESCE(h.artih_id, ''))),
							TRIM(UPPER(h.fmt_fp)),
							TRIM(UPPER(h.fmt_11digit))
						)
						  AND (
							TRIM(LOWER(COALESCE(rh.trecth_custid, ''))) = TRIM(LOWER(COALESCE(h.artih_custid, '')))
							OR TRIM(UPPER(COALESCE(rh.trecth_custname, ''))) = TRIM(UPPER(COALESCE(h.artih_custname, '')))
						  )
						  AND COALESCE(TRIM(rh.trecth_deleteyn), 'N') <> 'Y'
						  AND COALESCE(TRIM(rh.trecth_postingyn), 'N') = 'Y'
					), 0),
					COALESCE((
						SELECT SUM(rc.trectddd_bayar)
						FROM public.art_t_invoiced invd
						JOIN public.art_t_receiptdddd rc ON TRIM(rc.trectddd_nobtt) = TRIM(invd.artid_bttid)
						WHERE TRIM(invd.artid_artihid) IN (TRIM(COALESCE(h.artih_id, '')), TRIM(h.fmt_11digit))
					), 0),
					COALESCE(h.artih_dibayar, 0)
				),
				0
			) AS jumlah_tagihan
		FROM inv_base h
		WHERE (
			h.true_total - GREATEST(
				COALESCE((
					SELECT SUM(dd.trectdd_jumlah)
					FROM public.art_t_receiptdd dd
					JOIN public.art_t_receipth rh ON TRIM(rh.trecth_no) = TRIM(dd.trectdd_trectdtrecthno)
					WHERE TRIM(UPPER(dd.trectdd_nofpum)) IN (
						TRIM(UPPER(COALESCE(h.artih_nokw, ''))),
						TRIM(UPPER(COALESCE(h.artih_id, ''))),
						TRIM(UPPER(h.fmt_fp)),
						TRIM(UPPER(h.fmt_11digit))
					)
					  AND (
						TRIM(LOWER(COALESCE(rh.trecth_custid, ''))) = TRIM(LOWER(COALESCE(h.artih_custid, '')))
						OR TRIM(UPPER(COALESCE(rh.trecth_custname, ''))) = TRIM(UPPER(COALESCE(h.artih_custname, '')))
					  )
					  AND COALESCE(TRIM(rh.trecth_deleteyn), 'N') <> 'Y'
				), 0),
				COALESCE((
					SELECT SUM(rc.trectddd_bayar)
					FROM public.art_t_invoiced invd
					JOIN public.art_t_receiptdddd rc ON TRIM(rc.trectddd_nobtt) = TRIM(invd.artid_bttid)
					WHERE TRIM(invd.artid_artihid) IN (TRIM(COALESCE(h.artih_id, '')), TRIM(h.fmt_11digit))
				), 0),
				COALESCE(h.artih_dibayar, 0)
			)
		) > 0.01
	`

	var args []interface{}
	args = append(args, custID, custID)

	if tipe != "" && tipe != "ALL" && tipe != "SEMUA" {
		if tipe == "ORDER JEMPUT" || tipe == "OJ" {
			query += " AND RIGHT(TRIM(COALESCE(NULLIF(h.artih_nokw, ''), h.artih_id)), 3) = '/OJ'"
		} else if tipe == "PACKING" || tipe == "PCK" {
			query += " AND RIGHT(TRIM(COALESCE(NULLIF(h.artih_nokw, ''), h.artih_id)), 3) = 'PCK'"
		} else if tipe == "ASURANSI" || tipe == "ASR" {
			query += " AND RIGHT(TRIM(COALESCE(NULLIF(h.artih_nokw, ''), h.artih_id)), 3) = 'ASR'"
		} else if tipe == "INVOICE" {
			query += " AND RIGHT(TRIM(COALESCE(NULLIF(h.artih_nokw, ''), h.artih_id)), 3) NOT IN ('/OJ', 'PCK', 'ASR')"
		}
	}

	if q != "" {
		query += " AND (h.artih_nokw ILIKE ? OR h.artih_id ILIKE ? OR h.fmt_fp ILIKE ?)"
		args = append(args, "%"+q+"%", "%"+q+"%", "%"+q+"%")
	}

	query += " ORDER BY h.artih_tanggal ASC, h.artih_id ASC"

	if err := database.Raw(query, args...).Scan(&list).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal query faktur: " + err.Error()})
		return
	}

	for i := range list {
		list[i].TanggalStr = list[i].Tanggal.Format("2006-01-02")
		list[i].JumlahTagihan = bulatkanRupiah(list[i].JumlahTagihan)
		list[i].DPP = bulatkanRupiah(list[i].DPP)
		list[i].PPN = bulatkanRupiah(list[i].PPN)
		// Jika pembayaran sebelumnya parsial, hitung proporsi sisa Harga Jual; jika belum dibayar sama sekali, pakai DPP penuh
		if list[i].JumlahTagihan < bulatkanRupiah(list[i].DPP+list[i].PPN) {
			list[i].HargaJual = bulatkanRupiah(list[i].JumlahTagihan / 1.011)
		} else {
			list[i].HargaJual = list[i].DPP
		}
	}

	c.JSON(http.StatusOK, gin.H{"status": "success", "data": list})
}

// 2. POST /api/piutang/penerimaan-pembayaran-kredit/posting
func PostingPenerimaanPembayaranKreditHandler(c *gin.Context) {
	database := getJurnalDB(c)
	if database == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Database tidak terhubung"})
		return
	}

	var req struct {
		NoReceipt string `json:"no_receipt"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.NoReceipt == "" {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "No. Receipt wajib diisi"})
		return
	}

	noReceipt := strings.TrimSpace(req.NoReceipt)
	username := c.GetString("username")
	if username == "" {
		username = "SYSTEM"
	}

	// 1. Ambil Header Penerimaan
	var head struct {
		No         string    `gorm:"column:trecth_no"`
		Tanggal    time.Time `gorm:"column:trecth_tanggal"`
		CustID     string    `gorm:"column:trecth_custid"`
		CustName   string    `gorm:"column:trecth_custname"`
		Keterangan string    `gorm:"column:trecth_keterangan"`
		PostingYN  string    `gorm:"column:trecth_postingyn"`
		ExistingJ  string    `gorm:"column:trecth_tjurhno"`
	}
	if err := database.Table("public.art_t_receipth").
		Select("TRIM(trecth_no) AS trecth_no, trecth_tanggal, COALESCE(TRIM(trecth_custid), '') AS trecth_custid, COALESCE(TRIM(trecth_custname), '') AS trecth_custname, COALESCE(TRIM(trecth_keterangan), '') AS trecth_keterangan, COALESCE(TRIM(trecth_postingyn), 'N') AS trecth_postingyn, COALESCE(TRIM(trecth_tjurhno), '') AS trecth_tjurhno").
		Where("TRIM(trecth_no) = TRIM(?)", noReceipt).
		Take(&head).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"status": "error", "message": "Dokumen penerimaan tidak ditemukan"})
		return
	}

	if head.PostingYN == "Y" && head.ExistingJ != "" && head.ExistingJ != "-" {
		c.JSON(http.StatusOK, gin.H{
			"status":    "success",
			"message":   "Transaksi sudah diposting sebelumnya",
			"no_jurnal": head.ExistingJ,
		})
		return
	}

	// 2. Ambil Rincian Pembayaran Customer (Kas/Bank/Giro)
	var pays []struct {
		Type   string  `gorm:"column:trectd_type"`
		NoBG   string  `gorm:"column:trectd_nobg"`
		NmBank string  `gorm:"column:trectd_nmbank"`
		Nilai  float64 `gorm:"column:trectd_nilai"`
	}
	database.Table("public.art_t_receiptd").
		Select("COALESCE(TRIM(trectd_type), '0') AS trectd_type, COALESCE(TRIM(trectd_nobg), '') AS trectd_nobg, COALESCE(TRIM(trectd_nmbank), '') AS trectd_nmbank, COALESCE(trectd_nilai, 0) AS trectd_nilai").
		Where("TRIM(trectd_trecthno) = TRIM(?)", noReceipt).
		Scan(&pays)

	// 3. Ambil Rincian Pelunasan Faktur
	var invs []struct {
		NoFPUM string  `gorm:"column:trectdd_nofpum"`
		Jumlah float64 `gorm:"column:trectdd_jumlah"`
	}
	database.Table("public.art_t_receiptdd").
		Select("TRIM(trectdd_nofpum) AS trectdd_nofpum, COALESCE(trectdd_jumlah, 0) AS trectdd_jumlah").
		Where("TRIM(trectdd_trectdtrecthno) = TRIM(?)", noReceipt).
		Scan(&invs)

	// 4. Ambil Rincian Kurang / Lebih Bayar
	var hubs []struct {
		CAID       string  `gorm:"column:thrd_caid"`
		Jumlah     float64 `gorm:"column:thrd_jumlah"`
		Keterangan string  `gorm:"column:thrd_keterangan"`
		KodeLK     string  `gorm:"column:thrd_kodelk"`
	}
	database.Table("public.art_t_hubrectd").
		Select("TRIM(thrd_caid) AS thrd_caid, COALESCE(thrd_jumlah, 0) AS thrd_jumlah, COALESCE(TRIM(thrd_keterangan), '') AS thrd_keterangan, COALESCE(TRIM(thrd_kodelk), 'L') AS thrd_kodelk").
		Where("TRIM(thrd_trecthno) = TRIM(?)", noReceipt).
		Scan(&hubs)

	// 5. Tentukan Kode Cabang & Nomor Jurnal (YYMM + KODE_CABANG + T + URUT_5DIGIT)
	cabangKode := "001"
	if len(noReceipt) >= 3 {
		cabangKode = noReceipt[:3]
	}
	tglTrans := head.Tanggal
	if tglTrans.IsZero() {
		tglTrans = time.Now()
	}

	thnBln := tglTrans.Format("0601")
	prefixJur := thnBln + cabangKode + "T"
	var maxUrut int
	database.Raw(`
		SELECT COALESCE(MAX(RIGHT(TRIM(tjurh_no), 5)::int), 0)
		FROM public.gl_t_jurnalh
		WHERE TRIM(tjurh_no) LIKE ?
		  AND RIGHT(TRIM(tjurh_no), 5) ~ '^[0-9]+$'
	`, prefixJur+"%").Scan(&maxUrut)
	noJurnal := fmt.Sprintf("%s%05d", prefixJur, maxUrut+1)

	ketHeader := strings.TrimSpace(fmt.Sprintf("PENERIMAAN PIUTANG %s - %s (%s)", noReceipt, head.CustName, head.Keterangan))
	if head.Keterangan == "" {
		ketHeader = fmt.Sprintf("PENERIMAAN PIUTANG %s - %s", noReceipt, head.CustName)
	}

	// Lookup COA Default Kas/Bank & Piutang Usaha dari Master gl_m_chartaccount
	var coaPiutang string
	database.Table("public.gl_m_chartaccount").
		Select("TRIM(ca_id)").
		Where("COALESCE(ca_aktifyn, 'Y') = 'Y' AND (TRIM(ca_id) = 'A102010100' OR UPPER(ca_name) LIKE '%PIUTANG USAHA%')").
		Order("ca_id ASC").
		Limit(1).
		Scan(&coaPiutang)
	if coaPiutang == "" {
		coaPiutang = "A102010100"
	}

	var coaKasDefault string
	database.Table("public.gl_m_chartaccount").
		Select("TRIM(ca_id)").
		Where("COALESCE(ca_aktifyn, 'Y') = 'Y' AND (TRIM(ca_id) LIKE 'A101%' OR UPPER(ca_name) LIKE '%KAS%' OR UPPER(ca_name) LIKE '%BANK%')").
		Order("ca_id ASC").
		Limit(1).
		Scan(&coaKasDefault)
	if coaKasDefault == "" {
		coaKasDefault = "A101010100"
	}

	tx := database.Begin()

	// Sinkronkan sequence kolom id agar tidak pernah bentrok setelah migrasi data
	tx.Exec(`
		SELECT setval(
			pg_get_serial_sequence('public.art_t_receiptdd', 'id'),
			COALESCE((SELECT MAX(id) FROM public.art_t_receiptdd), 0) + 1,
			false
		)
	`)

	// 6. Insert Header Jurnal ke gl_t_jurnalh (agar tampil di General Ledger -> Jurnal)
	if err := tx.Table("public.gl_t_jurnalh").Create(map[string]interface{}{
		"tjurh_no":         noJurnal,
		"tjurh_tanggal":    tglTrans,
		"tjurh_type":       "T",
		"tjurh_keterangan": ketHeader,
		"tjurh_deleteyn":   "N",
		"tjurh_postyn":     "Y",
		"tjurh_updateid":   username,
		"tjurh_updatetime": time.Now(),
	}).Error; err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal membuat header jurnal GL: " + err.Error()})
		return
	}

	// 7. Insert Detail DEBET: Pembayaran Customer (Kas / Bank / Giro)
	for _, p := range pays {
		if p.Nilai <= 0 {
			continue
		}

		accCode := coaKasDefault
		bankNameClean := strings.ToUpper(strings.TrimSpace(p.NmBank))
		if bankNameClean != "" && bankNameClean != "BANK" {
			var bankAcc string
			database.Table("public.gl_m_bank").
				Select("TRIM(bank_acccode)").
				Where("COALESCE(TRIM(bank_aktifyn), 'Y') = 'Y' AND UPPER(TRIM(bank_name)) = ?", bankNameClean).
				Limit(1).
				Scan(&bankAcc)
			if bankAcc == "" {
				database.Table("public.gl_m_bank").
					Select("TRIM(bank_acccode)").
					Where("COALESCE(TRIM(bank_aktifyn), 'Y') = 'Y' AND UPPER(TRIM(bank_name)) LIKE ?", "%"+bankNameClean+"%").
					Limit(1).
					Scan(&bankAcc)
			}
			if bankAcc != "" {
				accCode = bankAcc
			}
		} else if p.Type == "2" {
			// Default Transfer Bank ke rekening bank aktif utama (misal BCA)
			var defaultBankAcc string
			database.Table("public.gl_m_bank").
				Select("TRIM(bank_acccode)").
				Where("COALESCE(TRIM(bank_aktifyn), 'Y') = 'Y' AND UPPER(TRIM(bank_name)) LIKE '%BCA%'").
				Order("bank_id ASC").
				Limit(1).
				Scan(&defaultBankAcc)
			if defaultBankAcc != "" {
				accCode = defaultBankAcc
			}
		}

		ketPay := fmt.Sprintf("TERIMA PEMBAYARAN %s (%s %s)", head.CustName, p.NmBank, p.NoBG)
		if err := tx.Table("public.gl_t_jurnald").Create(map[string]interface{}{
			"tjurd_tjurhno":    noJurnal,
			"tjurd_acccode":    accCode,
			"tjurd_agenid":     cabangKode,
			"tjurd_keterangan": strings.TrimSpace(ketPay),
			"tjurd_debet":      p.Nilai,
			"tjurd_kredit":     0,
		}).Error; err != nil {
			tx.Rollback()
			c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal menyimpan detail jurnal pembayaran: " + err.Error()})
			return
		}
	}

	// 8. Insert Detail Kurang / Lebih Bayar
	for _, h := range hubs {
		if h.Jumlah <= 0 || strings.TrimSpace(h.CAID) == "" {
			continue
		}
		isLebih := strings.ToUpper(strings.TrimSpace(h.KodeLK)) == "L"
		var debetVal, kreditVal float64
		if isLebih {
			kreditVal = h.Jumlah
		} else {
			debetVal = h.Jumlah
		}
		ketHub := h.Keterangan
		if ketHub == "" {
			ketHub = fmt.Sprintf("SELISIH PEMBAYARAN %s (%s)", head.CustName, noReceipt)
		}

		if err := tx.Table("public.gl_t_jurnald").Create(map[string]interface{}{
			"tjurd_tjurhno":    noJurnal,
			"tjurd_acccode":    strings.TrimSpace(h.CAID),
			"tjurd_agenid":     cabangKode,
			"tjurd_keterangan": ketHub,
			"tjurd_debet":      debetVal,
			"tjurd_kredit":     kreditVal,
		}).Error; err != nil {
			tx.Rollback()
			c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal menyimpan detail jurnal selisih: " + err.Error()})
			return
		}
	}

	// 9. Insert Detail KREDIT: Pelunasan Piutang Usaha per Faktur
	for _, inv := range invs {
		if inv.Jumlah <= 0 {
			continue
		}
		ketInv := fmt.Sprintf("PELUNASAN FAKTUR %s - %s", inv.NoFPUM, head.CustName)
		if err := tx.Table("public.gl_t_jurnald").Create(map[string]interface{}{
			"tjurd_tjurhno":    noJurnal,
			"tjurd_acccode":    coaPiutang,
			"tjurd_agenid":     cabangKode,
			"tjurd_keterangan": ketInv,
			"tjurd_debet":      0,
			"tjurd_kredit":     inv.Jumlah,
		}).Error; err != nil {
			tx.Rollback()
			c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal menyimpan detail jurnal piutang: " + err.Error()})
			return
		}

		// Update status terbayar & sisa bayar di art_t_invoiceh (khusus milik customer receipt ini)
		tx.Exec(`
			UPDATE public.art_t_invoiceh
			SET artih_dibayar = COALESCE(artih_dibayar, 0) + ?,
			    artih_sisabayar = GREATEST(COALESCE(NULLIF(artih_sisabayar, 0), artih_total, 0) - ?, 0),
			    artih_terbayar = CASE 
			        WHEN GREATEST(COALESCE(NULLIF(artih_sisabayar, 0), artih_total, 0) - ?, 0) <= 0.01 THEN 'Y'
			        ELSE 'N'
			    END
			WHERE (TRIM(artih_nokw) = TRIM(?) OR TRIM(artih_id) = TRIM(?))
			  AND (TRIM(artih_custid) = TRIM(?) OR UPPER(TRIM(artih_custname)) = UPPER(TRIM(?)))
		`, inv.Jumlah, inv.Jumlah, inv.Jumlah, inv.NoFPUM, inv.NoFPUM, head.CustID, head.CustName)
	}

	// 10. Update status posting & nomor jurnal pada art_t_receipth
	if err := tx.Exec(`
		UPDATE public.art_t_receipth 
		SET trecth_postingyn = 'Y',
		    trecth_tjurhno = ?,
		    trecth_updatetime = NOW()
		WHERE TRIM(trecth_no) = TRIM(?)
	`, noJurnal, noReceipt).Error; err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal update status receipt: " + err.Error()})
		return
	}

	tx.Commit()
	c.JSON(http.StatusOK, gin.H{
		"status":    "success",
		"message":   "Transaksi berhasil diposting ke General Ledger",
		"no_jurnal": noJurnal,
	})
}

// 3. POST /api/piutang/penerimaan-pembayaran-kredit/unposting
func UnpostingPenerimaanPembayaranKreditHandler(c *gin.Context) {
	database := getJurnalDB(c)
	if database == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Database tidak terhubung"})
		return
	}

	var req struct {
		NoReceipt string `json:"no_receipt"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.NoReceipt == "" {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "No. Receipt wajib diisi"})
		return
	}

	noReceipt := strings.TrimSpace(req.NoReceipt)

	var oldJurnal string
	database.Table("public.art_t_receipth").
		Select("COALESCE(TRIM(trecth_tjurhno), '')").
		Where("TRIM(trecth_no) = TRIM(?)", noReceipt).
		Scan(&oldJurnal)

	tx := database.Begin()

	if oldJurnal != "" && oldJurnal != "-" {
		tx.Exec("DELETE FROM public.gl_t_jurnald WHERE TRIM(tjurd_tjurhno) = TRIM(?)", oldJurnal)
		tx.Exec("DELETE FROM public.gl_t_jurnalh WHERE TRIM(tjurh_no) = TRIM(?)", oldJurnal)
	}

	if err := tx.Exec(`
		UPDATE public.art_t_receipth 
		SET trecth_postingyn = 'N',
		    trecth_tjurhno = '',
		    trecth_updatetime = NOW()
		WHERE TRIM(trecth_no) = TRIM(?)
	`, noReceipt).Error; err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal unposting transaksi: " + err.Error()})
		return
	}

	tx.Commit()
	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": "Transaksi berhasil di-unposting dan jurnal dihapus dari General Ledger",
	})
}

// GET /api/piutang/penerimaan-pembayaran-kredit/rekapitulasi-tipe2
func GetRekapitulasiTipe2Handler(c *gin.Context) {
	database := getJurnalDB(c)
	if database == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Database tidak terhubung"})
		return
	}

	startDate := c.Query("start_date")
	endDate := c.Query("end_date")
	cabang := c.Query("cabang")
	customer := c.Query("customer")
	noReceipt := c.Query("no_receipt")
	postingYN := c.Query("posting_yn")

	type SubBTT struct {
		BTTID   string  `json:"btt_id"`
		Tanggal string  `json:"tanggal"`
		Jumlah  float64 `json:"jumlah"`
	}

	type InvoiceDetail struct {
		NoFPUM   string   `json:"no_fpum"`
		Tanggal  string   `json:"tanggal"`
		BTT      float64  `json:"btt"`
		Asuransi float64  `json:"asuransi"`
		Tagihan  float64  `json:"tagihan"`
		Terbayar float64  `json:"terbayar"`
		SubBTTs  []SubBTT `json:"sub_btts"`
	}

	type RekapHeader struct {
		NoReceipt     string          `json:"no_receipt"`
		NoJurnal      string          `json:"no_jurnal"`
		Tanggal       string          `json:"tanggal"`
		CustID        string          `json:"cust_id"`
		CustName      string          `json:"cust_name"`
		Cash          float64         `json:"cash"`
		BG            float64         `json:"bg"`
		Transfer      float64         `json:"transfer"`
		Kurang        float64         `json:"kurang"`
		Lebih         float64         `json:"lebih"`
		Invoices      []InvoiceDetail `json:"invoices"`
		TotalKalUang  float64         `json:"total_kal_uang"`
		TotalKalTrans float64         `json:"total_kal_trans"`
	}

	// 1. Ambil data header penerimaan
	query := `
		SELECT 
			TRIM(h.trecth_no) AS no_receipt,
			COALESCE(TRIM(h.trecth_tjurhno), '-') AS no_jurnal,
			TO_CHAR(h.trecth_tanggal, 'YYYY-MM-DD') AS tanggal,
			COALESCE(TRIM(h.trecth_custid), '') AS cust_id,
			COALESCE(TRIM(h.trecth_custname), '') AS cust_name
		FROM public.art_t_receipth h
		WHERE COALESCE(h.trecth_deleteyn, 'N') <> 'Y'
	`
	var args []interface{}
	if startDate != "" && endDate != "" {
		query += " AND h.trecth_tanggal BETWEEN ? AND ?"
		args = append(args, startDate+" 00:00:00", endDate+" 23:59:59")
	}
	// Menggunakan variabel cabang agar tidak memicu error 'declared and not used'

	if cabang != "" && !strings.EqualFold(cabang, "ALL") && !strings.Contains(strings.ToUpper(cabang), "HOLDING") {
		query += ` AND LPAD(TRIM(SUBSTRING(h.trecth_no, 1, 3)), 3, '0') IN (
			SELECT LPAD(TRIM(agen_id::varchar), 3, '0')
			FROM public.glb_m_agen
			WHERE TRIM(agen_id::varchar) = TRIM(?)
			   OR UPPER(TRIM(agen_nama)) = UPPER(TRIM(?))
			   OR agen_nama ILIKE ?
		)`
		args = append(args, cabang, cabang, "%"+cabang+"%")
	}

	if customer != "" {
		query += " AND h.trecth_custname ILIKE ?"
		args = append(args, "%"+customer+"%")
	}
	if noReceipt != "" {
		query += " AND h.trecth_no ILIKE ?"
		args = append(args, "%"+noReceipt+"%")
	}
	if postingYN != "" && postingYN != "ALL" {
		query += " AND h.trecth_postingyn = ?"
		args = append(args, postingYN)
	}
	query += " ORDER BY h.trecth_tanggal DESC, h.trecth_no DESC"

	var rawHeaders []struct {
		NoReceipt string `gorm:"column:no_receipt"`
		NoJurnal  string `gorm:"column:no_jurnal"`
		Tanggal   string `gorm:"column:tanggal"`
		CustID    string `gorm:"column:cust_id"`
		CustName  string `gorm:"column:cust_name"`
	}

	if err := database.Raw(query, args...).Scan(&rawHeaders).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": err.Error()})
		return
	}

	var results []RekapHeader

	for _, rh := range rawHeaders {
		item := RekapHeader{
			NoReceipt: rh.NoReceipt,
			NoJurnal:  rh.NoJurnal,
			Tanggal:   rh.Tanggal,
			CustID:    rh.CustID,
			CustName:  rh.CustName,
			Invoices:  []InvoiceDetail{},
		}

		// Hitung Pembayaran Cash (0), Giro (1), Transfer (2)
		var pays []struct {
			Tipe  string  `gorm:"column:trectd_type"`
			Nilai float64 `gorm:"column:nilai"`
		}
		database.Raw("SELECT trectd_type, SUM(COALESCE(trectd_nilai, 0)) AS nilai FROM public.art_t_receiptd WHERE TRIM(trectd_trecthno) = ? GROUP BY trectd_type", rh.NoReceipt).Scan(&pays)
		for _, p := range pays {
			if p.Tipe == "0" {
				item.Cash += p.Nilai
			} else if p.Tipe == "1" {
				item.BG += p.Nilai
			} else {
				item.Transfer += p.Nilai
			}
		}

		// Hitung Kurang (K) / Lebih (L)
		var hubs []struct {
			KodeLK string  `gorm:"column:thrd_kodelk"`
			Jumlah float64 `gorm:"column:jumlah"`
		}
		database.Raw("SELECT thrd_kodelk, SUM(COALESCE(thrd_jumlah, 0)) AS jumlah FROM public.art_t_hubrectd WHERE TRIM(thrd_trecthno) = ? GROUP BY thrd_kodelk", rh.NoReceipt).Scan(&hubs)
		for _, hb := range hubs {
			if hb.KodeLK == "K" {
				item.Kurang += hb.Jumlah
			} else if hb.KodeLK == "L" {
				item.Lebih += hb.Jumlah
			}
		}

		// Ambil Pelunasan Faktur
		var invRows []struct {
			NoFPUM   string  `gorm:"column:trectdd_nofpum"`
			Jumlah   float64 `gorm:"column:trectdd_jumlah"`
			Tanggal  string  `gorm:"column:tanggal"`
			TotalTag float64 `gorm:"column:total_tag"`
		}
		invQuery := `
			SELECT 
				TRIM(d.trectdd_nofpum) AS trectdd_nofpum,
				COALESCE(d.trectdd_jumlah, 0) AS trectdd_jumlah,
				COALESCE(TO_CHAR(i.artih_tanggal, 'YYYY-MM-DD'), '-') AS tanggal,
				COALESCE(i.artih_total, 0) AS total_tag
			FROM public.art_t_receiptdd d
			LEFT JOIN public.art_t_invoiceh i ON TRIM(d.trectdd_nofpum) = TRIM(i.artih_nokw)
			WHERE TRIM(d.trectdd_trectdtrecthno) = ?
		`
		database.Raw(invQuery, rh.NoReceipt).Scan(&invRows)

		var totalFakturTerbayar float64 = 0

		for _, ir := range invRows {
			inv := InvoiceDetail{
				NoFPUM:   ir.NoFPUM,
				Tanggal:  ir.Tanggal,
				Tagihan:  ir.TotalTag,
				Terbayar: ir.Jumlah,
				SubBTTs:  []SubBTT{},
			}
			if strings.HasSuffix(strings.ToUpper(ir.NoFPUM), "ASR") {
				inv.Asuransi = ir.Jumlah
			} else {
				inv.BTT = ir.Jumlah
			}

			// Sub BTT (jika faktur eConote)
			if !strings.HasSuffix(strings.ToUpper(ir.NoFPUM), "ASR") {
				var btts []struct {
					BTTID   string  `gorm:"column:bttt_id"`
					Tanggal string  `gorm:"column:bttt_tanggal"`
					Harga   float64 `gorm:"column:harga"`
				}
				bttQuery := `
					SELECT 
						TRIM(e.bttt_id) AS bttt_id,
						COALESCE(TO_CHAR(e.bttt_tanggal, 'YYYY-MM-DD'), '-') AS bttt_tanggal,
						COALESCE(e.bttt_harga, 0) + COALESCE(e.bttt_biayapenerus, 0) + COALESCE(pck.pck_biaya, 0) AS harga
					FROM public.art_t_invoiceh inv
					JOIN public.art_t_invoiced invd ON TRIM(inv.artih_id) = TRIM(invd.artid_artihid)
					JOIN public.mkt_t_econote e ON TRIM(invd.artid_bttid) = TRIM(e.bttt_id)
					LEFT JOIN public.pck_t_packing pck ON TRIM(e.bttt_packingid) = TRIM(pck.pck_id)
					WHERE TRIM(inv.artih_nokw) = ?
					ORDER BY e.bttt_id ASC
				`
				database.Raw(bttQuery, ir.NoFPUM).Scan(&btts)
				for _, b := range btts {
					inv.SubBTTs = append(inv.SubBTTs, SubBTT{
						BTTID:   b.BTTID,
						Tanggal: b.Tanggal,
						Jumlah:  b.Harga,
					})
				}
			}

			totalFakturTerbayar += ir.Jumlah
			item.Invoices = append(item.Invoices, inv)
		}

		item.TotalKalUang = item.Cash + item.Transfer + item.BG + item.Kurang
		item.TotalKalTrans = totalFakturTerbayar + item.Lebih

		results = append(results, item)
	}

	c.JSON(http.StatusOK, gin.H{"status": "success", "data": results})
}

// GET /api/piutang/penerimaan-pembayaran-kredit/customers
func GetCustomersByCabangReceiptHandler(c *gin.Context) {
	database := getJurnalDB(c)
	if database == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Database corporate tidak terhubung"})
		return
	}

	cabang := strings.TrimSpace(c.Query("cabang"))
	agenID := strings.TrimSpace(c.Query("agen_id"))

	type CustOpt struct {
		CustID   string `json:"cust_id" gorm:"column:cust_id"`
		CustName string `json:"cust_name" gorm:"column:cust_name"`
	}

	query := database.Table("public.mkt_m_customer c").
		Select("DISTINCT TRIM(c.cust_id) AS cust_id, TRIM(c.cust_name) AS cust_name").
		Joins("LEFT JOIN public.glb_m_agen a ON TRIM(a.agen_id::varchar) = TRIM(c.cust_agenid::varchar) OR LPAD(TRIM(a.agen_id::varchar), 3, '0') = LPAD(TRIM(c.cust_agenid::varchar), 3, '0')").
		Where("COALESCE(TRIM(c.cust_aktifyn), 'Y') = 'Y'")

	//====start
	if cabang != "" && strings.ToUpper(cabang) != "ALL" {
		query = query.Where(`(
			UPPER(TRIM(COALESCE(a.agen_nama, ''))) = UPPER(TRIM(?))
			OR a.agen_nama ILIKE ?
			OR (? <> '' AND LPAD(TRIM(c.cust_agenid::varchar), 3, '0') = LPAD(TRIM(?), 3, '0'))
			OR LPAD(LEFT(TRIM(c.cust_id), 3), 3, '0') IN (
				SELECT LPAD(TRIM(agen_id::varchar), 3, '0')
				FROM public.glb_m_agen
				WHERE UPPER(TRIM(agen_nama)) = UPPER(TRIM(?)) OR agen_nama ILIKE ?
			)
		)`, cabang, "%"+cabang+"%", agenID, agenID, cabang, "%"+cabang+"%")
	}
	//====end

	var list []CustOpt
	if err := query.Order("cust_name ASC").Scan(&list).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "success", "data": list})
}

// GET /api/piutang/penerimaan-pembayaran-kredit/banks
func GetReceiptBanksHandler(c *gin.Context) {
	database := getJurnalDB(c)
	if database == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Database tidak terhubung"})
		return
	}

	type BankOpt struct {
		BankID      string `json:"bank_id" gorm:"column:bank_id"`
		BankName    string `json:"bank_name" gorm:"column:bank_name"`
		BankAccCode string `json:"bank_acccode" gorm:"column:bank_acccode"`
	}

	banks := make([]BankOpt, 0)
	database.Raw(`
		SELECT 
			TRIM(COALESCE(bank_id::varchar, '')) AS bank_id,
			TRIM(COALESCE(bank_name, '')) AS bank_name,
			TRIM(COALESCE(bank_acccode, '')) AS bank_acccode
		FROM public.gl_m_bank
		WHERE COALESCE(TRIM(bank_aktifyn), 'Y') = 'Y'
		  AND TRIM(COALESCE(bank_name, '')) <> ''
		  AND UPPER(TRIM(bank_name)) NOT LIKE '%PANIN%'
		ORDER BY bank_id ASC, bank_name ASC
	`).Scan(&banks)

	c.JSON(http.StatusOK, gin.H{"status": "success", "data": banks})
}

// Pembulatan Rupiah: bagian desimal > 0.5 dibulatkan ke atas (+1), <= 0.5 dibulatkan ke bawah (0)
func bulatkanRupiah(val float64) float64 {
	sign := 1.0
	if val < 0 {
		sign = -1.0
		val = -val
	}
	floorVal := float64(int64(val))
	dec := val - floorVal
	if dec >= 0.5000001 {
		return sign * (floorVal + 1)
	}
	return sign * floorVal
}
