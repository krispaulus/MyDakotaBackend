package handler

import (
	"dakotagroup/business-insight-be/db"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// LSPBReportItem merepresentasikan struktur objek di dalam array "REPORT"
// Semua field bertipe string sesuai spesifikasi kontrak API lama agar BOT customer kompatibel 100%
type LSPBReportItem struct {
	ROW                        string              `json:"ROW"`
	DN                         string              `json:"DN"`
	CUSTOMER                   string              `json:"CUSTOMER"`
	DELIVERTO                  string              `json:"DELIVERTO"`
	DELIVERCITY                string              `json:"DELIVERCITY"`
	AWBBTT                     string              `json:"AWBBTT"`
	PICKUPFROM                 string              `json:"PICKUPFROM"`
	SERVICE                    string              `json:"SERVICE"`
	HANDOVERDATE               string              `json:"HANDOVERDATE"`
	DELIVERDATE                string              `json:"DELIVERDATE"`
	LTLAND                     string              `json:"LTLAND"`
	LTSEA                      string              `json:"LTSEA"`
	LTAIR                      string              `json:"LTAIR"`
	HOLIDAY                    string              `json:"HOLIDAY"`
	ESTIMATEDDATEOFDELIVERY    string              `json:"ESTIMATEDDATEOFDELIVERY"`
	DATERECEIVED               string              `json:"DATERECEIVED"`
	RECIPIENTNAME              string              `json:"RECIPIENTNAME"`
	ONTIME                     string              `json:"ONTIME"`
	MISS                       string              `json:"MISS"`
	FAIL                       string              `json:"FAIL"`
	ONDELIVERY                 string              `json:"ONDELIVERY"`
	NOTICE                     string              `json:"NOTICE"`
	ESTIMATEDDATEOFDOCUMENTRET string              `json:"ESTIMATEDDATEOFDOCUMENTRETURNED"`
	SPBNUMBER                  string              `json:"SPBNUMBER"`
	DATEOFDOCUMENTRETURNED     string              `json:"DATEOFDOCUMENTRETURNED"`
	HOLYDAYONEDDR              string              `json:"HOLYDAYONEDDR"`
	INVOICENUMBER              string              `json:"INVOICENUMBER"`
	INVOICERELASEDATE          string              `json:"INVOICERELASEDATE"`
	DELIVERYHISTORY            []map[string]string `json:"DELIVERYHISTORY"`
}

// Struct internal penampung hasil query PostgreSQL
type lspbDBRow struct {
	DN               string     `gorm:"column:dn_od_sj"`
	Customer         string     `gorm:"column:cust_name"`
	DeliverTo        string     `gorm:"column:deliver_to"`
	DeliverCity      string     `gorm:"column:deliver_city"`
	AWBBTT           string     `gorm:"column:nomorbtt"`
	PickupFrom       string     `gorm:"column:pickup_from"`
	ServName         string     `gorm:"column:serv_name"`
	DtHandover       *time.Time `gorm:"column:dt_handover"`
	DtDeliver        *time.Time `gorm:"column:dt_deliver"`
	Darat            int        `gorm:"column:darat"`
	Laut             int        `gorm:"column:laut"`
	Udara            int        `gorm:"column:udara"`
	DtDiterima       *time.Time `gorm:"column:dt_diterima"`
	NamaPenerima     string     `gorm:"column:nama_penerima"`
	Notice           string     `gorm:"column:notice"`
	SPBNumber        string     `gorm:"column:spb_number"`
	DtDocReturned    *time.Time `gorm:"column:dt_doc_returned"`
	InvoiceNumber    string     `gorm:"column:invoice_number"`
	DtInvoiceRelease *time.Time `gorm:"column:dt_invoice_release"`
	IsGagal          int        `gorm:"column:is_gagal"`
}

// Struct sesuai kolom aktual public.mkt_t_ehistory
type eHistoryRow struct {
	HistBttID    string    `gorm:"column:hist_bttid"`
	HistAgenID   string    `gorm:"column:hist_agenid"`
	HistStatUrut int       `gorm:"column:hist_staturut"`
	HistTanggal  time.Time `gorm:"column:hist_tanggal"`
	HistKet      string    `gorm:"column:hist_ket"`
}

// GetLSPBReportAPI menangani GET /api/logistik/lspb/
func GetLSPBReportAPI(c *gin.Context) {
	startTime := time.Now()
	clientIP := c.ClientIP()
	rawQuery := c.Request.URL.RawQuery
	apiKey := strings.TrimSpace(c.Query("key"))

	database, ok := db.ResolveDB("C")
	if !ok || database == nil {
		database = db.DB
	}

	// 1. Validasi API Key (Wajib)
	if apiKey == "" {
		writeLSPBBotLog("GET_REPORT", clientIP, apiKey, "INVALID_KEY", 0, time.Since(startTime), rawQuery)
		c.JSON(http.StatusOK, gin.H{"ERR": "INVALID CUSTOMER APIS KEY"})
		return
	}

	custFilter, valid := validateLSPBApiKey(database, apiKey)
	if !valid {
		writeLSPBBotLog("GET_REPORT", clientIP, apiKey, "INVALID_KEY", 0, time.Since(startTime), rawQuery)
		c.JSON(http.StatusOK, gin.H{"ERR": "INVALID CUSTOMER APIS KEY"})
		return
	}

	// 2. Parsing Parameter Filter Query String (Parameterized - Bebas SQL Injection)
	var preConditions []string
	var args []interface{}

	// Filter wajib di tabel utama: DN tidak kosong
	preConditions = append(preConditions, "t.dn_od_sj IS NOT NULL AND TRIM(t.dn_od_sj) <> ''")

	// Filter customer berdasarkan api_keterangan dari glb_m_api_access
	if custFilter != "" {
		preConditions = append(preConditions, "(m.cust_name ILIKE ? OR e.bttt_asalname ILIKE ?)")
		pattern := "%" + custFilter + "%"
		args = append(args, pattern, pattern)
	}

	// Filter Tanggal Handover (getStartDate & getEndDate format MM/DD/YYYY)
	startDate := parseUSDateOrDefault(c.Query("getStartDate"), time.Date(2000, 1, 1, 0, 0, 0, 0, time.Local))
	endDate := parseUSDateOrDefault(c.Query("getEndDate"), time.Now())
	preConditions = append(preConditions, `COALESCE(
		e.bttt_tanggal::date,
		CASE 
			WHEN t.tanggal_handover::text LIKE '%%/%%/%%' 
				THEN TO_DATE(SPLIT_PART(t.tanggal_handover::text, ' ', 1), 'MM/DD/YYYY')
			WHEN NULLIF(SPLIT_PART(COALESCE(t.tanggal_handover::text, ''), ' ', 1), '') IS NOT NULL 
				THEN SPLIT_PART(t.tanggal_handover::text, ' ', 1)::date
			ELSE NULL
		END
	) BETWEEN ? AND ?`)
	args = append(args, startDate.Format("2006-01-02"), endDate.Format("2006-01-02"))

	// Filter DN langsung di CTE utama (agar tidak terpotong LIMIT 5000)
	if dnParam := strings.TrimSpace(c.Query("dn")); dnParam != "" {
		if strings.Contains(dnParam, ",") {
			parts := strings.Split(dnParam, ",")
			var cleanDNs []string
			for _, p := range parts {
				if trimmed := strings.TrimSpace(p); trimmed != "" {
					cleanDNs = append(cleanDNs, trimmed)
				}
			}
			if len(cleanDNs) > 0 {
				preConditions = append(preConditions, "TRIM(t.dn_od_sj) IN ?")
				args = append(args, cleanDNs)
			}
		} else {
			preConditions = append(preConditions, "t.dn_od_sj ILIKE ?")
			args = append(args, "%"+dnParam+"%")
		}
	}

	// Filter AWB / BTT langsung di CTE utama
	if awb := strings.TrimSpace(c.Query("awbbtt")); awb != "" {
		preConditions = append(preConditions, "t.nomorbtt ILIKE ?")
		args = append(args, awb)
	}

	preWhereClause := strings.Join(preConditions, " AND ")

	// Filter lanjutan setelah JOIN
	var postConditions []string
	postConditions = append(postConditions, "EXTRACT(YEAR FROM base.dt_handover) >= 2022")

	if pickup := strings.TrimSpace(c.Query("PickupFrom")); pickup != "" {
		postConditions = append(postConditions, "base.pickup_from ILIKE ?")
		args = append(args, "%"+pickup+"%")
	}
	if deliverTo := strings.TrimSpace(c.Query("deliverto")); deliverTo != "" {
		postConditions = append(postConditions, "base.deliver_to ILIKE ?")
		args = append(args, "%"+deliverTo+"%")
	}
	if deliverCity := strings.TrimSpace(c.Query("delivercity")); deliverCity != "" {
		postConditions = append(postConditions, "base.deliver_city ILIKE ?")
		args = append(args, "%"+deliverCity+"%")
	}
	if spbNo := strings.TrimSpace(c.Query("spbno")); spbNo != "" {
		postConditions = append(postConditions, "base.spb_number ILIKE ?")
		args = append(args, "%"+spbNo+"%")
	}
	if invNo := strings.TrimSpace(c.Query("invno")); invNo != "" {
		postConditions = append(postConditions, "base.invoice_number ILIKE ?")
		args = append(args, "%"+invNo+"%")
	}

	switch strings.ToUpper(strings.TrimSpace(c.Query("service"))) {
	case "LAND":
		postConditions = append(postConditions, "base.serv_name = 'DARAT'")
	case "SEA":
		postConditions = append(postConditions, "base.serv_name = 'LAUT'")
	case "AIR":
		postConditions = append(postConditions, "base.serv_name = 'UDARA'")
	}

	if c.Query("fail") == "1" {
		postConditions = append(postConditions, "base.is_gagal = 1")
	}
	if c.Query("od") == "1" {
		postConditions = append(postConditions, "base.dt_diterima IS NULL")
	}

	postWhereClause := strings.Join(postConditions, " AND ")

	// 3. Eksekusi Query Utama
	query := fmt.Sprintf(`
		WITH filtered_t AS (
			SELECT 
				t.dn_od_sj,
				t.nomorbtt,
				t.customerid,
				t.tanggal_handover,
				t.tanggal_diterima,
				t.nama_penerima,
				t.keterangan,
				e.bttt_tanggal,
				e.bttt_asalname,
				e.bttt_asalkota,
				e.bttt_asalcustid,
				e.bttt_tujuannama,
				e.bttt_tujuankota,
				e.bttt_servid,
				m.cust_name
			FROM public.opr_t_transportlspb t
			LEFT JOIN public.mkt_t_econote e ON e.bttt_id = t.nomorbtt
			LEFT JOIN public.mkt_m_customer m ON m.cust_id = COALESCE(NULLIF(TRIM(e.bttt_asalcustid), ''), TRIM(t.customerid))
			WHERE %s
			ORDER BY t.dn_od_sj DESC
			LIMIT 5000
		),
		base AS (
			SELECT 
				REGEXP_REPLACE(TRIM(t.dn_od_sj), '[\t\s]+', ' ', 'g') AS dn_od_sj,
				COALESCE(
					t.bttt_tanggal::date,
					CASE 
						WHEN COALESCE(t.tanggal_handover::text, v."Tanggal_HandOver"::text) LIKE '%%/%%/%%' 
							THEN TO_DATE(SPLIT_PART(COALESCE(t.tanggal_handover::text, v."Tanggal_HandOver"::text), ' ', 1), 'MM/DD/YYYY')
						WHEN NULLIF(SPLIT_PART(COALESCE(t.tanggal_handover::text, v."Tanggal_HandOver"::text, ''), ' ', 1), '') IS NOT NULL 
							THEN SPLIT_PART(COALESCE(t.tanggal_handover::text, v."Tanggal_HandOver"::text), ' ', 1)::date
						ELSE NULL
					END
				) AS dt_handover,
				CASE 
					WHEN NULLIF(TRIM(v."Tanggal_berangkat"::text), '') IS NOT NULL 
						THEN SPLIT_PART(v."Tanggal_berangkat"::text, ' ', 1)::date
					ELSE NULL
				END AS dt_deliver,
				COALESCE(NULLIF(TRIM(t.cust_name), ''), NULLIF(TRIM(v."Cust_Name"), ''), '') AS cust_name,
				COALESCE(NULLIF(TRIM(t.bttt_asalname), ''), '') AS asal_name,
				COALESCE(NULLIF(TRIM(v."PickupFrom"), ''), NULLIF(TRIM(t.bttt_asalkota), ''), '') AS pickup_from,
				COALESCE(NULLIF(TRIM(t.bttt_tujuannama), ''), NULLIF(TRIM(v."BTTT_TujuanNama"), ''), '') AS deliver_to,
				COALESCE(NULLIF(TRIM(t.bttt_tujuankota), ''), NULLIF(TRIM(v."BTTT_TujuanKota"), ''), '') AS deliver_city,
				COALESCE(NULLIF(TRIM(t.nomorbtt), ''), TRIM(v."nomorbtt"), '') AS nomorbtt,
				UPPER(COALESCE(NULLIF(TRIM(s.serv_name), ''), NULLIF(TRIM(v."Serv_Name"), ''), 'DARAT')) AS serv_name,
				COALESCE(NULLIF(lt.darat, 0), v."Darat", 0)::int AS darat,
				COALESCE(NULLIF(lt.laut, 0), v."Laut", 0)::int AS laut,
				COALESCE(NULLIF(lt.udara, 0), v."Udara", 0)::int AS udara,
				CASE 
					WHEN NULLIF(TRIM(COALESCE(t.tanggal_diterima::text, v."Tanggal_Diterima"::text, '')), '') IS NOT NULL THEN
						CASE 
							WHEN COALESCE(t.tanggal_diterima::text, v."Tanggal_Diterima"::text) LIKE '%%/%%/%%' 
								THEN TO_DATE(SPLIT_PART(COALESCE(t.tanggal_diterima::text, v."Tanggal_Diterima"::text), ' ', 1), 'MM/DD/YYYY')
							ELSE SPLIT_PART(COALESCE(t.tanggal_diterima::text, v."Tanggal_Diterima"::text), ' ', 1)::date
						END
					ELSE NULL
				END AS dt_diterima,
				COALESCE(NULLIF(TRIM(t.nama_penerima), ''), NULLIF(TRIM(v."Nama_Penerima"), ''), '') AS nama_penerima,
				COALESCE(NULLIF(TRIM(t.keterangan), ''), NULLIF(TRIM(v."Keterangan"), ''), '') AS notice,
				COALESCE(NULLIF(TRIM(v."spb_id"::text), ''), '') AS spb_number,
				sj.dt_doc_returned,
				COALESCE(NULLIF(TRIM(v."artih_nokw"), ''), '') AS invoice_number,
				CASE 
					WHEN NULLIF(TRIM(v."artih_tglacc"::text), '') IS NOT NULL 
						THEN SPLIT_PART(v."artih_tglacc"::text, ' ', 1)::date
					ELSE NULL
				END AS dt_invoice_release,
				CASE 
					WHEN UPPER(COALESCE(NULLIF(TRIM(t.keterangan), ''), v."Keterangan", '')) LIKE '%%GAGAL%%' THEN 1
					ELSE 0
				END AS is_gagal
			FROM filtered_t t
			LEFT JOIN vw_transport_lspb v ON v."DN_OD_SJ" = t.dn_od_sj
			LEFT JOIN public.mkt_m_service s ON s.serv_id::text = COALESCE(t.bttt_servid::text, v."bttt_servid"::text, '')
			LEFT JOIN LATERAL (
				SELECT COALESCE(h.mkt_t_kembalisj_tanggalditerima, h.mkt_t_kembalisj_tanggal)::date AS dt_doc_returned
				FROM public.mkt_t_kembalisj_d d
				INNER JOIN public.mkt_t_kembalisj_h h ON h.mkt_t_kembalisj_id = d.mkt_t_kembalisj_id_h
				WHERE (
					(NULLIF(TRIM(t.nomorbtt), '') IS NOT NULL AND TRIM(d.mkt_t_kembalisj_btt) = TRIM(t.nomorbtt))
					OR (NULLIF(TRIM(t.dn_od_sj), '') IS NOT NULL AND TRIM(d.mkt_t_kembalisj_nosj) = TRIM(t.dn_od_sj))
				)
				  AND COALESCE(h.mkt_t_kembalisj_aktifyn, 'Y') = 'Y'
				ORDER BY COALESCE(h.mkt_t_kembalisj_tanggalditerima, h.mkt_t_kembalisj_tanggal) DESC NULLS LAST
				LIMIT 1
			) sj ON TRUE
			LEFT JOIN LATERAL (
				SELECT l.darat, l.laut, l.udara
				FROM public.opr_t_transportplanningleadtime l
				WHERE l.customer_id = COALESCE(NULLIF(TRIM(t.bttt_asalcustid), ''), TRIM(t.customerid), '')
				  AND (
					  UPPER(l.kota_tujuan) = UPPER(COALESCE(NULLIF(TRIM(t.bttt_tujuankota), ''), NULLIF(TRIM(v."BTTT_TujuanKota"), ''), ''))
					  OR UPPER(l.kabupaten) = UPPER(COALESCE(NULLIF(TRIM(t.bttt_tujuankota), ''), NULLIF(TRIM(v."BTTT_TujuanKota"), ''), ''))
					  OR REGEXP_REPLACE(UPPER(l.kota_tujuan), '^(KAB\.|KABUPATEN|KOTA)\s+', '') = REGEXP_REPLACE(UPPER(COALESCE(NULLIF(TRIM(t.bttt_tujuankota), ''), NULLIF(TRIM(v."BTTT_TujuanKota"), ''), '')), '^(KAB\.|KABUPATEN|KOTA)\s+', '')
				  )
				ORDER BY CASE WHEN UPPER(l.kota_asal) = UPPER(COALESCE(NULLIF(TRIM(t.bttt_asalkota), ''), 'BEKASI')) THEN 0 ELSE 1 END ASC
				LIMIT 1
			) lt ON TRUE
		)
		SELECT *
		FROM base
		WHERE %s
		ORDER BY dt_handover DESC NULLS LAST, dn_od_sj ASC
	`, preWhereClause, postWhereClause)

	var dbRows []lspbDBRow
	if err := database.Raw(query, args...).Scan(&dbRows).Error; err != nil {
		writeLSPBBotLog("GET_REPORT", clientIP, apiKey, "DB_ERROR: "+err.Error(), 0, time.Since(startTime), rawQuery)
		c.JSON(http.StatusInternalServerError, gin.H{"ERR": "DATABASE QUERY ERROR"})
		return
	}

	if len(dbRows) == 0 {
		writeLSPBBotLog("GET_REPORT", clientIP, apiKey, "NO_DATA", 0, time.Since(startTime), rawQuery)
		c.JSON(http.StatusOK, gin.H{"ERR": "NO DATA AVAILABLE"})
		return
	}

	// 4. Preload Kalender Libur Nasional sekali per request
	holidayMap := loadHolidayMap(database)

	// 5. Batch Load DELIVERYHISTORY dari public.mkt_t_ehistory
	var bttList []string
	bttSeen := make(map[string]bool)
	for _, r := range dbRows {
		if r.AWBBTT != "" && !bttSeen[r.AWBBTT] {
			bttSeen[r.AWBBTT] = true
			bttList = append(bttList, r.AWBBTT)
		}
	}
	historyMap := loadDeliveryHistoryBatch(database, bttList)

	// 6. Susun Array REPORT
	filterOT := c.Query("ot")
	filterMiss := c.Query("miss")

	var report []LSPBReportItem
	rowNum := 1

	for _, r := range dbRows {
		serviceOut := "AIR"
		ltAktif := r.Udara
		if r.ServName == "DARAT" {
			serviceOut = "LAND"
			ltAktif = r.Darat
		} else if r.ServName == "LAUT" {
			serviceOut = "SEA"
			ltAktif = r.Laut
		}

		var eddStr, eddrStr string
		var holidayCount, holidayDDRCount int
		var eddTime *time.Time

		if r.DtHandover != nil && ltAktif > 0 {
			edd, hol := calculateWorkingDate(*r.DtHandover, ltAktif, holidayMap)
			eddTime = &edd
			eddStr = edd.Format("01/02/2006")
			holidayCount = hol

			// Estimasi Dokumen Kembali = 2 * LT + 1 hari kerja
			eddr, holDDR := calculateWorkingDate(*r.DtHandover, (2*ltAktif)+1, holidayMap)
			eddrStr = eddr.Format("01/02/2006")
			holidayDDRCount = holDDR
		}

		onTime, miss, onDelivery := "0", "0", "0"
		if r.DtDiterima != nil {
			if eddTime != nil && !r.DtDiterima.After(*eddTime) {
				onTime = "1"
			} else {
				miss = "1"
			}
		} else {
			onDelivery = "1"
		}

		if filterOT == "1" && onTime != "1" {
			continue
		}
		if filterMiss == "1" && miss != "1" {
			continue
		}

		item := LSPBReportItem{
			ROW:                        strconv.Itoa(rowNum),
			DN:                         strings.TrimSpace(r.DN),
			CUSTOMER:                   strings.TrimSpace(r.Customer),
			DELIVERTO:                  strings.TrimSpace(r.DeliverTo),
			DELIVERCITY:                strings.TrimSpace(r.DeliverCity),
			AWBBTT:                     strings.TrimSpace(r.AWBBTT),
			PICKUPFROM:                 strings.TrimSpace(r.PickupFrom),
			SERVICE:                    serviceOut,
			HANDOVERDATE:               formatDateUS(r.DtHandover),
			DELIVERDATE:                formatDateUS(r.DtDeliver),
			LTLAND:                     intToEmptyZero(r.Darat),
			LTSEA:                      intToEmptyZero(r.Laut),
			LTAIR:                      intToEmptyZero(r.Udara),
			HOLIDAY:                    strconv.Itoa(holidayCount),
			ESTIMATEDDATEOFDELIVERY:    eddStr,
			DATERECEIVED:               formatDateUS(r.DtDiterima),
			RECIPIENTNAME:              strings.TrimSpace(r.NamaPenerima),
			ONTIME:                     onTime,
			MISS:                       miss,
			FAIL:                       "0",
			ONDELIVERY:                 onDelivery,
			NOTICE:                     strings.TrimSpace(r.Notice),
			ESTIMATEDDATEOFDOCUMENTRET: eddrStr,
			SPBNUMBER:                  strings.TrimSpace(r.SPBNumber),
			DATEOFDOCUMENTRETURNED:     formatDateUS(r.DtDocReturned),
			HOLYDAYONEDDR:              strconv.Itoa(holidayDDRCount),
			INVOICENUMBER:              strings.TrimSpace(r.InvoiceNumber),
			INVOICERELASEDATE:          formatDateUS(r.DtInvoiceRelease),
			DELIVERYHISTORY:            historyMap[r.AWBBTT],
		}

		if item.DELIVERYHISTORY == nil {
			item.DELIVERYHISTORY = []map[string]string{}
		}

		report = append(report, item)
		rowNum++
	}

	if len(report) == 0 {
		writeLSPBBotLog("GET_REPORT", clientIP, apiKey, "NO_DATA", 0, time.Since(startTime), rawQuery)
		c.JSON(http.StatusOK, gin.H{"ERR": "NO DATA AVAILABLE"})
		return
	}

	writeLSPBBotLog("GET_REPORT", clientIP, apiKey, "SUCCESS", len(report), time.Since(startTime), rawQuery)
	c.JSON(http.StatusOK, gin.H{"REPORT": report})
}

// UpdateLSPBFetchStatusAPI menangani GET /api/logistik/lspb/update/
func UpdateLSPBFetchStatusAPI(c *gin.Context) {
	startTime := time.Now()
	clientIP := c.ClientIP()
	rawQuery := c.Request.URL.RawQuery
	apiKey := strings.TrimSpace(c.Query("key"))
	dn := strings.TrimSpace(c.Query("dn"))

	database, ok := db.ResolveDB("C")
	if !ok || database == nil {
		database = db.DB
	}

	if apiKey == "" {
		writeLSPBBotLog("GET_UPDATE", clientIP, apiKey, "INVALID_KEY", 0, time.Since(startTime), rawQuery)
		c.JSON(http.StatusOK, gin.H{"ERR": "INVALID CUSTOMER APIS KEY"})
		return
	}
	if _, valid := validateLSPBApiKey(database, apiKey); !valid {
		writeLSPBBotLog("GET_UPDATE", clientIP, apiKey, "INVALID_KEY", 0, time.Since(startTime), rawQuery)
		c.JSON(http.StatusOK, gin.H{"ERR": "INVALID CUSTOMER APIS KEY"})
		return
	}
	if dn == "" {
		writeLSPBBotLog("GET_UPDATE", clientIP, apiKey, "NO_DATA", 0, time.Since(startTime), rawQuery)
		c.JSON(http.StatusOK, gin.H{"ERR": "NO DATA AVAILABLE"})
		return
	}

	res := database.Exec(`UPDATE public.opr_t_transportlspb SET apifetchyn = 'Y' WHERE TRIM(dn_od_sj) = ?`, dn)
	if res.Error != nil {
		writeLSPBBotLog("GET_UPDATE", clientIP, apiKey, "DB_ERROR", 0, time.Since(startTime), rawQuery)
		c.JSON(http.StatusInternalServerError, gin.H{"ERR": "UPDATE FAILED"})
		return
	}
	if res.RowsAffected == 0 {
		writeLSPBBotLog("GET_UPDATE", clientIP, apiKey, "NO_DATA", 0, time.Since(startTime), rawQuery)
		c.JSON(http.StatusOK, gin.H{"ERR": "NO DATA AVAILABLE"})
		return
	}

	writeLSPBBotLog("GET_UPDATE", clientIP, apiKey, "UPDATE_SUCCESS", int(res.RowsAffected), time.Since(startTime), rawQuery)
	c.JSON(http.StatusOK, gin.H{"RESULT": "UPDATE SUCCESS"})
}

// --- HELPER FUNCTIONS ---

// validateLSPBApiKey memvalidasi api_key pada public.glb_m_api_access yang aktif (api_aktifyn = 'Y')
func validateLSPBApiKey(database *gorm.DB, key string) (string, bool) {
	var result struct {
		ApiKeterangan string `gorm:"column:api_keterangan"`
		Found         int    `gorm:"column:found"`
	}
	err := database.Raw(`
		SELECT 
			1 AS found,
			COALESCE(TRIM(api_keterangan), '') AS api_keterangan 
		FROM public.glb_m_api_access 
		WHERE TRIM(api_key) = ? 
		  AND COALESCE(TRIM(api_aktifyn), 'Y') = 'Y'
		LIMIT 1
	`, key).Scan(&result).Error

	if err != nil || result.Found == 0 {
		return "", false
	}
	return result.ApiKeterangan, true
}

func loadHolidayMap(database *gorm.DB) map[string]bool {
	holidays := make(map[string]bool)
	var dates []time.Time
	database.Raw(`SELECT tanggal FROM public.opr_m_harilibur`).Scan(&dates)
	for _, d := range dates {
		holidays[d.Format("2006-01-02")] = true
	}
	return holidays
}

func calculateWorkingDate(start time.Time, workingDays int, holidays map[string]bool) (time.Time, int) {
	curr := start
	added := 0
	holidayCount := 0

	for added < workingDays {
		curr = curr.AddDate(0, 0, 1)
		wd := curr.Weekday()
		isHoliday := holidays[curr.Format("2006-01-02")]

		if wd == time.Saturday || wd == time.Sunday || isHoliday {
			holidayCount++
			continue
		}
		added++
	}
	return curr, holidayCount
}

// loadDeliveryHistoryBatch mengambil riwayat tracking dari public.mkt_t_ehistory
func loadDeliveryHistoryBatch(database *gorm.DB, bttList []string) map[string][]map[string]string {
	result := make(map[string][]map[string]string)
	if len(bttList) == 0 {
		return result
	}

	var rows []eHistoryRow
	database.Raw(`
		SELECT 
			TRIM(hist_bttid) AS hist_bttid,
			COALESCE(TRIM(hist_agenid), '') AS hist_agenid,
			COALESCE(hist_staturut, 0) AS hist_staturut,
			hist_tanggal,
			COALESCE(TRIM(hist_ket), '') AS hist_ket
		FROM public.mkt_t_ehistory
		WHERE TRIM(hist_bttid) IN ?
		ORDER BY hist_tanggal DESC, hist_staturut DESC
	`, bttList).Scan(&rows)

	for _, h := range rows {
		statusText := "shipped"
		if h.HistStatUrut == 299 || strings.Contains(strings.ToUpper(h.HistKet), "DITERIMA") {
			statusText = "DITERIMA"
		} else if h.HistStatUrut == 300 || strings.Contains(strings.ToUpper(h.HistKet), "DIAMBIL SENDIRI") {
			statusText = "DIAMBIL SENDIRI"
		}

		tsKey := h.HistTanggal.Format("01/02/2006 15:04:05")
		valStr := fmt.Sprintf("keterangan:%s posisi : %s status: %s", h.HistKet, h.HistAgenID, statusText)

		result[h.HistBttID] = append(result[h.HistBttID], map[string]string{
			tsKey: valStr,
		})
	}
	return result
}

func parseUSDateOrDefault(raw string, def time.Time) time.Time {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return def
	}
	if t, err := time.Parse("01/02/2006", raw); err == nil {
		return t
	}
	if t, err := time.Parse("2006-01-02", raw); err == nil {
		return t
	}
	return def
}

func formatDateUS(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.Format("01/02/2006")
}

func intToEmptyZero(v int) string {
	if v <= 0 {
		return ""
	}
	return strconv.Itoa(v)
}

// writeLSPBBotLog menulis log aktivitas BOT customer ke file terpisah per hari: logs/lspb_bot_YYYY-MM-DD.log
func writeLSPBBotLog(action, clientIP, apiKey, status string, rowCount int, duration time.Duration, rawQuery string) {
	logDir := "logs"
	if err := os.MkdirAll(logDir, 0755); err != nil {
		return
	}

	fileName := fmt.Sprintf("%s/lspb_bot_%s.log", logDir, time.Now().Format("2006-01-02"))
	f, err := os.OpenFile(fileName, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return
	}
	defer f.Close()

	maskedKey := apiKey
	if len(apiKey) > 6 {
		maskedKey = apiKey[:3] + "***" + apiKey[len(apiKey)-3:]
	}

	timestamp := time.Now().Format("2006-01-02 15:04:05 WIB")
	logLine := fmt.Sprintf("[%s] [%s] IP=%s | Key=%s | Status=%s | Rows=%d | Duration=%v | Query=%s\n",
		timestamp, action, clientIP, maskedKey, status, rowCount, duration, rawQuery,
	)

	_, _ = f.WriteString(logLine)
}
