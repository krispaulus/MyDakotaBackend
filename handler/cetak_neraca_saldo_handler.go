package handler

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"dakotagroup/business-insight-be/db"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type neracaSaldoRow struct {
	CaID            string  `json:"ca_id"`
	CaName          string  `json:"ca_name"`
	CaJenis         string  `json:"ca_jenis"`
	SaldoAwalDebet  float64 `json:"saldo_awal_debet"`
	SaldoAwalKredit float64 `json:"saldo_awal_kredit"`
	MutasiDebet     float64 `json:"mutasi_debet"`
	MutasiKredit    float64 `json:"mutasi_kredit"`
	MutasiYTDDebet  float64 `json:"mutasi_ytd_debet"`
	MutasiYTDKredit float64 `json:"mutasi_ytd_kredit"`
	SaldoDebet      float64 `json:"saldo_debet"`
	SaldoKredit     float64 `json:"saldo_kredit"`
}

type neracaSaldoSummary struct {
	TotalSADebet   float64 `json:"total_sa_debet"`
	TotalSAKredit  float64 `json:"total_sa_kredit"`
	TotalMutDebet  float64 `json:"total_mut_debet"`
	TotalMutKredit float64 `json:"total_mut_kredit"`
	TotalYTDDebet  float64 `json:"total_ytd_debet"`
	TotalYTDKredit float64 `json:"total_ytd_kredit"`
	TotalSkDebet   float64 `json:"total_sk_debet"`
	TotalSkKredit  float64 `json:"total_sk_kredit"`
	IsBalanced     bool    `json:"is_balanced"`
}

func resolveNeracaSaldoDB(c *gin.Context) (*gorm.DB, string) {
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

// buildNeracaSaldoFormulas menyusun ekspresi SAD, SAK, MutD, MutK, MutYTDD, MutYTDK identik ASP lawas
func buildNeracaSaldoFormulas(blInt int) (string, string, string, string, string, string) {
	colMutD := fmt.Sprintf("COALESCE(m.tmsca_saldobln%02dd, 0)", blInt)
	colMutK := fmt.Sprintf("COALESCE(m.tmsca_saldobln%02dk, 0)", blInt)

	saDCols := []string{"COALESCE(m.tmsca_saldoawald, 0)"}
	saKCols := []string{"COALESCE(m.tmsca_saldoawalk, 0)"}
	for i := 1; i < blInt; i++ {
		saDCols = append(saDCols, fmt.Sprintf("COALESCE(m.tmsca_saldobln%02dd, 0)", i))
		saKCols = append(saKCols, fmt.Sprintf("COALESCE(m.tmsca_saldobln%02dk, 0)", i))
	}

	ytdDCols := append([]string{}, saDCols...)
	ytdDCols = append(ytdDCols, colMutD)

	ytdKCols := append([]string{}, saKCols...)
	ytdKCols = append(ytdKCols, colMutK)

	return strings.Join(saDCols, " + "),
		strings.Join(saKCols, " + "),
		colMutD,
		colMutK,
		strings.Join(ytdDCols, " + "),
		strings.Join(ytdKCols, " + ")
}

func computeNeracaSaldoData(database *gorm.DB, blInt int, tahunStr, pilcab, cabangID string) ([]neracaSaldoRow, neracaSaldoSummary, error) {
	filSAD, filSAK, filD, filK, filYTDD, filYTDK := buildNeracaSaldoFormulas(blInt)

	useCabangFilter := strings.ToUpper(strings.TrimSpace(pilcab)) == "Y" && strings.TrimSpace(cabangID) != ""

	var args []interface{}
	subQuery := fmt.Sprintf(`
		WITH agg_mutasi AS (
			SELECT 
				TRIM(m.tmsca_caid) AS ca_id,
				COALESCE(SUM(%s), 0) AS sad,
				COALESCE(SUM(%s), 0) AS sak,
				COALESCE(SUM(%s), 0) AS mut_d,
				COALESCE(SUM(%s), 0) AS mut_k,
				COALESCE(SUM(%s), 0) AS mut_ytd_d,
				COALESCE(SUM(%s), 0) AS mut_ytd_k
			FROM public.gl_t_mutasisaldoca m
			WHERE CAST(m.tmsca_tahun AS VARCHAR) = ?
			  AND TRIM(m.tmsca_caid) <> 'C102010200'
	`, filSAD, filSAK, filD, filK, filYTDD, filYTDK)
	args = append(args, tahunStr)

	if useCabangFilter {
		subQuery += " AND LPAD(TRIM(m.tmsca_agenid::varchar), 3, '0') = LPAD(TRIM(?), 3, '0')"
		args = append(args, cabangID)
	}

	subQuery += `
			GROUP BY TRIM(m.tmsca_caid)
		)
		SELECT 
			a.ca_id,
			COALESCE(TRIM(c.ca_name), a.ca_id) AS ca_name,
			COALESCE(TRIM(c.ca_jenis), 'D') AS ca_jenis,
			a.sad,
			a.sak,
			a.mut_d,
			a.mut_k,
			a.mut_ytd_d,
			a.mut_ytd_k
		FROM agg_mutasi a
		INNER JOIN public.gl_m_chartaccount c ON TRIM(c.ca_id) = a.ca_id
		WHERE COALESCE(TRIM(c.ca_type), 'D') = 'D'
		  AND COALESCE(TRIM(c.ca_aktifyn), 'Y') = 'Y'
		ORDER BY a.ca_id ASC
	`

	var rawResults []struct {
		CaID    string  `gorm:"column:ca_id"`
		CaName  string  `gorm:"column:ca_name"`
		CaJenis string  `gorm:"column:ca_jenis"`
		SAD     float64 `gorm:"column:sad"`
		SAK     float64 `gorm:"column:sak"`
		MutD    float64 `gorm:"column:mut_d"`
		MutK    float64 `gorm:"column:mut_k"`
		MutYTDD float64 `gorm:"column:mut_ytd_d"`
		MutYTDK float64 `gorm:"column:mut_ytd_k"`
	}

	if err := database.Raw(subQuery, args...).Scan(&rawResults).Error; err != nil {
		return nil, neracaSaldoSummary{}, err
	}

	rows := make([]neracaSaldoRow, 0, len(rawResults))
	var sum neracaSaldoSummary

	for _, r := range rawResults {
		caJenis := strings.ToUpper(strings.TrimSpace(r.CaJenis))
		var saDebet, saKredit, skD, skK float64

		if caJenis == "D" || caJenis == "DEBET" {
			if r.SAD-r.SAK >= 0 {
				saDebet = r.SAD - r.SAK
			} else {
				saKredit = (r.SAD - r.SAK) * -1
			}
			if r.MutYTDD-r.MutYTDK >= 0 {
				skD = r.MutYTDD - r.MutYTDK
			} else {
				skK = (r.MutYTDD - r.MutYTDK) * -1
			}
		} else if caJenis == "K" || caJenis == "KREDIT" {
			if r.SAK-r.SAD >= 0 {
				saKredit = r.SAK - r.SAD
			} else {
				saDebet = (r.SAK - r.SAD) * -1
			}
			if r.MutYTDK-r.MutYTDD >= 0 {
				skK = r.MutYTDK - r.MutYTDD
			} else {
				skD = (r.MutYTDK - r.MutYTDD) * -1
			}
		}

		sum.TotalSADebet += saDebet
		sum.TotalSAKredit += saKredit
		sum.TotalMutDebet += r.MutD
		sum.TotalMutKredit += r.MutK
		sum.TotalYTDDebet += r.MutYTDD
		sum.TotalYTDKredit += r.MutYTDK
		sum.TotalSkDebet += skD
		sum.TotalSkKredit += skK

		rows = append(rows, neracaSaldoRow{
			CaID:            r.CaID,
			CaName:          r.CaName,
			CaJenis:         caJenis,
			SaldoAwalDebet:  saDebet,
			SaldoAwalKredit: saKredit,
			MutasiDebet:     r.MutD,
			MutasiKredit:    r.MutK,
			MutasiYTDDebet:  r.MutYTDD,
			MutasiYTDKredit: r.MutYTDK,
			SaldoDebet:      skD,
			SaldoKredit:     skK,
		})
	}

	diff := sum.TotalSkDebet - sum.TotalSkKredit
	if diff < 0 {
		diff = -diff
	}
	sum.IsBalanced = diff < 0.01

	return rows, sum, nil
}

// GetNeracaSaldoReportHandler Menghitung & Menyajikan Data Laporan Neraca Saldo (Identik gl_t_neracasaldo_print.asp)
func GetNeracaSaldoReportHandler(c *gin.Context) {
	bulanStr := strings.TrimSpace(c.Query("bulan"))
	tahunStr := strings.TrimSpace(c.Query("tahun"))
	cabangID := strings.TrimSpace(c.Query("cabang"))
	pilcab := strings.TrimSpace(c.Query("pilcab"))

	if bulanStr == "" {
		bulanStr = fmt.Sprintf("%02d", int(time.Now().Month()))
	}
	if tahunStr == "" {
		tahunStr = fmt.Sprintf("%d", time.Now().Year())
	}

	blInt, err := strconv.Atoi(bulanStr)
	if err != nil || blInt < 1 || blInt > 12 {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Parameter bulan tidak valid"})
		return
	}
	if len(tahunStr) != 4 {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Parameter tahun tidak valid"})
		return
	}

	// Hitung tanggal akhir bulan (PER DD/MM/YYYY sesuai bytd di ASP lawas)
	firstOfMonth := time.Date(func() int { y, _ := strconv.Atoi(tahunStr); return y }(), time.Month(blInt), 1, 0, 0, 0, 0, time.Local)
	endOfMonth := firstOfMonth.AddDate(0, 1, -1)
	perTanggalStr := endOfMonth.Format("02/01/2006")

	database, ptID := resolveNeracaSaldoDB(c)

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
	lookupCabang := cabangID
	if lookupCabang == "" {
		lookupCabang = "1"
	}
	var agenRow map[string]interface{}
	if err := database.Raw(`
		SELECT * FROM public.glb_m_agen
		WHERE LPAD(TRIM(agen_id::varchar), 3, '0') = LPAD(TRIM(?), 3, '0')
		LIMIT 1
	`, lookupCabang).Scan(&agenRow).Error; err == nil && len(agenRow) > 0 {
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

	if strings.ToUpper(pilcab) != "Y" || cabangID == "" {
		cabangInfo["agen_nama"] = "KONSOLIDASI"
	}

	rows, sum, err := computeNeracaSaldoData(database, blInt, tahunStr, pilcab, cabangID)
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
			"per_tanggal": perTanggalStr,
		},
		"data":               rows,
		"summary":            sum,
		"grand_total_debet":  sum.TotalSkDebet,
		"grand_total_kredit": sum.TotalSkKredit,
		"is_balanced":        sum.IsBalanced,
	})
}

// ExportNeracaSaldoXlsHandler Export Neraca Saldo 8 Kolom ke Format File Excel (.xls)
func ExportNeracaSaldoXlsHandler(c *gin.Context) {
	bulanStr := strings.TrimSpace(c.Query("bulan"))
	tahunStr := strings.TrimSpace(c.Query("tahun"))
	cabangID := strings.TrimSpace(c.Query("cabang"))
	pilcab := strings.TrimSpace(c.Query("pilcab"))

	if bulanStr == "" {
		bulanStr = fmt.Sprintf("%02d", int(time.Now().Month()))
	}
	if tahunStr == "" {
		tahunStr = fmt.Sprintf("%d", time.Now().Year())
	}

	blInt, _ := strconv.Atoi(bulanStr)
	if blInt < 1 || blInt > 12 {
		blInt = int(time.Now().Month())
	}

	firstOfMonth := time.Date(func() int { y, _ := strconv.Atoi(tahunStr); return y }(), time.Month(blInt), 1, 0, 0, 0, 0, time.Local)
	perTanggalStr := firstOfMonth.AddDate(0, 1, -1).Format("02/01/2006")

	database, ptID := resolveNeracaSaldoDB(c)

	ptNama := "DAKOTA LOGISTIK INDONESIA"
	switch strings.ToUpper(ptID) {
	case "A", "DBS":
		ptNama = "DAKOTA BUANA SEMESTA"
	case "B", "DLB":
		ptNama = "DAKOTA LINTAS BUANA"
	}

	cabangNama := "KONSOLIDASI"
	if strings.ToUpper(pilcab) == "Y" && cabangID != "" {
		_ = database.Table("public.glb_m_agen").
			Select("TRIM(agen_nama)").
			Where("LPAD(TRIM(agen_id::varchar), 3, '0') = LPAD(TRIM(?), 3, '0')", cabangID).
			Scan(&cabangNama)
	}

	rows, sum, err := computeNeracaSaldoData(database, blInt, tahunStr, pilcab, cabangID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": err.Error()})
		return
	}

	nowStr := time.Now().Format("02/01/2006 15:04:05")
	var html strings.Builder

	html.WriteString(`<!DOCTYPE html><html><head><meta charset="utf-8">`)
	html.WriteString(`<style>
		td, th { font-family: Calibri, Arial, sans-serif; font-size: 11px; }
		.corporate-header { font-size: 14pt; font-weight: bold; text-transform: uppercase; }
		.title { font-size: 13pt; font-weight: bold; text-align: center; }
		.sub-title { font-size: 10pt; font-weight: bold; text-align: center; }
		.bg-grey { background-color: #CFCFCF; font-weight: bold; text-align: center; }
		.text-right { text-align: right; }
		.font-bold { font-weight: bold; }
	</style></head><body>`)

	html.WriteString(fmt.Sprintf(`<div class="corporate-header">%s</div>`, ptNama))
	html.WriteString(`<div>Jl. Wibawa Mukti II No. 8 Jatiasih, Bekasi</div><div>BEKASI KOTA</div><br>`)

	html.WriteString(`<table width="100%" border="0">`)
	html.WriteString(`<tr><td colspan="10" class="title">NERACA SALDO</td></tr>`)
	html.WriteString(fmt.Sprintf(`<tr><td colspan="10" class="sub-title">%s</td></tr>`, strings.ToUpper(cabangNama)))
	html.WriteString(fmt.Sprintf(`<tr><td colspan="10" class="sub-title">PER %s</td></tr>`, perTanggalStr))
	html.WriteString(fmt.Sprintf(`<tr><td colspan="10">Tanggal Cetak : %s</td></tr>`, nowStr))
	html.WriteString(`</table><br>`)

	html.WriteString(`<table width="100%" border="1" cellspacing="0" cellpadding="3">`)
	html.WriteString(`<tr class="bg-grey">
		<th rowspan="2">Kode Acc</th>
		<th rowspan="2">Nama Account</th>
		<th colspan="2">Saldo Awal</th>
		<th colspan="2">Mutasi Bln Ini</th>
		<th colspan="2">Mutasi YTD</th>
		<th colspan="2">Saldo Akhir</th>
	</tr>
	<tr class="bg-grey">
		<th>Debet</th><th>Kredit</th>
		<th>Debet</th><th>Kredit</th>
		<th>Debet</th><th>Kredit</th>
		<th>Debet</th><th>Kredit</th>
	</tr>`)

	for _, r := range rows {
		html.WriteString(fmt.Sprintf(`<tr>
			<td class="font-bold">%s</td>
			<td>%s</td>
			<td class="text-right">%.0f</td>
			<td class="text-right">%.0f</td>
			<td class="text-right">%.0f</td>
			<td class="text-right">%.0f</td>
			<td class="text-right">%.0f</td>
			<td class="text-right">%.0f</td>
			<td class="text-right font-bold">%.0f</td>
			<td class="text-right font-bold">%.0f</td>
		</tr>`, r.CaID, r.CaName, r.SaldoAwalDebet, r.SaldoAwalKredit, r.MutasiDebet, r.MutasiKredit, r.MutasiYTDDebet, r.MutasiYTDKredit, r.SaldoDebet, r.SaldoKredit))
	}

	html.WriteString(fmt.Sprintf(`<tr class="bg-grey">
		<td colspan="2" class="text-right font-bold">GRAND TOTAL</td>
		<td class="text-right font-bold">%.0f</td>
		<td class="text-right font-bold">%.0f</td>
		<td class="text-right font-bold">%.0f</td>
		<td class="text-right font-bold">%.0f</td>
		<td class="text-right font-bold">%.0f</td>
		<td class="text-right font-bold">%.0f</td>
		<td class="text-right font-bold">%.0f</td>
		<td class="text-right font-bold">%.0f</td>
	</tr>`, sum.TotalSADebet, sum.TotalSAKredit, sum.TotalMutDebet, sum.TotalMutKredit, sum.TotalYTDDebet, sum.TotalYTDKredit, sum.TotalSkDebet, sum.TotalSkKredit))

	html.WriteString(`</table></body></html>`)

	filename := fmt.Sprintf("NERACA_SALDO_%s_%s.xls", bulanStr, tahunStr)
	c.Header("Content-Type", "application/vnd.ms-excel")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", filename))
	c.String(http.StatusOK, html.String())
}
