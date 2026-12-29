package handler

import (
	"fmt"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type InvoiceListRow struct {
	ArtihID         string     `json:"artih_id" gorm:"column:artih_id"`
	ArtihTanggal    time.Time  `json:"artih_tanggal" gorm:"column:artih_tanggal"`
	ArtihCustID     string     `json:"artih_custid" gorm:"column:artih_custid"`
	CustName        string     `json:"cust_name" gorm:"column:cust_name"`
	ArtihCustName   string     `json:"artih_custname" gorm:"column:artih_custname"`
	CustNPWPName    string     `json:"cust_npwp_name" gorm:"column:cust_npwp_name"`
	CustAlamat      string     `json:"cust_alamat" gorm:"column:cust_alamat"`
	CustAlamat2     string     `json:"cust_alamat2" gorm:"column:cust_alamat2"`
	CustNPWP        string     `json:"cust_npwp" gorm:"column:cust_npwp"`
	NoPO            string     `json:"nopo" gorm:"column:nopo"`
	ArtihKeterangan string     `json:"artih_keterangan" gorm:"column:artih_keterangan"`
	ArtihDelete     string     `json:"artih_delete" gorm:"column:artih_delete"`
	ArtihNoKW       string     `json:"artih_nokw" gorm:"column:artih_nokw"`
	ArtihFktPajak   string     `json:"artih_fktpajak" gorm:"column:artih_fktpajak"`
	ArtihTotal      float64    `json:"artih_total" gorm:"column:artih_total"`
	ArtihDPP        float64    `json:"artih_dpp" gorm:"column:artih_dpp"`
	ArtihPPN        float64    `json:"artih_ppn" gorm:"column:artih_ppn"`
	Terbayar        float64    `json:"terbayar" gorm:"column:terbayar"`
	ArtihJenis      string     `json:"artih_jenis" gorm:"column:artih_jenis"`
	ArtihPostingYN  string     `json:"artih_postingyn" gorm:"column:artih_postingyn"`
	ArtihJournalID  string     `json:"artih_journalid" gorm:"column:artih_journalid"`
	ArtihTglAcc     *time.Time `json:"artih_tglacc" gorm:"column:artih_tglacc"`
	AgenNama        string     `json:"agen_nama" gorm:"column:agen_nama"`
	TglTukarFaktur  string     `json:"tgl_tukar_faktur" gorm:"column:tgl_tukar_faktur"`
	NamaTukarFaktur string     `json:"nama_tukar_faktur" gorm:"column:nama_tukar_faktur"`
	TotalPacking    float64    `json:"total_packing" gorm:"column:total_packing"`
	TotalPenerus    float64    `json:"total_penerus" gorm:"column:total_penerus"`
	TotalAsuransi   float64    `json:"total_asuransi" gorm:"column:total_asuransi"`
}

type InvoiceBTTDetailRow struct {
	BTTTID            string    `json:"bttt_id" gorm:"column:bttt_id"`
	BTTTServID        string    `json:"bttt_servid" gorm:"column:bttt_servid"`
	BTTTTanggal       time.Time `json:"bttt_tanggal" gorm:"column:bttt_tanggal"`
	BTTTAsalName      string    `json:"bttt_asalname" gorm:"column:bttt_asalname"`
	BTTTTujuanNama    string    `json:"bttt_tujuannama" gorm:"column:bttt_tujuannama"`
	BTTTTujuanKota    string    `json:"bttt_tujuankota" gorm:"column:bttt_tujuankota"`
	BTTTTujuanKodepos string    `json:"bttt_tujuankodepos" gorm:"column:bttt_tujuankodepos"` // 🎯 KODEPOS TUJUAN DARI DB
	BTTTVia           string    `json:"bttt_via" gorm:"column:bttt_via"`                     // 🎯 MODA PENGIRIMAN (DARAT/LAUT/UDARA) DARI DB
	BTTTNoSuratJalan  string    `json:"bttt_nosuratjalan" gorm:"column:bttt_nosuratjalan"`
	BTTTNamaBarang    string    `json:"bttt_namabarang" gorm:"column:bttt_namabarang"`
	BTTTJmlUnit       float64   `json:"bttt_jmlunit" gorm:"column:bttt_jmlunit"`
	BTTTBerat         float64   `json:"bttt_berat" gorm:"column:bttt_berat"`
	BTTTUkuran        float64   `json:"bttt_ukuran" gorm:"column:bttt_ukuran"`
	BTTTHarga         float64   `json:"bttt_harga" gorm:"column:bttt_harga"`
	BTTTBiayaPenerus  float64   `json:"bttt_biayapenerus" gorm:"column:bttt_biayapenerus"`
	BiayaPacking      float64   `json:"biaya_packing" gorm:"column:biaya_packing"`
	BiayaAsuransi     float64   `json:"biaya_asuransi" gorm:"column:biaya_asuransi"`
	NoSKB             string    `json:"no_skb" gorm:"column:no_skb"`
	Subtotal          float64   `json:"subtotal" gorm:"column:subtotal"`

	BTTTAsalAlamat      string  `json:"bttt_asalalamat" gorm:"column:bttt_asalalamat"`
	BTTTAsalKota        string  `json:"bttt_asalkota" gorm:"column:bttt_asalkota"`
	BTTTAsalTelp        string  `json:"bttt_asaltelp" gorm:"column:bttt_asaltelp"`
	BTTTAsalAgenNama    string  `json:"bttt_asalagennama" gorm:"column:bttt_asalagennama"`
	BTTTTujuanAlamat    string  `json:"bttt_tujuanalamat" gorm:"column:bttt_tujuanalamat"`
	BTTTTujuanKelurahan string  `json:"bttt_tujuankelurahan" gorm:"column:bttt_tujuankelurahan"`
	BTTTTujuanKecamatan string  `json:"bttt_tujuankecamatan" gorm:"column:bttt_tujuankecamatan"`
	BTTTTujuanTelp      string  `json:"bttt_tujuantelp" gorm:"column:bttt_tujuantelp"`
	BTTTTujuanAgenNama  string  `json:"bttt_tujuanagennama" gorm:"column:bttt_tujuanagennama"`
	BTTTUP              string  `json:"bttt_up" gorm:"column:bttt_up"`
	BTTTPaketYN         string  `json:"bttt_paketyn" gorm:"column:bttt_paketyn"`
	BTTTPembayaran      string  `json:"bttt_pembayaran" gorm:"column:bttt_pembayaran"`
	BTTTJenisHarga      string  `json:"bttt_jenisharga" gorm:"column:bttt_jenisharga"`
	BTTTKet             string  `json:"bttt_ket" gorm:"column:bttt_ket"`
	BTTTBeratVol        float64 `json:"bttt_beratvol" gorm:"column:bttt_beratvol"`
	BTTTUpdateID        string  `json:"bttt_updateid" gorm:"column:bttt_updateid"`
}

type CreateInvoiceReq struct {
	ARTIHTanggal    string   `json:"artih_tanggal" binding:"required"`
	ARTIHTglTempo   string   `json:"artih_tgltempo"`
	ARTIHCustID     string   `json:"artih_custid" binding:"required"`
	ARTIHCustName   string   `json:"artih_custname"`
	ARTIHAgenID     string   `json:"artih_agenid"`
	ARTIHJenis      string   `json:"artih_jenis" binding:"required"` // K, B, T
	ARTIHFktPajak   string   `json:"artih_fktpajak"`
	ARTIHKeterangan string   `json:"artih_keterangan"`
	BTTList         []string `json:"btt_list"`
}

// Helper konversi nama/kode cabang ke 3-digit kode agen resmi Dakota
func resolveKodeAgenNumeric(agenID string, agenNama string) string {
	cleanID := strings.TrimSpace(strings.ToUpper(agenID))
	cleanNama := strings.TrimSpace(strings.ToUpper(agenNama))

	// Mapping paten cabang utama
	if cleanID == "001" || cleanID == "1" || cleanID == "OTA" || strings.Contains(cleanNama, "PUSAT") {
		return "001" // DLI Pusat
	}
	if cleanID == "002" || cleanID == "2" || strings.Contains(cleanNama, "SURABAYA") {
		return "002" // DLI Surabaya
	}
	if cleanID == "006" || cleanID == "6" || strings.Contains(cleanNama, "SEMARANG") {
		return "006" // DLI Semarang
	}

	// Jika berupa angka lain, pastikan pad 3 digit (misal: "3" -> "003")
	numericOnly := regexp.MustCompile(`\D`).ReplaceAllString(cleanID, "")
	if numericOnly != "" {
		if num, err := strconv.Atoi(numericOnly); err == nil {
			return fmt.Sprintf("%03d", num)
		}
	}

	return "001" // Default ke DLI Pusat
}

// 1. GET /api/piutang/invoice (List Grid Invoice)
func GetInvoiceListHandler(c *gin.Context) {
	database := getJurnalDB(c)
	if database == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Database corporate tidak terhubung"})
		return
	}

	startDate := strings.TrimSpace(c.Query("start_date"))
	endDate := strings.TrimSpace(c.Query("end_date"))
	agenID := strings.TrimSpace(c.Query("agen_id"))
	customer := strings.TrimSpace(c.Query("customer"))
	noInvoice := strings.TrimSpace(c.Query("no_invoice"))
	noKwitansi := strings.TrimSpace(c.Query("no_kwitansi"))
	noBTT := strings.TrimSpace(c.Query("no_btt"))
	jenis := strings.TrimSpace(c.Query("jenis"))
	terbayar := strings.TrimSpace(c.Query("terbayar"))
	bypassTanggal := c.Query("bypass_tanggal") == "true" || c.Query("bypass_tanggal") == "1"

	query := database.Table("public.art_t_invoiceh h").
		Select(`
			h.artih_id,
			h.artih_tanggal,
			COALESCE(NULLIF(TRIM(h.artih_custid), ''), TRIM(c.cust_id), '') AS artih_custid,
			COALESCE(c.cust_name, h.artih_custname) AS cust_name,
			COALESCE(h.artih_custname, c.cust_name) AS artih_custname,
			COALESCE(
				NULLIF(TRIM(COALESCE(
					to_jsonb(c)->>'cust_npwpnama',
					to_jsonb(c)->>'cust_namanpwp',
					to_jsonb(c)->>'cust_npwp_name',
					to_jsonb(c)->>'cust_namapt',
					''
				)), ''),
				''
			) AS cust_npwp_name,			
			COALESCE(c.cust_alamat1, '') AS cust_alamat,
			COALESCE(c.cust_alamat2, '') AS cust_alamat2,
			COALESCE(c.cust_npwp, '') AS cust_npwp,
			COALESCE(NULLIF(TRIM(h.artih_keterangan), ''), '') AS artih_keterangan,
			COALESCE(h.artih_delete, 'N') AS artih_delete,
			COALESCE(h.artih_nokw, '') AS artih_nokw,
			COALESCE(NULLIF(TRIM(h.artih_fktpajak), ''), '') AS artih_fktpajak,
			COALESCE(h.artih_total, 0) AS artih_total,
			COALESCE(h.artih_dpp, 0) AS artih_dpp,
			COALESCE(h.artih_ppn, 0) AS artih_ppn,
			COALESCE(rp.total_terbayar, 0) AS terbayar,
			COALESCE(h.artih_jenis, 'K') AS artih_jenis,
			COALESCE(h.artih_postingyn, 'N') AS artih_postingyn,
			COALESCE(h.artih_journalid, '') AS artih_journalid,
			h.artih_tglacc,
			COALESCE(TO_CHAR(tf.tgl_tukar, 'YYYY-MM-DD'), '-') AS tgl_tukar_faktur,
			COALESCE(NULLIF(TRIM(tf.nama_tukar), ''), '-') AS nama_tukar_faktur,
			COALESCE(a.agen_nama, 'DLI PUSAT') AS agen_nama,
			COALESCE(rinc.total_packing, 0) AS total_packing,
			COALESCE(rinc.total_penerus, 0) AS total_penerus,
			COALESCE(rinc.total_asuransi, 0) AS total_asuransi
		`).
		Joins("LEFT JOIN public.mkt_m_customer c ON TRIM(LOWER(c.cust_id)) = TRIM(LOWER(h.artih_custid)) OR (TRIM(COALESCE(h.artih_custid, '')) = '' AND TRIM(LOWER(c.cust_name)) = TRIM(LOWER(h.artih_custname)))").
		Joins("LEFT JOIN public.glb_m_agen a ON a.agen_id::varchar = LPAD(LEFT(h.artih_id, 3), 3, '0')").
		Joins(`LEFT JOIN (
 		SELECT
 			TRIM(artitf_artihid) AS tf_id,
 			MAX(artitf_tanggal) AS tgl_tukar,
 			MAX(COALESCE(artitf_nama, '')) AS nama_tukar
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
			)`).
		Joins(`LEFT JOIN (
				SELECT d.artid_artihid, SUM(r.trectddd_bayar) AS total_terbayar
				FROM public.art_t_invoiced d
				LEFT JOIN public.art_t_receiptdddd r ON TRIM(r.trectddd_nobtt) = TRIM(d.artid_bttid)
				GROUP BY d.artid_artihid
			) rp ON TRIM(rp.artid_artihid) = TRIM(h.artih_id)`).
		Joins(`LEFT JOIN (
				SELECT
					TRIM(d.artid_artihid::varchar) AS inv_id,
					SUM(COALESCE(NULLIF(TRIM(e.bttt_biayapacking::varchar), '')::numeric, NULLIF(TRIM(p.pck_biaya::varchar), '')::numeric, 0)) AS total_packing,
					SUM(COALESCE(NULLIF(TRIM(e.bttt_biayapenerus::varchar), '')::numeric, 0)) AS total_penerus,
					SUM(COALESCE(NULLIF(TRIM(asr.totalbiaya::varchar), '')::numeric, 0)) AS total_asuransi
				FROM public.art_t_invoiced d
				LEFT JOIN public.mkt_t_econote e ON TRIM(e.bttt_id::varchar) = TRIM(d.artid_bttid::varchar)
				LEFT JOIN public.pck_t_packing p ON TRIM(p.pck_id::varchar) = TRIM(e.bttt_packingid::varchar)
				LEFT JOIN public.mkt_t_asuransi asr ON TRIM(asr.bttt_id::varchar) = TRIM(d.artid_bttid::varchar)
				GROUP BY TRIM(d.artid_artihid::varchar)
			) rinc ON TRIM(rinc.inv_id) = TRIM(h.artih_id)`)

	if !bypassTanggal && startDate != "" && endDate != "" {
		query = query.Where("h.artih_tanggal BETWEEN ? AND ?", startDate+" 00:00:00", endDate+" 23:59:59")
	}
	if agenID != "" && !strings.EqualFold(agenID, "ALL") && !strings.Contains(strings.ToUpper(agenID), "HOLDING") {
		query = query.Where(`(
			LPAD(LEFT(TRIM(h.artih_id), 3), 3, '0') = LPAD(TRIM(?), 3, '0')
			OR UPPER(TRIM(COALESCE(a.agen_nama, ''))) = UPPER(TRIM(?))
		)`, agenID, agenID)
	}
	if customer != "" {
		query = query.Where("(c.cust_name ILIKE ? OR h.artih_custname ILIKE ? OR h.artih_custid ILIKE ?)", "%"+customer+"%", "%"+customer+"%", "%"+customer+"%")
	}
	if noInvoice != "" {
		query = query.Where("h.artih_id ILIKE ?", "%"+noInvoice+"%")
	}
	if noKwitansi != "" {
		query = query.Where("h.artih_nokw ILIKE ?", "%"+noKwitansi+"%")
	}
	if jenis != "" {
		query = query.Where("h.artih_jenis = ?", jenis)
	}
	if terbayar != "" {
		query = query.Where("COALESCE(h.artih_terbayar, 'N') = ?", terbayar)
	}
	if noBTT != "" {
		query = query.Where("EXISTS (SELECT 1 FROM public.art_t_invoiced invd WHERE invd.artid_artihid = h.artih_id AND invd.artid_bttid ILIKE ?)", "%"+noBTT+"%")
	}

	var list []InvoiceListRow
	if err := query.Order("h.artih_tanggal DESC, h.artih_id DESC").Limit(500).Scan(&list).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status": "success",
		"data":   list,
	})
}

// 2. GET /api/piutang/invoice/detail
func GetInvoiceDetailHandler(c *gin.Context) {
	database := getJurnalDB(c)
	if database == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Database corporate tidak terhubung"})
		return
	}

	database.Exec(`ALTER TABLE public.art_t_invoiceh ADD COLUMN IF NOT EXISTS artih_tgltempo DATE`)

	invoiceID := strings.TrimSpace(c.Query("id"))
	if invoiceID == "" {
		invoiceID = strings.TrimSpace(c.Param("id"))
	}
	invoiceID = strings.TrimPrefix(invoiceID, "/")

	// Hanya konversi ke format 11-digit jika parameter BUKAN format /FP
	cleanSearchID := invoiceID
	d := regexp.MustCompile(`\D`).ReplaceAllString(invoiceID, "")
	if strings.Contains(strings.ToUpper(invoiceID), "/FP") && len(d) >= 13 {
		// Konversi 0010037/12/2026/FP -> 00112260037
		cleanSearchID = fmt.Sprintf("%s%s%s%s", d[:3], d[7:9], d[11:13], d[3:7])
	} else if len(d) == 11 {
		// Konversi 00112260037 -> 0010037/12/2026/FP
		cleanSearchID = fmt.Sprintf("%s%s/%s/20%s/FP", d[:3], d[7:11], d[3:5], d[5:7])
	}

	// 1. Query Header Invoice Fleksibel (Prioritas Exact Match artih_id)
	var header map[string]interface{}
	err := database.Table("public.art_t_invoiceh h").
		Select(`
			h.artih_id,
			h.artih_tanggal,
			h.artih_tgltempo,
			h.artih_custid,
			CASE 
				WHEN UPPER(TRIM(COALESCE(h.artih_custname, ''))) = 'UMUM' THEN 'UMUM'
				ELSE COALESCE(NULLIF(TRIM(h.artih_custname), ''), c.cust_name, '')
			END AS cust_name,
			COALESCE(h.artih_custname, c.cust_name, '') AS artih_custname,
			CASE 
				WHEN UPPER(TRIM(COALESCE(h.artih_custname, ''))) = 'UMUM' THEN ''
				ELSE COALESCE(
					NULLIF(TRIM(COALESCE(
						to_jsonb(c)->>'cust_npwpnama',
						to_jsonb(c)->>'cust_namanpwp',
						to_jsonb(c)->>'cust_npwp_name',
						to_jsonb(c)->>'cust_namapt',
						''
					)), ''),
					''
				)
			END AS cust_npwp_name,
			COALESCE(c.cust_alamat1, '') AS cust_alamat,
			COALESCE(c.cust_alamat1, '') AS cust_alamat1,
			COALESCE(c.cust_alamat2, '') AS cust_alamat2,
			COALESCE(
				NULLIF(TRIM(COALESCE(to_jsonb(c)->>'cust_top', to_jsonb(c)->>'cust_jangkawaktu', to_jsonb(c)->>'cust_hari', to_jsonb(c)->>'cust_kredit', '0')), '')::int,
				0
			) AS cust_top,
			COALESCE(po.nopo, po2.nopo, '') AS nopo,
			COALESCE(po.nopo, po2.nopo, '') AS no_po,
			COALESCE(h.artih_keterangan, '') AS artih_keterangan,
			COALESCE(h.artih_delete, 'N') AS artih_delete,
			COALESCE(h.artih_nokw, '') AS artih_nokw,
			COALESCE(h.artih_fktpajak, '') AS artih_fktpajak,
			COALESCE(h.artih_total::numeric, 0) AS artih_total,
			COALESCE(h.artih_dpp::numeric, 0) AS artih_dpp,
			COALESCE(h.artih_ppn::numeric, 0) AS artih_ppn,
			COALESCE(h.artih_jenis, 'K') AS artih_jenis,
			COALESCE(h.artih_postingyn, 'N') AS artih_postingyn,
			COALESCE(h.artih_journalid, '') AS artih_journalid,
			h.artih_tglacc,
			COALESCE(a.agen_nama, 'DLI PUSAT') AS agen_nama
		`).
		Joins("LEFT JOIN public.mkt_m_customer c ON TRIM(LOWER(c.cust_id)) = TRIM(LOWER(h.artih_custid))").
		Joins("LEFT JOIN public.mkt_m_customer_nopo po ON TRIM(LOWER(po.cust_id)) = TRIM(LOWER(h.artih_custid))").
		Joins("LEFT JOIN public.mkt_m_customer_nopo po2 ON TRIM(LOWER(po2.cust_id)) = TRIM(LOWER(c.cust_id))").
		Joins("LEFT JOIN public.glb_m_agen a ON a.agen_id::varchar = LPAD(LEFT(h.artih_id, 3), 3, '0')").
		Where(`COALESCE(h.artih_delete, 'N') <> 'Y' AND (
			TRIM(LOWER(h.artih_id)) = TRIM(LOWER(?))
			OR TRIM(LOWER(h.artih_id)) = TRIM(LOWER(?))
			OR TRIM(LOWER(h.artih_nokw)) = TRIM(LOWER(?))
		)`, invoiceID, cleanSearchID, invoiceID).
		Order(gorm.Expr("CASE WHEN TRIM(LOWER(h.artih_id)) = TRIM(LOWER(?)) THEN 1 ELSE 2 END", invoiceID)).
		Take(&header).Error

	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"status": "error", "message": "Invoice tidak ditemukan: " + err.Error()})
		return
	}

	// Siapkan varian ID hanya sebagai fallback jika realHeaderID belum memiliki detail di art_t_invoiced
	realHeaderID := strings.TrimSpace(fmt.Sprintf("%v", header["artih_id"]))
	targetDetailID := realHeaderID
	var directCount int64
	database.Table("public.art_t_invoiced").
		Where("TRIM(LOWER(artid_artihid::varchar)) = TRIM(LOWER(?))", realHeaderID).
		Count(&directCount)

	if directCount == 0 && strings.Contains(realHeaderID, "/FP") {
		d := regexp.MustCompile(`\D`).ReplaceAllString(realHeaderID, "")
		if len(d) >= 11 {
			targetDetailID = fmt.Sprintf("%s%s%s%s", d[:3], d[7:9], d[11:13], d[3:7])
		}
	}

	// 2. Query Detail BTT (Lengkap untuk Cetak Faktur & Print All BTT)
	var bttList []InvoiceBTTDetailRow
	err = database.Table("public.art_t_invoiced d").
		Select(`
			COALESCE(e.bttt_id::varchar, d.artid_bttid::varchar) AS bttt_id,			
			COALESCE(e.bttt_tanggal, NOW()) AS bttt_tanggal,
			COALESCE(e.bttt_asalname::varchar, c.cust_name, '') AS bttt_asalname,
			COALESCE(e.bttt_asalalamat::varchar, c.cust_alamat1, '') AS bttt_asalalamat,
			COALESCE(e.bttt_asalkota::varchar, c.cust_kotaid, 'BEKASI') AS bttt_asalkota,
			COALESCE(e.bttt_asaltelp::varchar, c.cust_telp1, '') AS bttt_asaltelp,
			COALESCE(ag1.agen_nama::varchar, 'DLI PUSAT') AS bttt_asalagennama,
			COALESCE(e.bttt_tujuannama::varchar, '') AS bttt_tujuannama,
			COALESCE(e.bttt_tujuanalamat::varchar, '') AS bttt_tujuanalamat,
			COALESCE(e.bttt_tujuankelurahan::varchar, '') AS bttt_tujuankelurahan,
			COALESCE(e.bttt_tujuankecamatan::varchar, '') AS bttt_tujuankecamatan,
			COALESCE(e.bttt_tujuankota::varchar, '') AS bttt_tujuankota,
			COALESCE(e.bttt_tujuankodepos::varchar, '-') AS bttt_tujuankodepos,
			COALESCE(e.bttt_tujuantelp::varchar, '') AS bttt_tujuantelp,
			COALESCE(ag2.agen_nama::varchar, e.bttt_tujuankota::varchar, 'DLI PUSAT') AS bttt_tujuanagennama,
			COALESCE(e.bttt_up::varchar, '-') AS bttt_up,
			TRIM(COALESCE(e.bttt_servid::varchar, '')) AS bttt_servid,
			CASE
				WHEN UPPER(TRIM(COALESCE(s.serv_name, ''))) <> '' THEN UPPER(TRIM(s.serv_name))
				WHEN TRIM(COALESCE(e.bttt_servid::varchar, '')) IN ('1', '01', 'D') THEN 'DARAT'
				WHEN TRIM(COALESCE(e.bttt_servid::varchar, '')) IN ('2', '02', 'L') THEN 'LAUT'
				WHEN TRIM(COALESCE(e.bttt_servid::varchar, '')) IN ('3', '03', 'U') THEN 'UDARA'
				ELSE 'DARAT'
			END AS bttt_via,
			COALESCE(e.bttt_paketyn::varchar, 'Y') AS bttt_paketyn,
			COALESCE(e.bttt_jenisharga::varchar, '2') AS bttt_jenisharga,
			TRIM(COALESCE(NULLIF(e.bttt_pembayaran::varchar, ''), e.bttt_jenisharga::varchar, '0')) AS bttt_pembayaran,
			COALESCE(
				NULLIF(NULLIF(TRIM(COALESCE(e.bttt_nosuratjalan::varchar, '')), ''), '-'),
				(
					SELECT STRING_AGG(DISTINCT TRIM(l.dn_od_sj), ', ' ORDER BY TRIM(l.dn_od_sj))
					FROM public.opr_t_transportlspb l
					WHERE TRIM(l.nomorbtt::varchar) = TRIM(e.bttt_id::varchar)
					AND TRIM(COALESCE(l.dn_od_sj, '')) <> ''
					AND TRIM(l.dn_od_sj) <> '-'
				),
				''
			) AS bttt_nosuratjalan,
			COALESCE(
				NULLIF(
					CASE 
						WHEN TRIM(COALESCE(e.bttt_ket::varchar, '')) ~* '^K\d{3,5}$' THEN ''
						ELSE TRIM(COALESCE(e.bttt_ket::varchar, ''))
					END,
					''
				),
				NULLIF(TRIM(COALESCE(to_jsonb(e)->>'ket_do_kembali', '')), ''),
				''
			) AS bttt_ket,
			COALESCE(e.bttt_namabarang::varchar, 'OBAT') AS bttt_namabarang,
			COALESCE(NULLIF(TRIM(e.bttt_jmlunit::varchar), '')::numeric, 1) AS bttt_jmlunit,
			GREATEST(
				COALESCE(NULLIF(TRIM(e.bttt_berat::varchar), '')::numeric, 1),
				COALESCE(NULLIF(TRIM(e.bttt_beratvol::varchar), '')::numeric, 0)
			) AS bttt_berat,
			COALESCE(NULLIF(TRIM(e.bttt_beratvol::varchar), '')::numeric, 0) AS bttt_beratvol,
			COALESCE(NULLIF(regexp_replace(COALESCE(e.bttt_ukuran::varchar, ''), '[^0-9.]', '', 'g'), '')::numeric, 0) AS bttt_ukuran,
			COALESCE(NULLIF(TRIM(e.bttt_harga::varchar), '')::numeric, 0) AS bttt_harga,
			COALESCE(NULLIF(TRIM(e.bttt_biayapenerus::varchar), '')::numeric, 0) AS bttt_biayapenerus,
			COALESCE(NULLIF(TRIM(e.bttt_biayapacking::varchar), '')::numeric, NULLIF(TRIM(p.pck_biaya::varchar), '')::numeric, 0) AS biaya_packing,
			COALESCE(NULLIF(TRIM(asr.totalbiaya::varchar), '')::numeric, 0) AS biaya_asuransi,
			COALESCE(e.bttt_updateid::varchar, 'STAFF') AS bttt_updateid,
			COALESCE(e.bttt_nosuratjalan::varchar, '') AS no_skb,
			(
				COALESCE(NULLIF(TRIM(e.bttt_harga::varchar), '')::numeric, 0) 
				+ COALESCE(NULLIF(TRIM(e.bttt_biayapenerus::varchar), '')::numeric, 0) 
				+ COALESCE(NULLIF(TRIM(e.bttt_biayapacking::varchar), '')::numeric, NULLIF(TRIM(p.pck_biaya::varchar), '')::numeric, 0) 
				+ COALESCE(NULLIF(TRIM(asr.totalbiaya::varchar), '')::numeric, 0)
			) AS subtotal
		`).
		Joins("LEFT JOIN public.mkt_t_econote e ON TRIM(LOWER(e.bttt_id::varchar)) = TRIM(LOWER(d.artid_bttid::varchar))").
		Joins("LEFT JOIN public.mkt_m_customer c ON TRIM(LOWER(c.cust_id::varchar)) = TRIM(LOWER(e.bttt_asalcustid::varchar))").
		Joins("LEFT JOIN public.glb_m_agen ag1 ON TRIM(ag1.agen_id::varchar) = TRIM(e.bttt_asalagenid::varchar)").
		Joins("LEFT JOIN public.mkt_m_service s ON TRIM(s.serv_id::varchar) = TRIM(e.bttt_servid::varchar)").
		Joins("LEFT JOIN public.glb_m_agen ag2 ON TRIM(ag2.agen_id::varchar) = TRIM(e.bttt_tujuanagenid::varchar)").
		Joins("LEFT JOIN public.pck_t_packing p ON TRIM(p.pck_id::varchar) = TRIM(e.bttt_packingid::varchar)").
		Joins("LEFT JOIN public.mkt_t_asuransi asr ON TRIM(asr.bttt_id::varchar) = TRIM(d.artid_bttid::varchar)").
		// Where("TRIM(LOWER(d.artid_artihid::varchar)) IN (TRIM(LOWER(?)), TRIM(LOWER(?)))", realHeaderID, targetDetailID).
		Where("TRIM(LOWER(d.artid_artihid::varchar)) IN (TRIM(LOWER(?)), TRIM(LOWER(?)))", realHeaderID, targetDetailID).
		Order("COALESCE(e.bttt_tanggal, NOW()) ASC, d.artid_bttid ASC").
		Scan(&bttList).Error

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal mengambil daftar BTT invoice: " + err.Error()})
		return
	}

	// 3. Query Kepala Akunting dari Parameter glb_m_param (Hanya untuk DLI PUSAT / cabang 001)
	var accHead string
	realArtihID := strings.TrimSpace(fmt.Sprintf("%v", header["artih_id"]))
	cabangInvoice := "001"
	if len(realArtihID) >= 3 {
		cabangInvoice = realArtihID[:3]
	}

	if cabangInvoice == "001" {
		database.Table("public.glb_m_param").
			Select("COALESCE(set_varvalue, '')").
			Where("TRIM(LOWER(set_varname)) = 'acc_head' AND (TRIM(COALESCE(set_cabid, '')) IN ('001', '1', '') )").
			Order("set_updatetime DESC NULLS LAST, set_cabid ASC").
			Limit(1).
			Scan(&accHead)
	}

	// Kirim response
	c.JSON(http.StatusOK, gin.H{
		"status":   "success",
		"header":   header,
		"acc_head": strings.TrimSpace(accHead),
		"btt_list": bttList,
	})
}

// 3. GET /api/piutang/invoice/unbilled-btt
func GetUnbilledBTTHandler(c *gin.Context) {
	database := getJurnalDB(c)
	if database == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Database corporate tidak terhubung"})
		return
	}

	custID := strings.TrimSpace(c.Query("cust_id"))
	startDate := strings.TrimSpace(c.Query("start_date"))
	endDate := strings.TrimSpace(c.Query("end_date"))
	bypassTanggal := c.Query("bypass_tanggal") == "true" || c.Query("bypass_tanggal") == "1"
	displayType := strings.ToUpper(strings.TrimSpace(c.Query("display_type")))

	query := database.Table("public.mkt_t_econote e").
		Select(`
			TRIM(BOTH FROM e.bttt_id::varchar) AS bttt_id,
			COALESCE(e.bttt_tanggal, NOW()) AS bttt_tanggal,
			COALESCE(e.bttt_asalname::varchar, '') AS bttt_asalname,
			COALESCE(e.bttt_tujuannama::varchar, '') AS bttt_tujuannama,
			COALESCE(e.bttt_tujuankota::varchar, '') AS bttt_tujuankota,
			COALESCE(
				NULLIF(NULLIF(TRIM(COALESCE(e.bttt_nosuratjalan::varchar, '')), ''), '-'),
				(
					SELECT STRING_AGG(DISTINCT TRIM(l.dn_od_sj), ', ' ORDER BY TRIM(l.dn_od_sj))
					FROM public.opr_t_transportlspb l
					WHERE TRIM(l.nomorbtt::varchar) = TRIM(e.bttt_id::varchar)
					AND TRIM(COALESCE(l.dn_od_sj, '')) <> ''
					AND TRIM(l.dn_od_sj) <> '-'
				),
				''
			) AS bttt_nosuratjalan,
			COALESCE(e.bttt_namabarang::varchar, '') AS bttt_namabarang,
			COALESCE(NULLIF(TRIM(e.bttt_jmlunit::varchar), '')::numeric, 0) AS bttt_jmlunit,
			GREATEST(
				COALESCE(NULLIF(TRIM(e.bttt_berat::varchar), '')::numeric, 0),
				COALESCE(NULLIF(TRIM(e.bttt_beratvol::varchar), '')::numeric, 0)
			) AS bttt_berat,
			COALESCE(NULLIF(regexp_replace(COALESCE(e.bttt_ukuran::varchar, ''), '[^0-9.]', '', 'g'), '')::numeric, 0) AS bttt_ukuran,
			COALESCE(NULLIF(TRIM(e.bttt_harga::varchar), '')::numeric, 0) AS bttt_harga,
			COALESCE(NULLIF(TRIM(e.bttt_biayapenerus::varchar), '')::numeric, 0) AS bttt_biayapenerus,
			COALESCE(NULLIF(TRIM(p.pck_biaya::varchar), '')::numeric, 0) AS biaya_packing,
			TRIM(COALESCE(e.bttt_servid::varchar, '')) AS bttt_servid,
			CASE
				WHEN UPPER(TRIM(COALESCE(s.serv_name, ''))) <> '' THEN UPPER(TRIM(s.serv_name))
				WHEN TRIM(COALESCE(e.bttt_servid::varchar, '')) IN ('1', '01', 'D') THEN 'DARAT'
				WHEN TRIM(COALESCE(e.bttt_servid::varchar, '')) IN ('2', '02', 'L') THEN 'LAUT'
				WHEN TRIM(COALESCE(e.bttt_servid::varchar, '')) IN ('3', '03', 'U') THEN 'UDARA'
				ELSE 'DARAT'
			END AS bttt_via,
			0::numeric AS biaya_asuransi,
			''::varchar AS no_skb,
			(
				(
					COALESCE(NULLIF(TRIM(e.bttt_harga::varchar), '')::numeric, 0) - 
					(COALESCE(NULLIF(TRIM(e.bttt_harga::varchar), '')::numeric, 0) * (COALESCE(NULLIF(TRIM(e.bttt_disc::varchar), '')::numeric, 0) / 100.0))
				) 
				+ COALESCE(NULLIF(TRIM(e.bttt_biayapenerus::varchar), '')::numeric, 0) 
				+ COALESCE(NULLIF(TRIM(p.pck_biaya::varchar), '')::numeric, 0)
			) AS subtotal
		`).
		Joins("LEFT JOIN public.pck_t_packing p ON TRIM(p.pck_id::varchar) = TRIM(e.bttt_packingid::varchar)").
		Joins("LEFT JOIN public.mkt_m_service s ON TRIM(s.serv_id::varchar) = TRIM(e.bttt_servid::varchar)").
		Where("COALESCE(e.bttt_aktifyn, 'Y') = 'Y'")

	// 🔒 VALIDASI 1: FILTER ANTI-SUDAH BAYAR / LUNAS
	query = query.Where(`
		NOT EXISTS (
			SELECT 1 FROM public.art_t_receiptdddd rc 
			WHERE TRIM(BOTH FROM rc.trectddd_nobtt::varchar) = TRIM(BOTH FROM e.bttt_id::varchar)
			  AND COALESCE(rc.trectddd_bayar, 0) > 0
		)
	`)

	// 🔒 VALIDASI 2: FILTER ANTI-DOUBLE INVOICE
	if displayType == "PI" {
		query = query.Joins("INNER JOIN public.art_t_proformad pid ON TRIM(pid.pid_bttid::varchar) = TRIM(e.bttt_id::varchar)")
	} else {
		query = query.Where(`
			NOT EXISTS (
				SELECT 1 FROM public.art_t_invoiced invd 
				INNER JOIN public.art_t_invoiceh invh ON TRIM(BOTH FROM invh.artih_id::varchar) = TRIM(BOTH FROM invd.artid_artihid::varchar) 
				WHERE TRIM(BOTH FROM invd.artid_bttid::varchar) = TRIM(BOTH FROM e.bttt_id::varchar) 
				  AND COALESCE(invh.artih_delete, 'N') <> 'Y'
			)
		`)
	}

	// 🔒 VALIDASI 3: EXACT MATCH CUST ID (TANPA LIKE NAMA)
	if custID != "" {
		cleanCustID := strings.TrimLeft(custID, "0")
		query = query.Where(`(
			TRIM(LOWER(COALESCE(e.bttt_asalcustid::varchar, ''))) = TRIM(LOWER(?))
			OR (
				? <> ''
				AND TRIM(LEADING '0' FROM TRIM(LOWER(COALESCE(e.bttt_asalcustid::varchar, '')))) = TRIM(LOWER(?))
			)
		)`, custID, cleanCustID, cleanCustID)
	} else {
		query = query.Where("1 = 0")
	}

	if !bypassTanggal && startDate != "" && endDate != "" {
		query = query.Where("e.bttt_tanggal BETWEEN ? AND ?", startDate+" 00:00:00", endDate+" 23:59:59")
	}

	var list []InvoiceBTTDetailRow
	if err := query.Order("e.bttt_tanggal DESC, e.bttt_id DESC").Limit(3000).Scan(&list).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal mengambil daftar unbilled BTT: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status": "success",
		"data":   list,
	})
}

// 4. POST /api/piutang/invoice/save (Simpan Invoice Baru / Update)
func SaveInvoiceHandler(c *gin.Context) {
	database := getJurnalDB(c)
	if database == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Database corporate tidak terhubung"})
		return
	}
	userID, _ := c.Get("username")

	database.Exec(`ALTER TABLE public.art_t_invoiceh ADD COLUMN IF NOT EXISTS artih_tgltempo DATE`)

	var req CreateInvoiceReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
		return
	}

	tgl, err := time.Parse("2006-01-02", strings.TrimSpace(req.ARTIHTanggal))
	if err != nil {
		tgl = time.Now()
	}

	// 🎯 Pastikan kode agen selalu berupa 3 digit angka (contoh: "001", "002", "006")
	agenIDPad := resolveKodeAgenNumeric(req.ARTIHAgenID, "")

	tx := database.Begin()
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
		}
	}()
	if len(req.BTTList) > 0 {
		// 🔒 VALIDASI PENGAMAN MUTLAK (ANTI-DOUBLE INVOICE & ANTI-DOUBLE PAYMENT)
		type ConflictBTT struct {
			BTTID     string `gorm:"column:btt_id"`
			InvoiceID string `gorm:"column:invoice_id"`
		}
		var conflicts []ConflictBTT

		// 1. Cek apakah ada BTT yang sudah masuk ke invoice lain yang aktif
		tx.Raw(`
			SELECT d.artid_bttid AS btt_id, h.artih_id AS invoice_id
			FROM public.art_t_invoiced d
			INNER JOIN public.art_t_invoiceh h ON TRIM(h.artih_id) = TRIM(d.artid_artihid)
			WHERE TRIM(d.artid_bttid) IN ?
			  AND COALESCE(h.artih_delete, 'N') <> 'Y'
			LIMIT 5
		`, req.BTTList).Scan(&conflicts)

		if len(conflicts) > 0 {
			tx.Rollback()
			var msg []string
			for _, c := range conflicts {
				msg = append(msg, fmt.Sprintf("BTT %s (sudah di Invoice %s)", c.BTTID, c.InvoiceID))
			}
			c.JSON(http.StatusBadRequest, gin.H{
				"status":  "error",
				"message": fmt.Sprintf("Gagal Simpan! Resi berikut sudah terdaftar di invoice lain: %s", strings.Join(msg, ", ")),
			})
			return
		}

		// 2. Cek apakah ada BTT yang sudah lunas/terbayar di kasir / pelunasan piutang
		var paidBTTs []string
		tx.Raw(`
			SELECT DISTINCT rc.trectddd_nobtt 
			FROM public.art_t_receiptdddd rc
			WHERE TRIM(rc.trectddd_nobtt) IN ? 
			  AND COALESCE(rc.trectddd_bayar, 0) > 0
			LIMIT 5
		`, req.BTTList).Scan(&paidBTTs)

		if len(paidBTTs) > 0 {
			tx.Rollback()
			c.JSON(http.StatusBadRequest, gin.H{
				"status":  "error",
				"message": fmt.Sprintf("Gagal Simpan! Resi berikut sudah memiliki histori pembayaran/lunas: %s", strings.Join(paidBTTs, ", ")),
			})
			return
		}
	}

	// 1. Generate Nomor Invoice (Cek nomor urut tertinggi dari format 11-digit & format /FP)
	mmyy := tgl.Format("0106")
	mmYYYY := tgl.Format("01/2006")
	var maxUrut int

	tx.Raw(`
    SELECT COALESCE(MAX(urut_num), 0) FROM (
        SELECT RIGHT(TRIM(artih_id), 4)::int AS urut_num
        FROM public.art_t_invoiceh
        WHERE LEFT(TRIM(artih_id), 3) = ?
          AND SUBSTRING(TRIM(artih_id), 4, 4) = ?
          AND TRIM(artih_id) ~ '^[0-9]{11}$'
        UNION ALL
        SELECT SUBSTRING(TRIM(artih_id), 4, 4)::int AS urut_num
        FROM public.art_t_invoiceh
        WHERE LEFT(TRIM(artih_id), 3) = ?
          AND TRIM(artih_id) LIKE ?
          AND SUBSTRING(TRIM(artih_id), 4, 4) ~ '^[0-9]{4}$'
    ) sub
	`, agenIDPad, mmyy, agenIDPad, agenIDPad+"%/"+mmYYYY+"/FP").Scan(&maxUrut)

	urut := maxUrut + 1
	newInvoiceID := fmt.Sprintf("%s%04d/%s/FP", agenIDPad, urut, mmYYYY)
	noKW := fmt.Sprintf("%04d/DLI/%s/%s/%s", urut, agenIDPad, tgl.Format("01"), tgl.Format("06"))

	for {
		var existCount int64
		legacy11ID := fmt.Sprintf("%s%s%04d", agenIDPad, mmyy, urut)
		tx.Table("public.art_t_invoiceh").
			Where("TRIM(artih_id) IN (?, ?) OR TRIM(artih_nokw) = ?", newInvoiceID, legacy11ID, noKW).
			Count(&existCount)
		if existCount == 0 {
			break
		}
		urut++
		newInvoiceID = fmt.Sprintf("%s%04d/%s/FP", agenIDPad, urut, mmYYYY)
		noKW = fmt.Sprintf("%04d/DLI/%s/%s/%s", urut, agenIDPad, tgl.Format("01"), tgl.Format("06"))
	}

	// 2. Hitung Total Tagihan dari BTT Terpilih
	var jbttTotal float64 = 0
	var bpckTotal float64 = 0
	var basrTotal float64 = 0

	// 3. Validasi kepemilikan BTT sesuai CustID invoice
	var mismatchBTTs []string
	cleanTargetCust := strings.TrimLeft(strings.TrimSpace(req.ARTIHCustID), "0")
	tx.Raw(`
		SELECT TRIM(bttt_id)
		FROM public.mkt_t_econote
		WHERE TRIM(bttt_id) IN ?
		  AND TRIM(LEADING '0' FROM TRIM(COALESCE(bttt_asalcustid, ''))) <> ?
		LIMIT 5
	`, req.BTTList, cleanTargetCust).Scan(&mismatchBTTs)

	if len(mismatchBTTs) > 0 {
		tx.Rollback()
		c.JSON(http.StatusBadRequest, gin.H{
			"status":  "error",
			"message": fmt.Sprintf("Gagal Simpan! Resi berikut bukan milik customer %s: %s", req.ARTIHCustID, strings.Join(mismatchBTTs, ", ")),
		})
		return
	}

	// 3. Validasi kepemilikan BTT sesuai CustID invoice
	if len(req.BTTList) > 0 {
		var mismatchBTTs []string
		cleanTargetCust := strings.TrimLeft(strings.TrimSpace(req.ARTIHCustID), "0")
		tx.Raw(`
			SELECT TRIM(bttt_id)
			FROM public.mkt_t_econote
			WHERE TRIM(bttt_id) IN ?
			  AND TRIM(LEADING '0' FROM TRIM(COALESCE(bttt_asalcustid, ''))) <> ?
			LIMIT 5
		`, req.BTTList, cleanTargetCust).Scan(&mismatchBTTs)

		if len(mismatchBTTs) > 0 {
			tx.Rollback()
			c.JSON(http.StatusBadRequest, gin.H{
				"status":  "error",
				"message": fmt.Sprintf("Gagal Simpan! Resi berikut bukan milik customer %s: %s", req.ARTIHCustID, strings.Join(mismatchBTTs, ", ")),
			})
			return
		}
	}

	for _, bttID := range req.BTTList {
		var row struct {
			Harga        float64
			Disc         float64
			BiayaPenerus float64
			Packing      float64
			Asuransi     float64
		}
		tx.Table("public.mkt_t_econote e").
			Select(`
                COALESCE(e.bttt_harga, 0) AS harga,
                COALESCE(e.bttt_disc, 0) AS disc,
                COALESCE(e.bttt_biayapenerus, 0) AS biaya_penerus,
                COALESCE(p.pck_biaya, 0) AS packing,
                COALESCE(asr.totalbiaya, 0) AS asuransi
            `).
			Joins("LEFT JOIN public.pck_t_packing p ON TRIM(p.pck_id) = TRIM(e.bttt_packingid::varchar)").
			Joins("LEFT JOIN public.mkt_t_asuransi asr ON TRIM(asr.bttt_id) = TRIM(e.bttt_id)").
			Where("TRIM(e.bttt_id) = TRIM(?)", bttID).
			Scan(&row)

		// Rumus harga bersih setelah diskon persis aplikasi lawas ASP:
		hargaNetto := row.Harga - (row.Harga * (row.Disc / 100.0))
		jbttTotal += (hargaNetto + row.BiayaPenerus)
		bpckTotal += row.Packing
		basrTotal += row.Asuransi

		// Insert Detail
		detailMap := map[string]interface{}{
			"artid_artihid": newInvoiceID,
			"artid_bttid":   strings.TrimSpace(bttID),
		}
		if err := tx.Table("public.art_t_invoiced").Create(&detailMap).Error; err != nil {
			tx.Rollback()
			c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal simpan rincian BTT: " + err.Error()})
			return
		}
	}

	// Aturan PPN Dakota Multi-Tahun
	// subtotalKenaPajak := jbttTotal + bpckTotal
	// var dppNilai float64 = subtotalKenaPajak
	// var ppnNilai float64 = 0

	// if tgl.Year() >= 2025 {
	// 	ppnNilai = dppNilai * 0.012 // Tarif PPN 1.2%
	// } else {
	// 	ppnNilai = subtotalKenaPajak * 0.011 // Default 1.1% jika masa pajak lama
	// }

	// grandTotalInvoice := subtotalKenaPajak + ppnNilai + basrTotal

	// Tarif PPN Tetap 1.1%
	subtotalKenaPajak := jbttTotal + bpckTotal
	dppNilai := subtotalKenaPajak
	ppnNilai := dppNilai * 0.011 // Murni 1.1%

	grandTotalInvoice := subtotalKenaPajak + ppnNilai + basrTotal
	// Hitung tanggal jatuh tempo: gunakan input manual user jika ada, atau hitung dari TOP master customer
	tglTempo := tgl
	if strings.TrimSpace(req.ARTIHTglTempo) != "" {
		if parsedTempo, errT := time.Parse("2006-01-02", strings.TrimSpace(req.ARTIHTglTempo)); errT == nil {
			tglTempo = parsedTempo
		}
	} else {
		var topHari int
		tx.Table("public.mkt_m_customer c").
			Select(`COALESCE(NULLIF(TRIM(COALESCE(to_jsonb(c)->>'cust_top', to_jsonb(c)->>'cust_jangkawaktu', to_jsonb(c)->>'cust_hari', to_jsonb(c)->>'cust_kredit', '0')), '')::int, 0)`).
			Where("TRIM(c.cust_id) = TRIM(?)", req.ARTIHCustID).
			Scan(&topHari)
		if topHari > 0 {
			tglTempo = tgl.AddDate(0, 0, topHari)
		}
	}

	fktPajakFinal := generateNextFakturPajakNo(tx, req.ARTIHFktPajak)

	// 3. Insert Header Invoice
	headerMap := map[string]interface{}{
		"artih_id":         newInvoiceID,
		"artih_nokw":       noKW,
		"artih_tanggal":    tgl,
		"artih_tgltempo":   tglTempo,
		"artih_custid":     strings.TrimSpace(req.ARTIHCustID),
		"artih_custname":   strings.TrimSpace(req.ARTIHCustName),
		"artih_keterangan": strings.TrimSpace(req.ARTIHKeterangan),
		"artih_dpp":        dppNilai,
		"artih_ppn":        ppnNilai,
		"artih_total":      grandTotalInvoice,
		"artih_fktpajak":   fktPajakFinal,
		"artih_jenis":      strings.TrimSpace(req.ARTIHJenis),
		"artih_terbayar":   "N",
		"artih_postingyn":  "N",
		"artih_delete":     "N",
		"artih_updateid":   fmt.Sprintf("%v", userID),
		"artih_updatetime": time.Now(),
	}

	if err := tx.Table("public.art_t_invoiceh").Create(&headerMap).Error; err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal simpan header invoice: " + err.Error()})
		return
	}

	if err := tx.Commit().Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal commit transaksi invoice: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":     "success",
		"message":    fmt.Sprintf("Invoice %s (Kwitansi %s) berhasil diterbitkan.", newInvoiceID, noKW),
		"invoice_id": newInvoiceID,
		"no_kw":      noKW,
	})
}

// 5. POST /api/piutang/invoice/acc (Update Tanggal ACC Faktur Penagihan)
func UpdateTglACCInvoiceHandler(c *gin.Context) {
	database := getJurnalDB(c)
	if database == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Database corporate tidak terhubung"})
		return
	}

	userVal, exists := c.Get("username")
	userStr := "SYSTEM"
	if exists && userVal != nil && fmt.Sprintf("%v", userVal) != "" {
		userStr = fmt.Sprintf("%v", userVal)
	}

	var req struct {
		ARTIHID string `json:"artih_id" binding:"required"`
		TglACC  string `json:"tgl_acc" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
		return
	}

	tgl, err := time.Parse("2006-01-02", strings.TrimSpace(req.TglACC))
	if err != nil {
		tgl = time.Now()
	}

	res := database.Table("public.art_t_invoiceh").
		Where("TRIM(LOWER(artih_id)) = TRIM(LOWER(?))", req.ARTIHID).
		Updates(map[string]interface{}{
			"artih_tglacc":     tgl,
			"artih_updateid":   userStr,
			"artih_updatetime": time.Now(),
		})

	if res.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal update tanggal ACC: " + res.Error.Error()})
		return
	}

	if res.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"status": "error", "message": "Nomor Invoice tidak ditemukan"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": "Tanggal ACC Faktur berhasil diperbarui.",
	})
}

// 6. DELETE /api/piutang/invoice (Pembatalan Permanen dengan Histori)
func DeleteInvoiceHandler(c *gin.Context) {
	database := getJurnalDB(c)
	if database == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Database corporate tidak terhubung"})
		return
	}
	invoiceID := strings.TrimSpace(c.Query("id"))
	if invoiceID == "" {
		invoiceID = strings.TrimSpace(c.Param("id"))
	}
	invoiceID = strings.TrimPrefix(invoiceID, "/")
	alasan := strings.TrimSpace(c.Query("alasan"))
	userID, _ := c.Get("username")

	var inv struct {
		PostingYN  string `gorm:"column:artih_postingyn"`
		DeleteYN   string `gorm:"column:artih_delete"`
		Keterangan string `gorm:"column:artih_keterangan"`
	}
	database.Table("public.art_t_invoiceh").
		Select("COALESCE(artih_postingyn, 'N') AS artih_postingyn, COALESCE(artih_delete, 'N') AS artih_delete, COALESCE(artih_keterangan, '') AS artih_keterangan").
		Where("TRIM(artih_id) = TRIM(?)", invoiceID).
		Scan(&inv)

	if inv.DeleteYN == "Y" {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Invoice ini sudah berstatus BATAL."})
		return
	}

	if inv.PostingYN == "Y" {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Invoice sudah diposting dan tidak dapat dibatalkan sebelum di-unposting."})
		return
	}

	ketBatal := fmt.Sprintf("[BATAL oleh %v - %s]", userID, time.Now().Format("02/01/2006 15:04"))
	if alasan != "" {
		ketBatal = fmt.Sprintf("%s Alasan: %s", ketBatal, alasan)
	}
	if inv.Keterangan != "" && inv.Keterangan != "-" {
		ketBatal = inv.Keterangan + " | " + ketBatal
	}

	// Tandai BATAL (artih_delete = 'Y'), nolkan tagihan, dan pertahankan nomor invoice agar tidak dipakai ulang
	if err := database.Table("public.art_t_invoiceh").Where("TRIM(artih_id) = TRIM(?)", invoiceID).Updates(map[string]interface{}{
		"artih_delete":     "Y",
		"artih_total":      0,
		"artih_dpp":        0,
		"artih_ppn":        0,
		"artih_fktpajak":   "",
		"artih_keterangan": ketBatal,
		"artih_updateid":   fmt.Sprintf("%v", userID),
		"artih_updatetime": time.Now(),
	}).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal membatalkan invoice: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": fmt.Sprintf("Invoice %s berhasil dibatalkan. Nomor tercatat dengan status BATAL dan tidak dapat digunakan kembali.", invoiceID),
	})
}

// POST /api/piutang/invoice/update
func UpdateInvoiceFullHandler(c *gin.Context) {
	database := getJurnalDB(c)
	if database == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Database corporate tidak terhubung"})
		return
	}
	userID, _ := c.Get("username")

	database.Exec(`ALTER TABLE public.art_t_invoiceh ADD COLUMN IF NOT EXISTS artih_tgltempo DATE`)

	var req struct {
		ARTIHID         string   `json:"artih_id" binding:"required"`
		ARTIHTanggal    string   `json:"artih_tanggal"`
		ARTIHTglTempo   string   `json:"artih_tgltempo"`
		ARTIHFktPajak   string   `json:"artih_fktpajak"`
		ARTIHKeterangan string   `json:"artih_keterangan"`
		RemoveBTTList   []string `json:"remove_btt_list"`
		AddBTTList      []string `json:"add_btt_list"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
		return
	}

	invoiceID := strings.TrimSpace(req.ARTIHID)

	var postingYN string
	database.Table("public.art_t_invoiceh").
		Select("COALESCE(artih_postingyn, 'N')").
		Where("TRIM(artih_id) = TRIM(?)", invoiceID).
		Scan(&postingYN)

	if postingYN == "Y" {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Invoice sudah diposting dan tidak dapat diubah."})
		return
	}

	tx := database.Begin()
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
		}
	}()

	// 1. Hapus BTT yang dicopot/dikeluarkan dari invoice
	if len(req.RemoveBTTList) > 0 {
		if err := tx.Table("public.art_t_invoiced").
			Where("TRIM(artid_artihid) = TRIM(?) AND TRIM(artid_bttid) IN ?", invoiceID, req.RemoveBTTList).
			Delete(map[string]interface{}{}).Error; err != nil {
			tx.Rollback()
			c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal menghapus BTT terpilih: " + err.Error()})
			return
		}
	}

	// 2. Tambah BTT baru ke dalam invoice (cegah duplikasi & pembayaran ganda)
	if len(req.AddBTTList) > 0 {
		// 🔒 Validasi: Pastikan BTT yang baru ditambahkan belum ada di invoice lain yang aktif
		var conflictBTTs []struct {
			BTTID     string `gorm:"column:btt_id"`
			InvoiceID string `gorm:"column:invoice_id"`
		}

		tx.Raw(`
			SELECT d.artid_bttid AS btt_id, h.artih_id AS invoice_id
			FROM public.art_t_invoiced d
			INNER JOIN public.art_t_invoiceh h ON TRIM(h.artih_id) = TRIM(d.artid_artihid)
			WHERE TRIM(d.artid_bttid) IN ?
			  AND TRIM(h.artih_id) <> TRIM(?)
			  AND COALESCE(h.artih_delete, 'N') <> 'Y'
			LIMIT 5
		`, req.AddBTTList, invoiceID).Scan(&conflictBTTs)

		if len(conflictBTTs) > 0 {
			tx.Rollback()
			var msg []string
			for _, c := range conflictBTTs {
				msg = append(msg, fmt.Sprintf("BTT %s (sudah di Invoice %s)", c.BTTID, c.InvoiceID))
			}
			c.JSON(http.StatusBadRequest, gin.H{
				"status":  "error",
				"message": fmt.Sprintf("Gagal Update! Resi berikut sudah terdaftar di invoice lain: %s", strings.Join(msg, ", ")),
			})
			return
		}

		// 🔒 Validasi: Pastikan BTT belum lunas/terbayar
		var paidList []string
		tx.Raw(`
			SELECT DISTINCT rc.trectddd_nobtt 
			FROM public.art_t_receiptdddd rc
			WHERE TRIM(rc.trectddd_nobtt) IN ? 
			  AND COALESCE(rc.trectddd_bayar, 0) > 0
			LIMIT 5
		`, req.AddBTTList).Scan(&paidList)

		if len(paidList) > 0 {
			tx.Rollback()
			c.JSON(http.StatusBadRequest, gin.H{
				"status":  "error",
				"message": fmt.Sprintf("Gagal Update! Resi berikut sudah lunas/terbayar: %s", strings.Join(paidList, ", ")),
			})
			return
		}

		var invCustID string
		tx.Table("public.art_t_invoiceh").
			Select("COALESCE(artih_custid, '')").
			Where("TRIM(artih_id) = TRIM(?)", invoiceID).
			Scan(&invCustID)

		cleanInvCust := strings.TrimLeft(strings.TrimSpace(invCustID), "0")
		var mismatchAddBTTs []string
		tx.Raw(`
			SELECT TRIM(bttt_id)
			FROM public.mkt_t_econote
			WHERE TRIM(bttt_id) IN ?
			  AND TRIM(LEADING '0' FROM TRIM(COALESCE(bttt_asalcustid, ''))) <> ?
			LIMIT 5
		`, req.AddBTTList, cleanInvCust).Scan(&mismatchAddBTTs)

		if len(mismatchAddBTTs) > 0 {
			tx.Rollback()
			c.JSON(http.StatusBadRequest, gin.H{
				"status":  "error",
				"message": fmt.Sprintf("Gagal Update! Resi berikut bukan milik customer %s: %s", invCustID, strings.Join(mismatchAddBTTs, ", ")),
			})
			return
		}

		// Proses Insert jika lolos validasi
		for _, bttID := range req.AddBTTList {
			bttID = strings.TrimSpace(bttID)
			if bttID == "" {
				continue
			}

			var count int64
			tx.Table("public.art_t_invoiced").
				Where("TRIM(artid_artihid) = TRIM(?) AND TRIM(artid_bttid) = TRIM(?)", invoiceID, bttID).
				Count(&count)

			if count == 0 {
				detailMap := map[string]interface{}{
					"artid_artihid":    invoiceID,
					"artid_bttid":      bttID,
					"artid_updateid":   fmt.Sprintf("%v", userID),
					"artid_updatetime": time.Now(),
				}
				if err := tx.Table("public.art_t_invoiced").Create(&detailMap).Error; err != nil {
					tx.Rollback()
					c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal menambah rincian BTT: " + err.Error()})
					return
				}
			}
		}
	}

	// 3. Recalculate Total, DPP, dan PPN Invoice secara akurat
	var summary struct {
		BiayaKirim float64
		Penerus    float64
		Packing    float64
	}
	tx.Table("public.art_t_invoiced d").
		Select(`
			COALESCE(SUM(COALESCE(e.bttt_harga, 0)), 0) AS biaya_kirim,
			COALESCE(SUM(COALESCE(e.bttt_biayapenerus, 0)), 0) AS penerus,
			COALESCE(SUM(COALESCE(NULLIF(TRIM(e.bttt_biayapacking::varchar), '')::numeric, NULLIF(TRIM(p.pck_biaya::varchar), '')::numeric, 0)), 0) AS packing
		`).
		Joins("LEFT JOIN public.mkt_t_econote e ON TRIM(e.bttt_id) = TRIM(d.artid_bttid)").
		Joins("LEFT JOIN public.pck_t_packing p ON TRIM(p.pck_id::varchar) = TRIM(e.bttt_packingid::varchar)").
		Where("TRIM(d.artid_artihid) = TRIM(?)", invoiceID).
		Scan(&summary)

	nilaiJual := summary.BiayaKirim + summary.Penerus + summary.Packing
	dpp := nilaiJual
	ppn := dpp * 0.011 // Tarif PPN logistik 1.1%
	totalTagihan := nilaiJual + ppn
	fktPajakFinal := generateNextFakturPajakNo(tx, req.ARTIHFktPajak)

	// 4. Update Header Invoice
	updateHeader := map[string]interface{}{
		"artih_dpp":   dpp,
		"artih_ppn":   ppn,
		"artih_total": totalTagihan,
		// "artih_fktpajak":   strings.TrimSpace(req.ARTIHFktPajak),
		"artih_fktpajak":   fktPajakFinal,
		"artih_keterangan": strings.TrimSpace(req.ARTIHKeterangan),
		"artih_updateid":   fmt.Sprintf("%v", userID),
		"artih_updatetime": time.Now(),
	}

	if req.ARTIHTanggal != "" {
		if tgl, err := time.Parse("2006-01-02", req.ARTIHTanggal); err == nil {
			updateHeader["artih_tanggal"] = tgl
		}
	}
	if req.ARTIHTglTempo != "" {
		if tglTempo, err := time.Parse("2006-01-02", req.ARTIHTglTempo); err == nil {
			updateHeader["artih_tgltempo"] = tglTempo
		}
	}

	if err := tx.Table("public.art_t_invoiceh").Where("TRIM(artih_id) = TRIM(?)", invoiceID).Updates(updateHeader).Error; err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal update header: " + err.Error()})
		return
	}

	tx.Commit()

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": fmt.Sprintf("Invoice %s berhasil diperbarui. Total Tagihan Baru: Rp %.2f", invoiceID, totalTagihan),
		"total":   totalTagihan,
		"dpp":     dpp,
		"ppn":     ppn,
	})
}

func UnpostingInvoiceHandler(c *gin.Context) {
	database := getJurnalDB(c)
	if database == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Database corporate tidak terhubung"})
		return
	}

	userID, _ := c.Get("username")
	if userID == nil || fmt.Sprintf("%v", userID) == "" {
		userID = "system"
	}

	var req struct {
		InvoiceID string `json:"invoice_id" binding:"required"`
		AgenID    string `json:"agen_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
		return
	}

	invoiceID := strings.TrimSpace(req.InvoiceID)

	// 1. Ambil data Header Invoice (tanpa artih_agenid)
	var inv struct {
		ARTIHID        string    `gorm:"column:artih_id"`
		ARTIHTanggal   time.Time `gorm:"column:artih_tanggal"`
		ARTIHJournalID *string   `gorm:"column:artih_journalid"`
		ARTIHPostingYN string    `gorm:"column:artih_postingyn"`
		ARTIHTerbayar  *string   `gorm:"column:artih_terbayar"`
	}

	err := database.Table("public.art_t_invoiceh").
		Select("artih_id, artih_tanggal, artih_journalid, artih_postingyn, artih_terbayar").
		Where("TRIM(LOWER(artih_id)) = TRIM(LOWER(?))", invoiceID).
		Take(&inv).Error

	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"status": "error", "message": "Data Invoice tidak ditemukan: " + err.Error()})
		return
	}

	if strings.ToUpper(strings.TrimSpace(inv.ARTIHPostingYN)) != "Y" {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Invoice ini belum diposting (masih berstatus Draft)"})
		return
	}

	// Validasi pembayaran jika kolom artih_terbayar ada isi nominal > 0
	if inv.ARTIHTerbayar != nil {
		valBayar := strings.TrimSpace(*inv.ARTIHTerbayar)
		if valBayar != "" && valBayar != "0" && valBayar != "0.00" && strings.ToUpper(valBayar) != "N" {
			if nominal, errParse := strconv.ParseFloat(valBayar, 64); errParse == nil && nominal > 0 {
				c.JSON(http.StatusBadRequest, gin.H{
					"status":  "error",
					"message": fmt.Sprintf("Invoice %s sudah memiliki pembayaran sebesar Rp %.2f! Batalkan pelunasan terlebih dahulu sebelum unposting.", invoiceID, nominal),
				})
				return
			}
		}
	}

	// 2. Validasi Periode Closing Bulanan
	agenID := strings.TrimSpace(req.AgenID)
	if agenID == "" || strings.ToUpper(agenID) == "OTA" {
		agenID = "001"
	}

	bulan := int(inv.ARTIHTanggal.Month())
	tahun := inv.ARTIHTanggal.Year()

	var closingCount int64
	database.Table("public.glb_m_closing").
		Where("bulan = ? AND tahun = ? AND (agenid = ? OR agenid = '001')", bulan, tahun, agenID).
		Count(&closingCount)

	if closingCount > 0 {
		c.JSON(http.StatusBadRequest, gin.H{
			"status":  "error",
			"message": fmt.Sprintf("Transaksi periode %02d/%d sudah diclosing! Unposting ditolak.", bulan, tahun),
		})
		return
	}

	tx := database.Begin()
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
		}
	}()

	// 3. Batalkan Jurnal Akuntansi (Dukung varian OTA vs 001)
	if inv.ARTIHJournalID != nil && strings.TrimSpace(*inv.ARTIHJournalID) != "" {
		journalNo := strings.TrimSpace(*inv.ARTIHJournalID)

		journalNoAlt := strings.ReplaceAll(journalNo, "001", "OTA")
		if strings.Contains(journalNo, "OTA") {
			journalNoAlt = strings.ReplaceAll(journalNo, "OTA", "001")
		}

		// Hapus Detail Jurnal (gl_t_jurnald)
		if err := tx.Exec("DELETE FROM public.gl_t_jurnald WHERE TRIM(tjurd_tjurhno) = TRIM(?) OR TRIM(tjurd_tjurhno) = TRIM(?)", journalNo, journalNoAlt).Error; err != nil {
			tx.Rollback()
			c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal menghapus jurnal detail: " + err.Error()})
			return
		}

		// Hapus Header Jurnal (gl_t_jurnalh)
		if err := tx.Exec("DELETE FROM public.gl_t_jurnalh WHERE TRIM(tjurh_no) = TRIM(?) OR TRIM(tjurh_no) = TRIM(?)", journalNo, journalNoAlt).Error; err != nil {
			tx.Rollback()
			c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal menghapus jurnal header: " + err.Error()})
			return
		}
	}

	// 4. Update Status Invoice kembali ke Draft
	updateSQL := `
		UPDATE public.art_t_invoiceh SET 
			artih_postingyn = 'N', 
			artih_journalid = NULL,
			artih_updateid = ?, 
			artih_updatetime = NOW() 
		WHERE TRIM(LOWER(artih_id)) = TRIM(LOWER(?))
	`
	if err := tx.Exec(updateSQL, fmt.Sprintf("%v", userID), inv.ARTIHID).Error; err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal update status invoice: " + err.Error()})
		return
	}

	if err := tx.Commit().Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal commit database: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": fmt.Sprintf("Invoice %s berhasil di-Unposting. Status kembali menjadi Draft.", invoiceID),
	})
}

func PostingInvoiceHandler(c *gin.Context) {
	database := getJurnalDB(c)
	if database == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Database tidak terhubung"})
		return
	}

	var req struct {
		InvoiceID string `json:"invoice_id" binding:"required"`
		AgenID    string `json:"agen_id"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Data tidak valid: " + err.Error()})
		return
	}

	invoiceID := strings.TrimSpace(req.InvoiceID)
	username := c.GetString("username")
	if username == "" {
		username = "system"
	}

	// 1. Ambil data Header Invoice
	var invHeader struct {
		ArtihID       string    `gorm:"column:artih_id"`
		ArtihTanggal  time.Time `gorm:"column:artih_tanggal"`
		ArtihTotal    float64   `gorm:"column:artih_total"`
		ArtihDPP      float64   `gorm:"column:artih_dpp"`
		ArtihPPN      float64   `gorm:"column:artih_ppn"`
		ArtihFktPajak string    `gorm:"column:artih_fktpajak"`
		ArtihNoKW     string    `gorm:"column:artih_nokw"`
		CabangCode    string    `gorm:"column:cabang_code"`
	}

	// Konversi dua arah antara format /FP (0060015/12/2026/FP) dan 11-digit (00612260015)
	altSearchID := invoiceID
	digitsOnly := regexp.MustCompile(`\D`).ReplaceAllString(invoiceID, "")
	if strings.Contains(strings.ToUpper(invoiceID), "/FP") && len(digitsOnly) >= 13 {
		// 0060015/12/2026/FP -> 00612260015
		altSearchID = fmt.Sprintf("%s%s%s%s", digitsOnly[:3], digitsOnly[7:9], digitsOnly[11:13], digitsOnly[3:7])
	} else if len(digitsOnly) == 11 {
		// 00612260015 -> 0060015/12/2026/FP
		altSearchID = fmt.Sprintf("%s%s/%s/20%s/FP", digitsOnly[:3], digitsOnly[7:11], digitsOnly[3:5], digitsOnly[5:7])
	}

	err := database.Table("public.art_t_invoiceh").
		Select(`
			artih_id,
			artih_tanggal,
			COALESCE(artih_total::numeric, 0) AS artih_total,
			COALESCE(artih_dpp::numeric, 0) AS artih_dpp,
			COALESCE(artih_ppn::numeric, 0) AS artih_ppn,
			COALESCE(artih_fktpajak, '') AS artih_fktpajak,
			COALESCE(artih_nokw, '') AS artih_nokw,
			LPAD(LEFT(artih_id, 3), 3, '0') AS cabang_code
		`).
		Where(`COALESCE(artih_delete, 'N') <> 'Y' AND (
			TRIM(LOWER(artih_id)) = TRIM(LOWER(?))
			OR TRIM(LOWER(artih_id)) = TRIM(LOWER(?))
			OR TRIM(LOWER(artih_nokw)) = TRIM(LOWER(?))
		)`, invoiceID, altSearchID, invoiceID).
		Order(gorm.Expr("CASE WHEN TRIM(LOWER(artih_id)) = TRIM(LOWER(?)) THEN 1 ELSE 2 END, artih_tanggal DESC", invoiceID)).
		Take(&invHeader).Error

	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"status": "error", "message": "Invoice tidak ditemukan: " + err.Error()})
		return
	}

	realInvoiceID := strings.TrimSpace(invHeader.ArtihID)

	var bttCount int64
	database.Table("public.art_t_invoiced").
		Where("TRIM(LOWER(artid_artihid)) = TRIM(LOWER(?))", realInvoiceID).
		Count(&bttCount)

	if bttCount == 0 || invHeader.ArtihTotal <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{
			"status":  "error",
			"message": "Gagal Posting! Invoice masih kosong (0 resi BTT). Silakan pilih minimal 1 BTT dan simpan terlebih dahulu.",
		})
		return
	}

	// Normalisasi agenID
	agenID := strings.TrimSpace(req.AgenID)
	if agenID == "" || strings.ToUpper(agenID) == "OTA" || agenID == "0" || agenID == "000" {
		agenID = strings.TrimSpace(invHeader.CabangCode)
	}
	if agenID == "" || strings.ToUpper(agenID) == "OTA" {
		agenID = "001"
	}

	tglInvoice := invHeader.ArtihTanggal
	if tglInvoice.IsZero() {
		tglInvoice = time.Now()
	}

	// 2. Format Keterangan Persis Sistem Lawas: "PENJUALAN KREDIT [Nomor Invoice /FP]"
	var invoiceNoResmi string
	if strings.Contains(invoiceID, "/FP") {
		invoiceNoResmi = invoiceID
	} else {
		// Bentuk format 0010001/10/2026/FP
		digits := regexp.MustCompile(`\D`).ReplaceAllString(realInvoiceID, "")
		urutStr := "0001"
		if len(digits) >= 4 {
			urutStr = digits[len(digits)-4:]
		}
		invoiceNoResmi = fmt.Sprintf("%s%s/%s/%s/FP", agenID, urutStr, tglInvoice.Format("01"), tglInvoice.Format("2006"))
	}
	keteranganJurnal := fmt.Sprintf("PENJUALAN KREDIT %s", invoiceNoResmi)

	// 3. Hitung Biaya Packing dari BTT terkait
	type BttSummary struct {
		TotalPacking float64 `gorm:"column:tot_packing"`
	}
	var bttSum BttSummary
	database.Table("public.art_t_invoiced d").
		Select("COALESCE(SUM(p.pck_biaya), 0) AS tot_packing").
		Joins("LEFT JOIN public.mkt_t_econote e ON TRIM(e.bttt_id::varchar) = TRIM(d.artid_bttid::varchar)").
		Joins("LEFT JOIN public.pck_t_packing p ON TRIM(p.pck_id::varchar) = TRIM(e.bttt_packingid::varchar)").
		Where("TRIM(d.artid_artihid::varchar) = TRIM(?)", realInvoiceID).
		Scan(&bttSum)

	packingNominal := bttSum.TotalPacking

	// 🌟 4. KALKULASI DPP & PPN IDENTIK SISTEM LAWAS
	dppNominal := invHeader.ArtihDPP
	ppnNominal := dppNominal * 0.011
	totalTagihan := invHeader.ArtihTotal

	// Jika di database bernilai 0, hitung otomatis dari total tagihan
	if dppNominal <= 0 && invHeader.ArtihTotal > 0 {
		dppNominal = math.Round(invHeader.ArtihTotal / 1.011)
	}

	if ppnNominal <= 0 && totalTagihan > 0 {
		ppnNominal = totalTagihan - dppNominal
	}

	// Pendapatan Jasa Kirim Kredit = DPP dikurangi packing
	pendapatanKirim := dppNominal - packingNominal
	if pendapatanKirim < 0 {
		pendapatanKirim = dppNominal
	}

	// Total Debet Piutang Usaha = DPP + PPN (Menjamin balance 100%)
	totalDebetPiutang := dppNominal + ppnNominal

	// 5. Generate Nomor Jurnal Resmi GL
	noJurnalResmi := generateNoJurnalGL(database, tglInvoice, agenID, "J")

	// 6. TRANSAKSI DATABASE (ACID SAFE)
	tx := database.Begin()
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
		}
	}()

	// 🧹 PEMBERSIHAN MUTLAK: Hapus seluruh sisa jurnal lama untuk invoice ini
	var oldJournals []string
	tx.Table("public.gl_t_jurnalh").
		Select("tjurh_no").
		Where("tjurh_keterangan ILIKE ? OR tjurh_keterangan ILIKE ?", "%"+realInvoiceID+"%", "%"+invoiceNoResmi+"%").
		Scan(&oldJournals)

	if len(oldJournals) > 0 {
		tx.Exec("DELETE FROM public.gl_t_jurnald WHERE tjurd_tjurhno IN ?", oldJournals)
		tx.Exec("DELETE FROM public.gl_t_jurnalh WHERE tjurh_no IN ?", oldJournals)
	}

	// Simpan Header Jurnal di gl_t_jurnalh
	insertJH := map[string]interface{}{
		"tjurh_no":         noJurnalResmi,
		"tjurh_tanggal":    tglInvoice,
		"tjurh_keterangan": keteranganJurnal,
		"tjurh_type":       "J",
		"tjurh_deleteyn":   "N",
		"tjurh_postyn":     "Y",
		"tjurh_updateid":   username,
		"tjurh_updatetime": time.Now(),
	}
	if err := tx.Table("public.gl_t_jurnalh").Create(&insertJH).Error; err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal simpan header jurnal: " + err.Error()})
		return
	}

	// 🌟 Susun 3 Baris Akun Sesuai Gambar 2 (Lawas):
	var details []map[string]interface{}

	// 1. Akun A102010100: PIUTANG USAHA (Debet)
	details = append(details, map[string]interface{}{
		"tjurd_tjurhno":    noJurnalResmi,
		"tjurd_acccode":    "A102010100",
		"tjurd_agenid":     agenID,
		"tjurd_keterangan": keteranganJurnal,
		"tjurd_debet":      totalDebetPiutang,
		"tjurd_kredit":     0,
	})

	// 2. Akun B102010600: UTANG PPN (Kredit)
	if ppnNominal > 0 {
		details = append(details, map[string]interface{}{
			"tjurd_tjurhno":    noJurnalResmi,
			"tjurd_acccode":    "B102010600",
			"tjurd_agenid":     agenID,
			"tjurd_keterangan": fmt.Sprintf("UTANG PPN : UTANG PPN %s", keteranganJurnal),
			"tjurd_debet":      0,
			"tjurd_kredit":     ppnNominal,
		})
	}

	// 3. Akun D101010200: PENDAPATAN KREDIT (Kredit)
	details = append(details, map[string]interface{}{
		"tjurd_tjurhno":    noJurnalResmi,
		"tjurd_acccode":    "D101010200",
		"tjurd_agenid":     agenID,
		"tjurd_keterangan": keteranganJurnal,
		"tjurd_debet":      0,
		"tjurd_kredit":     pendapatanKirim,
	})

	// 4. Akun D102010300: PENDAPATAN JASA PACKING (Kredit - jika ada)
	if packingNominal > 0 {
		details = append(details, map[string]interface{}{
			"tjurd_tjurhno":    noJurnalResmi,
			"tjurd_acccode":    "D102010300",
			"tjurd_agenid":     agenID,
			"tjurd_keterangan": fmt.Sprintf("BIAYA PACKING %s", keteranganJurnal),
			"tjurd_debet":      0,
			"tjurd_kredit":     packingNominal,
		})
	}

	// Simpan detail jurnal
	for _, d := range details {
		if err := tx.Table("public.gl_t_jurnald").Create(&d).Error; err != nil {
			tx.Rollback()
			c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal simpan rincian jurnal: " + err.Error()})
			return
		}
	}

	fktPajakFinal := strings.TrimSpace(invHeader.ArtihFktPajak)
	if fktPajakFinal == "" || fktPajakFinal == "010." || fktPajakFinal == "010" || fktPajakFinal == "-" {
		fktPajakFinal = generateNextFakturPajakNo(tx, invHeader.ArtihFktPajak)
	}

	// 7. Update Status Invoice di art_t_invoiceh
	updRes := tx.Table("public.art_t_invoiceh").
		Where("COALESCE(artih_delete, 'N') <> 'Y' AND (TRIM(LOWER(artih_id)) = TRIM(LOWER(?)) OR TRIM(LOWER(artih_id)) = TRIM(LOWER(?)))", realInvoiceID, altSearchID).
		Updates(map[string]interface{}{
			"artih_postingyn":  "Y",
			"artih_journalid":  noJurnalResmi,
			"artih_fktpajak":   fktPajakFinal,
			"artih_dpp":        dppNominal,
			"artih_ppn":        ppnNominal,
			"artih_total":      totalDebetPiutang,
			"artih_updateid":   username,
			"artih_updatetime": time.Now(),
		})
	if updRes.Error != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal update status invoice: " + updRes.Error.Error()})
		return
	}
	if updRes.RowsAffected == 0 {
		tx.Rollback()
		c.JSON(http.StatusNotFound, gin.H{"status": "error", "message": "Header invoice tidak terupdate di database (" + realInvoiceID + ")"})
		return
	}

	if err := tx.Commit().Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal commit database: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":     "success",
		"message":    "Invoice berhasil diposting",
		"journal_id": noJurnalResmi,
	})
}

func generateNoJurnalGL(database *gorm.DB, tglTrans time.Time, agenID string, tipeJurnal string) string {
	cleanAgen := strings.TrimSpace(agenID)

	// 🎯 KUNCI BEBAS OTA: Jika agenID mengandung 'OTA', kosong, atau bukan angka murni, jadikan '001' (PUSAT)
	if strings.ToUpper(cleanAgen) == "OTA" || cleanAgen == "" || cleanAgen == "0" || cleanAgen == "000" {
		cleanAgen = "001"
	}

	// Pastikan hanya angka dan panjangnya tepat 3 digit
	if _, err := strconv.Atoi(cleanAgen); err != nil {
		cleanAgen = "001"
	}
	cb3Digit := fmt.Sprintf("%03s", cleanAgen)
	if len(cb3Digit) > 3 {
		cb3Digit = cb3Digit[len(cb3Digit)-3:]
	}

	if tipeJurnal == "" {
		tipeJurnal = "J"
	}

	// Prefix standar GL: YYMM + 001 + J (contoh: 2609001J)
	prefix := fmt.Sprintf("%s%s%s", tglTrans.Format("0601"), cb3Digit, tipeJurnal)

	var lastNo string
	database.Table("public.gl_t_jurnalh").
		Select("tjurh_no").
		Where("tjurh_no LIKE ?", prefix+"%").
		Order("tjurh_no DESC").
		Limit(1).
		Scan(&lastNo)

	nextUrut := 1
	if lastNo != "" && len(lastNo) >= len(prefix)+5 {
		if num, err := strconv.Atoi(lastNo[len(prefix):]); err == nil {
			nextUrut = num + 1
		}
	}

	return fmt.Sprintf("%s%05d", prefix, nextUrut)
}

func generateNextFakturPajakNo(tx *gorm.DB, currentInput string) string {
	cleanInput := strings.TrimSpace(currentInput)
	// Jika user sudah mengisi nomor seri faktur pajak lengkap (misal 050.026.00.231061754), pakai langsung
	if len(cleanInput) >= 12 && cleanInput != "010." && cleanInput != "010" {
		return cleanInput
	}

	var master struct {
		Head  string `gorm:"column:fakturno_head"`
		Start string `gorm:"column:fakturno_start"`
		End   string `gorm:"column:fakturno_end"`
	}
	err := tx.Table("public.art_m_fakturno").
		Select("TRIM(fakturno_head) AS fakturno_head, TRIM(fakturno_start) AS fakturno_start, TRIM(fakturno_end) AS fakturno_end").
		Order("fakturno_updatetime DESC NULLS LAST").
		Limit(1).
		Scan(&master).Error

	if err != nil || master.Head == "" {
		return cleanInput
	}

	// Cari nomor urut tertinggi yang sudah dipakai dengan prefix master.Head
	var maxUsed int
	tx.Raw(`
		SELECT COALESCE(MAX(RIGHT(TRIM(artih_fktpajak), ?)::int), 0)
		FROM public.art_t_invoiceh
		WHERE TRIM(artih_fktpajak) LIKE ?
		  AND RIGHT(TRIM(artih_fktpajak), ?) ~ '^[0-9]+$'
	`, len(master.Start), master.Head+"%", len(master.Start)).Scan(&maxUsed)

	startNum, _ := strconv.Atoi(master.Start)
	endNum, _ := strconv.Atoi(master.End)
	if startNum < 1 {
		startNum = 1
	}

	nextNum := startNum
	if maxUsed >= startNum {
		nextNum = maxUsed + 1
	}
	if endNum > 0 && nextNum > endNum {
		return cleanInput // Jatah nomor seri habis
	}

	padLen := len(master.Start)
	if padLen < 8 {
		padLen = 8
	}
	// Format gabungan: 010.1111.00000001 (atau sesuai panjang fakturno_start)
	sep := "."
	if strings.HasSuffix(master.Head, ".") {
		sep = ""
	}
	return fmt.Sprintf("%s%s%0*d", master.Head, sep, padLen, nextNum)
}
