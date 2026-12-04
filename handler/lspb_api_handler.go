package handler

import (
	"context"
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
		writeLSPBBotLog("GET_REPORT", clientIP, apiKey, "INVALID_KEY", 0, time.Since(startTime), rawQuery, nil)
		c.JSON(http.StatusOK, gin.H{"ERR": "INVALID CUSTOMER APIS KEY"})
		return
	}

	custFilter, valid := validateLSPBApiKey(database, apiKey)
	if !valid {
		writeLSPBBotLog("GET_REPORT", clientIP, apiKey, "INVALID_KEY", 0, time.Since(startTime), rawQuery, nil)
		c.JSON(http.StatusOK, gin.H{"ERR": "INVALID CUSTOMER APIS KEY"})
		return
	}

	// 2. Parsing Parameter Filter Query String (Parameterized - Bebas SQL Injection)
	var preConditions []string
	var args []interface{}

	// Filter wajib: DN tidak kosong & tahun handover >= 2022
	preConditions = append(preConditions, "t.dn_od_sj IS NOT NULL AND TRIM(t.dn_od_sj) <> ''")
	preConditions = append(preConditions, `EXTRACT(YEAR FROM COALESCE(
		e.bttt_tanggal::date,
		CASE 
			WHEN t.tanggal_handover::text LIKE '%%/%%/%%' 
				THEN TO_DATE(SPLIT_PART(t.tanggal_handover::text, ' ', 1), 'MM/DD/YYYY')
			WHEN NULLIF(SPLIT_PART(COALESCE(t.tanggal_handover::text, ''), ' ', 1), '') IS NOT NULL 
				THEN SPLIT_PART(t.tanggal_handover::text, ' ', 1)::date
			ELSE NULL
		END
	)) >= 2022`)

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

	// Filter DN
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

	// Filter AWB / BTT
	if awb := strings.TrimSpace(c.Query("awbbtt")); awb != "" {
		preConditions = append(preConditions, "t.nomorbtt ILIKE ?")
		args = append(args, awb)
	}

	// Filter teks partial langsung ke tabel fisik
	if pickup := strings.TrimSpace(c.Query("PickupFrom")); pickup != "" {
		preConditions = append(preConditions, "e.bttt_asalkota ILIKE ?")
		args = append(args, "%"+pickup+"%")
	}
	if deliverTo := strings.TrimSpace(c.Query("deliverto")); deliverTo != "" {
		preConditions = append(preConditions, "e.bttt_tujuannama ILIKE ?")
		args = append(args, "%"+deliverTo+"%")
	}
	if deliverCity := strings.TrimSpace(c.Query("delivercity")); deliverCity != "" {
		preConditions = append(preConditions, "e.bttt_tujuankota ILIKE ?")
		args = append(args, "%"+deliverCity+"%")
	}

	// Filter Service
	switch strings.ToUpper(strings.TrimSpace(c.Query("service"))) {
	case "LAND":
		preConditions = append(preConditions, "UPPER(COALESCE(NULLIF(TRIM(s.serv_name), ''), 'DARAT')) = 'DARAT'")
	case "SEA":
		preConditions = append(preConditions, "UPPER(COALESCE(NULLIF(TRIM(s.serv_name), ''), 'DARAT')) = 'LAUT'")
	case "AIR":
		preConditions = append(preConditions, "UPPER(COALESCE(NULLIF(TRIM(s.serv_name), ''), 'DARAT')) = 'UDARA'")
	}

	// Filter Status (fail, od)
	if c.Query("fail") == "1" {
		preConditions = append(preConditions, "UPPER(COALESCE(TRIM(t.keterangan), '')) LIKE '%GAGAL%'")
	}
	if c.Query("od") == "1" {
		preConditions = append(preConditions, "NULLIF(TRIM(COALESCE(t.tanggal_diterima::text, '')), '') IS NULL")
	}

	preWhereClause := strings.Join(preConditions, " AND ")

	// 3. Eksekusi Query Utama LANGSUNG ke tabel fisik (tanpa JOIN ke vw_transport_lspb yang berat)
	query := fmt.Sprintf(`
		SELECT 
			REGEXP_REPLACE(TRIM(t.dn_od_sj), '[\t\s]+', ' ', 'g') AS dn_od_sj,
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
			COALESCE(NULLIF(TRIM(m.cust_name), ''), NULLIF(TRIM(e.bttt_asalname), ''), '') AS cust_name,
			COALESCE(NULLIF(TRIM(e.bttt_asalname), ''), '') AS asal_name,
			COALESCE(NULLIF(TRIM(e.bttt_asalkota), ''), '') AS pickup_from,
			COALESCE(NULLIF(TRIM(e.bttt_tujuannama), ''), '') AS deliver_to,
			COALESCE(NULLIF(TRIM(e.bttt_tujuankota), ''), '') AS deliver_city,
			COALESCE(NULLIF(TRIM(t.nomorbtt), ''), '') AS nomorbtt,
			UPPER(COALESCE(NULLIF(TRIM(s.serv_name), ''), 'DARAT')) AS serv_name,
			COALESCE(lt.darat, 0)::int AS darat,
			COALESCE(lt.laut, 0)::int AS laut,
			COALESCE(lt.udara, 0)::int AS udara,
			CASE 
				WHEN NULLIF(TRIM(COALESCE(t.tanggal_diterima::text, '')), '') IS NOT NULL THEN
					CASE 
						WHEN t.tanggal_diterima::text LIKE '%%/%%/%%' 
							THEN TO_DATE(SPLIT_PART(t.tanggal_diterima::text, ' ', 1), 'MM/DD/YYYY')
						ELSE SPLIT_PART(t.tanggal_diterima::text, ' ', 1)::date
					END
				ELSE NULL
			END AS dt_diterima,
			COALESCE(NULLIF(TRIM(t.nama_penerima), ''), '') AS nama_penerima,
			COALESCE(NULLIF(TRIM(t.keterangan), ''), '') AS notice,
			CASE 
				WHEN UPPER(COALESCE(NULLIF(TRIM(t.keterangan), ''), '')) LIKE '%%GAGAL%%' THEN 1
				ELSE 0
			END AS is_gagal
		FROM public.opr_t_transportlspb t
		LEFT JOIN public.mkt_t_econote e ON e.bttt_id = t.nomorbtt
		LEFT JOIN public.mkt_m_service s ON s.serv_id::text = COALESCE(e.bttt_servid::text, '')
		LEFT JOIN public.mkt_m_customer m ON m.cust_id = COALESCE(NULLIF(TRIM(e.bttt_asalcustid), ''), TRIM(t.customerid))
		LEFT JOIN LATERAL (
			SELECT l.darat, l.laut, l.udara
			FROM public.opr_t_transportplanningleadtime l
			WHERE l.customer_id = COALESCE(NULLIF(TRIM(e.bttt_asalcustid), ''), TRIM(t.customerid), '')
			  AND (
				  UPPER(l.kota_tujuan) = UPPER(COALESCE(NULLIF(TRIM(e.bttt_tujuankota), ''), ''))
				  OR UPPER(l.kabupaten) = UPPER(COALESCE(NULLIF(TRIM(e.bttt_tujuankota), ''), ''))
			  )
			LIMIT 1
		) lt ON TRUE
		WHERE %s
		ORDER BY t.dn_od_sj DESC
		LIMIT 5000
	`, preWhereClause)

	var dbRows []lspbDBRow
	ctx, cancel := context.WithTimeout(c.Request.Context(), 15*time.Second)
	defer cancel()

	if err := database.WithContext(ctx).Raw(query, args...).Scan(&dbRows).Error; err != nil {
		writeLSPBBotLog("GET_REPORT", clientIP, apiKey, "DB_ERROR: "+err.Error(), 0, time.Since(startTime), rawQuery, nil)
		c.JSON(http.StatusInternalServerError, gin.H{"ERR": "DATABASE QUERY ERROR"})
		return
	}

	if len(dbRows) == 0 {
		writeLSPBBotLog("GET_REPORT", clientIP, apiKey, "NO_DATA", 0, time.Since(startTime), rawQuery, nil)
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
		writeLSPBBotLog("GET_REPORT", clientIP, apiKey, "NO_DATA", 0, time.Since(startTime), rawQuery, nil)
		c.JSON(http.StatusOK, gin.H{"ERR": "NO DATA AVAILABLE"})
		return
	}

	writeLSPBBotLog("GET_REPORT", clientIP, apiKey, "SUCCESS", len(report), time.Since(startTime), rawQuery, report)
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
		writeLSPBBotLog("GET_UPDATE", clientIP, apiKey, "INVALID_KEY", 0, time.Since(startTime), rawQuery, nil)
		c.JSON(http.StatusOK, gin.H{"ERR": "INVALID CUSTOMER APIS KEY"})
		return
	}
	if _, valid := validateLSPBApiKey(database, apiKey); !valid {
		writeLSPBBotLog("GET_UPDATE", clientIP, apiKey, "INVALID_KEY", 0, time.Since(startTime), rawQuery, nil)
		c.JSON(http.StatusOK, gin.H{"ERR": "INVALID CUSTOMER APIS KEY"})
		return
	}
	if dn == "" {
		writeLSPBBotLog("GET_UPDATE", clientIP, apiKey, "NO_DATA", 0, time.Since(startTime), rawQuery, nil)
		c.JSON(http.StatusOK, gin.H{"ERR": "NO DATA AVAILABLE"})
		return
	}

	res := database.Exec(`UPDATE public.opr_t_transportlspb SET apifetchyn = 'Y' WHERE TRIM(dn_od_sj) = ?`, dn)
	if res.Error != nil {
		writeLSPBBotLog("GET_UPDATE", clientIP, apiKey, "DB_ERROR", 0, time.Since(startTime), rawQuery, nil)
		c.JSON(http.StatusInternalServerError, gin.H{"ERR": "UPDATE FAILED"})
		return
	}
	if res.RowsAffected == 0 {
		writeLSPBBotLog("GET_UPDATE", clientIP, apiKey, "NO_DATA", 0, time.Since(startTime), rawQuery, nil)
		c.JSON(http.StatusOK, gin.H{"ERR": "NO DATA AVAILABLE"})
		return
	}

	writeLSPBBotLog("GET_UPDATE", clientIP, apiKey, "UPDATE_SUCCESS", int(res.RowsAffected), time.Since(startTime), rawQuery, nil)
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
func writeLSPBBotLog(action, clientIP, apiKey, status string, rowCount int, duration time.Duration, rawQuery string, items []LSPBReportItem) {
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
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("[%s] [%s] IP=%s | Key=%s | Status=%s | Rows=%d | Duration=%v | Query=%s\n",
		timestamp, action, clientIP, maskedKey, status, rowCount, duration, rawQuery,
	))

	// Jabaran detail per item pengiriman yang ditarik BOT
	for _, it := range items {
		statusLabel := "ON_DELIVERY"
		if it.ONTIME == "1" {
			statusLabel = "ONTIME"
		} else if it.MISS == "1" {
			statusLabel = "MISS"
		}
		sb.WriteString(fmt.Sprintf("   -> Row=%s | DN=%s | BTT=%s | Tujuan=%s (%s) | Handover=%s | EDD=%s | TglTerima=%s | Penerima=%s | Status=%s\n",
			it.ROW, it.DN, it.AWBBTT, it.DELIVERTO, it.DELIVERCITY, it.HANDOVERDATE, it.ESTIMATEDDATEOFDELIVERY, it.DATERECEIVED, it.RECIPIENTNAME, statusLabel,
		))
	}

	_, _ = f.WriteString(sb.String())
}
