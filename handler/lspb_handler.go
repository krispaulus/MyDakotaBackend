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
		SELECT DISTINCT TRIM(cust_id) AS cust_id, TRIM(cust_name) AS cust_name
		FROM public.mkt_m_customer
		WHERE UPPER(COALESCE(cust_aktifyn, 'Y')) = 'Y'
		  AND TRIM(cust_id) LIKE '001%'
		  AND TRIM(COALESCE(cust_name, '')) <> ''
		ORDER BY TRIM(cust_name) ASC
	`).Scan(&customers).Error

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "success", "data": customers})
}

// GET API: Laporan lspb / Informasi LSPB (Mendukung 37 Kolom Penuh + Flag INV/DO)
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

	database.Exec(`
		CREATE TABLE IF NOT EXISTS public.opr_m_harilibur (
			id SERIAL PRIMARY KEY,
			tanggal DATE UNIQUE NOT NULL,
			keterangan VARCHAR(150) NOT NULL,
			created_by VARCHAR(50),
			created_at TIMESTAMP DEFAULT NOW()
		);
		CREATE INDEX IF NOT EXISTS idx_harilibur_tanggal ON public.opr_m_harilibur (tanggal);
	`)

	tglAwal := strings.TrimSpace(c.Query("tgla"))
	tglAkhir := strings.TrimSpace(c.Query("tgle"))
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

	// 1. Filter utama sedini mungkin di tabel fisik (t) & econote (e)
	if tglAwal != "" && tglAkhir != "" {
		baseConditions = append(baseConditions, `
			COALESCE(
				e.bttt_tanggal::date,
				CASE 
					WHEN t.tanggal_handover::text LIKE '%/%/%' 
						THEN TO_DATE(SPLIT_PART(t.tanggal_handover::text, ' ', 1), 'MM/DD/YYYY')
					WHEN NULLIF(SPLIT_PART(COALESCE(t.tanggal_handover::text, ''), ' ', 1), '') IS NOT NULL 
						THEN SPLIT_PART(t.tanggal_handover::text, ' ', 1)::date
					ELSE NULL
				END
			) BETWEEN ?::date AND ?::date
		`)
		args = append(args, tglAwal, tglAkhir)
	}
	// Pindahkan filter customer ke sini agar data customer lain tidak ikut di-join & dihitung!
	// if customer != "" {
	// 	baseConditions = append(baseConditions, `(e.bttt_asalname ILIKE ? OR m.cust_name ILIKE ?)`)
	// 	args = append(args, "%"+customer+"%", "%"+customer+"%")
	// }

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
		baseConditions = append(baseConditions, `(e.bttt_tujuankota ILIKE ? OR v."BTTT_TujuanKota" ILIKE ?)`)
		args = append(args, "%"+tujuan+"%", "%"+tujuan+"%")
	}
	if service != "" {
		baseConditions = append(baseConditions, `TRIM(COALESCE(e.bttt_servid::text, v."bttt_servid"::text, '')) = ?`)
		args = append(args, service)
	}

	baseWhereSQL := ""
	if len(baseConditions) > 0 {
		baseWhereSQL = " AND " + strings.Join(baseConditions, " AND ")
	}

	queryStr := fmt.Sprintf(`
		WITH base_lspb AS (
			SELECT 
				TRIM(t.dn_od_sj) AS dn_od_sj,
				COALESCE(NULLIF(TRIM(m.cust_name), ''), NULLIF(TRIM(e.bttt_asalname), ''), v."Cust_Name", '-') AS cust_name,
				COALESCE(NULLIF(TRIM(e.bttt_asalcustid), ''), TRIM(t.customerid), '') AS customer_id,
				COALESCE(
					e.bttt_tanggal::date,
					CASE 
						WHEN COALESCE(t.tanggal_handover::text, v."Tanggal_HandOver"::text) LIKE '%%/%%/%%' 
							THEN TO_DATE(SPLIT_PART(COALESCE(t.tanggal_handover::text, v."Tanggal_HandOver"::text), ' ', 1), 'MM/DD/YYYY')
						WHEN NULLIF(SPLIT_PART(COALESCE(t.tanggal_handover::text, v."Tanggal_HandOver"::text, ''), ' ', 1), '') IS NOT NULL 
							THEN SPLIT_PART(COALESCE(t.tanggal_handover::text, v."Tanggal_HandOver"::text), ' ', 1)::date
						ELSE NULL
					END
				) AS dt_handover,
				COALESCE(NULLIF(TRIM(t.nomorbtt), ''), TRIM(v."nomorbtt"), '') AS nomorbtt,
				COALESCE(NULLIF(TRIM(t.pickupfrom), ''), NULLIF(TRIM(v."PickupFrom"), ''), '') AS pickup_from,
				COALESCE(NULLIF(TRIM(e.bttt_tujuannama), ''), '-') AS bttt_tujuannama,
				COALESCE(NULLIF(TRIM(e.bttt_tujuankota), ''), NULLIF(TRIM(v."BTTT_TujuanKota"), ''), '-') AS bttt_tujuan_kota,
				UPPER(COALESCE(NULLIF(TRIM(s.serv_name), ''), NULLIF(TRIM(v."Serv_Name"), ''), 'DARAT')) AS serv_name,
				
				COALESCE(NULLIF(lt.darat, 0), v."Darat", 0)::int AS darat,
				COALESCE(NULLIF(lt.laut, 0), v."Laut", 0)::int AS laut,
				COALESCE(NULLIF(lt.udara, 0), v."Udara", 0)::int AS udara,
				COALESCE(NULLIF(regexp_replace(COALESCE(t.harilibur::text, ''), '[^0-9-]', '', 'g'), '')::int, 0) AS hari_libur_manual,

				COALESCE(
					CASE 
						WHEN NULLIF(TRIM(COALESCE(t.tanggal_diterima::text, v."Tanggal_Diterima"::text, '')), '') IS NOT NULL THEN
							CASE 
								WHEN COALESCE(t.tanggal_diterima::text, v."Tanggal_Diterima"::text) LIKE '%%/%%/%%' 
									THEN TO_DATE(SPLIT_PART(COALESCE(t.tanggal_diterima::text, v."Tanggal_Diterima"::text), ' ', 1), 'MM/DD/YYYY')
								ELSE SPLIT_PART(COALESCE(t.tanggal_diterima::text, v."Tanggal_Diterima"::text), ' ', 1)::date
							END
						ELSE NULL
					END,
					bbl.bbl_dt_diterima
				) AS dt_diterima,
				COALESCE(
					NULLIF(TRIM(t.nama_penerima), ''),
					NULLIF(TRIM(v."Nama_Penerima"), ''),
					NULLIF(TRIM(bbl.bbl_penerima), ''),
					''
				) AS nama_penerima,

				CASE 
					WHEN UPPER(COALESCE(NULLIF(TRIM(t.keterangan), ''), v."Keterangan", '')) LIKE '%%GAGAL%%' THEN 1
					ELSE 0
				END AS is_gagal,

				CASE 
					WHEN COALESCE(to_jsonb(t)->>'keterangan_edited_yn', 'N') = 'Y' 
						THEN COALESCE(NULLIF(TRIM(t.keterangan), ''), '')
					ELSE ''
				END AS keterangan,

				CASE 
					WHEN NULLIF(SPLIT_PART(COALESCE(t.tanggal_dokumenkembali::text, v."TB_TglKembali"::text, ''), ' ', 1), '') IS NOT NULL 
					THEN SPLIT_PART(COALESCE(t.tanggal_dokumenkembali::text, v."TB_TglKembali"::text), ' ', 1)::date
					ELSE NULL
				END AS dt_dokumen_kembali,
				COALESCE(NULLIF(TRIM(t.spb_id), ''), v.spb_id, '') AS spb_id,
				COALESCE(NULLIF(inv.artih_nokw, ''), NULLIF(TRIM(v.artih_nokw), ''), '') AS artih_nokw,
				COALESCE(NULLIF(TRIM(c.nomobil), ''), '') AS no_mobil,

				COALESCE(SPLIT_PART(COALESCE(t.tanggal_berangkat::text, v."Tanggal_berangkat"::text, ''), ' ', 1), '') AS tanggal_berangkat,
				COALESCE(to_jsonb(t)->>'tanggal_kendaraan_tiba', c.jammobiltiba, '') AS tanggal_kendaraan_tiba,
				COALESCE(to_jsonb(t)->>'tanggal_pi_approve', v.artih_tglacc, '') AS artih_tgl_acc,
				COALESCE(to_jsonb(t)->>'inv', 'N') AS inv,
				COALESCE(to_jsonb(t)->>'grn', 'N') AS grn,
				COALESCE(to_jsonb(t)->>'fp', 'N') AS fp,
				COALESCE(to_jsonb(t)->>'dll', 'N') AS dll,

				COALESCE(e.bttt_jmlunit, v."BTTT_JmlUnit", 1) AS bttt_jmlunit,
				COALESCE(e.bttt_beratvol, v."BTTT_BeratVol", 0) AS bttt_beratvol,
				COALESCE(NULLIF(e.bttt_ukuran::text, ''), v."BTTT_Ukuran", '0') AS bttt_ukuran,
				COALESCE(e.bttt_berat, v."BTTT_Berat", 1) AS bttt_berat,
				COALESCE(e.bttt_servid::text, v."bttt_servid"::text, '') AS bttt_servid,
				COALESCE(TO_CHAR(tb.tb_tglkembali, 'YYYY-MM-DD'), '') AS tgl_terima_btt_kembali

			FROM public.opr_t_transportlspb t
			LEFT JOIN public.mkt_t_econote e 
				ON e.bttt_id = t.nomorbtt
			LEFT JOIN vw_transport_lspb v
				ON v."DN_OD_SJ" = t.dn_od_sj
			LEFT JOIN (
				SELECT
					TRIM(d.artid_bttid::varchar) AS btt_key,
					MAX(
						CASE
							WHEN TRIM(COALESCE(h.artih_nokw, '')) <> '' THEN REPLACE(TRIM(h.artih_nokw), '/OTA/', '/001/')
							ELSE CONCAT(RIGHT(TRIM(h.artih_id), 4), '/DLI/', LPAD(LEFT(TRIM(h.artih_id), 3), 3, '0'), '/', TO_CHAR(h.artih_tanggal, 'MM/YY'))
						END
					) AS artih_nokw
				FROM public.art_t_invoiced d
				INNER JOIN public.art_t_invoiceh h ON TRIM(h.artih_id) = TRIM(d.artid_artihid)
				WHERE COALESCE(h.artih_delete, 'N') <> 'Y'
				GROUP BY TRIM(d.artid_bttid::varchar)
			) inv ON inv.btt_key = TRIM(t.nomorbtt::varchar)
			LEFT JOIN public.mkt_m_service s
				ON s.serv_id::text = COALESCE(e.bttt_servid::text, v."bttt_servid"::text, '')
			LEFT JOIN public.mkt_m_customer m 
				ON m.cust_id = COALESCE(NULLIF(TRIM(e.bttt_asalcustid), ''), TRIM(t.customerid))
			LEFT JOIN LATERAL (
				SELECT 
					b.bbl_tanggal::date AS bbl_dt_diterima,
					COALESCE(NULLIF(TRIM(to_jsonb(b)->>'bbl_penerima'), ''), NULLIF(TRIM(to_jsonb(b)->>'bbl_namapenerima'), ''), '') AS bbl_penerima
				FROM public.opr_t_ebbl b
				WHERE TRIM(b.bbl_bttid) = TRIM(t.nomorbtt)
				  AND UPPER(TRIM(COALESCE(b.bbl_terimayn, ''))) = 'Y'
				  AND COALESCE(TRIM(b.bbl_aktifyn), 'Y') = 'Y'
				ORDER BY b.bbl_tanggal DESC
				LIMIT 1
			) bbl ON TRUE
			LEFT JOIN LATERAL (
				SELECT l.darat, l.laut, l.udara
				FROM public.opr_t_transportplanningleadtime l
				WHERE l.customer_id = COALESCE(NULLIF(TRIM(e.bttt_asalcustid), ''), TRIM(t.customerid), '')
				  AND (
					  UPPER(l.kota_tujuan) = UPPER(COALESCE(NULLIF(TRIM(e.bttt_tujuankota), ''), NULLIF(TRIM(v."BTTT_TujuanKota"), ''), ''))
					  OR UPPER(l.kabupaten) = UPPER(COALESCE(NULLIF(TRIM(e.bttt_tujuankota), ''), NULLIF(TRIM(v."BTTT_TujuanKota"), ''), ''))
					  OR REGEXP_REPLACE(UPPER(l.kota_tujuan), '^(KAB\.|KABUPATEN|KOTA)\s+', '') = REGEXP_REPLACE(UPPER(COALESCE(NULLIF(TRIM(e.bttt_tujuankota), ''), NULLIF(TRIM(v."BTTT_TujuanKota"), ''), '')), '^(KAB\.|KABUPATEN|KOTA)\s+', '')
				  )
				ORDER BY 
					CASE WHEN UPPER(l.kota_asal) = UPPER(COALESCE(NULLIF(TRIM(e.bttt_asalkota), ''), 'BEKASI')) THEN 0 ELSE 1 END ASC
				LIMIT 1
			) lt ON TRUE
			LEFT JOIN public.opr_t_transportlspbwithcarinoutanddatetime c 
				ON c.nodo = t.dn_od_sj
			LEFT JOIN LATERAL (
				SELECT tb.tb_tglkembali
				FROM public.mkt_t_eterimabtt tb
				WHERE TRIM(tb.tb_bttid) = TRIM(t.nomorbtt)
				AND COALESCE(tb.tb_aktifyn, 'Y') = 'Y'
				ORDER BY tb.tb_tglkembali DESC
				LIMIT 1
			) tb ON TRUE
			WHERE t.dn_od_sj IS NOT NULL AND t.dn_od_sj <> ''
			%s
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

// SAVE / UPDATE LSPB (Menyesuaikan logika p-opr_t_lspb_e.asp pada web lawas)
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

	// Pastikan tabel hari libur otomatis dibuat jika belum ada di DB production/cabang
	database.Exec(`
		CREATE TABLE IF NOT EXISTS public.opr_m_harilibur (
			id SERIAL PRIMARY KEY,
			tanggal DATE UNIQUE NOT NULL,
			keterangan VARCHAR(150) NOT NULL,
			created_by VARCHAR(50),
			created_at TIMESTAMP DEFAULT NOW()
		);
		CREATE INDEX IF NOT EXISTS idx_harilibur_tanggal ON public.opr_m_harilibur (tanggal);
	`)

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

	custName := getStr("cust_name")
	custID := getStr("customer_id")
	if custID == "" && custName != "" {
		database.Raw(`SELECT TRIM(cust_id) FROM public.mkt_m_customer WHERE UPPER(TRIM(cust_name)) = UPPER(TRIM(?)) LIMIT 1`, custName).Scan(&custID)
	}

	pickupFrom := strings.ToUpper(getStr("pickup_from"))
	keterangan := strings.ToUpper(getStr("keterangan"))
	namaPenerima := strings.ToUpper(getStr("nama_penerima"))

	if namaPenerima == "" {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Nama penerima harus terisi"})
		return
	}

	tglHandover := parseDateOrNil(getStr("tanggal_handover"))
	tglBerangkat := parseDateOrNil(getStr("tanggal_berangkat"))
	tglKendTiba := parseDateOrNil(getStr("tanggal_kendaraan_tiba"))
	tglPIApprove := parseDateOrNil(getStr("tanggal_pi_disetujui"))
	tglDiterima := parseDateOrNil(getStr("tanggal_diterima"))

	invYN := getBoolYN("inv")
	grnYN := getBoolYN("grn")
	fpYN := getBoolYN("faktur_pajak")
	dllYN := getBoolYN("dokumen_lain")

	hariLibur := 0
	if hl, ok := payload["hari_libur"].(float64); ok {
		hariLibur = int(hl)
	}

	// Pastikan kolom pendukung di opr_t_transportlspb tersedia
	database.Exec(`ALTER TABLE public.opr_t_transportlspb ADD COLUMN IF NOT EXISTS tanggal_kendaraan_tiba DATE`)
	database.Exec(`ALTER TABLE public.opr_t_transportlspb ADD COLUMN IF NOT EXISTS tanggal_pi_approve DATE`)
	database.Exec(`ALTER TABLE public.opr_t_transportlspb ADD COLUMN IF NOT EXISTS inv VARCHAR(5) DEFAULT 'N'`)
	database.Exec(`ALTER TABLE public.opr_t_transportlspb ADD COLUMN IF NOT EXISTS grn VARCHAR(5) DEFAULT 'N'`)
	database.Exec(`ALTER TABLE public.opr_t_transportlspb ADD COLUMN IF NOT EXISTS fp VARCHAR(5) DEFAULT 'N'`)
	database.Exec(`ALTER TABLE public.opr_t_transportlspb ADD COLUMN IF NOT EXISTS dll VARCHAR(5) DEFAULT 'N'`)
	database.Exec(`ALTER TABLE public.opr_t_transportlspb ADD COLUMN IF NOT EXISTS keterangan_edited_yn VARCHAR(5) DEFAULT 'N'`)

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

	if isEdit {
		// 1. Update spesifik baris DO yang sedang dibuka (termasuk jika DN/OD/SJ-nya diubah)
		res := database.Table("public.opr_t_transportlspb").
			Where("UPPER(TRIM(dn_od_sj)) = UPPER(TRIM(?)) AND UPPER(TRIM(COALESCE(nomorbtt, ''))) = UPPER(TRIM(?))", originalNoDO, originalNoBTT).
			Updates(updates)

		if res.Error != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal update LSPB: " + res.Error.Error()})
			return
		}
		if res.RowsAffected == 0 {
			database.Table("public.opr_t_transportlspb").
				Where("UPPER(TRIM(dn_od_sj)) = UPPER(TRIM(?))", originalNoDO).
				Updates(updates)
		}

		// 2. Update semua DO lain yang memiliki Nomor BTT sama (case-insensitive)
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

			resBulk := database.Table("public.opr_t_transportlspb").
				Where("UPPER(TRIM(COALESCE(nomorbtt, ''))) = UPPER(TRIM(?)) AND UPPER(TRIM(dn_od_sj)) <> UPPER(TRIM(?))", targetBTT, noDO).
				Updates(bulkUpdatesByBTT)

			if resBulk.Error == nil {
				totalDOUpdated += resBulk.RowsAffected
			}

			// Sinkronkan juga ke opr_t_transportlspbwithcarinoutanddatetime untuk semua DO di BTT tersebut
			database.Exec(`
				UPDATE public.opr_t_transportlspbwithcarinoutanddatetime
				SET noskb = ?, updated_at = NOW()
				WHERE TRIM(nodo) IN (
					SELECT DISTINCT TRIM(dn_od_sj)
					FROM public.opr_t_transportlspb
					WHERE TRIM(COALESCE(nomorbtt, '')) = ?
				)
			`, targetBTT, targetBTT)
		}

		// Pastikan jika nomor DO utama berubah, tabel carinout ikut ter-update
		database.Exec(`
			UPDATE public.opr_t_transportlspbwithcarinoutanddatetime
			SET nodo = ?, noskb = ?, updated_at = NOW()
			WHERE TRIM(nodo) = ?
		`, noDO, targetBTT, originalNoDO)

		c.JSON(http.StatusOK, gin.H{
			"status":  "success",
			"message": fmt.Sprintf("Data LSPB berhasil diperbarui untuk %d DO pada BTT %s oleh %v!", totalDOUpdated, targetBTT, userID),
		})
		return
	}

	// Mode Tambah Baru
	if err := database.Table("public.opr_t_transportlspb").Create(&updates).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal menyimpan LSPB baru: " + err.Error()})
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
