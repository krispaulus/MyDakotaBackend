package handler

import (
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"dakotagroup/business-insight-be/db"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

var lspbV2TableInitOnce sync.Once

func ensureLSPBV2TablesOnce(database *gorm.DB) {
	lspbV2TableInitOnce.Do(func() {
		database.Exec(`
			CREATE TABLE IF NOT EXISTS public.opr_m_harilibur (
				id SERIAL PRIMARY KEY,
				tanggal DATE UNIQUE NOT NULL,
				keterangan VARCHAR(150) NOT NULL,
				created_by VARCHAR(50),
				created_at TIMESTAMP DEFAULT NOW()
			);
			CREATE TABLE IF NOT EXISTS public.opr_t_transportlspb_detail (
				id SERIAL PRIMARY KEY,
				dn_od_sj VARCHAR(100) UNIQUE NOT NULL,
				nomorbtt VARCHAR(50),
				jumlahkoli NUMERIC(12,2) DEFAULT 0,
				beratvolume NUMERIC(12,2) DEFAULT 0,
				volume NUMERIC(12,2) DEFAULT 0,
				berat NUMERIC(12,2) DEFAULT 0,
				updated_by VARCHAR(50),
				updated_at TIMESTAMP DEFAULT NOW()
			);
		`)
	})
}

// Helper hitung estimasi tanggal tiba & jumlah hari libur di memori Go (tanpa generate_series SQL)
func calcSLAInMemory(dtHandover time.Time, jamKeluar string, estHari int, sabtuYN string, liburMap map[string]bool) (estTiba time.Time, hariLibur int, wajibKembali time.Time, hariLiburDO int) {
	if estHari <= 0 {
		estHari = 1
	}

	// Penyesuaian JamMobilKeluar >= 12 (+1 hari) atau < 12 (-1 hari) sesuai ASP V2
	adj := dtHandover
	if len(jamKeluar) >= 2 && jamKeluar[0] >= '0' && jamKeluar[0] <= '9' && jamKeluar[1] >= '0' && jamKeluar[1] <= '9' {
		hour := int(jamKeluar[0]-'0')*10 + int(jamKeluar[1]-'0')
		if hour >= 12 {
			adj = dtHandover.AddDate(0, 0, 1)
		} else {
			adj = dtHandover.AddDate(0, 0, -1)
		}
	}

	isHoliday := func(d time.Time, allowSaturday bool) bool {
		wd := d.Weekday()
		if wd == time.Sunday {
			return true
		}
		if !allowSaturday && wd == time.Saturday {
			return true
		}
		return liburMap[d.Format("2006-01-02")]
	}

	allowSat := strings.EqualFold(sabtuYN, "Y")

	// 1. Hitung dt_estimasi_tiba & hari_libur
	cur := adj
	workCount := 0
	for workCount < estHari {
		cur = cur.AddDate(0, 0, 1)
		if isHoliday(cur, allowSat) {
			hariLibur++
		} else {
			workCount++
		}
	}
	estTiba = cur

	// 2. Hitung dt_wajib_kembali (2 * estHari + 1 hari kerja dari dtHandover) & hari_libur_do
	targetDOWork := (2 * estHari) + 1
	curDO := dtHandover
	workDO := 0
	for workDO < targetDOWork {
		curDO = curDO.AddDate(0, 0, 1)
		if isHoliday(curDO, false) {
			hariLiburDO++
		} else {
			workDO++
		}
	}
	wajibKembali = curDO

	return estTiba, hariLibur, wajibKembali, hariLiburDO
}

// GET /api/operasional/laporan-lspb-v2/list
func GetLSPBV2ReportList(c *gin.Context) {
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

	ensureLSPBV2TablesOnce(database)

	tglAwal := strings.TrimSpace(c.Query("tgla"))
	tglAkhir := strings.TrimSpace(c.Query("tgle"))
	customer := strings.TrimSpace(c.Query("customer"))
	nobtt := strings.TrimSpace(c.Query("nobtt"))
	nosj := strings.TrimSpace(c.Query("nosj"))
	nosmu := strings.TrimSpace(c.Query("nosmu"))
	tujuan := strings.TrimSpace(c.Query("tujuan"))
	service := strings.TrimSpace(c.Query("service"))
	status := strings.TrimSpace(c.Query("status"))
	posting := strings.TrimSpace(c.Query("posting"))
	kirim := strings.TrimSpace(c.Query("kirim"))
	agen := strings.TrimSpace(c.Query("agen"))
	bayar := strings.TrimSpace(c.Query("bayar"))
	pembayaran := strings.TrimSpace(c.Query("pembayaran"))

	var seedConds []string
	var args []interface{}

	// Filter langsung di tabel utama opr_t_transportlspb (tanpa fungsi pembungkus agar index terpakai)
	if tglAwal != "" && tglAkhir != "" {
		seedConds = append(seedConds, `(
			CASE
				WHEN TRIM(COALESCE(t.tanggal_handover, '')) ~ '^\d{4}-\d{2}-\d{2}'
					THEN LEFT(TRIM(t.tanggal_handover), 10)::date
				WHEN TRIM(COALESCE(t.tanggal_handover, '')) ~ '^\d{1,2}/\d{1,2}/\d{4}'
					THEN TO_DATE(SPLIT_PART(TRIM(t.tanggal_handover), ' ', 1), 'MM/DD/YYYY')
				ELSE NULL
			END BETWEEN ?::date AND ?::date
		)`)
		args = append(args, tglAwal, tglAkhir)
	}
	if nobtt != "" {
		seedConds = append(seedConds, `t.nomorbtt ILIKE ?`)
		args = append(args, "%"+nobtt+"%")
	}
	if nosj != "" {
		seedConds = append(seedConds, `t.dn_od_sj ILIKE ?`)
		args = append(args, "%"+nosj+"%")
	}

	// Filter sekunder pada mkt_t_econote / mkt_m_customer
	var extConds []string
	if customer != "" {
		extConds = append(extConds, `(m.cust_name ILIKE ? OR e.bttt_asalname ILIKE ?)`)
		args = append(args, "%"+customer+"%", "%"+customer+"%")
	}
	if nosmu != "" {
		extConds = append(extConds, `COALESCE(to_jsonb(e)->>'bttt_smuno', '') ILIKE ?`)
		args = append(args, "%"+nosmu+"%")
	}
	if tujuan != "" {
		extConds = append(extConds, `e.bttt_tujuankota ILIKE ?`)
		args = append(args, "%"+tujuan+"%")
	}
	if service != "" {
		extConds = append(extConds, `e.bttt_servid::text = ?`)
		args = append(args, service)
	}
	if posting == "Y" || posting == "N" {
		extConds = append(extConds, `UPPER(COALESCE(to_jsonb(e)->>'bttt_postingyn', 'N')) = ?`)
		args = append(args, posting)
	}
	if kirim == "Y" || kirim == "N" {
		extConds = append(extConds, `UPPER(COALESCE(to_jsonb(e)->>'bttt_kirimyn', 'N')) = ?`)
		args = append(args, kirim)
	}
	if agen == "Y" || agen == "N" {
		extConds = append(extConds, `UPPER(COALESCE(to_jsonb(e)->>'bttt_agenyn', 'N')) = ?`)
		args = append(args, agen)
	}
	if bayar == "Y" || bayar == "N" {
		extConds = append(extConds, `UPPER(COALESCE(to_jsonb(e)->>'bttt_bayaryn', 'N')) = ?`)
		args = append(args, bayar)
	}
	if pembayaran != "" {
		extConds = append(extConds, `TRIM(COALESCE(to_jsonb(e)->>'bttt_pembayaran', '')) = ?`)
		args = append(args, pembayaran)
	}

	seedWhereSQL := ""
	if len(seedConds) > 0 {
		seedWhereSQL = " AND " + strings.Join(seedConds, " AND ")
	}
	extWhereSQL := ""
	if len(extConds) > 0 {
		extWhereSQL = " AND " + strings.Join(extConds, " AND ")
	}

	var holidayDates []string
	database.Raw(`SELECT TO_CHAR(tanggal, 'YYYY-MM-DD') FROM public.opr_m_harilibur`).Scan(&holidayDates)
	liburMap := make(map[string]bool, len(holidayDates))
	for _, h := range holidayDates {
		liburMap[h] = true
	}

	// Jika tidak ada filter sekunder (customer/tujuan/service), batasi 1000 baris langsung di seed_lspb!
	seedLimitSQL := ""
	if len(extConds) == 0 {
		seedLimitSQL = " ORDER BY t.nomorbtt ASC, t.dn_od_sj ASC LIMIT 1000 "
	}

	queryStr := fmt.Sprintf(`
		WITH seed_lspb AS (
			SELECT
				t.dn_od_sj AS raw_dn_od_sj,
				t.nomorbtt AS raw_nomorbtt,
				t.customerid AS raw_customerid,
				t.tanggal_handover,
				t.pickupfrom,
				t.tanggal_berangkat,
				t.tanggal_diterima,
				t.nama_penerima,
				t.keterangan,
				t.tanggal_dokumenkembali,
				t.spb_id,
				COALESCE(to_jsonb(t)->>'tanggal_kendaraan_tiba', '') AS tanggal_kendaraan_tiba,
				to_jsonb(t)->>'tanggal_pi_approve' AS artih_tgl_acc,
				COALESCE(to_jsonb(t)->>'inv', 'N') AS inv,
				COALESCE(to_jsonb(t)->>'grn', 'N') AS grn,
				COALESCE(to_jsonb(t)->>'fp', 'N') AS fp,
				COALESCE(to_jsonb(t)->>'dll', 'N') AS dll
			FROM public.opr_t_transportlspb t
			WHERE t.dn_od_sj IS NOT NULL AND t.dn_od_sj <> ''
			%s
			%s
		),
		filtered_raw AS (
			SELECT 
				TRIM(t.raw_dn_od_sj) AS dn_od_sj,
				TRIM(COALESCE(t.raw_nomorbtt, '')) AS nomorbtt,
				COALESCE(NULLIF(TRIM(m.cust_name), ''), NULLIF(TRIM(e.bttt_asalname), ''), '-') AS cust_name,
				COALESCE(NULLIF(TRIM(e.bttt_asalcustid), ''), TRIM(t.raw_customerid), '') AS customer_id,
				COALESCE(NULLIF(t.tanggal_kendaraan_tiba, ''), c.jammobiltiba, '') AS tanggal_kendaraan_tiba,
				COALESCE(t.artih_tgl_acc, '') AS artih_tgl_acc,
				t.inv,
				t.grn,
				t.fp,
				t.dll,
				COALESCE(
					e.bttt_tanggal::date,
					CASE
						WHEN TRIM(COALESCE(t.tanggal_handover, '')) ~ '^\d{4}-\d{2}-\d{2}' THEN LEFT(TRIM(t.tanggal_handover), 10)::date
						WHEN TRIM(COALESCE(t.tanggal_handover, '')) ~ '^\d{1,2}/\d{1,2}/\d{4}' THEN TO_DATE(SPLIT_PART(TRIM(t.tanggal_handover), ' ', 1), 'MM/DD/YYYY')
						ELSE NULL
					END
				) AS dt_handover,
				COALESCE(NULLIF(TRIM(t.pickupfrom), ''), '') AS pickup_from,
				COALESCE(NULLIF(TRIM(e.bttt_tujuannama), ''), '-') AS bttt_tujuan_nama,
				COALESCE(NULLIF(TRIM(e.bttt_tujuankota), ''), '-') AS bttt_tujuan_kota,
				UPPER(COALESCE(NULLIF(TRIM(s.serv_name), ''), 'DARAT')) AS serv_name,
				COALESCE(SPLIT_PART(COALESCE(t.tanggal_berangkat::text, ''), ' ', 1), '') AS tanggal_berangkat,
				CASE
					WHEN TRIM(COALESCE(t.tanggal_diterima, '')) ~ '^\d{4}-\d{2}-\d{2}' THEN LEFT(TRIM(t.tanggal_diterima), 10)::date
					WHEN TRIM(COALESCE(t.tanggal_diterima, '')) ~ '^\d{1,2}/\d{1,2}/\d{4}' THEN TO_DATE(SPLIT_PART(TRIM(t.tanggal_diterima), ' ', 1), 'MM/DD/YYYY')
					ELSE NULL
				END AS raw_dt_diterima,
				NULLIF(TRIM(t.nama_penerima), '') AS raw_nama_penerima,
				CASE 
					WHEN UPPER(COALESCE(TRIM(t.keterangan), '')) LIKE '%%GAGAL%%' THEN 1
					ELSE 0
				END AS is_gagal,
				COALESCE(NULLIF(TRIM(t.keterangan), ''), NULLIF(TRIM(e.bttt_ket), ''), '') AS keterangan,
				CASE
					WHEN TRIM(COALESCE(t.tanggal_dokumenkembali, '')) ~ '^\d{4}-\d{2}-\d{2}' THEN LEFT(TRIM(t.tanggal_dokumenkembali), 10)::date
					WHEN TRIM(COALESCE(t.tanggal_dokumenkembali, '')) ~ '^\d{1,2}/\d{1,2}/\d{4}' THEN TO_DATE(SPLIT_PART(TRIM(t.tanggal_dokumenkembali), ' ', 1), 'MM/DD/YYYY')
					ELSE NULL
				END AS raw_dt_dokumen_kembali,
				COALESCE(NULLIF(TRIM(t.spb_id), ''), '') AS spb_id,
				COALESCE(NULLIF(TRIM(c.nomobil), ''), '') AS no_mobil,
				LEFT(COALESCE(NULLIF(TRIM(c.jammobilmasuk::text), ''), ''), 5) AS jam_mobil_masuk,
				LEFT(COALESCE(NULLIF(TRIM(c.jammobilkeluar::text), ''), ''), 5) AS jam_mobil_keluar,
				LEFT(COALESCE(NULLIF(TRIM(c.jammobiltiba::text), ''), ''), 5) AS jam_mobil_tiba,
				COALESCE(NULLIF(TRIM(c.noskb), ''), '') AS no_skb,
				COALESCE(dtl.jumlahkoli, e.bttt_jmlunit, 0)::numeric AS raw_koli,
				COALESCE(dtl.beratvolume, e.bttt_beratvol, 0)::numeric AS raw_berat_vol,
				COALESCE(dtl.volume, NULLIF(REGEXP_REPLACE(COALESCE(e.bttt_ukuran::text, '0'), '[^0-9.]', '', 'g'), '')::numeric, 0)::numeric AS raw_volume,
				COALESCE(dtl.berat, e.bttt_berat, 0)::numeric AS raw_berat
			FROM seed_lspb t
			LEFT JOIN public.mkt_t_econote e ON e.bttt_id = t.raw_nomorbtt
			LEFT JOIN public.opr_t_transportlspb_detail dtl ON dtl.dn_od_sj = t.raw_dn_od_sj
			LEFT JOIN public.mkt_m_service s ON s.serv_id::text = COALESCE(e.bttt_servid::text, '')
			LEFT JOIN public.mkt_m_customer m ON m.cust_id = COALESCE(NULLIF(TRIM(e.bttt_asalcustid), ''), TRIM(t.raw_customerid))
			LEFT JOIN public.opr_t_transportlspbwithcarinoutanddatetime c ON c.nodo = t.raw_dn_od_sj
			WHERE 1=1
			%s
			ORDER BY t.raw_nomorbtt ASC, t.raw_dn_od_sj ASC
			LIMIT 1000
		),
		distinct_btt AS (
			SELECT DISTINCT nomorbtt FROM filtered_raw WHERE nomorbtt <> ''
		),
		distinct_cust AS (
			SELECT DISTINCT customer_id FROM filtered_raw WHERE customer_id <> ''
		),
		distinct_sj AS (
			SELECT DISTINCT dn_od_sj FROM filtered_raw WHERE dn_od_sj <> ''
		),
		wd_bulk AS (
			SELECT DISTINCT ON (TRIM(w.cust_id))
				TRIM(w.cust_id) AS cust_id,
				UPPER(COALESCE(to_jsonb(w)->>'sabtuyn', to_jsonb(w)->>'SabtuYN', 'N')) AS sabtu_yn
			FROM public.mkt_m_customer_workdays w
			INNER JOIN distinct_cust dc ON dc.customer_id = TRIM(w.cust_id)
		),
		bbl_bulk AS (
			SELECT DISTINCT ON (b.bbl_bttid)
				TRIM(b.bbl_bttid) AS btt_key,
				b.bbl_tanggal::date AS bbl_dt_diterima,
				COALESCE(NULLIF(TRIM(to_jsonb(b)->>'bbl_penerima'), ''), NULLIF(TRIM(to_jsonb(b)->>'bbl_namapenerima'), ''), '') AS bbl_penerima,
				COALESCE(NULLIF(TRIM(to_jsonb(b)->>'bbl_foto'), ''), '') AS bbl_foto
			FROM public.opr_t_ebbl b
			INNER JOIN distinct_btt db ON db.nomorbtt = b.bbl_bttid
			WHERE UPPER(TRIM(COALESCE(b.bbl_terimayn, ''))) = 'Y'
			  AND COALESCE(TRIM(b.bbl_aktifyn), 'Y') = 'Y'
			ORDER BY b.bbl_bttid, b.bbl_tanggal DESC
		),
		ksj_bulk AS (
			SELECT DISTINCT ON (kd.mkt_t_kembalisj_nosj)
				TRIM(kd.mkt_t_kembalisj_nosj) AS no_sj,
				kh.mkt_t_kembalisj_tanggal::date AS tgl_kembali_sj
			FROM public.mkt_t_kembalisj_d kd
			INNER JOIN distinct_sj ds ON ds.dn_od_sj = kd.mkt_t_kembalisj_nosj
			INNER JOIN public.mkt_t_kembalisj_h kh ON kh.mkt_t_kembalisj_id = kd.mkt_t_kembalisj_id_h
			WHERE COALESCE(kh.mkt_t_kembalisj_aktifyn, 'Y') = 'Y'
			ORDER BY kd.mkt_t_kembalisj_nosj, kh.mkt_t_kembalisj_tanggal DESC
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
		inv_bulk AS (
			SELECT
				d.artid_bttid::varchar AS btt_key,
				MAX(
					CASE
						WHEN TRIM(COALESCE(h.artih_nokw, '')) <> '' THEN REPLACE(TRIM(h.artih_nokw), '/OTA/', '/001/')
						ELSE CONCAT(RIGHT(TRIM(h.artih_id), 4), '/DLI/', LPAD(LEFT(TRIM(h.artih_id), 3), 3, '0'), '/', TO_CHAR(h.artih_tanggal, 'MM/YY'))
					END
				) AS artih_nokw
			FROM public.art_t_invoiced d
			INNER JOIN distinct_btt db ON db.nomorbtt = d.artid_bttid::varchar
			INNER JOIN public.art_t_invoiceh h ON h.artih_id = d.artid_artihid
			WHERE COALESCE(h.artih_delete, 'N') <> 'Y'
			GROUP BY d.artid_bttid::varchar
		)
		SELECT 
			f.dn_od_sj,
			f.cust_name,
			f.customer_id,
			f.dt_handover,
			f.nomorbtt,
			f.pickup_from,
			f.bttt_tujuan_nama,
			f.bttt_tujuan_kota,
			f.serv_name,
			f.tanggal_berangkat,
			f.tanggal_kendaraan_tiba,
			f.inv,
			f.grn,
			f.fp,
			f.dll,
			COALESCE(lt.darat, 0)::int AS darat,
			COALESCE(lt.laut, 0)::int AS laut,
			COALESCE(lt.udara, 0)::int AS udara,
			COALESCE(f.raw_dt_diterima, bbl.bbl_dt_diterima) AS dt_diterima,
			COALESCE(f.raw_nama_penerima, NULLIF(bbl.bbl_penerima, ''), '') AS nama_penerima,
			COALESCE(bbl.bbl_foto, '') AS foto_pod,
			f.is_gagal,
			f.keterangan,
			COALESCE(ksj.tgl_kembali_sj, f.raw_dt_dokumen_kembali) AS dt_dokumen_kembali,
			f.spb_id,
			f.no_mobil,
			f.jam_mobil_masuk,
			f.jam_mobil_keluar,
			f.jam_mobil_tiba,
			f.no_skb,
			f.artih_tgl_acc,
			COALESCE(wd.sabtu_yn, 'N') AS sabtu_yn,
			f.raw_koli,
			f.raw_berat_vol,
			f.raw_volume,
			f.raw_berat,
			COALESCE(inv.artih_nokw, '') AS artih_nokw
		FROM filtered_raw f
		LEFT JOIN wd_bulk wd ON wd.cust_id = f.customer_id
		LEFT JOIN bbl_bulk bbl ON bbl.btt_key = f.nomorbtt
		LEFT JOIN ksj_bulk ksj ON ksj.no_sj = f.dn_od_sj
		LEFT JOIN inv_bulk inv ON inv.btt_key = f.nomorbtt
		LEFT JOIN lt_bulk lt 
			ON lt.customer_id = f.customer_id
			AND lt.kota_norm = REGEXP_REPLACE(UPPER(f.bttt_tujuan_kota), '^(KAB\.|KABUPATEN|KOTA)\s+', '')
		ORDER BY f.nomorbtt ASC, f.dn_od_sj ASC, f.dt_handover DESC NULLS LAST
	`, seedWhereSQL, seedLimitSQL, extWhereSQL)

	type rawV2Row struct {
		DnOdSj           string     `gorm:"column:dn_od_sj"`
		CustName         string     `gorm:"column:cust_name"`
		CustomerID       string     `gorm:"column:customer_id"`
		DtHandover       *time.Time `gorm:"column:dt_handover"`
		NomorBTT         string     `gorm:"column:nomorbtt"`
		PickupFrom       string     `gorm:"column:pickup_from"`
		BtttTujuanNama   string     `gorm:"column:bttt_tujuan_nama"`
		BtttTujuanKota   string     `gorm:"column:bttt_tujuan_kota"`
		ServName         string     `gorm:"column:serv_name"`
		TanggalBerangkat string     `gorm:"column:tanggal_berangkat"`
		Darat            int        `gorm:"column:darat"`
		Laut             int        `gorm:"column:laut"`
		Udara            int        `gorm:"column:udara"`
		DtDiterima       *time.Time `gorm:"column:dt_diterima"`
		NamaPenerima     string     `gorm:"column:nama_penerima"`
		IsGagal          int        `gorm:"column:is_gagal"`
		Keterangan       string     `gorm:"column:keterangan"`
		DtDokumenKembali *time.Time `gorm:"column:dt_dokumen_kembali"`
		SpbID            string     `gorm:"column:spb_id"`
		NoMobil          string     `gorm:"column:no_mobil"`
		JamMobilMasuk    string     `gorm:"column:jam_mobil_masuk"`
		JamMobilKeluar   string     `gorm:"column:jam_mobil_keluar"`
		JamMobilTiba     string     `gorm:"column:jam_mobil_tiba"`
		NoSKB            string     `gorm:"column:no_skb"`
		ArtihTglAcc      string     `gorm:"column:artih_tgl_acc"`
		SabtuYN          string     `gorm:"column:sabtu_yn"`
		RawKoli          float64    `gorm:"column:raw_koli"`
		RawBeratVol      float64    `gorm:"column:raw_berat_vol"`
		RawVolume        float64    `gorm:"column:raw_volume"`
		RawBerat         float64    `gorm:"column:raw_berat"`
		ArtihNoKw        string     `gorm:"column:artih_nokw"`
		FotoPOD          string     `gorm:"column:foto_pod"`
		TanggalKendaraanTiba string `gorm:"column:tanggal_kendaraan_tiba"`
		Inv                  string `gorm:"column:inv"`
		Grn                  string `gorm:"column:grn"`
		Fp                   string `gorm:"column:fp"`
		Dll                  string `gorm:"column:dll"`
	}

	var rows []rawV2Row
	if err := database.Raw(queryStr, args...).Scan(&rows).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"status":  "error",
			"message": "Gagal memuat Laporan LSPB V2: " + err.Error(),
		})
		return
	}

	results := make([]map[string]interface{}, 0, len(rows))
	for _, r := range rows {
		if status == "DELIVERED" && r.DtDiterima == nil {
			continue
		}
		if status == "SHIPPED" && r.DtDiterima != nil {
			continue
		}

		estHari := r.Darat
		if r.ServName == "LAUT" && r.Laut > 0 {
			estHari = r.Laut
		} else if r.ServName == "UDARA" && r.Udara > 0 {
			estHari = r.Udara
		} else if estHari <= 0 {
			estHari = max(r.Darat, max(r.Laut, max(r.Udara, 1)))
		}

		tglHandoverStr := ""
		tglEstimasiStr := ""
		tglWajibKembaliStr := ""
		hariLibur := 0
		hariLiburDO := 0
		var estTibaTime time.Time

		if r.DtHandover != nil {
			tglHandoverStr = r.DtHandover.Format("2006-01-02")
			estTiba, hLibur, wajibKembali, hLiburDO := calcSLAInMemory(*r.DtHandover, r.JamMobilKeluar, estHari, r.SabtuYN, liburMap)
			estTibaTime = estTiba
			tglEstimasiStr = estTiba.Format("2006-01-02")
			tglWajibKembaliStr = wajibKembali.Format("2006-01-02")
			hariLibur = hLibur
			hariLiburDO = hLiburDO
		}

		tglDiterimaStr := ""
		var realisasiHari interface{} = nil
		onTime := 0
		missLeadTime := 0
		dalamPengiriman := 0

		if r.DtDiterima != nil {
			tglDiterimaStr = r.DtDiterima.Format("2006-01-02")
			if r.DtHandover != nil {
				realisasiHari = int(r.DtDiterima.Sub(*r.DtHandover).Hours() / 24)
			}
			if r.IsGagal == 0 && r.DtHandover != nil {
				if !r.DtDiterima.After(estTibaTime) {
					onTime = 1
				} else {
					missLeadTime = 1
				}
			}
		} else if r.IsGagal == 0 {
			dalamPengiriman = 1
		}

		tglDokKembaliStr := ""
		if r.DtDokumenKembali != nil {
			tglDokKembaliStr = r.DtDokumenKembali.Format("2006-01-02")
		}

		beratFinal := r.RawBerat
		upperCust := strings.ToUpper(r.CustName)
		if strings.Contains(upperCust, "MERCK") || strings.Contains(upperCust, "MCLS") {
			beratFinal = 1
		}

		results = append(results, map[string]interface{}{
			"dn_od_sj":                  r.DnOdSj,
			"cust_name":                 r.CustName,
			"customer_id":               r.CustomerID,
			"tanggal_handover":          tglHandoverStr,
			"nomorbtt":                  r.NomorBTT,
			"pickup_from":               r.PickupFrom,
			"bttt_tujuan_nama":          r.BtttTujuanNama,
			"bttt_tujuan_kota":          r.BtttTujuanKota,
			"serv_name":                 r.ServName,
			"tanggal_berangkat":         r.TanggalBerangkat,
			"darat":                     r.Darat,
			"laut":                      r.Laut,
			"udara":                     r.Udara,
			"hari_libur":                hariLibur,
			"tanggal_diterima":          tglDiterimaStr,
			"tanggal_sampai_harusnya":   tglEstimasiStr,
			"realisasi_hari":            realisasiHari,
			"on_time":                   onTime,
			"miss_lead_time":            missLeadTime,
			"gagal":                     r.IsGagal,
			"dalam_pengiriman":          dalamPengiriman,
			"nama_penerima":             r.NamaPenerima,
			"keterangan":                r.Keterangan,
			"tgl_dokumen_wajib_kembali": tglWajibKembaliStr,
			"tgl_dokumen_kembali":       tglDokKembaliStr,
			"hari_libur_do":             hariLiburDO,
			"spb_id":                    r.SpbID,
			"artih_nokw":                r.ArtihNoKw,
			"no_mobil":                  r.NoMobil,
			"jam_mobil_masuk":           r.JamMobilMasuk,
			"jam_mobil_keluar":          r.JamMobilKeluar,
			"jam_mobil_tiba":            r.JamMobilTiba,
			"artih_tgl_acc":             r.ArtihTglAcc,
			"bttt_jml_unit":             r.RawKoli,
			"bttt_berat_vol":            r.RawBeratVol,
			"bttt_ukuran":               r.RawVolume,
			"bttt_berat":                beratFinal,
			"no_skb":                    r.NoSKB,
			"foto_pod":                  r.FotoPOD,
			"tanggal_kendaraan_tiba":    r.TanggalKendaraanTiba,
			"inv":                       r.Inv,
			"grn":                       r.Grn,
			"fp":                        r.Fp,
			"dll":                       r.Dll,
		})
	}

	c.JSON(http.StatusOK, gin.H{
		"status": "success",
		"data":   results,
		"count":  len(results),
	})
}

// POST /api/operasional/laporan-lspb-v2/detail-save
func SaveLSPBV2CargoDetail(c *gin.Context) {
	ptID, exists := c.Get("pt_id")
	if !exists || fmt.Sprintf("%v", ptID) == "" {
		ptID = "C"
	}
	database, ok := db.ResolveDB(fmt.Sprintf("%v", ptID))
	if !ok {
		database = db.DB
	}

	ensureLSPBV2TablesOnce(database)

	userID, _ := c.Get("username")
	if userID == nil || fmt.Sprintf("%v", userID) == "" {
		userID = "ADMIN"
	}

	var req struct {
		DnOdSj      string  `json:"dn_od_sj" binding:"required"`
		NomorBtt    string  `json:"nomorbtt"`
		JumlahKoli  float64 `json:"jumlah_koli"`
		BeratVolume float64 `json:"berat_volume"`
		Volume      float64 `json:"volume"`
		Berat       float64 `json:"berat"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Payload tidak valid: " + err.Error()})
		return
	}

	err := database.Exec(`
		INSERT INTO public.opr_t_transportlspb_detail (dn_od_sj, nomorbtt, jumlahkoli, beratvolume, volume, berat, updated_by, updated_at)
		VALUES (TRIM(?), TRIM(?), ?, ?, ?, ?, ?, NOW())
		ON CONFLICT (dn_od_sj) DO UPDATE SET
			nomorbtt = EXCLUDED.nomorbtt,
			jumlahkoli = EXCLUDED.jumlahkoli,
			beratvolume = EXCLUDED.beratvolume,
			volume = EXCLUDED.volume,
			berat = EXCLUDED.berat,
			updated_by = EXCLUDED.updated_by,
			updated_at = NOW()
	`, req.DnOdSj, req.NomorBtt, req.JumlahKoli, req.BeratVolume, req.Volume, req.Berat, fmt.Sprintf("%v", userID)).Error

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal menyimpan detail cargo V2: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": fmt.Sprintf("Detail Koli/Berat untuk DN %s berhasil disimpan!", req.DnOdSj),
	})
}
