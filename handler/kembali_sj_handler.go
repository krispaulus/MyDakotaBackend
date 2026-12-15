package handler

import (
	"bytes"
	"crypto/tls"
	"encoding/base64"
	"fmt"
	"net"
	"net/http"
	"net/smtp"
	"os"
	"strconv"
	"strings"
	"time"

	"dakotagroup/business-insight-be/models"

	"github.com/gin-gonic/gin"
)

// 1. GET LIST PENGEMBALIAN SURAT JALAN
func GetKembaliSJList(c *gin.Context) {
	database := getDynamicDB(c)

	tglAwal := strings.TrimSpace(c.Query("tgl_awal"))
	tglAkhir := strings.TrimSpace(c.Query("tgl_akhir"))
	custName := strings.TrimSpace(c.Query("customer_name"))
	docID := strings.TrimSpace(c.Query("document_id"))
	noSJ := strings.TrimSpace(c.Query("no_sj"))

	// Ambil agen_id dari query frontend terlebih dahulu, fallback ke token JWT
	agenID := strings.TrimSpace(c.Query("agen_id"))
	if agenID == "" {
		if authAgen, exists := c.Get("agen_id"); exists && authAgen != nil {
			agenID = strings.TrimSpace(fmt.Sprintf("%v", authAgen))
		}
	}

	// Cek ke master public.glb_m_agen apakah cabang ini Pusat/Holding atau Cabang Operasional (tanpa hardcode)
	isPusat := agenID == "" || strings.EqualFold(agenID, "ALL")
	kodeCabang3 := ""
	if !isPusat {
		var agenInfo struct {
			Kode3   string `gorm:"column:kode3"`
			IsPusat string `gorm:"column:is_pusat"`
		}
		database.Raw(`
			SELECT 
				LPAD(TRIM(COALESCE(NULLIF(TRIM(a.agen_kode), ''), a.agen_id::varchar)), 3, '0') AS kode3,
				CASE 
					WHEN UPPER(TRIM(COALESCE(to_jsonb(a)->>'agen_pusatyn', ''))) = 'Y' THEN 'Y'
					WHEN UPPER(TRIM(COALESCE(a.agen_nama, ''))) LIKE '%PUSAT%' 
					     OR UPPER(TRIM(COALESCE(a.agen_nama, ''))) LIKE '%HOLDING%' THEN 'Y'
					ELSE 'N'
				END AS is_pusat
			FROM public.glb_m_agen a
			WHERE TRIM(a.agen_id::varchar) = TRIM(?)
			   OR TRIM(a.agen_kode::varchar) = TRIM(?)
			   OR UPPER(TRIM(a.agen_nama)) = UPPER(TRIM(?))
			LIMIT 1
		`, agenID, agenID, agenID).Scan(&agenInfo)

		if agenInfo.IsPusat == "Y" {
			isPusat = true
		} else if agenInfo.Kode3 != "" {
			kodeCabang3 = agenInfo.Kode3
		} else if len(agenID) <= 3 {
			kodeCabang3 = fmt.Sprintf("%03s", agenID)
		}
	}

	var results []models.KembaliSJResponse

	query := database.Table("public.mkt_t_kembalisj_h h").
		Select(`
			h.mkt_t_kembalisj_id, 
			h.mkt_t_kembalisj_tanggal, 
			h.mkt_t_kembalisj_custid, 
			c.cust_name, 
			h.mkt_t_kembalisj_keterangan, 
			COALESCE(NULLIF(TRIM(u.realname), ''), NULLIF(TRIM(h.mkt_t_kembalisj_updateid), ''), '-') AS mkt_t_kembalisj_updateid,
			COALESCE(h.mkt_t_kembalisj_diterima, '-') AS mkt_t_kembalisj_diterima, 
			h.mkt_t_kembalisj_tanggalditerima, 
			h.mkt_t_kembalisj_aktifyn
		`).
		Joins("LEFT JOIN public.mkt_m_customer c ON TRIM(h.mkt_t_kembalisj_custid) = TRIM(c.cust_id)").
		Joins("LEFT JOIN public.weblogin u ON LOWER(TRIM(u.username)) = LOWER(TRIM(h.mkt_t_kembalisj_updateid))").
		Where("h.mkt_t_kembalisj_aktifyn = ?", "Y")

	// Filter per cabang jika bukan Pusat/Holding (berdasarkan 3 digit prefix nomor dokumen pengembalian SJ)
	if !isPusat && kodeCabang3 != "" {
		query = query.Where("LEFT(TRIM(h.mkt_t_kembalisj_id), 3) = ?", kodeCabang3)
	}

	if tglAwal != "" && tglAkhir != "" {
		query = query.Where("h.mkt_t_kembalisj_tanggal BETWEEN ? AND ?", tglAwal+" 00:00:00", tglAkhir+" 23:59:59")
	}
	if custName != "" {
		query = query.Where("c.cust_name ILIKE ?", "%"+custName+"%")
	}
	if docID != "" {
		query = query.Where("h.mkt_t_kembalisj_id ILIKE ?", "%"+docID+"%")
	}
	if noSJ != "" {
		query = query.Where("h.mkt_t_kembalisj_id IN (SELECT mkt_t_kembalisj_id_h FROM public.mkt_t_kembalisj_d WHERE mkt_t_kembalisj_nosj ILIKE ?)", "%"+noSJ+"%")
	}

	if err := query.Order("h.mkt_t_kembalisj_tanggal DESC").Scan(&results).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "success", "data": results})
}

// 2. GET DAFTAR SURAT JALAN / BTT / SCAN BARCODE (SESUAI get-KembaliSJ.asp, get-KembaliSJbyBTT.asp, get-KembaliSJbyBTTScan.asp)
func GetAvailableSJ(c *gin.Context) {
	database := getDynamicDB(c)

	customerID := strings.TrimSpace(c.Query("customer_id"))
	mode := strings.ToLower(strings.TrimSpace(c.Query("mode"))) // "sj" | "btt" | "scan"
	tglAwal := strings.TrimSpace(c.Query("tgla"))
	tglAkhir := strings.TrimSpace(c.Query("tgle"))
	bttID := strings.TrimSpace(c.Query("bttid"))
	search := strings.TrimSpace(c.Query("search"))

	type AvailableSJItem struct {
		NoSJ         string  `json:"no_sj"`
		NoBTT        string  `json:"no_btt"`
		TglKirim     string  `json:"tgl_kirim"`
		CustomerID   string  `json:"customer_id"`
		CustomerName string  `json:"customer_name"`
		TglDiterima  string  `json:"tgl_diterima"`
		NamaPenerima string  `json:"nama_penerima"`
		Colly        int     `json:"colly"`
		Berat        float64 `json:"berat"`
		BeratVol     float64 `json:"berat_vol"`
	}

	var list []AvailableSJItem

	query := database.Table("public.opr_t_transportlspb t").
		Select(`
			TRIM(COALESCE(t.dn_od_sj, '')) AS no_sj,
			TRIM(COALESCE(t.nomorbtt, '')) AS no_btt,
			COALESCE(
				TO_CHAR(e.bttt_tanggal, 'DD/MM/YYYY'),
				NULLIF(SPLIT_PART(COALESCE(t.tanggal_handover::text, ''), ' ', 1), ''),
				'-'
			) AS tgl_kirim,
			COALESCE(NULLIF(TRIM(e.bttt_asalcustid), ''), TRIM(t.customerid), '') AS customer_id,
			COALESCE(NULLIF(TRIM(cu.cust_name), ''), NULLIF(TRIM(e.bttt_asalname), ''), '-') AS customer_name,
			COALESCE(NULLIF(SPLIT_PART(COALESCE(t.tanggal_diterima::text, ''), ' ', 1), ''), '-') AS tgl_diterima,
			COALESCE(NULLIF(TRIM(t.nama_penerima), ''), '-') AS nama_penerima,
			COALESCE(e.bttt_jmlunit, 1) AS colly,
			COALESCE(e.bttt_berat, 0) AS berat,
			COALESCE(e.bttt_beratvol, 0) AS berat_vol
		`).
		Joins("LEFT JOIN public.mkt_t_econote e ON UPPER(TRIM(e.bttt_id::text)) = UPPER(TRIM(t.nomorbtt::text))").
		Joins("LEFT JOIN public.mkt_m_customer cu ON TRIM(cu.cust_id::text) = COALESCE(NULLIF(TRIM(e.bttt_asalcustid), ''), TRIM(t.customerid))").
		Where("(t.spb_id IS NULL OR TRIM(t.spb_id) = '' OR UPPER(TRIM(t.spb_id)) = 'NULL')").
		Where("t.dn_od_sj IS NOT NULL AND TRIM(t.dn_od_sj) <> ''").
		Where("t.tanggal_diterima IS NOT NULL AND TRIM(t.tanggal_diterima::text) NOT IN ('', '-', 'NULL', 'null')").
		Where("t.nama_penerima IS NOT NULL AND TRIM(t.nama_penerima) NOT IN ('', '-', 'NULL', 'null')").
		Where(`NOT EXISTS (
			SELECT 1 
			FROM public.mkt_t_kembalisj_d d
			JOIN public.mkt_t_kembalisj_h h ON TRIM(h.mkt_t_kembalisj_id) = TRIM(d.mkt_t_kembalisj_id_h)
			WHERE TRIM(d.mkt_t_kembalisj_nosj) = TRIM(t.dn_od_sj)
			  AND COALESCE(h.mkt_t_kembalisj_aktifyn, 'Y') = 'Y'
		)`)

	if customerID != "" {
		query = query.Where("(TRIM(e.bttt_asalcustid) = ? OR TRIM(t.customerid) = ?)", customerID, customerID)
	}

	if mode == "scan" {
		if bttID == "" {
			c.JSON(http.StatusOK, gin.H{"status": "success", "data": []AvailableSJItem{}})
			return
		}
		query = query.Where("(UPPER(TRIM(t.nomorbtt)) = UPPER(?) OR UPPER(TRIM(t.dn_od_sj)) = UPPER(?))", bttID, bttID)
	} else {
		if tglAwal != "" && tglAkhir != "" {
			query = query.Where(`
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
			`, tglAwal, tglAkhir)
		}
		if search != "" {
			query = query.Where("(t.dn_od_sj ILIKE ? OR t.nomorbtt ILIKE ?)", "%"+search+"%", "%"+search+"%")
		}
	}

	tglKirimExpr := `COALESCE(
		e.bttt_tanggal::date,
		CASE 
			WHEN t.tanggal_handover::text LIKE '%/%/%' 
				THEN TO_DATE(SPLIT_PART(t.tanggal_handover::text, ' ', 1), 'MM/DD/YYYY')
			WHEN NULLIF(SPLIT_PART(COALESCE(t.tanggal_handover::text, ''), ' ', 1), '') IS NOT NULL 
				THEN SPLIT_PART(t.tanggal_handover::text, ' ', 1)::date
			ELSE NULL
		END
	)`

	if mode == "btt" {
		query = query.Order(tglKirimExpr + " ASC NULLS LAST, t.nomorbtt ASC, t.dn_od_sj ASC")
	} else {
		query = query.Order(tglKirimExpr + " ASC NULLS LAST, t.dn_od_sj ASC, t.nomorbtt ASC")
	}

	if err := query.Scan(&list).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "success", "data": list})
}

type SJPair struct {
	NoSJ  string `json:"no_sj"`
	NoBTT string `json:"no_btt"`
}

type CreateKembaliSJReq struct {
	CustomerID string   `json:"customer_id" binding:"required"`
	Tanggal    string   `json:"tanggal" binding:"required"`
	Pengirim   string   `json:"pengirim"`
	Keterangan string   `json:"keterangan"`
	InvYN      string   `json:"inv_yn"`
	LampDO     string   `json:"lamp_do"`
	ListSJ     []SJPair `json:"list_sj"`
	DaftarNoSJ []string `json:"daftar_nosj"`
}

// 3. PROSES SIMPAN PENGEMBALIAN SURAT JALAN (SESUAI p-mkt_t_kembaliSJ_a.asp)
func CreateKembaliSJ(c *gin.Context) {
	database := getDynamicDB(c)

	var req CreateKembaliSJReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Format data tidak valid: " + err.Error()})
		return
	}

	// Gabungkan input dari list_sj maupun daftar_nosj agar kompatibel
	itemsToSave := req.ListSJ
	if len(itemsToSave) == 0 && len(req.DaftarNoSJ) > 0 {
		for _, noSJ := range req.DaftarNoSJ {
			cleanSJ := strings.TrimSpace(noSJ)
			if cleanSJ == "" {
				continue
			}
			var noBTT string
			database.Table("public.opr_t_transportlspb").
				Select("TRIM(COALESCE(nomorbtt, ''))").
				Where("TRIM(dn_od_sj) = ?", cleanSJ).
				Limit(1).
				Scan(&noBTT)
			itemsToSave = append(itemsToSave, SJPair{NoSJ: cleanSJ, NoBTT: noBTT})
		}
	}

	if len(itemsToSave) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Silakan pilih/centang minimal 1 Surat Jalan terlebih dahulu"})
		return
	}

	agenID := "001"
	if authAgen, exists := c.Get("agen_id"); exists && authAgen != nil && fmt.Sprintf("%v", authAgen) != "" {
		rawAgen := strings.TrimSpace(fmt.Sprintf("%v", authAgen))
		if len(rawAgen) < 3 {
			agenID = fmt.Sprintf("%03s", rawAgen)
		} else {
			agenID = rawAgen[:3]
		}
	}

	pembuatName := "SYSTEM"
	if authRealName, exists := c.Get("realname"); exists && authRealName != nil && strings.TrimSpace(fmt.Sprintf("%v", authRealName)) != "" {
		pembuatName = strings.ToUpper(strings.TrimSpace(fmt.Sprintf("%v", authRealName)))
	} else if authUser, exists := c.Get("username"); exists && authUser != nil && strings.TrimSpace(fmt.Sprintf("%v", authUser)) != "" {
		rawUser := strings.TrimSpace(fmt.Sprintf("%v", authUser))
		var dbRealName string
		database.Table("public.weblogin").
			Select("TRIM(COALESCE(realname, ''))").
			Where("LOWER(TRIM(username)) = LOWER(?)", rawUser).
			Limit(1).
			Scan(&dbRealName)

		if dbRealName != "" {
			pembuatName = strings.ToUpper(dbRealName)
		} else {
			pembuatName = strings.ToUpper(rawUser)
		}
	}

	// Parse tanggal pengembalian (format YYYY-MM-DD) untuk membentuk ekor MMYY + "SJ"
	tglPengembalian, errTgl := time.Parse("2006-01-02", strings.TrimSpace(req.Tanggal))
	if errTgl != nil {
		tglPengembalian = time.Now()
	}
	ekor := fmt.Sprintf("%02d%02dSJ", int(tglPengembalian.Month()), tglPengembalian.Year()%100)

	invYN := strings.ToUpper(strings.TrimSpace(req.InvYN))
	if invYN != "Y" {
		invYN = "N"
	}
	lampDO := strings.TrimSpace(req.LampDO)
	if lampDO == "" {
		lampDO = "0"
	}

	// Pastikan kolom pendukung invyn & lampdo tersedia jika belum ada
	database.Exec(`ALTER TABLE public.mkt_t_kembalisj_h ADD COLUMN IF NOT EXISTS mkt_t_kembalisj_invyn VARCHAR(5) DEFAULT 'N'`)
	database.Exec(`ALTER TABLE public.mkt_t_kembalisj_h ADD COLUMN IF NOT EXISTS mkt_t_kembalisj_lampdo VARCHAR(10) DEFAULT '0'`)

	tx := database.Begin()

	var lastUrut struct {
		Urut string
	}
	tx.Raw(`
		SELECT SUBSTRING(mkt_t_kembalisj_id, 4, 6) AS urut 
		FROM public.mkt_t_kembalisj_h 
		WHERE LEFT(mkt_t_kembalisj_id, 3) = ? AND RIGHT(mkt_t_kembalisj_id, 6) = ? 
		ORDER BY SUBSTRING(mkt_t_kembalisj_id, 4, 6) DESC 
		LIMIT 1
	`, agenID, ekor).Scan(&lastUrut)

	counter := 1
	if lastUrut.Urut != "" {
		if val, err := strconv.Atoi(lastUrut.Urut); err == nil {
			counter = val + 1
		}
	}
	keID := fmt.Sprintf("%s%06d%s", agenID, counter, ekor)

	insertH := `
		INSERT INTO public.mkt_t_kembalisj_h 
			(mkt_t_kembalisj_id, mkt_t_kembalisj_custid, mkt_t_kembalisj_tanggal, mkt_t_kembalisj_keterangan, mkt_t_kembalisj_invyn, mkt_t_kembalisj_lampdo, mkt_t_kembalisj_updateid, mkt_t_kembalisj_updatetime, mkt_t_kembalisj_aktifyn) 
		VALUES 
			(?, ?, ?::timestamp, ?, ?, ?, ?, CURRENT_TIMESTAMP, 'Y')
	`
	if err := tx.Exec(insertH, keID, strings.TrimSpace(req.CustomerID), tglPengembalian.Format("2006-01-02")+" 00:00:00", strings.ToUpper(strings.TrimSpace(req.Keterangan)), invYN, lampDO, pembuatName).Error; err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal simpan header: " + err.Error()})
		return
	}

	for _, item := range itemsToSave {
		noSJ := strings.TrimSpace(item.NoSJ)
		noBTT := strings.TrimSpace(item.NoBTT)
		if noSJ == "" {
			continue
		}

		if noBTT == "" {
			tx.Table("public.opr_t_transportlspb").
				Select("TRIM(COALESCE(nomorbtt, ''))").
				Where("TRIM(dn_od_sj) = ?", noSJ).
				Limit(1).
				Scan(&noBTT)
		}

		// Cek apakah SJ ini sudah tercatat di pengembalian yang masih aktif
		var existingDocID string
		tx.Raw(`
			SELECT TRIM(d.mkt_t_kembalisj_id_h)
			FROM public.mkt_t_kembalisj_d d
			JOIN public.mkt_t_kembalisj_h h ON TRIM(h.mkt_t_kembalisj_id) = TRIM(d.mkt_t_kembalisj_id_h)
			WHERE TRIM(d.mkt_t_kembalisj_nosj) = ?
			  AND COALESCE(h.mkt_t_kembalisj_aktifyn, 'Y') = 'Y'
			LIMIT 1
		`, noSJ).Scan(&existingDocID)

		if existingDocID != "" {
			tx.Rollback()
			c.JSON(http.StatusConflict, gin.H{
				"status":  "error",
				"message": fmt.Sprintf("No. Surat Jalan %s sudah pernah dibuatkan pengembalian dengan No: %s", noSJ, existingDocID),
			})
			return
		}

		// Bersihkan jika ada sisa record lama yang sudah tidak aktif/yatim agar tidak kena pkey duplicate
		// Validasi kelengkapan Tanggal Diterima & Nama Penerima di LSPB
		var cekPOD struct {
			TglDiterima  string `gorm:"column:tgl_diterima"`
			NamaPenerima string `gorm:"column:nama_penerima"`
		}
		tx.Raw(`
			SELECT 
				COALESCE(NULLIF(TRIM(tanggal_diterima::text), ''), '') AS tgl_diterima,
				COALESCE(NULLIF(TRIM(nama_penerima), ''), '') AS nama_penerima
			FROM public.opr_t_transportlspb
			WHERE TRIM(dn_od_sj) = ?
			LIMIT 1
		`, noSJ).Scan(&cekPOD)

		if cekPOD.TglDiterima == "" || cekPOD.TglDiterima == "-" || cekPOD.NamaPenerima == "" || cekPOD.NamaPenerima == "-" {
			tx.Rollback()
			c.JSON(http.StatusBadRequest, gin.H{
				"status":  "error",
				"message": fmt.Sprintf("No. Surat Jalan %s belum bisa dikembalikan karena Tanggal Diterima dan Nama Penerima belum lengkap!", noSJ),
			})
			return
		}

		// Bersihkan jika ada sisa record lama yang sudah tidak aktif/yatim agar tidak kena pkey duplicate
		tx.Exec(`DELETE FROM public.mkt_t_kembalisj_d WHERE TRIM(mkt_t_kembalisj_nosj) = ?`, noSJ)

		insertD := `
			INSERT INTO public.mkt_t_kembalisj_d 
				(mkt_t_kembalisj_id_h, mkt_t_kembalisj_nosj, mkt_t_kembalisj_btt) 
			VALUES 
				(?, ?, ?)
		`

		if err := tx.Exec(insertD, keID, noSJ, noBTT).Error; err != nil {
			tx.Rollback()
			c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal simpan detail SJ: " + err.Error()})
			return
		}

		updateLSPB := `
			UPDATE public.opr_t_transportlspb 
			SET spb_id = ?, tanggal_dokumenkembali = ?::timestamp 
			WHERE TRIM(dn_od_sj) = ?
		`
		tx.Exec(updateLSPB, keID, tglPengembalian.Format("2006-01-02")+" 00:00:00", noSJ)
	}

	tx.Commit()

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": fmt.Sprintf("Pengembalian Surat Jalan berhasil dibuat dengan No: %s", keID),
		"spb_id":  keID,
	})
}

// 4. BATALKAN / HAPUS PENGEMBALIAN SURAT JALAN
func DeleteKembaliSJ(c *gin.Context) {
	database := getDynamicDB(c)

	idSJ := strings.TrimSpace(c.Param("id"))
	if idSJ == "" {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "ID Pengembalian wajib diisi"})
		return
	}

	tx := database.Begin()
	tx.Exec("UPDATE public.opr_t_transportlspb SET spb_id = NULL, tanggal_dokumenkembali = NULL WHERE TRIM(spb_id) = ?", idSJ)
	tx.Exec("DELETE FROM public.mkt_t_kembalisj_d WHERE TRIM(mkt_t_kembalisj_id_h) = ?", idSJ)
	tx.Exec("DELETE FROM public.mkt_t_kembalisj_h WHERE TRIM(mkt_t_kembalisj_id) = ?", idSJ)
	tx.Commit()

	c.JSON(http.StatusOK, gin.H{"status": "success", "message": fmt.Sprintf("Pengembalian %s berhasil dibatalkan", idSJ)})
}

// GET /marketing/outstanding-sj/:customer_id (Kompatibilitas route lama)
func GetOutstandingSJ(c *gin.Context) {
	database := getDynamicDB(c)
	customerID := strings.TrimSpace(c.Param("customer_id"))
	if customerID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Customer ID wajib diisi"})
		return
	}

	type SJItem struct {
		NoSJ string `json:"mkt_t_kembalisj_nosj"`
	}

	var results []SJItem
	err := database.Table("public.opr_t_transportlspb").
		Select("DISTINCT TRIM(dn_od_sj) AS mkt_t_kembalisj_nosj").
		Where("TRIM(customerid) = ? AND (spb_id IS NULL OR TRIM(spb_id) = '' OR UPPER(TRIM(spb_id)) = 'NULL')", customerID).
		Where("dn_od_sj IS NOT NULL AND TRIM(dn_od_sj) <> ''").
		Order("mkt_t_kembalisj_nosj ASC").
		Scan(&results).Error

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status": "success",
		"data":   results,
	})
}

// POST /marketing/kembali-sj/add (Kompatibilitas route lama)
func CreateKembaliSJAdd(c *gin.Context) {
	CreateKembaliSJ(c)
}

// 5. GET DETAIL & DATA PRINT PENGEMBALIAN SURAT JALAN (SESUAI mkt_t_kembaliSJ_print.asp)
func GetKembaliSJDetail(c *gin.Context) {
	database := getDynamicDB(c)

	idSJ := strings.TrimSpace(c.Param("id"))
	if idSJ == "" {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Nomor Pengembalian wajib diisi"})
		return
	}

	agenID := "001"
	if authAgen, exists := c.Get("agen_id"); exists && authAgen != nil && fmt.Sprintf("%v", authAgen) != "" {
		rawAgen := strings.TrimSpace(fmt.Sprintf("%v", authAgen))
		if len(rawAgen) < 3 {
			agenID = fmt.Sprintf("%03s", rawAgen)
		} else {
			agenID = rawAgen[:3]
		}
	}

	// Info Cabang Header (GLB_M_Agen) - aman untuk variasi nama kolom telepon
	var agen struct {
		AgenNama   string `json:"agen_nama"`
		AgenAlamat string `json:"agen_alamat"`
		AgenKota   string `json:"agen_kota"`
		AgenPhone1 string `json:"agen_phone1"`
		AgenPhone2 string `json:"agen_phone2"`
	}
	database.Raw(`
		SELECT 
			COALESCE(to_jsonb(a)->>'agen_nama', 'DLI PUSAT') AS agen_nama,
			COALESCE(to_jsonb(a)->>'agen_alamat', '') AS agen_alamat,
			COALESCE(to_jsonb(a)->>'agen_kota', '') AS agen_kota,
			COALESCE(
				NULLIF(to_jsonb(a)->>'agen_phone1', ''),
				NULLIF(to_jsonb(a)->>'agen_phone', ''),
				NULLIF(to_jsonb(a)->>'agen_telp', ''),
				''
			) AS agen_phone1,
			COALESCE(to_jsonb(a)->>'agen_phone2', '') AS agen_phone2
		FROM public.glb_m_agen a
		WHERE TRIM(agen_id::text) = ? OR TRIM(agen_id::text) = TRIM(LEADING '0' FROM ?)
		LIMIT 1
	`, agenID, agenID).Scan(&agen)

	// Header Pengembalian SJ (Wajib pakai tag gorm:"column:..." agar GORM tidak salah baca nama kolom)
	var header struct {
		ID              string `json:"mkt_t_kembalisj_id" gorm:"column:mkt_t_kembalisj_id"`
		CustID          string `json:"mkt_t_kembalisj_custid" gorm:"column:mkt_t_kembalisj_custid"`
		CustName        string `json:"cust_name" gorm:"column:cust_name"`
		CustEmail       string `json:"cust_email" gorm:"column:cust_email"`
		Tanggal         string `json:"mkt_t_kembalisj_tanggal" gorm:"column:mkt_t_kembalisj_tanggal"`
		Keterangan      string `json:"mkt_t_kembalisj_keterangan" gorm:"column:mkt_t_kembalisj_keterangan"`
		InvYN           string `json:"inv_yn" gorm:"column:inv_yn"`
		LampDO          string `json:"lamp_do" gorm:"column:lamp_do"`
		UpdateID        string `json:"mkt_t_kembalisj_updateid" gorm:"column:mkt_t_kembalisj_updateid"`
		DiterimaOleh    string `json:"mkt_t_kembalisj_diterima" gorm:"column:mkt_t_kembalisj_diterima"`
		TanggalDiterima string `json:"mkt_t_kembalisj_tanggalditerima" gorm:"column:mkt_t_kembalisj_tanggalditerima"`
		AktifYN         string `json:"mkt_t_kembalisj_aktifyn" gorm:"column:mkt_t_kembalisj_aktifyn"`
	}

	errH := database.Raw(`
		SELECT 
			TRIM(h.mkt_t_kembalisj_id) AS mkt_t_kembalisj_id,
			TRIM(COALESCE(h.mkt_t_kembalisj_custid, '')) AS mkt_t_kembalisj_custid,
			COALESCE(TRIM(c.cust_name), '-') AS cust_name,
			COALESCE(TRIM(c.cust_email), '') AS cust_email,
			COALESCE(TO_CHAR(h.mkt_t_kembalisj_tanggal, 'YYYY-MM-DD'), '') AS mkt_t_kembalisj_tanggal,
			COALESCE(h.mkt_t_kembalisj_keterangan, '') AS mkt_t_kembalisj_keterangan,
			COALESCE(to_jsonb(h)->>'mkt_t_kembalisj_invyn', to_jsonb(h)->>'inv_yesno', 'N') AS inv_yn,
			COALESCE(to_jsonb(h)->>'mkt_t_kembalisj_lampdo', to_jsonb(h)->>'ketdoorig', '0') AS lamp_do,
			COALESCE(NULLIF(TRIM(u.realname), ''), NULLIF(TRIM(h.mkt_t_kembalisj_updateid), ''), '-') AS mkt_t_kembalisj_updateid,
			COALESCE(h.mkt_t_kembalisj_diterima, '') AS mkt_t_kembalisj_diterima,
			COALESCE(TO_CHAR(h.mkt_t_kembalisj_tanggalditerima, 'YYYY-MM-DD'), '') AS mkt_t_kembalisj_tanggalditerima,
			COALESCE(h.mkt_t_kembalisj_aktifyn, 'Y') AS mkt_t_kembalisj_aktifyn
		FROM public.mkt_t_kembalisj_h h
		LEFT JOIN public.mkt_m_customer c ON TRIM(h.mkt_t_kembalisj_custid) = TRIM(c.cust_id)
		LEFT JOIN public.weblogin u ON LOWER(TRIM(u.username)) = LOWER(TRIM(h.mkt_t_kembalisj_updateid))
		WHERE TRIM(h.mkt_t_kembalisj_id) = ?
		LIMIT 1
	`, idSJ).Scan(&header).Error

	if errH != nil || header.ID == "" {
		c.JSON(http.StatusNotFound, gin.H{"status": "error", "message": "Data pengembalian tidak ditemukan"})
		return
	}

	// Detail SJ (Sesuai query detail_cmd pada mkt_t_kembaliSJ_print.asp)
	type DetailRow struct {
		NoSJ         string  `json:"no_sj"`
		NoBTT        string  `json:"no_btt"`
		TujuanNama   string  `json:"tujuan_nama"`
		Colly        int     `json:"colly"`
		Berat        float64 `json:"berat"`
		Volume       string  `json:"volume"`
		BeratVol     float64 `json:"berat_vol"`
		NamaPenerima string  `json:"nama_penerima"`
		TglDiterima  string  `json:"tgl_diterima"`
		TglKirim     string  `json:"tgl_kirim"`
		CustomerName string  `json:"customer_name"`
		Inv          string  `json:"inv"`
		Grn          string  `json:"grn"`
	}

	var details []DetailRow
	database.Raw(`
		SELECT 
			TRIM(d.mkt_t_kembalisj_nosj) AS no_sj,
			COALESCE(NULLIF(TRIM(t.nomorbtt), ''), TRIM(d.mkt_t_kembalisj_btt), '') AS no_btt,
			COALESCE(NULLIF(TRIM(e.bttt_tujuannama), ''), '-') AS tujuan_nama,
			COALESCE(e.bttt_jmlunit, 1) AS colly,
			COALESCE(e.bttt_berat, 0) AS berat,
			COALESCE(NULLIF(TRIM(e.bttt_ukuran::text), ''), '0') AS volume,
			COALESCE(e.bttt_beratvol, 0) AS berat_vol,
			COALESCE(NULLIF(TRIM(t.nama_penerima), ''), '') AS nama_penerima,
			COALESCE(NULLIF(SPLIT_PART(COALESCE(t.tanggal_diterima::text, ''), ' ', 1), ''), '') AS tgl_diterima,
			COALESCE(TO_CHAR(e.bttt_tanggal, 'DD/MM/YYYY'), '') AS tgl_kirim,
			COALESCE(TRIM(c.cust_name), '-') AS customer_name,
			COALESCE(to_jsonb(t)->>'inv', 'N') AS inv,
			COALESCE(to_jsonb(t)->>'grn', 'N') AS grn
		FROM public.mkt_t_kembalisj_d d
		LEFT JOIN public.opr_t_transportlspb t ON TRIM(t.dn_od_sj) = TRIM(d.mkt_t_kembalisj_nosj)
		LEFT JOIN public.mkt_t_econote e ON UPPER(TRIM(e.bttt_id::text)) = UPPER(TRIM(COALESCE(NULLIF(t.nomorbtt, ''), d.mkt_t_kembalisj_btt, '')))
		LEFT JOIN public.mkt_m_customer c ON TRIM(c.cust_id) = COALESCE(NULLIF(TRIM(e.bttt_asalcustid), ''), TRIM(t.customerid))
		WHERE TRIM(d.mkt_t_kembalisj_id_h) = ?
		ORDER BY COALESCE(NULLIF(TRIM(t.nomorbtt), ''), TRIM(d.mkt_t_kembalisj_btt), '') ASC, TRIM(d.mkt_t_kembalisj_nosj) ASC
	`, idSJ).Scan(&details)

	configDB := getConfigDB(c)
	var configTo, configCC string
	configDB.Raw(`
		SELECT COALESCE(set_varvalue, '') 
		FROM public.glb_m_param 
		WHERE LOWER(TRIM(set_varname)) = 'email_kembalisj_to' 
		ORDER BY set_updatetime DESC NULLS LAST LIMIT 1
	`).Scan(&configTo)

	configDB.Raw(`
		SELECT COALESCE(set_varvalue, '') 
		FROM public.glb_m_param 
		WHERE LOWER(TRIM(set_varname)) = 'email_kembalisj_cc' 
		ORDER BY set_updatetime DESC NULLS LAST LIMIT 1
	`).Scan(&configCC)

	defaultEmailTo := strings.TrimSpace(configTo)
	if defaultEmailTo == "" || strings.EqualFold(defaultEmailTo, "CUSTOMER") {
		defaultEmailTo = header.CustEmail
	}

	c.JSON(http.StatusOK, gin.H{
		"status":           "success",
		"agen":             agen,
		"header":           header,
		"details":          details,
		"default_email_to": defaultEmailTo,
		"default_email_cc": strings.TrimSpace(configCC),
	})
}

// 6. UPDATE / EDIT PENGEMBALIAN SURAT JALAN
func UpdateKembaliSJ(c *gin.Context) {
	database := getDynamicDB(c)

	idSJ := strings.TrimSpace(c.Param("id"))
	if idSJ == "" {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Nomor Pengembalian wajib diisi"})
		return
	}

	var req CreateKembaliSJReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Format data tidak valid: " + err.Error()})
		return
	}

	if len(req.ListSJ) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Minimal harus ada 1 Nomor Surat Jalan"})
		return
	}

	pembuatName := "SYSTEM"
	if authRealName, exists := c.Get("realname"); exists && authRealName != nil && strings.TrimSpace(fmt.Sprintf("%v", authRealName)) != "" {
		pembuatName = strings.ToUpper(strings.TrimSpace(fmt.Sprintf("%v", authRealName)))
	} else if authUser, exists := c.Get("username"); exists && authUser != nil && strings.TrimSpace(fmt.Sprintf("%v", authUser)) != "" {
		rawUser := strings.TrimSpace(fmt.Sprintf("%v", authUser))
		var dbRealName string
		database.Table("public.weblogin").
			Select("TRIM(COALESCE(realname, ''))").
			Where("LOWER(TRIM(username)) = LOWER(?)", rawUser).
			Limit(1).
			Scan(&dbRealName)

		if dbRealName != "" {
			pembuatName = strings.ToUpper(dbRealName)
		} else {
			pembuatName = strings.ToUpper(rawUser)
		}
	}

	tglPengembalian, errTgl := time.Parse("2006-01-02", strings.TrimSpace(req.Tanggal))
	if errTgl != nil {
		tglPengembalian = time.Now()
	}

	invYN := strings.ToUpper(strings.TrimSpace(req.InvYN))
	if invYN != "Y" {
		invYN = "N"
	}
	lampDO := strings.TrimSpace(req.LampDO)
	if lampDO == "" {
		lampDO = "0"
	}

	tx := database.Begin()

	// Update Header
	errH := tx.Exec(`
		UPDATE public.mkt_t_kembalisj_h
		SET mkt_t_kembalisj_custid = ?,
			mkt_t_kembalisj_tanggal = ?::timestamp,
			mkt_t_kembalisj_keterangan = ?,
			mkt_t_kembalisj_invyn = ?,
			mkt_t_kembalisj_lampdo = ?,
			mkt_t_kembalisj_updateid = ?,
			mkt_t_kembalisj_updatetime = CURRENT_TIMESTAMP
		WHERE TRIM(mkt_t_kembalisj_id) = ?
	`, strings.TrimSpace(req.CustomerID), tglPengembalian.Format("2006-01-02")+" 00:00:00", strings.ToUpper(strings.TrimSpace(req.Keterangan)), invYN, lampDO, pembuatName, idSJ).Error

	if errH != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal update header: " + errH.Error()})
		return
	}

	// Reset spb_id lama di LSPB & hapus detail lama
	tx.Exec(`UPDATE public.opr_t_transportlspb SET spb_id = NULL, tanggal_dokumenkembali = NULL WHERE TRIM(spb_id) = ?`, idSJ)
	tx.Exec(`DELETE FROM public.mkt_t_kembalisj_d WHERE TRIM(mkt_t_kembalisj_id_h) = ?`, idSJ)

	// Insert ulang detail baru
	for _, item := range req.ListSJ {
		noSJ := strings.TrimSpace(item.NoSJ)
		noBTT := strings.TrimSpace(item.NoBTT)
		if noSJ == "" {
			continue
		}
		if noBTT == "" {
			tx.Table("public.opr_t_transportlspb").
				Select("TRIM(COALESCE(nomorbtt, ''))").
				Where("TRIM(dn_od_sj) = ?", noSJ).
				Limit(1).
				Scan(&noBTT)
		}

		tx.Exec(`DELETE FROM public.mkt_t_kembalisj_d WHERE TRIM(mkt_t_kembalisj_nosj) = ?`, noSJ)
		if errD := tx.Exec(`
			INSERT INTO public.mkt_t_kembalisj_d (mkt_t_kembalisj_id_h, mkt_t_kembalisj_nosj, mkt_t_kembalisj_btt)
			VALUES (?, ?, ?)
		`, idSJ, noSJ, noBTT).Error; errD != nil {
			tx.Rollback()
			c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal update detail SJ: " + errD.Error()})
			return
		}

		tx.Exec(`
			UPDATE public.opr_t_transportlspb 
			SET spb_id = ?, tanggal_dokumenkembali = ?::timestamp 
			WHERE TRIM(dn_od_sj) = ?
		`, idSJ, tglPengembalian.Format("2006-01-02")+" 00:00:00", noSJ)
	}

	tx.Commit()
	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": fmt.Sprintf("Data Pengembalian Surat Jalan %s berhasil diperbarui!", idSJ),
	})
}

// 7. SEND EMAIL PENGEMBALIAN SURAT JALAN KE CUSTOMER (DENGAN ATTACHMENT EXCEL + HTML BODY)
func SendEmailKembaliSJ(c *gin.Context) {
	database := getDynamicDB(c)

	var req struct {
		ID      string `json:"id" binding:"required"`
		ToEmail string `json:"to_email"`
		CCEmail string `json:"cc_email"`
		Subject string `json:"subject"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "ID Pengembalian wajib diisi"})
		return
	}

	configDB := getConfigDB(c)
	getParam := func(varName, envFallback string) string {
		var val string
		configDB.Raw(`
			SELECT COALESCE(set_varvalue, '') 
			FROM public.glb_m_param 
			WHERE LOWER(TRIM(set_varname)) = LOWER(TRIM(?))
			ORDER BY set_updatetime DESC NULLS LAST LIMIT 1
		`, varName).Scan(&val)
		val = strings.TrimSpace(val)
		if val != "" {
			return val
		}
		return strings.TrimSpace(os.Getenv(envFallback))
	}

	var header struct {
		ID         string `gorm:"column:id"`
		CustName   string `gorm:"column:cust_name"`
		CustEmail  string `gorm:"column:cust_email"`
		Tanggal    string `gorm:"column:tanggal"`
		Keterangan string `gorm:"column:keterangan"`
		UpdateID   string `gorm:"column:update_id"`
	}

	database.Raw(`
		SELECT 
			TRIM(h.mkt_t_kembalisj_id) AS id,
			COALESCE(TRIM(c.cust_name), '-') AS cust_name,
			COALESCE(TRIM(c.cust_email), '') AS cust_email,
			COALESCE(TO_CHAR(h.mkt_t_kembalisj_tanggal, 'DD/MM/YYYY'), '-') AS tanggal,
			COALESCE(h.mkt_t_kembalisj_keterangan, '-') AS keterangan,
			COALESCE(NULLIF(TRIM(u.realname), ''), NULLIF(TRIM(h.mkt_t_kembalisj_updateid), ''), '-') AS update_id
		FROM public.mkt_t_kembalisj_h h
		LEFT JOIN public.mkt_m_customer c ON TRIM(h.mkt_t_kembalisj_custid) = TRIM(c.cust_id)
		LEFT JOIN public.weblogin u ON LOWER(TRIM(u.username)) = LOWER(TRIM(h.mkt_t_kembalisj_updateid))
		WHERE TRIM(h.mkt_t_kembalisj_id) = ?
		LIMIT 1
	`, strings.TrimSpace(req.ID)).Scan(&header)

	toEmail := strings.TrimSpace(req.ToEmail)
	if toEmail == "" {
		cfgTo := getParam("Email_KembaliSJ_To", "")
		if cfgTo != "" && !strings.EqualFold(cfgTo, "CUSTOMER") {
			toEmail = cfgTo
		} else {
			toEmail = header.CustEmail
		}
	}
	if toEmail == "" {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Alamat email tujuan (TO) kosong. Isi manual atau atur 'Email_KembaliSJ_To' di Manajemen Konfigurasi."})
		return
	}

	ccEmail := strings.TrimSpace(req.CCEmail)
	if ccEmail == "" {
		ccEmail = getParam("Email_KembaliSJ_CC", "")
	}

	type EmailDetailRow struct {
		NoSJ         string
		NoBTT        string
		TujuanNama   string
		Colly        int
		Berat        float64
		NamaPenerima string
		TglDiterima  string
	}
	var rows []EmailDetailRow
	database.Raw(`
		SELECT 
			TRIM(d.mkt_t_kembalisj_nosj) AS no_sj,
			COALESCE(NULLIF(TRIM(t.nomorbtt), ''), TRIM(d.mkt_t_kembalisj_btt), '-') AS no_btt,
			COALESCE(NULLIF(TRIM(e.bttt_tujuannama), ''), '-') AS tujuan_nama,
			COALESCE(e.bttt_jmlunit, 1) AS colly,
			COALESCE(e.bttt_berat, 0) AS berat,
			COALESCE(NULLIF(TRIM(t.nama_penerima), ''), '-') AS nama_penerima,
			COALESCE(NULLIF(SPLIT_PART(COALESCE(t.tanggal_diterima::text, ''), ' ', 1), ''), '-') AS tgl_diterima
		FROM public.mkt_t_kembalisj_d d
		LEFT JOIN public.opr_t_transportlspb t ON TRIM(t.dn_od_sj) = TRIM(d.mkt_t_kembalisj_nosj)
		LEFT JOIN public.mkt_t_econote e ON UPPER(TRIM(e.bttt_id::text)) = UPPER(TRIM(COALESCE(NULLIF(t.nomorbtt, ''), d.mkt_t_kembalisj_btt, '')))
		WHERE TRIM(d.mkt_t_kembalisj_id_h) = ?
		ORDER BY no_btt ASC, no_sj ASC
	`, strings.TrimSpace(req.ID)).Scan(&rows)

	subject := strings.TrimSpace(req.Subject)
	if subject == "" {
		subject = fmt.Sprintf("Pengembalian Surat Jalan Customer - %s (%s)", header.ID, header.CustName)
	}

	// 1. Susun baris tabel untuk Body Email & Attachment Excel
	// 1. Susun baris tabel untuk Body Email & Attachment Excel (Tanpa Colly & Berat)
	var trEmailHTML strings.Builder
	var trExcelHTML strings.Builder

	for i, r := range rows {
		diterimaStr := "-"
		if r.NamaPenerima != "" && r.NamaPenerima != "-" {
			if r.TglDiterima != "" && r.TglDiterima != "-" {
				diterimaStr = fmt.Sprintf("%s (%s)", r.NamaPenerima, r.TglDiterima)
			} else {
				diterimaStr = r.NamaPenerima
			}
		}

		// Baris untuk Body Email (5 Kolom: No, No. Surat Jalan, No. BTT, Tujuan Kepada, Diterima Oleh)
		trEmailHTML.WriteString(fmt.Sprintf(`
			<tr>
				<td style="border:1px solid #cbd5e1;padding:6px;text-align:center;">%d</td>
				<td style="border:1px solid #cbd5e1;padding:6px;font-family:monospace;">%s</td>
				<td style="border:1px solid #cbd5e1;padding:6px;font-family:monospace;">%s</td>
				<td style="border:1px solid #cbd5e1;padding:6px;">%s</td>
				<td style="border:1px solid #cbd5e1;padding:6px;">%s</td>
			</tr>
		`, i+1, r.NoSJ, r.NoBTT, r.TujuanNama, diterimaStr))

		// Baris untuk File Attachment Excel (6 Kolom: No, No. Surat Jalan, No. BTT, Tujuan Kepada, Diterima Oleh, Remarks)
		trExcelHTML.WriteString(fmt.Sprintf(`
			<tr>
				<td style="border:1px solid #94a3b8;padding:5px;text-align:center;">%d</td>
				<td style="border:1px solid #94a3b8;padding:5px;mso-number-format:'\@';font-weight:bold;">%s</td>
				<td style="border:1px solid #94a3b8;padding:5px;mso-number-format:'\@';">%s</td>
				<td style="border:1px solid #94a3b8;padding:5px;">%s</td>
				<td style="border:1px solid #94a3b8;padding:5px;">%s</td>
				<td style="border:1px solid #94a3b8;padding:5px;"></td>
			</tr>
		`, i+1, r.NoSJ, r.NoBTT, r.TujuanNama, diterimaStr))
	}

	// 2. HTML Body Email
	htmlBody := fmt.Sprintf(`
		<div style="font-family:Arial,sans-serif;font-size:13px;color:#1e293b;">
			<h2 style="color:#0f172a;margin-bottom:4px;">PENGEMBALIAN SURAT JALAN CUSTOMER</h2>
			<p style="margin-top:0;color:#64748b;">PT. Dakota Lintas Buana / Dakota Logistik Indonesia</p>
			<table style="margin-bottom:14px;font-size:13px;">
				<tr><td><b>No. Pengembalian</b></td><td>: %s</td></tr>
				<tr><td><b>Tanggal</b></td><td>: %s</td></tr>
				<tr><td><b>Customer</b></td><td>: %s</td></tr>
				<tr><td><b>Keterangan</b></td><td>: %s</td></tr>
			</table>
			<table style="width:100%%;border-collapse:collapse;font-size:12px;">
				<thead>
					<tr style="background:#1e293b;color:#fff;">
						<th style="border:1px solid #1e293b;padding:7px;">No</th>
						<th style="border:1px solid #1e293b;padding:7px;">No. Surat Jalan</th>
						<th style="border:1px solid #1e293b;padding:7px;">No. BTT</th>
						<th style="border:1px solid #1e293b;padding:7px;">Tujuan Kepada</th>
						<th style="border:1px solid #1e293b;padding:7px;">Diterima Oleh</th>
					</tr>
				</thead>
				<tbody>%s</tbody>
			</table>
			<p style="margin-top:14px;font-size:12px;color:#0f172a;">
				<i>* Lampiran file Excel (<b>PENGEMBALIAN_SJ_%s.xls</b>) telah disertakan pada email ini.</i>
			</p>
			<p style="margin-top:10px;font-size:12px;color:#475569;">Dibuat oleh: <b>%s</b></p>
		</div>
	`, header.ID, header.Tanggal, header.CustName, header.Keterangan, trEmailHTML.String(), header.ID, header.UpdateID)

	// 3. Konten File Excel (.xls) untuk Attachment
	excelContent := fmt.Sprintf("\ufeff"+`
		<html xmlns:o="urn:schemas-microsoft-com:office:office"
		      xmlns:x="urn:schemas-microsoft-com:office:excel"
		      xmlns="http://www.w3.org/TR/REC-html40">
		<head>
			<meta charset="UTF-8" />
			<style>
				table { border-collapse: collapse; font-family: Arial, sans-serif; font-size: 11px; }
				th { background-color: #1e293b; color: #ffffff; font-weight: bold; border: 1px solid #334155; padding: 6px; }
				td { padding: 5px; }
			</style>
		</head>
		<body>
			<table>
				<tr><td colspan="6" style="font-size:14px;font-weight:bold;">PENGEMBALIAN SURAT JALAN CUSTOMER</td></tr>
				<tr><td colspan="6" style="font-size:11px;">PT. Dakota Lintas Buana / Dakota Logistik Indonesia</td></tr>
				<tr><td colspan="6"></td></tr>
				<tr><td><b>No. Pengembalian</b></td><td colspan="5" style="mso-number-format:'\@';">: %s</td></tr>
				<tr><td><b>Tanggal</b></td><td colspan="5" style="mso-number-format:'\@';">: %s</td></tr>
				<tr><td><b>Customer</b></td><td colspan="5">: %s</td></tr>
				<tr><td><b>Keterangan</b></td><td colspan="5">: %s</td></tr>
				<tr><td colspan="6"></td></tr>
				<thead>
					<tr>
						<th>No</th>
						<th>No. Surat Jalan</th>
						<th>No. BTT</th>
						<th>Tujuan Kepada</th>
						<th>Diterima Oleh</th>
						<th>Remarks</th>
					</tr>
				</thead>
				<tbody>
					%s
				</tbody>
				<tfoot>
					<tr style="background-color:#f1f5f9;font-weight:bold;">
						<td colspan="6" style="border:1px solid #94a3b8;padding:6px;text-align:center;">TOTAL: %d DOKUMEN</td>
					</tr>
				</tfoot>
			</table>
		</body>
		</html>
	`, header.ID, header.Tanggal, header.CustName, header.Keterangan, trExcelHTML.String(), len(rows))

	smtpHost := getParam("SMTP_Host", "SMTP_HOST")
	smtpPort := getParam("SMTP_Port", "SMTP_PORT")
	smtpUser := getParam("SMTP_User", "SMTP_USER")
	smtpPass := getParam("SMTP_Pass", "SMTP_PASS")

	if smtpHost == "" || smtpUser == "" || smtpPass == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"status":  "error",
			"message": "Konfigurasi SMTP belum lengkap. Silakan atur SMTP_Host, SMTP_Port, SMTP_User, dan SMTP_Pass di menu Settings -> Manajemen Konfigurasi.",
		})
		return
	}
	if smtpPort == "" {
		smtpPort = "587"
	}

	var recipients []string
	for _, addr := range strings.Split(toEmail, ",") {
		if clean := strings.TrimSpace(addr); clean != "" {
			recipients = append(recipients, clean)
		}
	}
	if ccEmail != "" {
		for _, addr := range strings.Split(ccEmail, ",") {
			if clean := strings.TrimSpace(addr); clean != "" {
				recipients = append(recipients, clean)
			}
		}
	}

	// 4. Susun MIME Multipart (HTML Body + Attachment Excel)
	boundary := fmt.Sprintf("DLI_BOUNDARY_%d", time.Now().UnixNano())
	fileName := fmt.Sprintf("PENGEMBALIAN_SJ_%s.xls", header.ID)
	fromName := getParam("SMTP_From_Name", "SMTP_FROM_NAME")
	if fromName == "" {
		fromName = "Dakota Cargo"
	}

	var msgBuf bytes.Buffer
	msgBuf.WriteString(fmt.Sprintf("From: \"%s\" <%s>\r\n", fromName, smtpUser))
	msgBuf.WriteString(fmt.Sprintf("To: %s\r\n", toEmail))
	if ccEmail != "" {
		msgBuf.WriteString(fmt.Sprintf("Cc: %s\r\n", ccEmail))
	}
	msgBuf.WriteString(fmt.Sprintf("Subject: %s\r\n", subject))
	msgBuf.WriteString(fmt.Sprintf("Date: %s\r\n", time.Now().Format(time.RFC1123Z)))
	msgBuf.WriteString(fmt.Sprintf("Message-ID: <%d.%s@dakotacargo.co.id>\r\n", time.Now().UnixNano(), header.ID))
	msgBuf.WriteString("MIME-Version: 1.0\r\n")
	msgBuf.WriteString(fmt.Sprintf("Content-Type: multipart/mixed; boundary=\"%s\"\r\n\r\n", boundary))

	// Part 1: Body HTML
	msgBuf.WriteString(fmt.Sprintf("--%s\r\n", boundary))
	msgBuf.WriteString("Content-Type: text/html; charset=\"UTF-8\"\r\n")
	msgBuf.WriteString("Content-Transfer-Encoding: 8bit\r\n\r\n")
	msgBuf.WriteString(htmlBody)
	msgBuf.WriteString("\r\n\r\n")

	// Part 2: Attachment Excel (Base64 terlipat rapi per 76 karakter sesuai standar RFC 2045)
	msgBuf.WriteString(fmt.Sprintf("--%s\r\n", boundary))
	msgBuf.WriteString(fmt.Sprintf("Content-Type: application/vnd.ms-excel; name=\"%s\"\r\n", fileName))
	msgBuf.WriteString("Content-Transfer-Encoding: base64\r\n")
	msgBuf.WriteString(fmt.Sprintf("Content-Disposition: attachment; filename=\"%s\"\r\n\r\n", fileName))

	encodedExcel := base64.StdEncoding.EncodeToString([]byte(excelContent))
	for i := 0; i < len(encodedExcel); i += 76 {
		end := i + 76
		if end > len(encodedExcel) {
			end = len(encodedExcel)
		}
		msgBuf.WriteString(encodedExcel[i:end])
		msgBuf.WriteString("\r\n")
	}
	msgBuf.WriteString(fmt.Sprintf("\r\n--%s--\r\n", boundary))

	auth := smtp.PlainAuth("", smtpUser, smtpPass, smtpHost)
	addr := smtpHost + ":" + smtpPort
	msgBytes := msgBuf.Bytes()

	var sendErr error
	if smtpPort == "465" {
		tlsConfig := &tls.Config{
			InsecureSkipVerify: true,
			ServerName:         smtpHost,
		}
		dialer := &net.Dialer{Timeout: 15 * time.Second}
		conn, errDial := tls.DialWithDialer(dialer, "tcp", addr, tlsConfig)
		if errDial != nil {
			sendErr = fmt.Errorf("koneksi ke %s gagal/timeout (15s): %w", addr, errDial)
		} else {
			client, errClient := smtp.NewClient(conn, smtpHost)
			if errClient != nil {
				sendErr = errClient
			} else {
				defer client.Close()
				if errAuth := client.Auth(auth); errAuth != nil {
					sendErr = errAuth
				} else if errMail := client.Mail(smtpUser); errMail != nil {
					sendErr = errMail
				} else {
					for _, rcpt := range recipients {
						if errRcpt := client.Rcpt(rcpt); errRcpt != nil {
							sendErr = errRcpt
							break
						}
					}
					if sendErr == nil {
						w, errData := client.Data()
						if errData != nil {
							sendErr = errData
						} else {
							_, sendErr = w.Write(msgBytes)
							w.Close()
						}
					}
				}
				client.Quit()
			}
		}
	} else {
		// STARTTLS untuk port 587
		sendErr = smtp.SendMail(addr, auth, smtpUser, recipients, msgBytes)
	}

	if sendErr != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"status":  "error",
			"message": "Gagal mengirim email via SMTP: " + sendErr.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": fmt.Sprintf("Email Pengembalian Surat Jalan %s beserta lampiran Excel (%s) berhasil terkirim ke %s!", header.ID, fileName, toEmail),
	})
}
