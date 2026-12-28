package handler

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"dakotagroup/business-insight-be/db"

	"github.com/gin-gonic/gin"
)

// GET /api/operasional/laporan-lspb/customers
// Mengambil daftar Customer aktif seperti di aplikasi ASP lawas
func GetLSPBCustomers(c *gin.Context) {
	ptID, exists := c.Get("pt_id")
	if !exists || fmt.Sprintf("%v", ptID) == "" {
		ptID = c.Query("pt_id")
		if ptID == "" {
			ptID = "C"
		}
	}
	database, ok := db.ResolveDB(fmt.Sprintf("%v", ptID))
	if !ok {
		database = db.DB
	}

	var customers []map[string]interface{}
	err := database.Raw(`
		SELECT TRIM(cust_id) AS cust_id, TRIM(cust_name) AS cust_name
		FROM public.mkt_m_customer
		WHERE cust_aktifyn = 'Y'
		  AND cust_id LIKE '001%'
		  AND cust_name IS NOT NULL
		  AND cust_name <> ''
		ORDER BY cust_name ASC
	`).Scan(&customers).Error

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "success", "data": customers})
}

func GetLSPBReportList(c *gin.Context) {
	ptID, exists := c.Get("pt_id")
	if !exists || fmt.Sprintf("%v", ptID) == "" {
		ptID = c.Query("pt_id")
		if ptID == "" {
			ptID = "C"
		}
	}
	database, ok := db.ResolveDB(fmt.Sprintf("%v", ptID))
	if !ok {
		database = db.DB
	}

	tglAwal := strings.TrimSpace(c.Query("tgla"))
	tglAkhir := strings.TrimSpace(c.Query("tgle"))
	bypassTanggal := strings.EqualFold(strings.TrimSpace(c.Query("bypass_tanggal")), "Y") || strings.EqualFold(strings.TrimSpace(c.Query("bypass_tanggal")), "true")
	customer := strings.TrimSpace(c.Query("customer"))
	nobtt := strings.TrimSpace(c.Query("nobtt"))
	spb := strings.TrimSpace(c.Query("spb"))
	nosj := strings.TrimSpace(c.Query("nosj"))
	tujuan := strings.TrimSpace(c.Query("tujuan"))
	service := strings.TrimSpace(c.Query("service"))
	status := strings.TrimSpace(c.Query("status"))
	kirim := strings.TrimSpace(c.Query("kirim"))
	bayar := strings.TrimSpace(c.Query("bayar"))

	var baseConditions []string
	var args []interface{}

	// Filter tanggal hanya dijalankan jika Bypass Filter Tanggal tidak dicentang
	if !bypassTanggal && tglAwal != "" && tglAkhir != "" {
		baseConditions = append(baseConditions, `
			(
				(e.bttt_tanggal >= ?::timestamp AND e.bttt_tanggal < (?::date + INTERVAL '1 day'))
				OR (
					e.bttt_tanggal IS NULL AND
					CASE 
						WHEN t.tanggal_handover::text LIKE '%/%/%' 
							THEN TO_DATE(SPLIT_PART(t.tanggal_handover::text, ' ', 1), 'MM/DD/YYYY')
						WHEN NULLIF(SPLIT_PART(COALESCE(t.tanggal_handover::text, ''), ' ', 1), '') IS NOT NULL 
							THEN SPLIT_PART(t.tanggal_handover::text, ' ', 1)::date
						ELSE NULL
					END BETWEEN ?::date AND ?::date
				)
			)
		`)
		args = append(args, tglAwal+" 00:00:00", tglAkhir, tglAwal, tglAkhir)
	}

	if customer != "" {
		baseConditions = append(baseConditions, `(m.cust_name ILIKE ? OR e.bttt_asalname ILIKE ?)`)
		args = append(args, "%"+customer+"%", "%"+customer+"%")
	}
	if nobtt != "" {
		baseConditions = append(baseConditions, `t.nomorbtt ILIKE ?`)
		args = append(args, "%"+nobtt+"%")
	}
	if spb != "" {
		baseConditions = append(baseConditions, `t.spb_id ILIKE ?`)
		args = append(args, "%"+spb+"%")
	}
	if nosj != "" {
		baseConditions = append(baseConditions, `t.dn_od_sj ILIKE ?`)
		args = append(args, "%"+nosj+"%")
	}
	if tujuan != "" {
		baseConditions = append(baseConditions, `e.bttt_tujuankota ILIKE ?`)
		args = append(args, "%"+tujuan+"%")
	}
	if service != "" {
		baseConditions = append(baseConditions, `TRIM(COALESCE(e.bttt_servid::text, '')) = ?`)
		args = append(args, service)
	}

	baseWhereSQL := ""
	if len(baseConditions) > 0 {
		baseWhereSQL = " AND " + strings.Join(baseConditions, " AND ")
	}

	queryStr := fmt.Sprintf(`
		WITH filtered_raw AS (
			SELECT 
				TRIM(t.dn_od_sj) AS dn_od_sj,
				TRIM(COALESCE(t.nomorbtt, '')) AS nomorbtt,
				TRIM(COALESCE(t.customerid, '')) AS raw_cust_id,
				COALESCE(NULLIF(TRIM(m.cust_name), ''), NULLIF(TRIM(e.bttt_asalname), ''), '-') AS cust_name,
				COALESCE(NULLIF(TRIM(e.bttt_asalcustid), ''), TRIM(t.customerid), '') AS customer_id,
				COALESCE(
					e.bttt_tanggal::date,
					CASE 
						WHEN t.tanggal_handover::text LIKE '%%/%%/%%' 
							THEN TO_DATE(SPLIT_PART(t.tanggal_handover::text, ' ', 1), 'MM/DD/YYYY')
						WHEN NULLIF(SPLIT_PART(COALESCE(t.tanggal_handover::text, ''), ' ', 1), '') IS NOT NULL 
							THEN SPLIT_PART(t.tanggal_handover::text, ' ', 1)::date
						ELSE NULL
					END
				) AS dt_handover,
				NULLIF(TRIM(t.pickupfrom), '') AS raw_pickup_from,
				NULLIF(TRIM(k_asal.kota_nama), '') AS asal_kota_nama,
				NULLIF(TRIM(a.agen_kota), '') AS agen_kota_nama,
				COALESCE(NULLIF(TRIM(e.bttt_tujuannama), ''), '-') AS bttt_tujuannama,
				COALESCE(NULLIF(TRIM(e.bttt_tujuankota), ''), '-') AS bttt_tujuan_kota,
				COALESCE(NULLIF(TRIM(e.bttt_asalkota), ''), 'BEKASI') AS bttt_asal_kota,
				UPPER(COALESCE(NULLIF(TRIM(s.serv_name), ''), 'DARAT')) AS serv_name,
				COALESCE(NULLIF(regexp_replace(COALESCE(t.harilibur::text, ''), '[^0-9-]', '', 'g'), '')::int, 0) AS hari_libur_manual,
				CASE 
					WHEN NULLIF(TRIM(COALESCE(t.tanggal_diterima::text, '')), '') IS NOT NULL THEN
						CASE 
							WHEN t.tanggal_diterima::text LIKE '%%/%%/%%' 
								THEN TO_DATE(SPLIT_PART(t.tanggal_diterima::text, ' ', 1), 'MM/DD/YYYY')
							ELSE SPLIT_PART(t.tanggal_diterima::text, ' ', 1)::date
						END
					ELSE NULL
				END AS raw_dt_diterima,
				NULLIF(TRIM(t.nama_penerima), '') AS raw_nama_penerima,
				CASE 
					WHEN UPPER(COALESCE(NULLIF(TRIM(t.keterangan), ''), '')) LIKE '%%GAGAL%%' THEN 1
					ELSE 0
				END AS is_gagal,
				CASE 
					WHEN COALESCE(to_jsonb(t)->>'keterangan_edited_yn', 'N') = 'Y' 
						THEN COALESCE(NULLIF(TRIM(t.keterangan), ''), '')
					ELSE ''
				END AS keterangan,
				CASE 
					WHEN NULLIF(SPLIT_PART(COALESCE(t.tanggal_dokumenkembali::text, ''), ' ', 1), '') IS NOT NULL 
					THEN SPLIT_PART(t.tanggal_dokumenkembali::text, ' ', 1)::date
					ELSE NULL
				END AS dt_dokumen_kembali,
				COALESCE(NULLIF(TRIM(t.spb_id), ''), '') AS spb_id,
				COALESCE(SPLIT_PART(COALESCE(t.tanggal_berangkat::text, ''), ' ', 1), '') AS tanggal_berangkat,
				COALESCE(to_jsonb(t)->>'tanggal_kendaraan_tiba', '') AS raw_tgl_kend_tiba,
				COALESCE(to_jsonb(t)->>'tanggal_pi_approve', '') AS artih_tgl_acc,
				COALESCE(to_jsonb(t)->>'inv', 'N') AS inv,
				COALESCE(to_jsonb(t)->>'grn', 'N') AS grn,
				COALESCE(to_jsonb(t)->>'fp', 'N') AS fp,
				COALESCE(to_jsonb(t)->>'dll', 'N') AS dll,
				COALESCE(e.bttt_jmlunit, 1) AS bttt_jmlunit,
				COALESCE(e.bttt_beratvol, 0) AS bttt_beratvol,
				COALESCE(NULLIF(e.bttt_ukuran::text, ''), '0') AS bttt_ukuran,
				COALESCE(e.bttt_berat, 1) AS bttt_berat,
				COALESCE(e.bttt_servid::text, '') AS bttt_servid
			FROM public.opr_t_transportlspb t
			LEFT JOIN public.mkt_t_econote e ON e.bttt_id = t.nomorbtt
			LEFT JOIN public.mkt_m_service s ON s.serv_id::text = COALESCE(e.bttt_servid::text, '')
			LEFT JOIN public.mkt_m_customer m ON m.cust_id = COALESCE(NULLIF(TRIM(e.bttt_asalcustid), ''), TRIM(t.customerid))
			LEFT JOIN public.glb_m_kota k_asal ON TRIM(k_asal.kota_id::text) = COALESCE(NULLIF(TRIM(e.bttt_asalkota), ''), TRIM(m.cust_kotaid))
			LEFT JOIN public.glb_m_agen a ON LPAD(TRIM(a.agen_id::varchar), 3, '0') = LPAD(TRIM(COALESCE(e.bttt_asalagenid, '')), 3, '0')
			WHERE t.dn_od_sj IS NOT NULL AND t.dn_od_sj <> ''
			%s
		),
		distinct_btt AS (
			SELECT DISTINCT nomorbtt FROM filtered_raw WHERE nomorbtt <> ''
		),
		distinct_do AS (
			SELECT DISTINCT UPPER(TRIM(dn_od_sj)) AS do_key FROM filtered_raw WHERE dn_od_sj <> ''
		),
		distinct_cust AS (
			SELECT DISTINCT customer_id FROM filtered_raw WHERE customer_id <> ''
		),
		car_inout_bulk AS (
			SELECT DISTINCT ON (UPPER(TRIM(c.nodo)))
				UPPER(TRIM(c.nodo)) AS do_key,
				COALESCE(NULLIF(TRIM(c.nomobil), ''), '') AS no_mobil,
				COALESCE(c.jammobiltiba, '') AS jammobiltiba
			FROM public.opr_t_transportlspbwithcarinoutanddatetime c
			INNER JOIN distinct_do d ON d.do_key = UPPER(TRIM(c.nodo))
			ORDER BY UPPER(TRIM(c.nodo)), c.updated_at DESC NULLS LAST
		),
		pickup_hist_bulk AS (
			SELECT DISTINCT ON (TRIM(COALESCE(t_hist.customerid, '')))
				TRIM(COALESCE(t_hist.customerid, '')) AS cust_key,
				TRIM(t_hist.pickupfrom) AS pickup_from
			FROM public.opr_t_transportlspb t_hist
			INNER JOIN distinct_cust dc ON dc.customer_id = TRIM(COALESCE(t_hist.customerid, ''))
			WHERE NULLIF(TRIM(t_hist.pickupfrom), '') IS NOT NULL
			  AND UPPER(TRIM(t_hist.pickupfrom)) NOT LIKE 'CGK%%'
			ORDER BY TRIM(COALESCE(t_hist.customerid, '')), t_hist.tanggal_handover DESC NULLS LAST
		),
		inv_bulk AS (
			SELECT
				TRIM(d.artid_bttid::varchar) AS btt_key,
				MAX(
					CASE
						WHEN TRIM(COALESCE(h.artih_nokw, '')) <> '' THEN REPLACE(TRIM(h.artih_nokw), '/OTA/', '/001/')
						ELSE CONCAT(RIGHT(TRIM(h.artih_id), 4), '/DLI/', LPAD(LEFT(TRIM(h.artih_id), 3), 3, '0'), '/', TO_CHAR(h.artih_tanggal, 'MM/YY'))
					END
				) AS artih_nokw
			FROM public.art_t_invoiced d
			INNER JOIN distinct_btt db ON db.nomorbtt = TRIM(d.artid_bttid::varchar)
			INNER JOIN public.art_t_invoiceh h ON TRIM(h.artih_id) = TRIM(d.artid_artihid)
			WHERE COALESCE(h.artih_delete, 'N') <> 'Y'
			GROUP BY TRIM(d.artid_bttid::varchar)
		),
		bbl_bulk AS (
			SELECT DISTINCT ON (TRIM(b.bbl_bttid))
				TRIM(b.bbl_bttid) AS btt_key,
				b.bbl_tanggal::date AS bbl_dt_diterima,
				COALESCE(NULLIF(TRIM(to_jsonb(b)->>'bbl_penerima'), ''), NULLIF(TRIM(to_jsonb(b)->>'bbl_namapenerima'), ''), '') AS bbl_penerima
			FROM public.opr_t_ebbl b
			INNER JOIN distinct_btt db ON db.nomorbtt = TRIM(b.bbl_bttid)
			WHERE UPPER(TRIM(COALESCE(b.bbl_terimayn, ''))) = 'Y'
			  AND COALESCE(TRIM(b.bbl_aktifyn), 'Y') = 'Y'
			ORDER BY TRIM(b.bbl_bttid), b.bbl_tanggal DESC
		),
		tb_bulk AS (
			SELECT DISTINCT ON (TRIM(tb.tb_bttid))
				TRIM(tb.tb_bttid) AS btt_key,
				TO_CHAR(tb.tb_tglkembali, 'YYYY-MM-DD') AS tgl_terima_btt_kembali
			FROM public.mkt_t_eterimabtt tb
			INNER JOIN distinct_btt db ON db.nomorbtt = TRIM(tb.tb_bttid)
			WHERE COALESCE(tb.tb_aktifyn, 'Y') = 'Y'
			ORDER BY TRIM(tb.tb_bttid), tb.tb_tglkembali DESC
		),
		lt_bulk AS (
			SELECT DISTINCT ON (
				l.customer_id,
				REGEXP_REPLACE(UPPER(COALESCE(l.kota_tujuan, '')), '^(KAB\.|KABUPATEN|KOTA)\s+', '')
			)
				l.customer_id,
				REGEXP_REPLACE(UPPER(COALESCE(l.kota_tujuan, '')), '^(KAB\.|KABUPATEN|KOTA)\s+', '') AS kota_norm,
				COALESCE(l.darat, 0)::int AS darat,
				COALESCE(l.laut, 0)::int AS laut,
				COALESCE(l.udara, 0)::int AS udara
			FROM public.opr_t_transportplanningleadtime l
			INNER JOIN distinct_cust dc ON dc.customer_id = l.customer_id
			ORDER BY 
				l.customer_id,
				REGEXP_REPLACE(UPPER(COALESCE(l.kota_tujuan, '')), '^(KAB\.|KABUPATEN|KOTA)\s+', ''),
				CASE WHEN UPPER(COALESCE(l.kota_asal, '')) = 'BEKASI' THEN 0 ELSE 1 END ASC
		),
		base_lspb AS (
			SELECT
				f.*,
				COALESCE(c.no_mobil, '') AS no_mobil,
				COALESCE(NULLIF(f.raw_tgl_kend_tiba, ''), c.jammobiltiba, '') AS tanggal_kendaraan_tiba,
				COALESCE(f.raw_pickup_from, ph.pickup_from, f.asal_kota_nama, f.agen_kota_nama, '') AS pickup_from,
				COALESCE(lt.darat, 0) AS darat,
				COALESCE(lt.laut, 0) AS laut,
				COALESCE(lt.udara, 0) AS udara,
				COALESCE(f.raw_dt_diterima, bbl.bbl_dt_diterima) AS dt_diterima,
				COALESCE(f.raw_nama_penerima, NULLIF(bbl.bbl_penerima, ''), '') AS nama_penerima,
				COALESCE(inv.artih_nokw, '') AS artih_nokw,
				COALESCE(tb.tgl_terima_btt_kembali, '') AS tgl_terima_btt_kembali
			FROM filtered_raw f
			LEFT JOIN car_inout_bulk c ON c.do_key = UPPER(TRIM(f.dn_od_sj))
			LEFT JOIN pickup_hist_bulk ph ON ph.cust_key = f.customer_id
			LEFT JOIN inv_bulk inv ON inv.btt_key = f.nomorbtt
			LEFT JOIN bbl_bulk bbl ON bbl.btt_key = f.nomorbtt
			LEFT JOIN tb_bulk tb ON tb.btt_key = f.nomorbtt
			LEFT JOIN lt_bulk lt 
				ON lt.customer_id = f.customer_id
				AND lt.kota_norm = REGEXP_REPLACE(UPPER(f.bttt_tujuan_kota), '^(KAB\.|KABUPATEN|KOTA)\s+', '')
		),
		calc_lspb AS (
			SELECT
				b.*,
				CASE 
					WHEN b.serv_name = 'LAUT' AND b.laut > 0 THEN b.laut
					WHEN b.serv_name = 'UDARA' AND b.udara > 0 THEN b.udara
					WHEN b.darat > 0 THEN b.darat
					ELSE GREATEST(b.darat, b.laut, b.udara, 1)
				END AS leadtime_aktif
			FROM base_lspb b
		),
		estimasi_lspb AS (
			SELECT
				c.*,
				CASE 
					WHEN c.dt_handover IS NULL THEN NULL
					ELSE COALESCE((
						SELECT gs::date
						FROM generate_series(
							c.dt_handover + 1,
							c.dt_handover + (c.leadtime_aktif * 3) + 15,
							'1 day'::interval
						) gs
						WHERE EXTRACT(ISODOW FROM gs) NOT IN (6, 7)
						  AND NOT EXISTS (
							  SELECT 1 FROM public.opr_m_harilibur hl WHERE hl.tanggal = gs::date
						  )
						ORDER BY gs ASC
						OFFSET (c.leadtime_aktif - 1)
						LIMIT 1
					), c.dt_handover + c.leadtime_aktif)
				END AS dt_estimasi_tiba,
				CASE 
					WHEN c.dt_handover IS NULL THEN NULL
					ELSE COALESCE((
						SELECT gs::date
						FROM generate_series(
							c.dt_handover + 1,
							c.dt_handover + (c.leadtime_aktif * 6) + 20,
							'1 day'::interval
						) gs
						WHERE EXTRACT(ISODOW FROM gs) NOT IN (6, 7)
						  AND NOT EXISTS (
							  SELECT 1 FROM public.opr_m_harilibur hl WHERE hl.tanggal = gs::date
						  )
						ORDER BY gs ASC
						OFFSET (2 * c.leadtime_aktif)
						LIMIT 1
					), c.dt_handover + (2 * c.leadtime_aktif) + 1)
				END AS dt_wajib_kembali
			FROM calc_lspb c
		)
		SELECT
			dn_od_sj,
			cust_name,
			customer_id,
			COALESCE(TO_CHAR(dt_handover, 'YYYY-MM-DD'), '') AS tanggal_handover,
			nomorbtt,
			pickup_from,
			bttt_tujuannama,
			bttt_tujuan_kota,
			serv_name,
			darat,
			laut,
			udara,
			CASE 
				WHEN dt_handover IS NOT NULL AND dt_estimasi_tiba IS NOT NULL 
					THEN GREATEST((dt_estimasi_tiba - dt_handover) - leadtime_aktif, 0)
				ELSE 0
			END AS hari_libur,
			COALESCE(TO_CHAR(dt_diterima, 'YYYY-MM-DD'), '') AS tanggal_diterima,
			COALESCE(TO_CHAR(dt_estimasi_tiba, 'YYYY-MM-DD'), '') AS tanggal_sampai_harusnya,
			CASE 
				WHEN dt_diterima IS NOT NULL AND dt_handover IS NOT NULL THEN (dt_diterima - dt_handover)
				ELSE NULL
			END AS realisasi_hari,
			CASE 
				WHEN is_gagal = 0 AND dt_diterima IS NOT NULL AND dt_estimasi_tiba IS NOT NULL 
				     AND dt_diterima <= dt_estimasi_tiba THEN 1
				ELSE 0
			END AS on_time,
			CASE 
				WHEN is_gagal = 0 AND dt_diterima IS NOT NULL AND dt_estimasi_tiba IS NOT NULL 
				     AND dt_diterima > dt_estimasi_tiba THEN 1
				ELSE 0
			END AS miss_lead_time,
			is_gagal AS gagal,
			CASE 
				WHEN is_gagal = 0 AND dt_diterima IS NULL THEN 1
				ELSE 0
			END AS dalam_pengiriman,
			nama_penerima,
			keterangan,
			COALESCE(TO_CHAR(dt_wajib_kembali, 'YYYY-MM-DD'), '') AS tgl_dokumen_wajib_kembali,
			COALESCE(TO_CHAR(dt_dokumen_kembali, 'YYYY-MM-DD'), '') AS tb_tglkembali,
			CASE 
				WHEN dt_diterima IS NOT NULL AND dt_dokumen_kembali IS NOT NULL AND dt_dokumen_kembali > dt_diterima THEN (
					SELECT COUNT(*)::int
					FROM generate_series(dt_diterima + 1, dt_dokumen_kembali, '1 day'::interval) gs
					WHERE EXTRACT(ISODOW FROM gs) IN (6, 7)
					   OR EXISTS (SELECT 1 FROM public.opr_m_harilibur hl WHERE hl.tanggal = gs::date)
				)
				ELSE 0
			END AS hari_libur_do,
			spb_id,
			artih_nokw,
			no_mobil,
			tanggal_berangkat,
			tanggal_kendaraan_tiba,
			artih_tgl_acc,
			inv,
			grn,
			fp,
			dll,
			bttt_jmlunit,
			bttt_beratvol,
			bttt_ukuran,
			bttt_berat,
			tgl_terima_btt_kembali
		FROM estimasi_lspb
		WHERE 1=1
	`, baseWhereSQL)

	var postConditions []string
	switch status {
	case "DELIVERED":
		postConditions = append(postConditions, `dt_diterima IS NOT NULL`)
	case "SHIPPED":
		postConditions = append(postConditions, `dt_diterima IS NULL`)
	}

	switch kirim {
	case "Y":
		postConditions = append(postConditions, `dt_dokumen_kembali IS NOT NULL`)
	case "N":
		postConditions = append(postConditions, `dt_dokumen_kembali IS NULL`)
	}

	switch bayar {
	case "Y":
		postConditions = append(postConditions, `TRIM(COALESCE(spb_id, '')) <> ''`)
	case "N":
		postConditions = append(postConditions, `TRIM(COALESCE(spb_id, '')) = ''`)
	}

	if len(postConditions) > 0 {
		queryStr += " AND " + strings.Join(postConditions, " AND ")
	}

	queryStr += ` ORDER BY dt_handover DESC NULLS LAST, dn_od_sj ASC `
	if bypassTanggal {
		queryStr += ` LIMIT 500 `
	}

	var results []map[string]interface{}
	if err := database.Raw(queryStr, args...).Scan(&results).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"status":  "error",
			"message": "Gagal memuat laporan lspb: " + err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status": "success",
		"data":   results,
		"count":  len(results),
	})
}

func SaveLSPB(c *gin.Context) {
	ptID, exists := c.Get("pt_id")
	if !exists || fmt.Sprintf("%v", ptID) == "" {
		ptID = c.Query("pt_id")
		if ptID == "" {
			ptID = "C"
		}
	}
	database, ok := db.ResolveDB(fmt.Sprintf("%v", ptID))
	if !ok {
		database = db.DB
	}

	userID, _ := c.Get("username")
	if userID == nil || fmt.Sprintf("%v", userID) == "" {
		userID = "SYSTEM"
	}

	var payload map[string]interface{}
	if err := c.ShouldBindJSON(&payload); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Payload tidak valid: " + err.Error()})
		return
	}

	getStr := func(key string) string {
		if v, ok := payload[key]; ok && v != nil {
			s := strings.TrimSpace(fmt.Sprintf("%v", v))
			if s != "<nil>" {
				return s
			}
		}
		return ""
	}

	getBoolYN := func(key string) string {
		if v, ok := payload[key]; ok && v != nil {
			if b, isBool := v.(bool); isBool {
				if b {
					return "Y"
				}
				return "N"
			}
			s := strings.ToUpper(strings.TrimSpace(fmt.Sprintf("%v", v)))
			if s == "Y" || s == "TRUE" || s == "1" {
				return "Y"
			}
		}
		return "N"
	}

	parseDateOrNil := func(val string) interface{} {
		val = strings.TrimSpace(val)
		if val == "" {
			return nil
		}
		for _, layout := range []string{"2006-01-02", "01/02/2006", "02/01/2006", "2006-01-02 15:04:05"} {
			if t, err := time.Parse(layout, val); err == nil {
				return t.Format("2006-01-02")
			}
		}
		return val
	}

	isEdit := false
	if v, ok := payload["is_edit"].(bool); ok {
		isEdit = v
	}

	originalNoDO := getStr("original_nodo")
	originalNoBTT := getStr("original_nobtt")
	noDO := getStr("nodo")
	if originalNoDO == "" {
		originalNoDO = noDO
	}
	noBTT := getStr("noskb")
	if noBTT == "" {
		noBTT = getStr("nomorbtt")
	}
	if originalNoBTT == "" {
		originalNoBTT = noBTT
	}

	if noDO == "" {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "DN / OD / SJ Number wajib diisi"})
		return
	}

	// 🔒 PENJAGAAN ANTI-DOUBLE: DN / OD / SJ tidak boleh sama
	var dupCount int64
	if !isEdit {
		database.Table("public.opr_t_transportlspb").
			Where("UPPER(TRIM(dn_od_sj)) = UPPER(TRIM(?))", noDO).
			Count(&dupCount)
	} else if !strings.EqualFold(strings.TrimSpace(noDO), strings.TrimSpace(originalNoDO)) {
		database.Table("public.opr_t_transportlspb").
			Where("UPPER(TRIM(dn_od_sj)) = UPPER(TRIM(?)) AND UPPER(TRIM(dn_od_sj)) <> UPPER(TRIM(?))", noDO, originalNoDO).
			Count(&dupCount)
	}
	if dupCount > 0 {
		c.JSON(http.StatusConflict, gin.H{
			"status":  "error",
			"message": fmt.Sprintf("Nomor DN / OD / SJ %s sudah terdaftar! Tidak boleh double.", noDO),
		})
		return
	}

	pickupFrom := strings.ToUpper(getStr("pickup_from"))
	keterangan := strings.ToUpper(getStr("keterangan"))
	namaPenerima := strings.ToUpper(getStr("nama_penerima"))

	custName := getStr("cust_name")
	custID := getStr("customer_id")

	// Jika BTT sudah ada di mkt_t_econote, pakai pemilik asli BTT agar tidak bentrok dengan trigger
	if noBTT != "" {
		var bttCustID string
		database.Raw(`
			SELECT TRIM(COALESCE(bttt_asalcustid, ''))
			FROM public.mkt_t_econote
			WHERE TRIM(bttt_id) = TRIM(?)
			LIMIT 1
		`, noBTT).Scan(&bttCustID)
		if bttCustID != "" {
			custID = bttCustID
		}
	}

	if custID == "" && custName != "" {
		database.Raw(`SELECT TRIM(cust_id) FROM public.mkt_m_customer WHERE UPPER(TRIM(cust_name)) = UPPER(TRIM(?)) LIMIT 1`, custName).Scan(&custID)
	}

	tglHandover := parseDateOrNil(getStr("tanggal_handover"))
	tglBerangkat := parseDateOrNil(getStr("tanggal_berangkat"))
	tglKendTiba := parseDateOrNil(getStr("tanggal_kendaraan_tiba"))
	tglPIApprove := parseDateOrNil(getStr("tanggal_pi_disetujui"))
	tglDiterima := parseDateOrNil(getStr("tanggal_diterima"))

	// Validasi dua arah Receive Info
	if tglDiterima != nil && namaPenerima == "" {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Nama penerima harus terisi"})
		return
	}
	if namaPenerima != "" && tglDiterima == nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Tanggal diterima harus terisi"})
		return
	}

	invYN := getBoolYN("inv")
	grnYN := getBoolYN("grn")
	fpYN := getBoolYN("faktur_pajak")
	dllYN := getBoolYN("dokumen_lain")

	hariLibur := 0
	if hl, ok := payload["hari_libur"].(float64); ok {
		hariLibur = int(hl)
	}

	keteranganEditedYN := "N"
	if keterangan != "" {
		keteranganEditedYN = "Y"
	}

	updates := map[string]interface{}{
		"dn_od_sj":               noDO,
		"nomorbtt":               noBTT,
		"pickupfrom":             pickupFrom,
		"keterangan":             keterangan,
		"keterangan_edited_yn":   keteranganEditedYN,
		"tanggal_handover":       tglHandover,
		"tanggal_berangkat":      tglBerangkat,
		"tanggal_kendaraan_tiba": tglKendTiba,
		"tanggal_pi_approve":     tglPIApprove,
		"tanggal_diterima":       tglDiterima,
		"nama_penerima":          namaPenerima,
		"harilibur":              fmt.Sprintf("%d", hariLibur),
		"inv":                    invYN,
		"grn":                    grnYN,
		"fp":                     fpYN,
		"dll":                    dllYN,
	}

	if custID != "" {
		updates["customerid"] = custID
	}

	tx := database.Begin()

	if isEdit {
		res := tx.Table("public.opr_t_transportlspb").
			Where("UPPER(TRIM(dn_od_sj)) = UPPER(TRIM(?)) AND UPPER(TRIM(COALESCE(nomorbtt, ''))) = UPPER(TRIM(?))", originalNoDO, originalNoBTT).
			Updates(updates)

		if res.Error != nil {
			tx.Rollback()
			c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal update LSPB: " + res.Error.Error()})
			return
		}
		if res.RowsAffected == 0 {
			res = tx.Table("public.opr_t_transportlspb").
				Where("UPPER(TRIM(dn_od_sj)) = UPPER(TRIM(?))", originalNoDO).
				Updates(updates)
			if res.Error != nil {
				tx.Rollback()
				c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal update LSPB: " + res.Error.Error()})
				return
			}
		}

		targetBTT := noBTT
		if targetBTT == "" {
			targetBTT = originalNoBTT
		}

		totalDOUpdated := res.RowsAffected
		if targetBTT != "" {
			bulkUpdatesByBTT := make(map[string]interface{})
			for k, v := range updates {
				if k != "dn_od_sj" {
					bulkUpdatesByBTT[k] = v
				}
			}

			resBulk := tx.Table("public.opr_t_transportlspb").
				Where("UPPER(TRIM(COALESCE(nomorbtt, ''))) = UPPER(TRIM(?)) AND UPPER(TRIM(dn_od_sj)) <> UPPER(TRIM(?))", targetBTT, noDO).
				Updates(bulkUpdatesByBTT)

			if resBulk.Error == nil {
				totalDOUpdated += resBulk.RowsAffected
			}

			tx.Exec(`
				UPDATE public.opr_t_transportlspbwithcarinoutanddatetime
				SET noskb = ?, updated_at = NOW()
				WHERE TRIM(nodo) IN (
					SELECT DISTINCT TRIM(dn_od_sj)
					FROM public.opr_t_transportlspb
					WHERE TRIM(COALESCE(nomorbtt, '')) = ?
				)
			`, targetBTT, targetBTT)
		}

		tx.Exec(`
			UPDATE public.opr_t_transportlspbwithcarinoutanddatetime
			SET nodo = ?, noskb = ?, updated_at = NOW()
			WHERE TRIM(nodo) = ?
		`, noDO, targetBTT, originalNoDO)

		if err := tx.Commit().Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal commit update LSPB: " + err.Error()})
			return
		}

		c.JSON(http.StatusOK, gin.H{
			"status":  "success",
			"message": fmt.Sprintf("Data LSPB berhasil diperbarui untuk %d DO pada BTT %s oleh %v!", totalDOUpdated, targetBTT, userID),
		})
		return
	}

	if err := tx.Table("public.opr_t_transportlspb").Create(&updates).Error; err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal menyimpan LSPB baru: " + err.Error()})
		return
	}

	if err := tx.Commit().Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal commit LSPB baru: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": fmt.Sprintf("Data LSPB baru %s berhasil disimpan!", noDO),
	})
}

// DELETE lspb KENDARAAN
func DeleteLSPB(c *gin.Context) {
	ptID, exists := c.Get("pt_id")
	if !exists || fmt.Sprintf("%v", ptID) == "" {
		ptID = c.Query("pt_id")
		if ptID == "" {
			ptID = "C"
		}
	}
	database, ok := db.ResolveDB(fmt.Sprintf("%v", ptID))
	if !ok {
		database = db.DB
	}

	nodo := strings.TrimSpace(c.Param("nodo"))
	if nodo == "" {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "No DO wajib disertakan"})
		return
	}

	database.Exec(`DELETE FROM public.opr_t_transportlspb WHERE TRIM(dn_od_sj) = ?`, nodo)
	database.Exec(`DELETE FROM public.opr_t_transportlspbwithcarinoutanddatetime WHERE TRIM(nodo) = ?`, nodo)

	c.JSON(http.StatusOK, gin.H{"status": "success", "message": "Data lspb berhasil dihapus"})
}

// GET /api/operasional/laporan-lspb/penerima-history?q=
func GetLSPBPenerimaHistory(c *gin.Context) {
	ptID, exists := c.Get("pt_id")
	if !exists || fmt.Sprintf("%v", ptID) == "" {
		ptID = c.Query("pt_id")
		if ptID == "" {
			ptID = "C"
		}
	}
	database, ok := db.ResolveDB(fmt.Sprintf("%v", ptID))
	if !ok {
		database = db.DB
	}

	q := strings.TrimSpace(c.Query("q"))

	type PenerimaItem struct {
		NamaPenerima string `json:"nama_penerima" gorm:"column:nama_penerima"`
		TotalDipakai int    `json:"total_dipakai" gorm:"column:total_dipakai"`
	}

	var list []PenerimaItem
	sqlQuery := database.Table("public.opr_t_transportlspb").
		Select("UPPER(TRIM(nama_penerima)) AS nama_penerima, COUNT(*) AS total_dipakai").
		Where("nama_penerima IS NOT NULL AND TRIM(nama_penerima) <> '' AND TRIM(nama_penerima) <> '-'")

	if q != "" {
		sqlQuery = sqlQuery.Where("UPPER(TRIM(nama_penerima)) ILIKE ?", "%"+strings.ToUpper(q)+"%")
	}

	err := sqlQuery.
		Group("UPPER(TRIM(nama_penerima))").
		Order("COUNT(*) DESC, UPPER(TRIM(nama_penerima)) ASC").
		Limit(30).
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
