package handler

import (
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

type MutasiRekapRow struct {
	CabangStr  string  `json:"cabang_nama"`
	CustID     string  `json:"cust_id"`
	CustName   string  `json:"cust_name"`
	SaldoAwal  float64 `json:"saldo_awal"`
	Transaksi  float64 `json:"transaksi"`
	Pembayaran float64 `json:"pembayaran"`
	SaldoAkhir float64 `json:"saldo_akhir"`
}

type MutasiDetailItem struct {
	Tanggal          string  `json:"tanggal"`
	NoBukti          string  `json:"no_bukti"`
	Tipe             string  `json:"tipe"` // INVOICE / RECEIPT / CREDIT_NOTE
	InvoiceNominal   float64 `json:"invoice_nominal"`
	TotalTerbayar    float64 `json:"total_terbayar"`
	PengurangPiutang float64 `json:"pengurang_piutang"`
	BayarKwitansi    float64 `json:"bayar_kwitansi"`
	SelisihPenambah  float64 `json:"selisih_penambah"`
	SaldoBerjalan    float64 `json:"saldo_berjalan"`
}

type MutasiCustomerDetailGroup struct {
	CustID           string             `json:"cust_id"`
	CustName         string             `json:"cust_name"`
	CabangNama       string             `json:"cabang_nama"`
	SaldoAwal        float64            `json:"saldo_awal"`
	SubTotalInvoice  float64            `json:"subtotal_invoice"`
	SubTotalTerbayar float64            `json:"subtotal_terbayar"`
	SubTotalPotongan float64            `json:"subtotal_potongan"`
	SubTotalKwitansi float64            `json:"subtotal_kwitansi"`
	SubTotalPenambah float64            `json:"subtotal_penambah"`
	SaldoAkhir       float64            `json:"saldo_akhir"`
	Details          []MutasiDetailItem `json:"details"`
}

type MutasiKartuRow struct {
	Tanggal     string  `json:"tanggal"`
	NoBukti     string  `json:"no_bukti"`
	Keterangan  string  `json:"keterangan"`
	Penjualan   float64 `json:"penjualan"`
	OrderJemput float64 `json:"order_jemput"`
	TagihTurun  float64 `json:"tagih_turun"`
	Pembayaran  float64 `json:"pembayaran"`
	Saldo       float64 `json:"saldo"`
}

type MutasiKartuGroup struct {
	CustID     string           `json:"cust_id"`
	CustName   string           `json:"cust_name"`
	CabangNama string           `json:"cabang_nama"`
	SaldoAwal  float64          `json:"saldo_awal"`
	SaldoAkhir float64          `json:"saldo_akhir"`
	Rows       []MutasiKartuRow `json:"rows"`
}

// GET /api/piutang/mutasi-piutang
func GetMutasiPiutangHandler(c *gin.Context) {
	database := getJurnalDB(c)
	if database == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Database corporate tidak terhubung"})
		return
	}

	startDate := strings.TrimSpace(c.Query("start_date"))
	endDate := strings.TrimSpace(c.Query("end_date"))
	cabangID := strings.TrimSpace(c.Query("cabang_id"))
	custID := strings.TrimSpace(c.Query("cust_id"))
	modeLaporan := strings.TrimSpace(c.Query("mode")) // 1 = Detail, 2 = Rekap, 3 = Kartu

	if startDate == "" || endDate == "" {
		startDate = time.Now().Format("2006-01") + "-01"
		endDate = time.Now().Format("2006-01-02")
	}

	startTS := startDate + " 00:00:00"
	endTS := endDate + " 23:59:59"

	// 1. Ambil daftar Customer aktif sesuai filter cabang/customer
	type CustHead struct {
		CustID     string `gorm:"column:cust_id"`
		CustName   string `gorm:"column:cust_name"`
		CabangNama string `gorm:"column:agen_nama"`
	}

	custQuery := database.Table("public.mkt_m_customer c").
		Select(`
			TRIM(c.cust_id::varchar) AS cust_id,
			TRIM(c.cust_name::varchar) AS cust_name,
			COALESCE(NULLIF(TRIM(a.agen_nama::varchar), ''), 'PUSAT') AS agen_nama
		`).
		Joins("LEFT JOIN public.glb_m_agen a ON TRIM(a.agen_id::varchar) = TRIM(c.cust_agenid::varchar)").
		Where("COALESCE(TRIM(c.cust_aktifyn), 'Y') = 'Y'")

	if custID != "" && custID != "ALL" {
		custQuery = custQuery.Where("TRIM(c.cust_id::varchar) = TRIM(?)", custID)
	}
	if cabangID != "" && cabangID != "ALL" {
		custQuery = custQuery.Where(
			"(TRIM(c.cust_agenid::varchar) = TRIM(?) OR TRIM(COALESCE(a.agen_cabangid::varchar, '')) = TRIM(?))",
			cabangID, cabangID,
		)
	}

	var custList []CustHead
	if err := custQuery.Order("c.cust_name ASC").Scan(&custList).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal query data customer: " + err.Error()})
		return
	}

	// =========================================================================
	// HELPER AGREGASI GLOBAL (MEMANGKAS N+1 QUERY)
	// =========================================================================
	type SumRow struct {
		CustID string  `gorm:"column:cust_id"`
		Total  float64 `gorm:"column:total"`
	}
	loadMap := func(sql string, args ...interface{}) map[string]float64 {
		var rows []SumRow
		database.Raw(sql, args...).Scan(&rows)
		m := make(map[string]float64, len(rows))
		for _, r := range rows {
			m[strings.TrimSpace(r.CustID)] = r.Total
		}
		return m
	}

	// Saldo awal dinamis (sebelum start_date) — artih_total sudah termasuk PPN 1.1%
	invLaluMap := loadMap(`
		SELECT TRIM(artih_custid::varchar) AS cust_id, COALESCE(SUM(artih_total), 0) AS total
		FROM public.art_t_invoiceh
		WHERE artih_tanggal < ? AND COALESCE(TRIM(artih_delete), 'N') = 'N'
		GROUP BY TRIM(artih_custid::varchar)
	`, startTS)

	bayarLaluMap := loadMap(`
		SELECT sub.cust_id, COALESCE(SUM(sub.nilai), 0) AS total
		FROM (
			SELECT
				TRIM(h.trecth_custid::varchar) AS cust_id,
				TRIM(h.trecth_no::varchar) AS rec_no,
				COALESCE(MAX(d.trectd_nilai), 0) AS nilai
			FROM public.art_t_receipth h
			INNER JOIN public.art_t_receiptd d
				ON TRIM(d.trectd_trecthno::varchar) = TRIM(h.trecth_no::varchar)
			WHERE h.trecth_tanggal < ? AND COALESCE(TRIM(h.trecth_deleteyn), 'N') = 'N'
			GROUP BY TRIM(h.trecth_custid::varchar), TRIM(h.trecth_no::varchar)
		) sub
		GROUP BY sub.cust_id
	`, startTS)

	potongLaluMap := loadMap(`
		SELECT TRIM(h.thrd_custid::varchar) AS cust_id, COALESCE(SUM(h.thrd_jumlah), 0) AS total
		FROM public.art_t_hubrectd h
		INNER JOIN public.art_t_receipth r
			ON TRIM(r.trecth_no::varchar) = TRIM(h.thrd_trecthno::varchar)
		WHERE r.trecth_tanggal < ?
		  AND COALESCE(TRIM(r.trecth_deleteyn), 'N') = 'N'
		  AND (TRIM(h.thrd_kodelk) = 'K' OR (TRIM(h.thrd_kodelk) = 'L' AND TRIM(h.thrd_caid) = 'B106010300'))
		GROUP BY TRIM(h.thrd_custid::varchar)
	`, startTS)

	cnLaluMap := loadMap(`
		SELECT TRIM(artcnh_custid::varchar) AS cust_id, COALESCE(SUM(artcnh_total), 0) AS total
		FROM public.art_t_creditnoteh
		WHERE artcnh_tanggal < ?
		  AND COALESCE(TRIM(artcnh_postingyn), 'N') = 'Y'
		  AND COALESCE(TRIM(artcnh_deleteyn), 'N') = 'N'
		GROUP BY TRIM(artcnh_custid::varchar)
	`, startTS)

	// Basis saldo awal dari ar_t_sapiutang (gunakan tahun terbaru yang tersedia <= tahun startDate, atau 2025)
	saAwalMap := loadMap(`
		SELECT TRIM(sa_custid::varchar) AS cust_id, COALESCE(SUM(sa_awal), 0) AS total
		FROM public.ar_t_sapiutang
		WHERE TRIM(sa_tahun::varchar) = '2025'
		GROUP BY TRIM(sa_custid::varchar)
	`)

	getSaldoAwal := func(cID string) float64 {
		return saAwalMap[cID] + invLaluMap[cID] - (bayarLaluMap[cID] + potongLaluMap[cID] + cnLaluMap[cID])
	}

	// =========================================================================
	// MODE 2: REKAP PELANGGAN (SESUAI rpt_mutasiPiutangRekap.asp)
	// =========================================================================
	if modeLaporan == "2" {
		invMap := loadMap(`
			SELECT TRIM(artih_custid::varchar) AS cust_id, COALESCE(SUM(artih_total), 0) AS total
			FROM public.art_t_invoiceh
			WHERE artih_tanggal BETWEEN ? AND ? AND COALESCE(TRIM(artih_delete), 'N') = 'N'
			GROUP BY TRIM(artih_custid::varchar)
		`, startTS, endTS)

		bayarMap := loadMap(`
			SELECT sub.cust_id, COALESCE(SUM(sub.nilai), 0) AS total
			FROM (
				SELECT
					TRIM(h.trecth_custid::varchar) AS cust_id,
					TRIM(h.trecth_no::varchar) AS rec_no,
					COALESCE(MAX(d.trectd_nilai), 0) AS nilai
				FROM public.art_t_receipth h
				INNER JOIN public.art_t_receiptd d
					ON TRIM(d.trectd_trecthno::varchar) = TRIM(h.trecth_no::varchar)
				WHERE h.trecth_tanggal BETWEEN ? AND ?
				  AND COALESCE(TRIM(h.trecth_deleteyn), 'N') = 'N'
				GROUP BY TRIM(h.trecth_custid::varchar), TRIM(h.trecth_no::varchar)
			) sub
			GROUP BY sub.cust_id
		`, startTS, endTS)

		// Pengurang ('K') + Penambah/Selisih ('L' & B106010300) pada periode yang sama
		hubMap := loadMap(`
			SELECT TRIM(h.thrd_custid::varchar) AS cust_id, COALESCE(SUM(h.thrd_jumlah), 0) AS total
			FROM public.art_t_hubrectd h
			INNER JOIN public.art_t_receipth r
				ON TRIM(r.trecth_no::varchar) = TRIM(h.thrd_trecthno::varchar)
			WHERE r.trecth_tanggal BETWEEN ? AND ?
			  AND COALESCE(TRIM(r.trecth_deleteyn), 'N') = 'N'
			  AND (TRIM(h.thrd_kodelk) = 'K' OR (TRIM(h.thrd_kodelk) = 'L' AND TRIM(h.thrd_caid) = 'B106010300'))
			GROUP BY TRIM(h.thrd_custid::varchar)
		`, startTS, endTS)

		cnMap := loadMap(`
			SELECT TRIM(artcnh_custid::varchar) AS cust_id, COALESCE(SUM(artcnh_total), 0) AS total
			FROM public.art_t_creditnoteh
			WHERE artcnh_tanggal BETWEEN ? AND ?
			  AND COALESCE(TRIM(artcnh_postingyn), 'N') = 'Y'
			  AND COALESCE(TRIM(artcnh_deleteyn), 'N') = 'N'
			GROUP BY TRIM(artcnh_custid::varchar)
		`, startTS, endTS)

		rekapList := make([]MutasiRekapRow, 0)
		for _, ch := range custList {
			saldoAwal := getSaldoAwal(ch.CustID)
			totalInv := invMap[ch.CustID]
			totalBayar := bayarMap[ch.CustID] + hubMap[ch.CustID] + cnMap[ch.CustID]
			saldoAkhir := (saldoAwal + totalInv) - totalBayar

			if saldoAwal != 0 || totalInv != 0 || totalBayar != 0 {
				rekapList = append(rekapList, MutasiRekapRow{
					CabangStr:  ch.CabangNama,
					CustID:     ch.CustID,
					CustName:   ch.CustName,
					SaldoAwal:  saldoAwal,
					Transaksi:  totalInv,
					Pembayaran: totalBayar,
					SaldoAkhir: saldoAkhir,
				})
			}
		}

		c.JSON(http.StatusOK, gin.H{
			"status": "success",
			"mode":   "2",
			"data":   rekapList,
		})
		return
	}

	// =========================================================================
	// MODE 3: KARTU PIUTANG (DIURUTKAN KRONOLOGIS INVOICE + RECEIPT + CN)
	// =========================================================================
	if modeLaporan == "3" {
		kartuGroups := make([]MutasiKartuGroup, 0)

		for _, ch := range custList {
			saldoAwal := getSaldoAwal(ch.CustID)
			rows := make([]MutasiKartuRow, 0)

			// Invoice Rows
			type InvRow struct {
				ID      string    `gorm:"column:artih_id"`
				Tanggal time.Time `gorm:"column:artih_tanggal"`
				Total   float64   `gorm:"column:artih_total"`
			}
			var invRows []InvRow
			database.Table("public.art_t_invoiceh").
				Select("TRIM(artih_id::varchar) AS artih_id, artih_tanggal, COALESCE(artih_total, 0) AS artih_total").
				Where("TRIM(artih_custid::varchar) = TRIM(?) AND artih_tanggal BETWEEN ? AND ? AND COALESCE(TRIM(artih_delete), 'N') = 'N'", ch.CustID, startTS, endTS).
				Order("artih_tanggal ASC, artih_id ASC").
				Scan(&invRows)

			for _, inv := range invRows {
				rows = append(rows, MutasiKartuRow{
					Tanggal:    inv.Tanggal.Format("2006-01-02"),
					NoBukti:    inv.ID,
					Keterangan: "Penjualan Kredit (Invoice)",
					Penjualan:  inv.Total,
				})
			}

			// Receipt Rows (grouped by receipt header to avoid duplication)
			type RectRow struct {
				No      string    `gorm:"column:trecth_no"`
				Tanggal time.Time `gorm:"column:trecth_tanggal"`
				Nilai   float64   `gorm:"column:nilai"`
			}
			var rectRows []RectRow
			database.Raw(`
				SELECT
					TRIM(h.trecth_no::varchar) AS trecth_no,
					h.trecth_tanggal,
					COALESCE(SUM(d.trectd_nilai), 0) AS nilai
				FROM public.art_t_receipth h
				INNER JOIN public.art_t_receiptd d
					ON TRIM(d.trectd_trecthno::varchar) = TRIM(h.trecth_no::varchar)
				WHERE TRIM(h.trecth_custid::varchar) = TRIM(?)
				  AND h.trecth_tanggal BETWEEN ? AND ?
				  AND COALESCE(TRIM(h.trecth_deleteyn), 'N') = 'N'
				GROUP BY TRIM(h.trecth_no::varchar), h.trecth_tanggal
				ORDER BY h.trecth_tanggal ASC, TRIM(h.trecth_no::varchar) ASC
			`, ch.CustID, startTS, endTS).Scan(&rectRows)

			for _, r := range rectRows {
				rows = append(rows, MutasiKartuRow{
					Tanggal:    r.Tanggal.Format("2006-01-02"),
					NoBukti:    r.No,
					Keterangan: "Penerimaan Pembayaran Kas/Bank",
					Pembayaran: r.Nilai,
				})
			}

			// Credit Note Rows
			type CNRow struct {
				No      string    `gorm:"column:artcnh_no"`
				Tanggal time.Time `gorm:"column:artcnh_tanggal"`
				Total   float64   `gorm:"column:artcnh_total"`
			}
			var cnRows []CNRow
			database.Table("public.art_t_creditnoteh").
				Select("TRIM(artcnh_no::varchar) AS artcnh_no, artcnh_tanggal, COALESCE(artcnh_total, 0) AS artcnh_total").
				Where("TRIM(artcnh_custid::varchar) = TRIM(?) AND artcnh_tanggal BETWEEN ? AND ? AND COALESCE(TRIM(artcnh_postingyn), 'N') = 'Y' AND COALESCE(TRIM(artcnh_deleteyn), 'N') = 'N'", ch.CustID, startTS, endTS).
				Scan(&cnRows)

			for _, cn := range cnRows {
				rows = append(rows, MutasiKartuRow{
					Tanggal:    cn.Tanggal.Format("2006-01-02"),
					NoBukti:    "CN - " + cn.No,
					Keterangan: "Credit Note (Pengurang Piutang)",
					Pembayaran: cn.Total,
				})
			}

			// Urutkan kronologis lalu hitung saldo berjalan
			sort.SliceStable(rows, func(i, j int) bool {
				if rows[i].Tanggal != rows[j].Tanggal {
					return rows[i].Tanggal < rows[j].Tanggal
				}
				return rows[i].NoBukti < rows[j].NoBukti
			})

			saldoBerjalan := saldoAwal
			for i := range rows {
				saldoBerjalan += rows[i].Penjualan - rows[i].Pembayaran
				rows[i].Saldo = saldoBerjalan
			}

			if saldoAwal != 0 || len(rows) > 0 {
				kartuGroups = append(kartuGroups, MutasiKartuGroup{
					CustID:     ch.CustID,
					CustName:   ch.CustName,
					CabangNama: ch.CabangNama,
					SaldoAwal:  saldoAwal,
					SaldoAkhir: saldoBerjalan,
					Rows:       rows,
				})
			}
		}

		c.JSON(http.StatusOK, gin.H{
			"status": "success",
			"mode":   "3",
			"data":   kartuGroups,
		})
		return
	}

	// =========================================================================
	// MODE 1: DETAIL TRANSAKSI (DEFAULT)
	// =========================================================================
	detailGroups := make([]MutasiCustomerDetailGroup, 0)

	for _, ch := range custList {
		saldoAwal := getSaldoAwal(ch.CustID)
		details := make([]MutasiDetailItem, 0)
		var subInv, subTerima, subPotong, subKwitansi, subPenambah float64

		// A. Rincian Invoice
		type InvDetail struct {
			ID      string    `gorm:"column:artih_id"`
			Tanggal time.Time `gorm:"column:artih_tanggal"`
			Total   float64   `gorm:"column:artih_total"`
		}
		var invoices []InvDetail
		database.Table("public.art_t_invoiceh").
			Select("TRIM(artih_id::varchar) AS artih_id, artih_tanggal, COALESCE(artih_total, 0) AS artih_total").
			Where("TRIM(artih_custid::varchar) = TRIM(?) AND artih_tanggal BETWEEN ? AND ? AND COALESCE(TRIM(artih_delete), 'N') = 'N'", ch.CustID, startTS, endTS).
			Order("artih_tanggal ASC, artih_id ASC").
			Scan(&invoices)

		for _, inv := range invoices {
			subInv += inv.Total
			details = append(details, MutasiDetailItem{
				Tanggal:        inv.Tanggal.Format("2006-01-02"),
				NoBukti:        inv.ID,
				Tipe:           "INVOICE",
				InvoiceNominal: inv.Total,
			})
		}

		// B. Rincian Kwitansi Pembayaran (art_t_receiptd + art_t_receiptdd)
		type ReceiptDetail struct {
			No      string    `gorm:"column:trecth_no"`
			Tanggal time.Time `gorm:"column:trecth_tanggal"`
			Nilai   float64   `gorm:"column:nilai"`
			Terima  float64   `gorm:"column:terima"`
		}
		var receipts []ReceiptDetail
		database.Raw(`
			SELECT
				TRIM(h.trecth_no::varchar) AS trecth_no,
				h.trecth_tanggal,
				COALESCE(MAX(d.trectd_nilai), 0) AS nilai,
				COALESCE(dd_sum.total_dd, 0) AS terima
			FROM public.art_t_receipth h
			LEFT JOIN public.art_t_receiptd d
				ON TRIM(d.trectd_trecthno::varchar) = TRIM(h.trecth_no::varchar)
			LEFT JOIN (
				SELECT
					TRIM(trectdd_trectdtrecthno::varchar) AS rec_no,
					SUM(COALESCE(trectdd_jumlah, 0)) AS total_dd
				FROM public.art_t_receiptdd
				GROUP BY TRIM(trectdd_trectdtrecthno::varchar)
			) dd_sum ON dd_sum.rec_no = TRIM(h.trecth_no::varchar)
			WHERE TRIM(h.trecth_custid::varchar) = TRIM(?)
			  AND h.trecth_tanggal BETWEEN ? AND ?
			  AND COALESCE(TRIM(h.trecth_deleteyn), 'N') = 'N'
			GROUP BY TRIM(h.trecth_no::varchar), h.trecth_tanggal, dd_sum.total_dd
			ORDER BY h.trecth_tanggal ASC, TRIM(h.trecth_no::varchar) ASC
		`, ch.CustID, startTS, endTS).Scan(&receipts)

		for _, rec := range receipts {
			var jmlPotong float64
			database.Table("public.art_t_hubrectd").
				Where("TRIM(thrd_trecthno::varchar) = TRIM(?) AND TRIM(thrd_kodelk) = 'K'", rec.No).
				Select("COALESCE(SUM(thrd_jumlah), 0)").
				Scan(&jmlPotong)

			var jmlTambah float64
			database.Table("public.art_t_hubrectd").
				Where("TRIM(thrd_trecthno::varchar) = TRIM(?) AND TRIM(thrd_kodelk) = 'L' AND TRIM(thrd_caid) = 'B106010300'", rec.No).
				Select("COALESCE(SUM(thrd_jumlah), 0)").
				Scan(&jmlTambah)

			subTerima += rec.Terima
			subPotong += jmlPotong
			subKwitansi += rec.Nilai
			subPenambah += jmlTambah

			details = append(details, MutasiDetailItem{
				Tanggal:          rec.Tanggal.Format("2006-01-02"),
				NoBukti:          rec.No,
				Tipe:             "RECEIPT",
				TotalTerbayar:    rec.Terima,
				PengurangPiutang: jmlPotong,
				BayarKwitansi:    rec.Nilai,
				SelisihPenambah:  jmlTambah,
			})
		}

		// C. Rincian Credit Note
		type CNDetail struct {
			No      string    `gorm:"column:artcnh_no"`
			Tanggal time.Time `gorm:"column:artcnh_tanggal"`
			Total   float64   `gorm:"column:artcnh_total"`
		}
		var cns []CNDetail
		database.Table("public.art_t_creditnoteh").
			Select("TRIM(artcnh_no::varchar) AS artcnh_no, artcnh_tanggal, COALESCE(artcnh_total, 0) AS artcnh_total").
			Where("TRIM(artcnh_custid::varchar) = TRIM(?) AND artcnh_tanggal BETWEEN ? AND ? AND COALESCE(TRIM(artcnh_postingyn), 'N') = 'Y' AND COALESCE(TRIM(artcnh_deleteyn), 'N') = 'N'", ch.CustID, startTS, endTS).
			Scan(&cns)

		for _, cn := range cns {
			subPotong += cn.Total
			details = append(details, MutasiDetailItem{
				Tanggal:          cn.Tanggal.Format("2006-01-02"),
				NoBukti:          "CN - " + cn.No,
				Tipe:             "CREDIT_NOTE",
				PengurangPiutang: cn.Total,
			})
		}

		saldoAkhir := (saldoAwal + subInv) - (subKwitansi + subPotong + subPenambah)

		if saldoAwal != 0 || len(details) > 0 {
			detailGroups = append(detailGroups, MutasiCustomerDetailGroup{
				CustID:           ch.CustID,
				CustName:         ch.CustName,
				CabangNama:       ch.CabangNama,
				SaldoAwal:        saldoAwal,
				SubTotalInvoice:  subInv,
				SubTotalTerbayar: subTerima,
				SubTotalPotongan: subPotong,
				SubTotalKwitansi: subKwitansi,
				SubTotalPenambah: subPenambah,
				SaldoAkhir:       saldoAkhir,
				Details:          details,
			})
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"status": "success",
		"mode":   "1",
		"data":   detailGroups,
	})
}

// GET /api/customers & GET /api/marketing/customers
func GetCustomerDropdownHandler(c *gin.Context) {
	database := getJurnalDB(c)
	if database == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Database corporate tidak terhubung"})
		return
	}

	type CustOption struct {
		CustID   string `json:"cust_id" gorm:"column:cust_id"`
		CustName string `json:"cust_name" gorm:"column:cust_name"`
		AgenID   string `json:"cust_agenid" gorm:"column:cust_agenid"`
	}

	var customers []CustOption
	database.Table("public.mkt_m_customer").
		Select("TRIM(cust_id::varchar) AS cust_id, TRIM(cust_name::varchar) AS cust_name, COALESCE(TRIM(cust_agenid::varchar), '') AS cust_agenid").
		Where("COALESCE(TRIM(cust_aktifyn), 'Y') = 'Y'").
		Order("cust_name ASC").
		Scan(&customers)

	c.JSON(http.StatusOK, gin.H{
		"status": "success",
		"data":   customers,
	})
}
