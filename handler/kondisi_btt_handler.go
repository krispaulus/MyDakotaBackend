package handler

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type KondisiBTTItem struct {
	TipeDokumen        string     `json:"tipe_dokumen" gorm:"column:tipe_dokumen"`
	NoDokumen          string     `json:"no_dokumen" gorm:"column:no_dokumen"`
	TglDokumen         time.Time  `json:"tgl_dokumen" gorm:"column:tgl_dokumen"`
	CustID             string     `json:"cust_id" gorm:"column:cust_id"`
	CustName           string     `json:"cust_name" gorm:"column:cust_name"`
	Layanan            string     `json:"layanan" gorm:"column:layanan"`
	MetodeBayar        string     `json:"metode_bayar" gorm:"column:metode_bayar"`
	PackingID          string     `json:"packing_id" gorm:"column:packing_id"`
	ByPacking          float64    `json:"by_packing" gorm:"column:by_packing"`
	NoKwitansi         string     `json:"no_kwitansi" gorm:"column:no_kwitansi"`
	TglKwitansi        *time.Time `json:"tgl_kwitansi" gorm:"column:tgl_kwitansi"`
	NoTT               string     `json:"no_tt" gorm:"column:no_tt"`
	TglTT              *time.Time `json:"tgl_tt" gorm:"column:tgl_tt"`
	NoPembayaran       string     `json:"no_pembayaran" gorm:"column:no_pembayaran"`
	TglBayar           *time.Time `json:"tgl_bayar" gorm:"column:tgl_bayar"`
	NoJurnalPembayaran string     `json:"no_jurnal_pembayaran" gorm:"column:no_jurnal_pembayaran"`
	ByKirim            float64    `json:"by_kirim" gorm:"column:by_kirim"`
	UangMuka           float64    `json:"uang_muka" gorm:"column:uang_muka"`
	TerbayarNominal    float64    `json:"terbayar_nominal" gorm:"column:terbayar_nominal"`
	Dikembalikan       float64    `json:"dikembalikan" gorm:"column:dikembalikan"`
	TotalBiaya         float64    `json:"total_biaya" gorm:"column:total_biaya"`
	Koli               float64    `json:"koli" gorm:"column:koli"`
	Berat              float64    `json:"berat" gorm:"column:berat"`
	KotaTujuan         string     `json:"kota_tujuan" gorm:"column:kota_tujuan"`
	Kecamatan          string     `json:"kecamatan" gorm:"column:kecamatan"`
	Penerima           string     `json:"penerima" gorm:"column:penerima"`
	TglBTTKembali      *time.Time `json:"tgl_btt_kembali" gorm:"column:tgl_btt_kembali"`
	NoSPB              string     `json:"no_spb" gorm:"column:no_spb"`
	UmurBTT            int        `json:"umur_btt" gorm:"column:umur_btt"`
	BTTDBS             string     `json:"btt_dbs" gorm:"column:btt_dbs"`
	PIC                string     `json:"pic" gorm:"column:pic"`
	CabangBerwenang    string     `json:"cabang_berwenang" gorm:"column:cabang_berwenang"`
	BTTKembaliYN       string     `json:"btt_kembali_yn" gorm:"column:btt_kembali_yn"`
	SudahInvoiceYN     string     `json:"sudah_invoice_yn" gorm:"column:sudah_invoice_yn"`
	NoInvoice          string     `json:"no_invoice" gorm:"column:no_invoice"`
	TerbayarYN         string     `json:"terbayar_yn" gorm:"column:terbayar_yn"`
	AgenAsalID         string     `json:"agen_asal_id" gorm:"column:agen_asal_id"`
	AgenAsalNama       string     `json:"agen_asal_nama" gorm:"column:agen_asal_nama"`
}

func tableExists(db *gorm.DB, tableName string) bool {
	var reg *string
	_ = db.Raw("SELECT to_regclass(?)", tableName).Scan(&reg).Error
	return reg != nil && *reg != ""
}

// 1. GET /api/piutang/kondisi-btt/options
func GetKondisiBTTOptionsHandler(c *gin.Context) {
	database := getJurnalDB(c)
	if database == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Database corporate tidak terhubung"})
		return
	}

	var picList []string
	_ = database.Table("public.mkt_m_customer").
		Where("cust_pic IS NOT NULL AND TRIM(cust_pic) <> ''").
		Distinct("cust_pic").
		Order("cust_pic ASC").
		Pluck("cust_pic", &picList)

	c.JSON(http.StatusOK, gin.H{
		"status":   "success",
		"pic_list": picList,
	})
}

// 2. GET /api/piutang/kondisi-btt (Fast Subquery + No Jurnal Pembayaran + Kecamatan)
func GetKondisiBTTListHandler(c *gin.Context) {
	database := getJurnalDB(c)
	if database == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Database corporate tidak terhubung"})
		return
	}

	startDate := strings.TrimSpace(c.Query("start_date"))
	endDate := strings.TrimSpace(c.Query("end_date"))
	cabangAsal := strings.TrimSpace(c.Query("cabang_asal"))
	cabangBerwenang := strings.TrimSpace(c.Query("cabang_berwenang"))
	pic := strings.TrimSpace(c.Query("pic"))
	customer := strings.TrimSpace(c.Query("customer"))
	bttKembali := strings.TrimSpace(c.Query("btt_kembali"))
	sudahInvoice := strings.TrimSpace(c.Query("sudah_invoice"))
	bayar := strings.TrimSpace(c.Query("bayar"))
	pembayaran := strings.TrimSpace(c.Query("pembayaran"))
	tglPelunasan := strings.TrimSpace(c.Query("tgl_pelunasan"))
	jenisNaikTurun := strings.ToUpper(strings.TrimSpace(c.Query("jenis")))
	showBTT := c.Query("show_btt") != "false" && c.Query("show_btt") != "0"
	showOJ := c.Query("show_oj") != "false" && c.Query("show_oj") != "0"
	bypassTanggal := c.Query("bypass_tanggal") == "true" || c.Query("bypass_tanggal") == "1"

	hasLSPB := tableExists(database, "public.opr_t_transportlspb")
	hasESPTurun := tableExists(database, "public.opr_t_esp_turun")
	hasOrderJemput := tableExists(database, "public.mkt_t_orderjemput")

	var allResults []KondisiBTTItem

	if showBTT {
		var whereConds []string
		var whereArgs []interface{}
		whereConds = append(whereConds, "COALESCE(e.bttt_aktifyn, 'Y') = 'Y'")

		if !bypassTanggal && startDate != "" && endDate != "" {
			whereConds = append(whereConds, "e.bttt_tanggal BETWEEN ? AND ?")
			whereArgs = append(whereArgs, startDate+" 00:00:00", endDate+" 23:59:59")
		}
		if cabangAsal != "" && cabangAsal != "ALL" {
			whereConds = append(whereConds, "LPAD(LEFT(TRIM(e.bttt_id::varchar), 3), 3, '0') = LPAD(?, 3, '0')")
			whereArgs = append(whereArgs, cabangAsal)
		}
		if cabangBerwenang != "" {
			whereConds = append(whereConds, "(ag_tujuan.agen_nama ILIKE ? OR e.bttt_tujuankota ILIKE ?)")
			whereArgs = append(whereArgs, "%"+cabangBerwenang+"%", "%"+cabangBerwenang+"%")
		}
		if pic != "" {
			whereConds = append(whereConds, "c.cust_pic ILIKE ?")
			whereArgs = append(whereArgs, "%"+pic+"%")
		}
		if customer != "" {
			whereConds = append(whereConds, "(c.cust_name ILIKE ? OR e.bttt_asalname ILIKE ? OR e.bttt_asalcustid::varchar ILIKE ?)")
			whereArgs = append(whereArgs, "%"+customer+"%", "%"+customer+"%", "%"+customer+"%")
		}
		if pembayaran == "TUNAI" {
			whereConds = append(whereConds, "TRIM(COALESCE(e.bttt_pembayaran::varchar, '')) = '1'")
		} else if pembayaran == "KREDIT" {
			whereConds = append(whereConds, "TRIM(COALESCE(e.bttt_pembayaran::varchar, '')) = '2'")
		} else if pembayaran == "TAGIH TURUN" {
			whereConds = append(whereConds, "TRIM(COALESCE(e.bttt_pembayaran::varchar, '')) NOT IN ('1', '2')")
		}
		if jenisNaikTurun == "N" {
			whereConds = append(whereConds, "TRIM(COALESCE(e.bttt_pembayaran::varchar, '')) <> '3'")
		} else if jenisNaikTurun == "T" {
			whereConds = append(whereConds, "TRIM(COALESCE(e.bttt_pembayaran::varchar, '')) = '3'")
		}

		whereSQL := strings.Join(whereConds, " AND ")

		// CTE lspb hanya proses BTT yang ada di distinct_btt
		lspbCTE := `lspb_bulk AS (
			SELECT ''::varchar AS btt_key, 'N'::varchar AS is_kembali, NULL::timestamp AS tgl_kembali, ''::varchar AS no_spb WHERE 1=0
		)`
		if hasLSPB {
			lspbCTE = `lspb_bulk AS (
				SELECT
					TRIM(t.nomorbtt::varchar) AS btt_key,
					MAX(CASE WHEN COALESCE(t.grn, 'N') = 'Y' OR t.tanggal_diterima IS NOT NULL THEN 'Y' ELSE 'N' END) AS is_kembali,
					MAX(t.tanggal_diterima)::timestamp AS tgl_kembali,
					MAX(COALESCE(
						NULLIF(TRIM(COALESCE(to_jsonb(t)->>'no_spb', '')), ''),
						NULLIF(TRIM(COALESCE(to_jsonb(t)->>'nomor_spb', '')), ''),
						NULLIF(TRIM(COALESCE(to_jsonb(t)->>'spb_id', '')), ''),
						NULLIF(TRIM(COALESCE(to_jsonb(t)->>'nospb', '')), ''),
						NULLIF(TRIM(COALESCE(to_jsonb(t)->>'sp_id', '')), ''),
						''
					)) AS no_spb
				FROM public.opr_t_transportlspb t
				INNER JOIN distinct_btt db ON db.btt_key = TRIM(t.nomorbtt::varchar)
				WHERE t.nomorbtt IS NOT NULL AND TRIM(t.nomorbtt::varchar) <> ''
				GROUP BY TRIM(t.nomorbtt::varchar)
			)`
		}

		// CTE spb hanya proses BTT yang ada di distinct_btt
		hasESPNaik := tableExists(database, "public.opr_t_esp_naik")
		spbCTE := `spb_bulk AS (
			SELECT ''::varchar AS btt_key, ''::varchar AS sp_id WHERE 1=0
		)`
		if hasESPTurun && hasESPNaik {
			spbCTE = `spb_bulk AS (
				SELECT btt_key, MAX(sp_id) AS sp_id FROM (
					SELECT
						TRIM(COALESCE(to_jsonb(et)->>'sp_bttid', to_jsonb(et)->>'bttt_id', to_jsonb(et)->>'btt_id', '')) AS btt_key,
						COALESCE(
							NULLIF(TRIM(COALESCE(to_jsonb(et)->>'sp_id', '')), ''),
							NULLIF(TRIM(COALESCE(to_jsonb(et)->>'sp_turunid', '')), ''),
							NULLIF(TRIM(COALESCE(to_jsonb(et)->>'sp_no', '')), ''),
							NULLIF(TRIM(COALESCE(to_jsonb(et)->>'spb_id', '')), ''),
							''
						) AS sp_id
					FROM public.opr_t_esp_turun et
					WHERE TRIM(COALESCE(to_jsonb(et)->>'sp_bttid', to_jsonb(et)->>'bttt_id', to_jsonb(et)->>'btt_id', '')) IN (SELECT btt_key FROM distinct_btt)
					UNION ALL
					SELECT
						TRIM(COALESCE(to_jsonb(en)->>'sp_bttid', to_jsonb(en)->>'bttt_id', to_jsonb(en)->>'btt_id', '')) AS btt_key,
						COALESCE(
							NULLIF(TRIM(COALESCE(to_jsonb(en)->>'sp_id', '')), ''),
							NULLIF(TRIM(COALESCE(to_jsonb(en)->>'sp_naikid', '')), ''),
							NULLIF(TRIM(COALESCE(to_jsonb(en)->>'sp_no', '')), ''),
							NULLIF(TRIM(COALESCE(to_jsonb(en)->>'spb_id', '')), ''),
							''
						) AS sp_id
					FROM public.opr_t_esp_naik en
					WHERE TRIM(COALESCE(to_jsonb(en)->>'sp_bttid', to_jsonb(en)->>'bttt_id', to_jsonb(en)->>'btt_id', '')) IN (SELECT btt_key FROM distinct_btt)
				) u
				WHERE btt_key <> '' AND sp_id <> ''
				GROUP BY btt_key
			)`
		} else if hasESPTurun {
			spbCTE = `spb_bulk AS (
				SELECT
					TRIM(COALESCE(to_jsonb(et)->>'sp_bttid', to_jsonb(et)->>'bttt_id', to_jsonb(et)->>'btt_id', '')) AS btt_key,
					MAX(COALESCE(
						NULLIF(TRIM(COALESCE(to_jsonb(et)->>'sp_id', '')), ''),
						NULLIF(TRIM(COALESCE(to_jsonb(et)->>'sp_turunid', '')), ''),
						NULLIF(TRIM(COALESCE(to_jsonb(et)->>'sp_no', '')), ''),
						NULLIF(TRIM(COALESCE(to_jsonb(et)->>'spb_id', '')), ''),
						''
					)) AS sp_id
				FROM public.opr_t_esp_turun et
				WHERE TRIM(COALESCE(to_jsonb(et)->>'sp_bttid', to_jsonb(et)->>'bttt_id', to_jsonb(et)->>'btt_id', '')) IN (SELECT btt_key FROM distinct_btt)
				GROUP BY TRIM(COALESCE(to_jsonb(et)->>'sp_bttid', to_jsonb(et)->>'bttt_id', to_jsonb(et)->>'btt_id', ''))
			)`
		}

		// Post filter (invoice, lunas, btt kembali, tgl pelunasan)
		var postConds []string
		var postArgs []interface{}
		if bttKembali == "Y" {
			postConds = append(postConds, "COALESCE(lspb.is_kembali, 'N') = 'Y'")
		} else if bttKembali == "N" {
			postConds = append(postConds, "COALESCE(lspb.is_kembali, 'N') <> 'Y'")
		}
		isInvoicedExpr := `(inv.artih_id IS NOT NULL OR fb.flag_inv_yn = 'Y' OR fb.raw_no_inv NOT IN ('', '-'))`
		if sudahInvoice == "Y" {
			postConds = append(postConds, isInvoicedExpr)
		} else if sudahInvoice == "N" {
			postConds = append(postConds, "NOT "+isInvoicedExpr)
		}
		if bayar == "Y" {
			postConds = append(postConds, "(COALESCE(rc.total_bayar, 0) > 0 OR COALESCE(fb.bttt_bayaryn, 'N') = 'Y')")
		} else if bayar == "N" {
			postConds = append(postConds, "(COALESCE(rc.total_bayar, 0) = 0 AND COALESCE(fb.bttt_bayaryn, 'N') <> 'Y')")
		}
		if tglPelunasan != "" {
			postConds = append(postConds, "rc.tgl_bayar <= ?")
			postArgs = append(postArgs, tglPelunasan+" 23:59:59")
		}
		postWhereSQL := ""
		if len(postConds) > 0 {
			postWhereSQL = " AND " + strings.Join(postConds, " AND ")
		}

		limitSQL := ""
		if bypassTanggal {
			limitSQL = " LIMIT 1000 "
		}

		fullSQL := fmt.Sprintf(`
			WITH filtered_btt AS (
				SELECT
					TRIM(e.bttt_id::varchar) AS btt_key,
					e.bttt_tanggal,
					e.bttt_pembayaran,
					e.bttt_asalcustid,
					e.bttt_servid,
					e.bttt_packingid,
					e.bttt_harga,
					e.bttt_biayapenerus,
					e.bttt_jmlunit,
					e.bttt_berat,
					e.bttt_beratvol,
					e.bttt_tujuankota,
					e.bttt_tujuankecamatan,
					e.bttt_tujuannama,
					e.bttt_nosuratjalan,
					e.bttt_bayaryn,
					UPPER(TRIM(COALESCE(to_jsonb(e)->>'bttt_invoiceyn', 'N'))) AS flag_inv_yn,
					TRIM(COALESCE(to_jsonb(e)->>'bttt_noinvoice', to_jsonb(e)->>'bttt_invoiceid', '')) AS raw_no_inv,
					COALESCE(c.cust_name, e.bttt_asalname, '') AS resolved_cust_name,
					COALESCE(c.cust_pic, '') AS resolved_pic,
					COALESCE(a.agen_nama, 'DLI PUSAT') AS resolved_agen_asal,
					COALESCE(NULLIF(TRIM(ag_tujuan.agen_nama), ''), NULLIF(TRIM(e.bttt_tujuankota), ''), 'DLI PUSAT') AS resolved_cab_berwenang,
					UPPER(TRIM(COALESCE(s.serv_name, ''))) AS resolved_serv_name,
					COALESCE(
						NULLIF(TRIM(e.bttt_biayapacking::varchar), '')::numeric,
						p.pck_biaya::numeric,
						0
					) AS resolved_pck_biaya
				FROM public.mkt_t_econote e
				LEFT JOIN public.mkt_m_customer c ON TRIM(c.cust_id::varchar) = TRIM(e.bttt_asalcustid::varchar)
				LEFT JOIN public.glb_m_agen a ON LPAD(TRIM(a.agen_id::varchar), 3, '0') = LPAD(LEFT(TRIM(e.bttt_id::varchar), 3), 3, '0')
				LEFT JOIN public.glb_m_agen ag_tujuan ON LPAD(TRIM(ag_tujuan.agen_id::varchar), 3, '0') = LPAD(TRIM(COALESCE(e.bttt_tujuanagenid::varchar, '')), 3, '0')
				LEFT JOIN public.mkt_m_service s ON TRIM(s.serv_id::varchar) = TRIM(e.bttt_servid::varchar)
				LEFT JOIN public.pck_t_packing p ON TRIM(p.pck_id::varchar) = TRIM(COALESCE(e.bttt_packingid::varchar, ''))
				WHERE %s
			),
			distinct_btt AS (
				SELECT DISTINCT btt_key FROM filtered_btt WHERE btt_key <> ''
			),
			inv_bulk AS (
				SELECT
					TRIM(d.artid_bttid::varchar) AS btt_key,
					MAX(TRIM(h.artih_id)) AS artih_id,
					MAX(
						CASE
							WHEN TRIM(COALESCE(h.artih_nokw, '')) <> '' THEN REPLACE(TRIM(h.artih_nokw), '/OTA/', '/001/')
							ELSE CONCAT(RIGHT(TRIM(h.artih_id), 4), '/DLI/', LPAD(LEFT(TRIM(h.artih_id), 3), 3, '0'), '/', TO_CHAR(h.artih_tanggal, 'MM/YY'))
						END
					) AS artih_nokw,
					MAX(h.artih_tanggal) AS artih_tanggal
				FROM public.art_t_invoiced d
				INNER JOIN distinct_btt db ON db.btt_key = TRIM(d.artid_bttid::varchar)
				INNER JOIN public.art_t_invoiceh h ON TRIM(h.artih_id) = TRIM(d.artid_artihid)
				WHERE COALESCE(h.artih_delete, 'N') <> 'Y'
				GROUP BY TRIM(d.artid_bttid::varchar)
			),
rc_bulk AS (
				SELECT
					btt_key,
					MAX(no_bayar) AS no_bayar,
					MAX(tgl_bayar) AS tgl_bayar,
					MAX(no_jurnal) AS no_jurnal,
					SUM(total_bayar) AS total_bayar
				FROM (
					-- Sumber 1: pembayaran per BTT (art_t_receiptdddd)
					SELECT
						TRIM(rd.trectddd_nobtt::varchar) AS btt_key,
						MAX(rh.trecth_no) AS no_bayar,
						MAX(rh.trecth_tanggal) AS tgl_bayar,
						MAX(REPLACE(TRIM(COALESCE(rh.trecth_tjurhno, '')), 'OTA', '001')) AS no_jurnal,
						SUM(COALESCE(rd.trectddd_bayar, 0)) AS total_bayar
					FROM public.art_t_receiptdddd rd
					INNER JOIN distinct_btt db ON db.btt_key = TRIM(rd.trectddd_nobtt::varchar)
					INNER JOIN public.art_t_receipth rh ON TRIM(rh.trecth_no) = TRIM(rd.trectddd_trecthno)
					GROUP BY TRIM(rd.trectddd_nobtt::varchar)

					UNION ALL

					-- Sumber 2 (fallback): pembayaran per faktur (art_t_receiptdd) jika belum ada di art_t_receiptdddd
					SELECT
						ib.btt_key,
						MAX(rh.trecth_no) AS no_bayar,
						MAX(rh.trecth_tanggal) AS tgl_bayar,
						MAX(REPLACE(TRIM(COALESCE(rh.trecth_tjurhno, '')), 'OTA', '001')) AS no_jurnal,
						MAX(COALESCE(dd.trectdd_jumlah, 0)) AS total_bayar
					FROM inv_bulk ib
					INNER JOIN public.art_t_receiptdd dd
						ON TRIM(dd.trectdd_nofpum) IN (TRIM(ib.artih_nokw), TRIM(ib.artih_id))
					INNER JOIN public.art_t_receipth rh
						ON TRIM(rh.trecth_no) = TRIM(dd.trectdd_trectdtrecthno)
					WHERE NOT EXISTS (
						SELECT 1 FROM public.art_t_receiptdddd rd2
						WHERE TRIM(rd2.trectddd_nobtt::varchar) = ib.btt_key
						  AND COALESCE(rd2.trectddd_bayar, 0) > 0
					)
					GROUP BY ib.btt_key
				) rc_all
				GROUP BY btt_key
			),
			%s,
			%s
			SELECT
				CASE WHEN TRIM(COALESCE(fb.bttt_pembayaran::varchar, '')) = '3' THEN 'BTT TURUN' ELSE 'BTT NAIK' END AS tipe_dokumen,
				fb.btt_key AS no_dokumen,
				fb.bttt_tanggal AS tgl_dokumen,
				COALESCE(TRIM(fb.bttt_asalcustid::varchar), '') AS cust_id,
				fb.resolved_cust_name AS cust_name,
				CASE
					WHEN fb.resolved_serv_name <> '' THEN fb.resolved_serv_name
					WHEN TRIM(COALESCE(fb.bttt_servid::varchar, '')) IN ('1', '01', 'D') THEN 'DARAT'
					WHEN TRIM(COALESCE(fb.bttt_servid::varchar, '')) IN ('2', '02', 'L') THEN 'LAUT'
					WHEN TRIM(COALESCE(fb.bttt_servid::varchar, '')) IN ('3', '03', 'U') THEN 'UDARA'
					ELSE 'DARAT'
				END AS layanan,
				CASE
					WHEN TRIM(COALESCE(fb.bttt_pembayaran::varchar, '')) = '1' THEN 'TUNAI'
					WHEN TRIM(COALESCE(fb.bttt_pembayaran::varchar, '')) = '2' THEN 'KREDIT'
					ELSE 'TAGIH TURUN'
				END AS metode_bayar,
				COALESCE(TRIM(fb.bttt_packingid::varchar), '') AS packing_id,
				fb.resolved_pck_biaya AS by_packing,
				COALESCE(inv.artih_nokw, '') AS no_kwitansi,
				inv.artih_tanggal AS tgl_kwitansi,
				'' AS no_tt,
				NULL::timestamp AS tgl_tt,
				COALESCE(rc.no_bayar, '') AS no_pembayaran,
				rc.tgl_bayar AS tgl_bayar,
				COALESCE(rc.no_jurnal, '') AS no_jurnal_pembayaran,
				(COALESCE(fb.bttt_harga::numeric, 0) + COALESCE(fb.bttt_biayapenerus::numeric, 0)) AS by_kirim,
				0::numeric AS uang_muka,
				COALESCE(rc.total_bayar, 0) AS terbayar_nominal,
				0::numeric AS dikembalikan,
				(COALESCE(fb.bttt_harga::numeric, 0) + COALESCE(fb.bttt_biayapenerus::numeric, 0) + fb.resolved_pck_biaya) AS total_biaya,
				COALESCE(fb.bttt_jmlunit::numeric, 0) AS koli,
				GREATEST(COALESCE(fb.bttt_berat::numeric, 0), COALESCE(fb.bttt_beratvol::numeric, 0)) AS berat,
				COALESCE(fb.bttt_tujuankota, '') AS kota_tujuan,
				COALESCE(fb.bttt_tujuankecamatan, '') AS kecamatan,
				COALESCE(fb.bttt_tujuannama, '') AS penerima,
				lspb.tgl_kembali AS tgl_btt_kembali,
				CASE
					WHEN COALESCE(NULLIF(spb.sp_id, ''), lspb.no_spb, '') = TRIM(COALESCE(fb.bttt_nosuratjalan, '')) THEN ''
					ELSE COALESCE(NULLIF(spb.sp_id, ''), lspb.no_spb, '')
				END AS no_spb,
				CASE
					WHEN lspb.is_kembali = 'Y' THEN NULL
					ELSE GREATEST(EXTRACT(DAY FROM (NOW() - fb.bttt_tanggal))::int, 0)
				END AS umur_btt,
				'' AS btt_dbs,
				fb.resolved_pic AS pic,
				fb.resolved_cab_berwenang AS cabang_berwenang,
				COALESCE(lspb.is_kembali, 'N') AS btt_kembali_yn,
				CASE
					WHEN inv.artih_id IS NOT NULL OR fb.flag_inv_yn = 'Y' OR fb.raw_no_inv NOT IN ('', '-')
					THEN 'Y' ELSE 'N'
				END AS sudah_invoice_yn,
				COALESCE(inv.artih_id, NULLIF(fb.raw_no_inv, ''), '-') AS no_invoice,
				CASE
					WHEN COALESCE(rc.total_bayar, 0) > 0 OR COALESCE(fb.bttt_bayaryn, 'N') = 'Y'
					THEN 'Y' ELSE 'N'
				END AS terbayar_yn,
				LPAD(LEFT(fb.btt_key, 3), 3, '0') AS agen_asal_id,
				fb.resolved_agen_asal AS agen_asal_nama
			FROM filtered_btt fb
			LEFT JOIN inv_bulk inv ON inv.btt_key = fb.btt_key
			LEFT JOIN rc_bulk rc ON rc.btt_key = fb.btt_key
			LEFT JOIN lspb_bulk lspb ON lspb.btt_key = fb.btt_key
			LEFT JOIN spb_bulk spb ON spb.btt_key = fb.btt_key
			WHERE 1=1 %s
			ORDER BY fb.bttt_tanggal ASC, fb.btt_key ASC
			%s
		`, whereSQL, lspbCTE, spbCTE, postWhereSQL, limitSQL)

		allArgs := append(whereArgs, postArgs...)
		var bttItems []KondisiBTTItem
		if err := database.Raw(fullSQL, allArgs...).Scan(&bttItems).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal query kondisi BTT: " + err.Error()})
			return
		}
		allResults = append(allResults, bttItems...)
	}

	if showOJ && hasOrderJemput {
		var ojItems []KondisiBTTItem
		ojQuery := database.Table("public.mkt_t_orderjemput o").
			Select(`
				'ORDER JEMPUT' AS tipe_dokumen,
				TRIM(o.order_id::varchar) AS no_dokumen,
				o.order_date AS tgl_dokumen,
				COALESCE(TRIM(o.order_custid::varchar), '') AS cust_id,
				COALESCE(c.cust_name, '') AS cust_name,
				'' AS layanan,
				'KREDIT' AS metode_bayar,
				'' AS packing_id,
				0::numeric AS by_packing,
				'' AS no_kwitansi,
				NULL::timestamp AS tgl_kwitansi,
				'' AS no_tt,
				NULL::timestamp AS tgl_tt,
				'' AS no_pembayaran,
				NULL::timestamp AS tgl_bayar,
				'' AS no_jurnal_pembayaran,
				COALESCE(o.order_amount::numeric, 0) AS by_kirim,
				0::numeric AS uang_muka,
				0::numeric AS terbayar_nominal,
				0::numeric AS dikembalikan,
				COALESCE(o.order_amount::numeric, 0) AS total_biaya,
				COALESCE(o.order_koli::numeric, 0) AS koli,
				GREATEST(COALESCE(o.order_berat::numeric, 0), COALESCE(o.order_volume::numeric, 0)) AS berat,
				'' AS kota_tujuan,
				'' AS kecamatan,
				'' AS penerima,
				NULL::timestamp AS tgl_btt_kembali,
				'' AS no_spb,
				0 AS umur_btt,
				'' AS btt_dbs,
				COALESCE(c.cust_pic, '') AS pic,
				'' AS cabang_berwenang,
				'N' AS btt_kembali_yn,
				'N' AS sudah_invoice_yn,
				'-' AS no_invoice,
				'N' AS terbayar_yn,
				LPAD(LEFT(TRIM(o.order_id::varchar), 3), 3, '0') AS agen_asal_id,
				COALESCE(a.agen_nama, 'DLI PUSAT') AS agen_asal_nama
			`).
			Joins("LEFT JOIN public.mkt_m_customer c ON TRIM(c.cust_id::varchar) = TRIM(o.order_custid::varchar)").
			Joins("LEFT JOIN public.glb_m_agen a ON LPAD(TRIM(a.agen_id::varchar), 3, '0') = LPAD(LEFT(TRIM(o.order_id::varchar), 3), 3, '0')").
			Where("COALESCE(o.order_activeyn, 'Y') = 'Y'")

		if !bypassTanggal && startDate != "" && endDate != "" {
			ojQuery = ojQuery.Where("o.order_date BETWEEN ? AND ?", startDate+" 00:00:00", endDate+" 23:59:59")
		}
		if cabangAsal != "" && cabangAsal != "ALL" {
			ojQuery = ojQuery.Where("LPAD(LEFT(TRIM(o.order_id::varchar), 3), 3, '0') = LPAD(?, 3, '0')", cabangAsal)
		}
		if customer != "" {
			ojQuery = ojQuery.Where("(c.cust_name ILIKE ? OR o.order_custid::varchar ILIKE ?)", "%"+customer+"%", "%"+customer+"%")
		}
		if pic != "" {
			ojQuery = ojQuery.Where("c.cust_pic ILIKE ?", "%"+pic+"%")
		}
		if sudahInvoice == "Y" {
			ojQuery = ojQuery.Where(`EXISTS (
				SELECT 1 FROM public.art_t_invoiced d
				JOIN public.art_t_invoiceh h ON TRIM(h.artih_id) = TRIM(d.artid_artihid)
				WHERE TRIM(d.artid_bttid::varchar) = TRIM(o.order_id::varchar)
				  AND COALESCE(h.artih_delete, 'N') <> 'Y'
			)`)
		} else if sudahInvoice == "N" {
			ojQuery = ojQuery.Where(`NOT EXISTS (
				SELECT 1 FROM public.art_t_invoiced d
				JOIN public.art_t_invoiceh h ON TRIM(h.artih_id) = TRIM(d.artid_artihid)
				WHERE TRIM(d.artid_bttid::varchar) = TRIM(o.order_id::varchar)
				  AND COALESCE(h.artih_delete, 'N') <> 'Y'
			)`)
		}

		if err := ojQuery.Order("o.order_date ASC, o.order_id ASC").Scan(&ojItems).Error; err == nil {
			allResults = append(allResults, ojItems...)
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"status": "success",
		"data":   allResults,
	})
}
