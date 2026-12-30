package handler

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"dakotagroup/business-insight-be/db"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func resolveBukuBesarDB(c *gin.Context) (*gorm.DB, string) {
	ptID := strings.TrimSpace(c.Query("pt_id"))
	if ptID == "" {
		if val, exists := c.Get("pt_id"); exists && val != nil {
			ptID = strings.TrimSpace(fmt.Sprintf("%v", val))
		}
	}
	if ptID == "" {
		ptID = "C"
	}

	if database, ok := db.ResolveDB(ptID); ok && database != nil {
		return database, ptID
	}
	dbMap := map[string]string{
		"a": "dbs", "A": "dbs", "dbs": "dbs",
		"b": "dlb", "B": "dlb", "dlb": "dlb",
		"c": "dli", "C": "dli", "dli": "dli", "holding": "dli",
	}
	if target, ok := dbMap[ptID]; ok {
		if database, ok2 := db.ResolveDB(target); ok2 && database != nil {
			return database, ptID
		}
	}
	return db.GetDB(), ptID
}

// buildSaldoAwalExpr menyusun ekspresi kolom saldo awal bulanan sesuai logika ASP lawas
func buildSaldoAwalExpr(month int) (string, string) {
	colsD := []string{"COALESCE(tmsca_saldoawald, 0)"}
	colsK := []string{"COALESCE(tmsca_saldoawalk, 0)"}
	for m := 1; m < month; m++ {
		colsD = append(colsD, fmt.Sprintf("COALESCE(tmsca_saldobln%02dd, 0)", m))
		colsK = append(colsK, fmt.Sprintf("COALESCE(tmsca_saldobln%02dk, 0)", m))
	}
	return strings.Join(colsD, " + "), strings.Join(colsK, " + ")
}

type bukuBesarAccountResult struct {
	CaID             string                   `json:"ca_id"`
	CaName           string                   `json:"ca_name"`
	CaJenis          string                   `json:"ca_jenis"`
	SaldoAwalDebet   float64                  `json:"saldo_awal_debet"`
	SaldoAwalKredit  float64                  `json:"saldo_awal_kredit"`
	SaldoAwal        float64                  `json:"saldo_awal"`
	TotalMutasiDebet float64                  `json:"total_mutasi_debet"`
	TotalMutasiKred  float64                  `json:"total_mutasi_kredit"`
	TotalDebet       float64                  `json:"total_debet"`
	TotalKredit      float64                  `json:"total_kredit"`
	SaldoAkhir       float64                  `json:"saldo_akhir"`
	Details          []map[string]interface{} `json:"details"`
}

func computeBukuBesarData(database *gorm.DB, tanggalStart, tanggalEnd, akuna, akune, cabangID, piltrans string) ([]bukuBesarAccountResult, error) {
	tglA, err := time.Parse("2006-01-02", tanggalStart)
	if err != nil {
		tglA = time.Now()
		tanggalStart = tglA.Format("2006-01-02")
	}
	if tanggalEnd == "" {
		tanggalEnd = tanggalStart
	}

	tahun := tglA.Year()
	bulan := int(tglA.Month())
	hari := tglA.Day()
	filD, filK := buildSaldoAwalExpr(bulan)

	useCabang := cabangID != "" && strings.ToUpper(cabangID) != "ALL"

	// Helper filter rentang akun COA
	buildAkunFilter := func(colExpr string, args *[]interface{}) string {
		if akuna != "" && akune != "" {
			*args = append(*args, akuna, akune)
			return fmt.Sprintf(" AND %s BETWEEN TRIM(?) AND TRIM(?)", colExpr)
		} else if akuna != "" {
			*args = append(*args, "%"+akuna+"%")
			return fmt.Sprintf(" AND %s ILIKE ?", colExpr)
		}
		return ""
	}

	// Helper filter cabang: satukan '1', '001', dan 'PUSAT DAKOTA' menjadi '001'
	buildCabangFilter := func(colExpr string, args *[]interface{}) string {
		if !useCabang {
			return ""
		}
		target := cabangID
		upperTarget := strings.ToUpper(strings.TrimSpace(cabangID))
		if upperTarget == "1" || upperTarget == "001" || upperTarget == "PUSAT DAKOTA" {
			target = "001"
		}
		*args = append(*args, target)
		return fmt.Sprintf(
			" AND (CASE WHEN UPPER(TRIM(%s::varchar)) IN ('1', '001', 'PUSAT DAKOTA') THEN '001' ELSE LPAD(TRIM(%s::varchar), 3, '0') END) = LPAD(TRIM(?), 3, '0')",
			colExpr, colExpr,
		)
	}

	// 1. Ambil daftar COA aktif
	var coaArgs []interface{}
	queryCoa := `
		SELECT DISTINCT
			TRIM(ca.ca_id) AS ca_id,
			COALESCE(TRIM(ca.ca_name), '') AS ca_name,
			COALESCE(TRIM(ca.ca_jenis), 'D') AS ca_jenis
		FROM public.gl_m_chartaccount ca
	`
	if piltrans == "A" {
		queryCoa += `
			INNER JOIN public.gl_t_jurnald d ON TRIM(d.tjurd_acccode) = TRIM(ca.ca_id)
			INNER JOIN public.gl_t_jurnalh h ON TRIM(h.tjurh_no) = TRIM(d.tjurd_tjurhno)
		`
	}

	queryCoa += `
		WHERE COALESCE(TRIM(ca.ca_type), 'D') = 'D'
		  AND COALESCE(TRIM(ca.ca_aktifyn), 'Y') = 'Y'
		  AND TRIM(ca.ca_id) <> 'B902099032'
	`

	if piltrans == "A" {
		queryCoa += `
			AND COALESCE(TRIM(h.tjurh_deleteyn), 'N') = 'N'
			AND h.tjurh_tanggal BETWEEN ? AND ?
		`
		coaArgs = append(coaArgs, tanggalStart+" 00:00:00", tanggalEnd+" 23:59:59")
		queryCoa += buildCabangFilter("d.tjurd_agenid", &coaArgs)
	}

	queryCoa += buildAkunFilter("TRIM(ca.ca_id)", &coaArgs)
	queryCoa += " ORDER BY ca_id ASC"

	var coaList []struct {
		CaID    string `gorm:"column:ca_id"`
		CaName  string `gorm:"column:ca_name"`
		CaJenis string `gorm:"column:ca_jenis"`
	}
	if err := database.Raw(queryCoa, coaArgs...).Scan(&coaList).Error; err != nil {
		return nil, err
	}
	if len(coaList) == 0 {
		return []bukuBesarAccountResult{}, nil
	}

	// 2. BULK QUERY SALDO AWAL (1x Query untuk semua akun)
	type saBulkRow struct {
		CaID     string  `gorm:"column:ca_id"`
		SADebet  float64 `gorm:"column:sadebet"`
		SAKredit float64 `gorm:"column:sakredit"`
	}
	saMap := make(map[string]saBulkRow, len(coaList))

	var tblCheck *string
	database.Raw("SELECT to_regclass('public.gl_t_mutasisaldoca')::text").Scan(&tblCheck)
	if tblCheck != nil && *tblCheck != "" {
		var saArgs []interface{}
		saQuery := fmt.Sprintf(`
			SELECT 
				TRIM(tmsca_caid) AS ca_id,
				COALESCE(SUM(%s), 0) AS sadebet,
				COALESCE(SUM(%s), 0) AS sakredit
			FROM public.gl_t_mutasisaldoca
			WHERE CAST(tmsca_tahun AS VARCHAR) = ?
		`, filD, filK)
		saArgs = append(saArgs, fmt.Sprintf("%d", tahun))

		saQuery += buildCabangFilter("tmsca_agenid", &saArgs)
		saQuery += buildAkunFilter("TRIM(tmsca_caid)", &saArgs)
		saQuery += " GROUP BY TRIM(tmsca_caid)"

		var saRows []saBulkRow
		database.Raw(saQuery, saArgs...).Scan(&saRows)
		for _, r := range saRows {
			saMap[r.CaID] = r
		}
	}

	// 3. BULK QUERY TAMBAHAN MUTASI HARIAN (1x Query jika tanggalStart > tanggal 1)
	type tbBulkRow struct {
		CaID    string  `gorm:"column:ca_id"`
		TDebet  float64 `gorm:"column:tdebet"`
		TKredit float64 `gorm:"column:tkredit"`
	}
	tbMap := make(map[string]tbBulkRow, len(coaList))

	if hari > 1 {
		awalBulan := fmt.Sprintf("%04d-%02d-01 00:00:00", tahun, bulan)
		sehariSebelum := tglA.AddDate(0, 0, -1).Format("2006-01-02") + " 23:59:59"

		var tbArgs []interface{}
		tbQuery := `
			SELECT 
				TRIM(d.tjurd_acccode) AS ca_id,
				COALESCE(SUM(d.tjurd_debet), 0) AS tdebet,
				COALESCE(SUM(d.tjurd_kredit), 0) AS tkredit
			FROM public.gl_t_jurnalh h
			INNER JOIN public.gl_t_jurnald d ON TRIM(d.tjurd_tjurhno) = TRIM(h.tjurh_no)
			WHERE COALESCE(TRIM(h.tjurh_deleteyn), 'N') = 'N'
			  AND h.tjurh_tanggal BETWEEN ? AND ?
		`
		tbArgs = append(tbArgs, awalBulan, sehariSebelum)
		tbQuery += buildCabangFilter("d.tjurd_agenid", &tbArgs)
		tbQuery += buildAkunFilter("TRIM(d.tjurd_acccode)", &tbArgs)
		tbQuery += " GROUP BY TRIM(d.tjurd_acccode)"

		var tbRows []tbBulkRow
		database.Raw(tbQuery, tbArgs...).Scan(&tbRows)
		for _, r := range tbRows {
			tbMap[r.CaID] = r
		}
	}

	// 4. BULK QUERY MUTASI DETAIL PERIODE BERJALAN (1x Query untuk semua akun)
	type detBulkRow struct {
		CaID       string  `gorm:"column:ca_id"`
		NoJurnal   string  `gorm:"column:no_jurnal"`
		Tanggal    string  `gorm:"column:tanggal"`
		Keterangan string  `gorm:"column:keterangan"`
		Debet      float64 `gorm:"column:debet"`
		Kredit     float64 `gorm:"column:kredit"`
	}
	var detArgs []interface{}
	queryDetail := `
		SELECT 
			TRIM(d.tjurd_acccode) AS ca_id,
			COALESCE(TRIM(d.tjurd_tjurhno), TRIM(h.tjurh_no), '-') AS no_jurnal,
			CASE 
				WHEN h.tjurh_tanggal IS NULL THEN '-'
				ELSE TO_CHAR(h.tjurh_tanggal::timestamp, 'DD/MM/YYYY')
			END AS tanggal,
			COALESCE(NULLIF(TRIM(d.tjurd_keterangan), ''), NULLIF(TRIM(h.tjurh_keterangan), ''), '-') AS keterangan,
			COALESCE(d.tjurd_debet, 0) AS debet,
			COALESCE(d.tjurd_kredit, 0) AS kredit
		FROM public.gl_t_jurnalh h
		INNER JOIN public.gl_t_jurnald d ON TRIM(d.tjurd_tjurhno) = TRIM(h.tjurh_no)
		WHERE COALESCE(TRIM(h.tjurh_deleteyn), 'N') = 'N'
		  AND h.tjurh_tanggal BETWEEN ? AND ?
	`
	detArgs = append(detArgs, tanggalStart+" 00:00:00", tanggalEnd+" 23:59:59")

	queryDetail += buildCabangFilter("d.tjurd_agenid", &detArgs)
	queryDetail += buildAkunFilter("TRIM(d.tjurd_acccode)", &detArgs)
	queryDetail += " ORDER BY TRIM(d.tjurd_acccode) ASC, h.tjurh_tanggal ASC, h.tjurh_no ASC"

	var allDetails []detBulkRow
	database.Raw(queryDetail, detArgs...).Scan(&allDetails)

	detailMap := make(map[string][]detBulkRow, len(coaList))
	for _, det := range allDetails {
		detailMap[det.CaID] = append(detailMap[det.CaID], det)
	}

	// 5. Susun hasil akhir di memori (tanpa query database lagi)
	results := make([]bukuBesarAccountResult, 0, len(coaList))

	for _, coa := range coaList {
		caID := strings.TrimSpace(coa.CaID)
		caJenis := strings.ToUpper(strings.TrimSpace(coa.CaJenis))
		rawDetails := detailMap[caID]

		if piltrans == "A" && len(rawDetails) == 0 {
			continue
		}

		saRow := saMap[caID]
		tbRow := tbMap[caID]

		sDebetTotal := saRow.SADebet + tbRow.TDebet
		sKreditTotal := saRow.SAKredit + tbRow.TKredit

		var saDebet, saKredit float64
		if caJenis == "D" || caJenis == "DEBET" {
			if sDebetTotal-sKreditTotal >= 0 {
				saDebet = sDebetTotal - sKreditTotal
			} else {
				saKredit = (sDebetTotal - sKreditTotal) * -1
			}
		} else if caJenis == "K" || caJenis == "KREDIT" {
			if sKreditTotal-sDebetTotal >= 0 {
				saKredit = sKreditTotal - sDebetTotal
			} else {
				saDebet = (sKreditTotal - sDebetTotal) * -1
			}
		}

		var tDebet, tKredit float64
		var runningSaldo float64
		if caJenis == "D" || caJenis == "DEBET" {
			runningSaldo = saDebet - saKredit
		} else {
			runningSaldo = saKredit - saDebet
		}
		saldoAwalNet := runningSaldo

		details := make([]map[string]interface{}, 0, len(rawDetails))
		for _, rd := range rawDetails {
			tDebet += rd.Debet
			tKredit += rd.Kredit
			if caJenis == "D" || caJenis == "DEBET" {
				runningSaldo += (rd.Debet - rd.Kredit)
			} else {
				runningSaldo += (rd.Kredit - rd.Debet)
			}

			details = append(details, map[string]interface{}{
				"no_jurnal":  rd.NoJurnal,
				"tanggal":    rd.Tanggal,
				"keterangan": rd.Keterangan,
				"debet":      rd.Debet,
				"kredit":     rd.Kredit,
				"saldo":      runningSaldo,
			})
		}

		grandDebet := saDebet + tDebet
		grandKredit := saKredit + tKredit
		var saldoAkhir float64
		if caJenis == "D" || caJenis == "DEBET" {
			saldoAkhir = grandDebet - grandKredit
		} else if caJenis == "K" || caJenis == "KREDIT" {
			saldoAkhir = grandKredit - grandDebet
		}

		results = append(results, bukuBesarAccountResult{
			CaID:             caID,
			CaName:           coa.CaName,
			CaJenis:          caJenis,
			SaldoAwalDebet:   saDebet,
			SaldoAwalKredit:  saKredit,
			SaldoAwal:        saldoAwalNet,
			TotalMutasiDebet: tDebet,
			TotalMutasiKred:  tKredit,
			TotalDebet:       grandDebet,
			TotalKredit:      grandKredit,
			SaldoAkhir:       saldoAkhir,
			Details:          details,
		})
	}

	return results, nil
}

// SearchCoaHandler Auto-complete Pencarian Kode/Nama Akun COA
func SearchCoaHandler(c *gin.Context) {
	keyword := strings.TrimSpace(c.Query("caname"))
	database, _ := resolveBukuBesarDB(c)

	query := `
		SELECT TRIM(ca_id) AS ca_id, TRIM(ca_name) AS ca_name 
		FROM public.gl_m_chartaccount 
		WHERE COALESCE(TRIM(ca_name), '') <> '' 
		  AND (ca_name ILIKE ? OR ca_id ILIKE ?)
		  AND COALESCE(TRIM(ca_aktifyn), 'Y') = 'Y'
		ORDER BY ca_id ASC LIMIT 20
	`

	var results []map[string]interface{}
	_ = database.Raw(query, "%"+keyword+"%", "%"+keyword+"%").Scan(&results)

	c.JSON(http.StatusOK, gin.H{"status": "success", "data": results})
}

// GetBukuBesarReportHandler Menghitung & Menyajikan Data Laporan Buku Besar
func GetBukuBesarReportHandler(c *gin.Context) {
	tanggalStart := strings.TrimSpace(c.Query("tanggalStart"))
	tanggalEnd := strings.TrimSpace(c.Query("tanggalEnd"))
	akuna := strings.TrimSpace(c.Query("akuna"))
	akune := strings.TrimSpace(c.Query("akune"))
	cabangID := strings.TrimSpace(c.Query("cabang"))
	piltrans := strings.TrimSpace(c.Query("piltrans"))
	if piltrans == "" {
		piltrans = "S"
	}

	database, ptID := resolveBukuBesarDB(c)

	// Info Header Perusahaan & Cabang untuk Cetak
	ptNama := "DAKOTA LOGISTIK INDONESIA"
	switch strings.ToUpper(ptID) {
	case "A", "DBS":
		ptNama = "DAKOTA BUANA SEMESTA"
	case "B", "DLB":
		ptNama = "DAKOTA LINTAS BUANA"
	}

	cabangInfo := map[string]string{
		"agen_nama":   "KONSOLIDASI",
		"agen_alamat": "Jl. Wibawa Mukti II No. 8 Jatiasih, Bekasi",
		"agen_kota":   "BEKASI KOTA",
		"agen_phone1": "(021) 8603278",
		"agen_phone2": "(021) 86608589",
	}
	targetCabang := cabangID
	if targetCabang == "" || strings.ToUpper(targetCabang) == "ALL" {
		targetCabang = "1"
	}
	var agenRow map[string]interface{}
	if err := database.Raw(`
		SELECT * FROM public.glb_m_agen
		WHERE LPAD(TRIM(agen_id::varchar), 3, '0') = LPAD(TRIM(?), 3, '0')
		LIMIT 1
	`, targetCabang).Scan(&agenRow).Error; err == nil && len(agenRow) > 0 {
		if v, ok := agenRow["agen_nama"]; ok && v != nil && strings.TrimSpace(fmt.Sprintf("%v", v)) != "" {
			cabangInfo["agen_nama"] = strings.TrimSpace(fmt.Sprintf("%v", v))
		}
		if v, ok := agenRow["agen_alamat"]; ok && v != nil && strings.TrimSpace(fmt.Sprintf("%v", v)) != "" {
			cabangInfo["agen_alamat"] = strings.TrimSpace(fmt.Sprintf("%v", v))
		}
		if v, ok := agenRow["agen_kota"]; ok && v != nil && strings.TrimSpace(fmt.Sprintf("%v", v)) != "" {
			cabangInfo["agen_kota"] = strings.TrimSpace(fmt.Sprintf("%v", v))
		}
		for _, k := range []string{"agen_telp", "agen_telepon", "agen_phone", "agen_phone1", "agen_notelp"} {
			if v, ok := agenRow[k]; ok && v != nil && strings.TrimSpace(fmt.Sprintf("%v", v)) != "" {
				cabangInfo["agen_phone1"] = strings.TrimSpace(fmt.Sprintf("%v", v))
				cabangInfo["agen_phone2"] = ""
				break
			}
		}
	}

	if cabangID == "" || strings.ToUpper(cabangID) == "ALL" {
		cabangInfo["agen_nama"] = "KONSOLIDASI"
	}

	reportData, err := computeBukuBesarData(database, tanggalStart, tanggalEnd, akuna, akune, cabangID, piltrans)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status": "success",
		"header": gin.H{
			"pt_nama":     ptNama,
			"agen_nama":   cabangInfo["agen_nama"],
			"agen_alamat": cabangInfo["agen_alamat"],
			"agen_kota":   cabangInfo["agen_kota"],
			"agen_phone1": cabangInfo["agen_phone1"],
			"agen_phone2": cabangInfo["agen_phone2"],
		},
		"data": reportData,
	})
}

// ExportBukuBesarXlsHandler Menghasilkan File XLS Murni Persis Format App Lawas
func ExportBukuBesarXlsHandler(c *gin.Context) {
	tanggalStart := strings.TrimSpace(c.Query("tanggalStart"))
	tanggalEnd := strings.TrimSpace(c.Query("tanggalEnd"))
	akuna := strings.TrimSpace(c.Query("akuna"))
	akune := strings.TrimSpace(c.Query("akune"))
	cabangID := strings.TrimSpace(c.Query("cabang"))
	piltrans := strings.TrimSpace(c.Query("piltrans"))
	if piltrans == "" {
		piltrans = "S"
	}

	database, ptID := resolveBukuBesarDB(c)

	ptNama := "DAKOTA LOGISTIK INDONESIA"
	switch strings.ToUpper(ptID) {
	case "A", "DBS":
		ptNama = "DAKOTA BUANA SEMESTA"
	case "B", "DLB":
		ptNama = "DAKOTA LINTAS BUANA"
	}

	cabangNama := "KONSOLIDASI"
	if cabangID != "" && strings.ToUpper(cabangID) != "ALL" {
		_ = database.Table("public.glb_m_agen").
			Select("TRIM(agen_nama)").
			Where("LPAD(TRIM(agen_id::varchar), 3, '0') = LPAD(TRIM(?), 3, '0')", cabangID).
			Scan(&cabangNama)
	}

	reportData, err := computeBukuBesarData(database, tanggalStart, tanggalEnd, akuna, akune, cabangID, piltrans)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": err.Error()})
		return
	}

	nowStr := time.Now().Format("02/01/2006 15:04:05")
	var html strings.Builder

	html.WriteString(`<!DOCTYPE html><html><head><meta charset="utf-8">`)
	html.WriteString(`<style>
		td { font-family: Calibri, Arial, sans-serif; font-size: 11px; }
		.corporate-header { font-size: 14pt; font-weight: bold; font-family: Calibri, Arial, sans-serif; text-transform: uppercase; }
		.title { font-size: 13pt; font-weight: bold; text-align: center; }
		.sub-title { font-size: 10pt; font-weight: bold; text-align: center; }
		.bg-grey { background-color: #CFCFCF; font-weight: bold; text-align: center; }
		.bg-light { background-color: #EBEBEB; font-weight: bold; }
		.text-right { text-align: right; }
		.font-bold { font-weight: bold; }
	</style></head><body>`)

	html.WriteString(fmt.Sprintf(`<div class="corporate-header">%s</div>`, ptNama))
	html.WriteString(`<div>Jl. Wibawa Mukti II No. 8 Jatiasih, Bekasi</div><div>BEKASI KOTA</div><br>`)

	html.WriteString(`<table width="100%" border="0">`)
	html.WriteString(`<tr><td colspan="7" class="title">BUKU BESAR</td></tr>`)
	html.WriteString(fmt.Sprintf(`<tr><td colspan="7" class="sub-title">%s</td></tr>`, strings.ToUpper(cabangNama)))
	html.WriteString(fmt.Sprintf(`<tr><td colspan="7" class="sub-title">PERIODE %s - %s</td></tr>`, tanggalStart, tanggalEnd))
	html.WriteString(fmt.Sprintf(`<tr><td colspan="7">Tanggal Cetak : %s</td></tr>`, nowStr))
	html.WriteString(`</table><br>`)

	html.WriteString(`<table width="100%" border="1" cellspacing="0" cellpadding="3">`)
	html.WriteString(`<tr class="bg-grey">
		<td>Tanggal</td>
		<td>No. Jurnal</td>
		<td colspan="2">Keterangan</td>
		<td>Debet</td>
		<td>Kredit</td>
		<td>Saldo</td>
	</tr>`)

	for _, acc := range reportData {
		html.WriteString(fmt.Sprintf(`<tr>
			<td class="font-bold">%s</td>
			<td class="font-bold" colspan="2">%s</td>
			<td class="text-right font-bold">Saldo Awal :</td>
			<td class="text-right font-bold">%.2f</td>
			<td class="text-right font-bold">%.2f</td>
			<td class="text-right font-bold">%.2f</td>
		</tr>`, acc.CaID, acc.CaName, acc.SaldoAwalDebet, acc.SaldoAwalKredit, acc.SaldoAwal))

		for _, det := range acc.Details {
			dVal, _ := det["debet"].(float64)
			kVal, _ := det["kredit"].(float64)
			sVal, _ := det["saldo"].(float64)
			html.WriteString(fmt.Sprintf(`<tr>
				<td>%s</td>
				<td>%s</td>
				<td colspan="2">%s</td>
				<td class="text-right">%.2f</td>
				<td class="text-right">%.2f</td>
				<td class="text-right">%.2f</td>
			</tr>`, det["tanggal"], det["no_jurnal"], det["keterangan"], dVal, kVal, sVal))
		}

		html.WriteString(fmt.Sprintf(`<tr class="bg-light">
			<td colspan="4" class="text-right font-bold">Saldo Akhir :</td>
			<td class="text-right font-bold">%.2f</td>
			<td class="text-right font-bold">%.2f</td>
			<td class="text-right font-bold">%.2f</td>
		</tr>`, acc.TotalDebet, acc.TotalKredit, acc.SaldoAkhir))
	}

	html.WriteString(`</table></body></html>`)

	filename := fmt.Sprintf("BUKU_BESAR_%s.xls", time.Now().Format("20060102_150405"))
	c.Header("Content-Type", "application/vnd.ms-excel")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", filename))
	c.String(http.StatusOK, html.String())
}
