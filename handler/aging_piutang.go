package handler

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

type AgingPiutangRow struct {
	CustID        string  `json:"cust_id" gorm:"column:cust_id"`
	CustName      string  `json:"cust_name" gorm:"column:cust_name"`
	CabangID      string  `json:"cabang_id" gorm:"column:cabang_id"`
	CabangNama    string  `json:"cabang_nama" gorm:"column:cabang_nama"`
	NoInvoice     string  `json:"no_invoice" gorm:"column:no_invoice"`
	TglInvoice    string  `json:"tgl_invoice" gorm:"column:tgl_invoice"`
	TglTukar      string  `json:"tgl_tukar" gorm:"column:tgl_tukar"`
	NamaTukar     string  `json:"nama_tukar" gorm:"column:nama_tukar"`
	TglJT         string  `json:"tgl_jt" gorm:"column:tgl_jt"`
	TglJatuhTempo string  `json:"tgl_jatuh_tempo" gorm:"column:tgl_jatuh_tempo"`
	TotalTagihan  float64 `json:"total_tagihan" gorm:"column:total_tagihan"`
	TotalBayar    float64 `json:"total_bayar" gorm:"column:total_bayar"`
	SisaPiutang   float64 `json:"sisa_piutang" gorm:"column:sisa_piutang"`
	UmurHari      int     `json:"umur_hari" gorm:"column:umur_hari"`
	BucketCurrent float64 `json:"bucket_current"`
	Bucket31_60   float64 `json:"bucket_31_60"`
	Bucket61_90   float64 `json:"bucket_61_90"`
	BucketOver90  float64 `json:"bucket_over_90"`
}

// GET /api/piutang/aging
func GetAgingPiutangHandler(c *gin.Context) {
	database := getJurnalDB(c)
	if database == nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"status":  "error",
			"message": "Database corporate tidak terhubung",
		})
		return
	}

	startDate := strings.TrimSpace(c.Query("start_date"))
	endDate := strings.TrimSpace(c.Query("end_date"))
	cabangID := strings.TrimSpace(c.Query("cabang_id"))
	custID := strings.TrimSpace(c.Query("cust_id"))
	bypassTanggal := c.Query("bypass_tanggal") == "true" || c.Query("bypass_tanggal") == "1"

	subqueryDateFilter := ""
	var subqueryParams []interface{}
	if !bypassTanggal && startDate != "" && endDate != "" {
		subqueryDateFilter = " AND inv.artih_tanggal BETWEEN ? AND ?"
		subqueryParams = append(subqueryParams, startDate+" 00:00:00", endDate+" 23:59:59")
	}

	subquerySql := fmt.Sprintf(`LEFT JOIN (
		SELECT 
			TRIM(d.artid_artihid) AS artid_artihid, 
			SUM(COALESCE(r.trectddd_bayar, 0)) AS total_terbayar
		FROM public.art_t_invoiced d
		INNER JOIN public.art_t_invoiceh inv ON TRIM(inv.artih_id) = TRIM(d.artid_artihid)
		LEFT JOIN public.art_t_receiptdddd r ON TRIM(r.trectddd_nobtt) = TRIM(d.artid_bttid)
		WHERE COALESCE(inv.artih_delete, 'N') = 'N'%s
		GROUP BY TRIM(d.artid_artihid)
	) rp ON rp.artid_artihid = TRIM(h.artih_id)`, subqueryDateFilter)

	// Subquery agregat Tukar Faktur (mencocokkan format /FP maupun 11-digit migrasi)
	tfJoinSql := `LEFT JOIN (
		SELECT
			TRIM(artitf_artihid) AS tf_id,
			MAX(artitf_tanggal) AS tgl_tukar,
			MAX(COALESCE(artitf_nama, '')) AS nama_tukar,
			MAX(artitf_tgljt) AS tgl_jt_tf
		FROM public.art_t_invoicetf
		WHERE TRIM(COALESCE(artitf_artihid, '')) <> ''
		GROUP BY TRIM(artitf_artihid)
	) tf ON (
		TRIM(LOWER(tf.tf_id)) = TRIM(LOWER(h.artih_id))
		OR (
			TRIM(tf.tf_id) ~ '^[0-9]{11}$'
			AND TRIM(LOWER(h.artih_id)) = LOWER(
				LEFT(TRIM(tf.tf_id), 3) || RIGHT(TRIM(tf.tf_id), 4) || '/' ||
				SUBSTRING(TRIM(tf.tf_id), 4, 2) || '/20' || SUBSTRING(TRIM(tf.tf_id), 6, 2) || '/FP'
			)
		)
		OR (
			TRIM(h.artih_id) ~ '^[0-9]{11}$'
			AND TRIM(LOWER(tf.tf_id)) = LOWER(
				LEFT(TRIM(h.artih_id), 3) || RIGHT(TRIM(h.artih_id), 4) || '/' ||
				SUBSTRING(TRIM(h.artih_id), 4, 2) || '/20' || SUBSTRING(TRIM(h.artih_id), 6, 2) || '/FP'
			)
		)
	)`

	// Subquery agregat pelunasan faktur/kwitansi dari art_t_receiptdd
	ddJoinSql := `LEFT JOIN (
		SELECT
			TRIM(UPPER(dd.trectdd_nofpum)) AS ref_no,
			SUM(COALESCE(dd.trectdd_jumlah, 0)) AS total_bayar_dd
		FROM public.art_t_receiptdd dd
		INNER JOIN public.art_t_receipth rh
			ON TRIM(rh.trecth_no) = TRIM(dd.trectdd_trectdtrecthno)
		WHERE COALESCE(TRIM(rh.trecth_deleteyn), 'N') <> 'Y'
		  AND TRIM(COALESCE(dd.trectdd_nofpum, '')) <> ''
		GROUP BY TRIM(UPPER(dd.trectdd_nofpum))
	) rp_dd ON (
		rp_dd.ref_no = TRIM(UPPER(COALESCE(h.artih_nokw, '')))
		OR rp_dd.ref_no = TRIM(UPPER(h.artih_id))
	)`

	query := database.Table("public.art_t_invoiceh h").
		Select(`
			TRIM(h.artih_custid) AS cust_id,
			COALESCE(c.cust_name, h.artih_custname) AS cust_name,
			LPAD(LEFT(TRIM(h.artih_id), 3), 3, '0') AS cabang_id,
			COALESCE(a.agen_nama, 'DLI PUSAT') AS cabang_nama,
			CASE 
				WHEN TRIM(COALESCE(h.artih_id, '')) ~ '^[0-9]{11}$' THEN
					SUBSTRING(TRIM(h.artih_id), 1, 3) || RIGHT(TRIM(h.artih_id), 4) || '/' || TO_CHAR(h.artih_tanggal, 'MM/YYYY') || '/FP'
				ELSE TRIM(h.artih_id)
			END AS no_invoice,
			TO_CHAR(h.artih_tanggal, 'YYYY-MM-DD') AS tgl_invoice,
			COALESCE(TO_CHAR(tf.tgl_tukar, 'YYYY-MM-DD'), '-') AS tgl_tukar,
			COALESCE(NULLIF(TRIM(tf.nama_tukar), ''), '-') AS nama_tukar,
			COALESCE(
				TO_CHAR(tf.tgl_jt_tf, 'YYYY-MM-DD'),
				TO_CHAR(NULLIF(to_jsonb(h)->>'artih_tgltempo', '')::date, 'YYYY-MM-DD'),
				TO_CHAR(COALESCE(tf.tgl_tukar, h.artih_tanggal) + (
					COALESCE(NULLIF(REGEXP_REPLACE(COALESCE(to_jsonb(c)->>'cust_kredit', to_jsonb(c)->>'cust_top', '30'), '[^0-9]', '', 'g'), ''), '30')::int || ' days'
				)::interval, 'YYYY-MM-DD')
			) AS tgl_jt,
			COALESCE(
				TO_CHAR(tf.tgl_jt_tf, 'YYYY-MM-DD'),
				TO_CHAR(NULLIF(to_jsonb(h)->>'artih_tgltempo', '')::date, 'YYYY-MM-DD'),
				TO_CHAR(COALESCE(tf.tgl_tukar, h.artih_tanggal) + (
					COALESCE(NULLIF(REGEXP_REPLACE(COALESCE(to_jsonb(c)->>'cust_kredit', to_jsonb(c)->>'cust_top', '30'), '[^0-9]', '', 'g'), ''), '30')::int || ' days'
				)::interval, 'YYYY-MM-DD')
			) AS tgl_jatuh_tempo,
			COALESCE(h.artih_total, 0) AS total_tagihan,
			GREATEST(
				COALESCE(rp.total_terbayar, 0),
				COALESCE(rp_dd.total_bayar_dd, 0),
				COALESCE(h.artih_dibayar, 0)
			) AS total_bayar,
			GREATEST(
				COALESCE(h.artih_total, 0) - GREATEST(
					COALESCE(rp.total_terbayar, 0),
					COALESCE(rp_dd.total_bayar_dd, 0),
					COALESCE(h.artih_dibayar, 0)
				),
				0
			) AS sisa_piutang,
			GREATEST(CURRENT_DATE - COALESCE(tf.tgl_tukar, h.artih_tanggal)::date, 0) AS umur_hari
		`).
		Joins("LEFT JOIN public.mkt_m_customer c ON TRIM(c.cust_id) = TRIM(h.artih_custid)").
		Joins("LEFT JOIN public.glb_m_agen a ON a.agen_id::varchar = LPAD(LEFT(TRIM(h.artih_id), 3), 3, '0')").
		Joins(subquerySql, subqueryParams...).
		Joins(tfJoinSql).
		Joins(ddJoinSql).
		Where("COALESCE(TRIM(h.artih_delete), 'N') = 'N'").
		Where("COALESCE(TRIM(h.artih_terbayar), 'N') <> 'Y'").
		Where(`(COALESCE(h.artih_total, 0) - GREATEST(
			COALESCE(rp.total_terbayar, 0),
			COALESCE(rp_dd.total_bayar_dd, 0),
			COALESCE(h.artih_dibayar, 0)
		)) >= 1`)

	if !bypassTanggal && startDate != "" && endDate != "" {
		query = query.Where("h.artih_tanggal BETWEEN ? AND ?", startDate+" 00:00:00", endDate+" 23:59:59")
	}

	if cabangID != "" && cabangID != "ALL" {
		query = query.Where("LPAD(LEFT(TRIM(h.artih_id), 3), 3, '0') = LPAD(?, 3, '0')", cabangID)
	}

	if custID != "" && custID != "ALL" {
		query = query.Where("TRIM(h.artih_custid) = TRIM(?)", custID)
	}

	var rawData []AgingPiutangRow
	if err := query.Order("h.artih_custid ASC, h.artih_tanggal ASC").Scan(&rawData).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": err.Error()})
		return
	}

	finalData := make([]AgingPiutangRow, 0, len(rawData))
	var totalCurrent, total31_60, total61_90, totalOver90, grandTotal float64

	for _, item := range rawData {
		row := item
		if row.UmurHari <= 30 {
			row.BucketCurrent = row.SisaPiutang
			totalCurrent += row.SisaPiutang
		} else if row.UmurHari <= 60 {
			row.Bucket31_60 = row.SisaPiutang
			total31_60 += row.SisaPiutang
		} else if row.UmurHari <= 90 {
			row.Bucket61_90 = row.SisaPiutang
			total61_90 += row.SisaPiutang
		} else {
			row.BucketOver90 = row.SisaPiutang
			totalOver90 += row.SisaPiutang
		}
		grandTotal += row.SisaPiutang
		finalData = append(finalData, row)
	}

	c.JSON(http.StatusOK, gin.H{
		"status": "success",
		"data":   finalData,
		"summary": gin.H{
			"total_current": totalCurrent,
			"total_31_60":   total31_60,
			"total_61_90":   total61_90,
			"total_over_90": totalOver90,
			"grand_total":   grandTotal,
		},
	})
}
