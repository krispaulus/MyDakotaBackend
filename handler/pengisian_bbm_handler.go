package handler

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"dakotagroup/business-insight-be/db"
	"dakotagroup/business-insight-be/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// =========================================================================
// 1. LIST DATA PENGISIAN BBM + STATUS POSTING (JURNAL & KAS KELUAR)
// =========================================================================
func GetPengisianBBMList(c *gin.Context) {
	ptID, _ := c.Get("pt_id")
	ptStr := fmt.Sprintf("%v", ptID)
	if ptStr == "" || ptStr == "<nil>" {
		ptStr = "C"
	}
	database, ok := db.ResolveDB(ptStr)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Database tidak terhubung"})
		return
	}

	ptNama := getDynamicPTName(database, ptStr)

	tgla := strings.TrimSpace(c.Query("tgla"))
	tgle := strings.TrimSpace(c.Query("tgle"))
	agenID := strings.TrimSpace(c.Query("agen_id"))
	if agenID == "" {
		if tokenAgen, exists := c.Get("agen_id"); exists && tokenAgen != nil {
			val := strings.TrimSpace(fmt.Sprintf("%v", tokenAgen))
			if val != "" && val != "<nil>" {
				agenID = val
			}
		}
	}
	agenNama := strings.TrimSpace(c.Query("agen_nama"))
	noMobil := strings.TrimSpace(c.Query("no_mobil"))
	chkTgl := strings.TrimSpace(c.Query("chktgl"))

	var whereClauses []string
	var args []interface{}
	args = append(args, ptNama, getParamValue(database, "Disetujui_BBM", "Deni Arjianto"))

	if (chkTgl == "true" || chkTgl == "on") && tgla != "" && tgle != "" {
		whereClauses = append(whereClauses, "b.bbm_date >= ?::timestamp AND b.bbm_date < (?::date + INTERVAL '1 day')")
		args = append(args, tgla+" 00:00:00", tgle)
	}

	if agenID != "" {
		agenNoZero := strings.TrimLeft(agenID, "0")
		if agenNoZero == "" {
			agenNoZero = "0"
		}
		whereClauses = append(whereClauses, "LTRIM(TRIM(b.bbm_agenid::varchar), '0') = ?")
		args = append(args, agenNoZero)
	} else if agenNama != "" {
		whereClauses = append(whereClauses, "(UPPER(a.agen_nama) LIKE UPPER(?) OR UPPER(b.bbm_agenid) LIKE UPPER(?))")
		args = append(args, "%"+agenNama+"%", "%"+agenNama+"%")
	}

	if noMobil != "" {
		whereClauses = append(whereClauses, "UPPER(b.bbm_kendid) LIKE UPPER(?)")
		args = append(args, "%"+noMobil+"%")
	}

	filterSQL := ""
	if len(whereClauses) > 0 {
		filterSQL = " AND " + strings.Join(whereClauses, " AND ")
	}

	// STEP 1: Ambil 500 baris utama opr_t_isibbm secara cepat tanpa LATERAL subquery
	queryStr := fmt.Sprintf(`
		SELECT 
			? AS pt_nama,
			? AS disetujui_nama,
			COALESCE(NULLIF(TRIM(b.bbm_id), ''), '-') AS bbm_id,
			COALESCE(TRIM(b.bbm_agenid), '') AS bbm_agenid,
			TO_CHAR(b.bbm_date, 'YYYY-MM-DD HH24:MI:SS') AS bbm_date,
			COALESCE(TRIM(b.bbm_kendid), '-') AS bbm_kendid,
			COALESCE(b.bbm_km, 0) AS bbm_km,
			COALESCE(b.bbm_isi, 0) AS bbm_isi,
			COALESCE(b.bbm_harga, 0) AS bbm_harga,
			COALESCE(TRIM(b.bbm_voucherid), '-') AS bbm_voucherid,
			COALESCE(a.agen_nama, TRIM(b.bbm_agenid), '-') AS agen_nama,
			COALESCE(NULLIF(TRIM(a.agen_alamat), ''), '') AS agen_alamat,
			COALESCE(NULLIF(TRIM(a.agen_kota), ''), '') AS agen_kota,
			COALESCE(
				NULLIF(TRIM(to_jsonb(a)->>'agen_phone1'), ''),
				NULLIF(TRIM(to_jsonb(a)->>'agen_telp1'), ''),
				NULLIF(TRIM(to_jsonb(a)->>'agen_telp'), ''),
				''
			) AS agen_phone,
			COALESCE(TRIM(b.bbm_jenis), 'D') AS bbm_jenis,
			COALESCE(TRIM(b.bbm_lokasipengisian), '-') AS bbm_lokasipengisian,
			COALESCE(TRIM(b.bbm_nipsopir1), '') AS bbm_nipsopir1,
			COALESCE(TRIM(b.bbm_nipsopir2), '') AS bbm_nipsopir2,
			COALESCE(TRIM(k1.kry_nama), '') AS sopir1_nama,
			COALESCE(TRIM(k2.kry_nama), '') AS sopir2_nama,
			COALESCE(
				NULLIF(TRIM(to_jsonb(b)->>'bbm_stsid'), ''),
				NULLIF(TRIM(to_jsonb(b)->>'bbm_nosurattugas'), ''),
				''
			) AS no_surat_tugas,
			COALESCE(
				NULLIF(TRIM(to_jsonb(b)->>'bbm_trayek'), ''),
				''
			) AS nama_trayek,
			COALESCE(TRIM(b.bbm_aktifyn), 'Y') AS bbm_aktifyn,
			CASE WHEN COALESCE(TRIM(b.bbm_aktifyn), 'Y') = 'Y' THEN 'YA' ELSE 'TIDAK' END AS aktifjd
		FROM public.opr_t_isibbm b
		LEFT OUTER JOIN public.glb_m_agen a 
			ON LTRIM(TRIM(b.bbm_agenid::varchar), '0') = LTRIM(TRIM(a.agen_id::varchar), '0')
		LEFT OUTER JOIN public.hrd_m_karyawan k1
			ON TRIM(b.bbm_nipsopir1) <> '' AND TRIM(b.bbm_nipsopir1) = TRIM(k1.kry_nip)
		LEFT OUTER JOIN public.hrd_m_karyawan k2
			ON TRIM(b.bbm_nipsopir2) <> '' AND TRIM(b.bbm_nipsopir2) = TRIM(k2.kry_nip)
		WHERE 1=1 %s
		ORDER BY b.bbm_date DESC, b.bbm_id DESC
		LIMIT 500
	`, filterSQL)

	type RawResult struct {
		PTNama             string  `gorm:"column:pt_nama" json:"pt_nama"`
		DisetujuiNama      string  `gorm:"column:disetujui_nama" json:"disetujui_nama"`
		BBMID              string  `gorm:"column:bbm_id" json:"bbm_id"`
		BBMAgenID          string  `gorm:"column:bbm_agenid" json:"bbm_agenid"`
		BBMDate            string  `gorm:"column:bbm_date" json:"bbm_date"`
		BBMKendID          string  `gorm:"column:bbm_kendid" json:"bbm_kendid"`
		BBMKm              float64 `gorm:"column:bbm_km" json:"bbm_km"`
		BBMIsi             float64 `gorm:"column:bbm_isi" json:"bbm_isi"`
		BBMHarga           float64 `gorm:"column:bbm_harga" json:"bbm_harga"`
		BBMVoucherID       string  `gorm:"column:bbm_voucherid" json:"bbm_voucherid"`
		AgenNama           string  `gorm:"column:agen_nama" json:"agen_nama"`
		AgenAlamat         string  `gorm:"column:agen_alamat" json:"agen_alamat"`
		AgenKota           string  `gorm:"column:agen_kota" json:"agen_kota"`
		AgenPhone          string  `gorm:"column:agen_phone" json:"agen_phone"`
		BBMJenis           string  `gorm:"column:bbm_jenis" json:"bbm_jenis"`
		BBMLokasiPengisian string  `gorm:"column:bbm_lokasipengisian" json:"bbm_lokasipengisian"`
		BBMNipSopir1       string  `gorm:"column:bbm_nipsopir1" json:"bbm_nipsopir1"`
		BBMNipSopir2       string  `gorm:"column:bbm_nipsopir2" json:"bbm_nipsopir2"`
		BBMAktifYN         string  `gorm:"column:bbm_aktifyn" json:"bbm_aktifyn"`
		AktifJD            string  `gorm:"column:aktifjd" json:"aktifjd"`
		CBID               string  `gorm:"-" json:"cb_id"`
		CBNoJurnal         string  `gorm:"-" json:"cb_nojurnal"`
		CBAktifYN          string  `gorm:"-" json:"cb_aktifyn"`
		Sopir1Nama         string  `gorm:"column:sopir1_nama" json:"sopir1_nama"`
		Sopir2Nama         string  `gorm:"column:sopir2_nama" json:"sopir2_nama"`
		NoSuratTugas       string  `gorm:"column:no_surat_tugas" json:"no_surat_tugas"`
		NamaTrayek         string  `gorm:"column:nama_trayek" json:"nama_trayek"`
		OperasionalNama    string  `gorm:"-" json:"operasional_nama"`
	}

	var rawList []RawResult
	if err := database.Raw(queryStr, args...).Scan(&rawList).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal query pengisian BBM: " + err.Error()})
		return
	}

	if len(rawList) == 0 {
		c.JSON(http.StatusOK, gin.H{"status": "success", "data": []RawResult{}, "count": 0})
		return
	}

	// STEP 2: Bulk load parameter operasional_* (1x query)
	var paramRows []struct {
		VarName  string `gorm:"column:var_name"`
		VarValue string `gorm:"column:var_value"`
	}
	database.Raw(`
		SELECT LOWER(TRIM(set_varname)) AS var_name, TRIM(set_varvalue) AS var_value
		FROM public.glb_m_param
		WHERE LOWER(TRIM(set_varname)) LIKE 'operasional_%'
		  AND TRIM(COALESCE(set_varvalue, '')) <> ''
		ORDER BY id ASC
	`).Scan(&paramRows)

	opParamMap := make(map[string]string, len(paramRows))
	for _, p := range paramRows {
		opParamMap[p.VarName] = p.VarValue
	}

	// Kumpulkan bbm_id, rentang tanggal, dan plat nomor yang membutuhkan lookup surat tugas
	bbmIDSet := make(map[string]bool, len(rawList))
	kendSet := make(map[string]bool)
	var kendList []string
	minDate := rawList[len(rawList)-1].BBMDate
	if len(minDate) >= 10 {
		minDate = minDate[:10]
	}

	for _, r := range rawList {
		if r.BBMID != "" && r.BBMID != "-" {
			bbmIDSet[r.BBMID] = true
		}
		if r.NoSuratTugas == "" || r.NamaTrayek == "" {
			cleanKend := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(r.BBMKendID), " ", ""))
			if cleanKend != "" && cleanKend != "-" && !kendSet[cleanKend] {
				kendSet[cleanKend] = true
				kendList = append(kendList, cleanKend)
			}
		}
	}

	// STEP 3: Bulk lookup status posting CashBank (1x query)
	type cbInfo struct {
		CBID       string
		CBNoJurnal string
		CBAktifYN  string
	}
	cbMap := make(map[string]cbInfo, len(bbmIDSet))

	var cbRows []struct {
		CBID       string `gorm:"column:cb_id"`
		CBNoJurnal string `gorm:"column:cb_nojurnal"`
		CBAktifYN  string `gorm:"column:cb_aktifyn"`
		BBMToken   string `gorm:"column:bbm_token"`
	}
	database.Raw(`
		SELECT 
			TRIM(cb_id) AS cb_id,
			TRIM(cb_nojurnal) AS cb_nojurnal,
			COALESCE(cb_aktifyn, 'Y') AS cb_aktifyn,
			SPLIT_PART(TRIM(cb_ket), ' ', 1) AS bbm_token
		FROM public.gl_t_cashbank
		WHERE COALESCE(cb_aktifyn, 'Y') = 'Y'
		  AND cb_ket LIKE '% - BBM%'
		  AND (? = '' OR cb_tanggal >= (?::date - INTERVAL '7 days'))
		ORDER BY cb_tanggal ASC
	`, minDate, minDate).Scan(&cbRows)

	for _, cr := range cbRows {
		if bbmIDSet[cr.BBMToken] {
			cbMap[cr.BBMToken] = cbInfo{
				CBID:       cr.CBID,
				CBNoJurnal: cr.CBNoJurnal,
				CBAktifYN:  cr.CBAktifYN,
			}
		}
	}

	// STEP 4: Bulk lookup Surat Tugas & Trayek terbaru per plat nomor (1x query)
	type stInfo struct {
		NoST   string
		Trayek string
	}
	stMap := make(map[string]stInfo, len(kendList))

	if len(kendList) > 0 {
		var stRows []struct {
			KendNorm     string `gorm:"column:kend_norm"`
			NoSuratTugas string `gorm:"column:no_surat_tugas"`
			NamaTrayek   string `gorm:"column:nama_trayek"`
		}
		database.Raw(`
			SELECT DISTINCT ON (kend_norm)
				kend_norm,
				no_surat_tugas,
				nama_trayek
			FROM (
				SELECT
					UPPER(REPLACE(TRIM(COALESCE(to_jsonb(s)->>'esj_kendid', to_jsonb(s)->>'sj_kendid', to_jsonb(s)->>'esj_nopol', '')), ' ', '')) AS kend_norm,
					TRIM(COALESCE(to_jsonb(s)->>'esj_id', to_jsonb(s)->>'sj_id', to_jsonb(s)->>'sts_id', '')) AS no_surat_tugas,
					TRIM(COALESCE(
						to_jsonb(t)->>'trh_nama',
						to_jsonb(t)->>'trayek_nama',
						to_jsonb(t)->>'tr_nama',
						to_jsonb(s)->>'esj_trayek',
						to_jsonb(s)->>'sj_trayek',
						''
					)) AS nama_trayek,
					COALESCE(NULLIF(to_jsonb(s)->>'esj_tanggal', ''), NULLIF(to_jsonb(s)->>'sj_tanggal', ''), NULLIF(to_jsonb(s)->>'esj_tgl', ''), '') AS tgl_sort
				FROM public.opr_t_esuratjalan s
				LEFT JOIN public.opr_m_trayekh t 
					ON TRIM(COALESCE(to_jsonb(s)->>'esj_trayekid', to_jsonb(s)->>'sj_trayekid', to_jsonb(s)->>'esj_trhid', ''))
					 = TRIM(COALESCE(to_jsonb(t)->>'trh_id', to_jsonb(t)->>'trayek_id', to_jsonb(t)->>'tr_id', ''))
				WHERE UPPER(REPLACE(TRIM(COALESCE(to_jsonb(s)->>'esj_kendid', to_jsonb(s)->>'sj_kendid', to_jsonb(s)->>'esj_nopol', '')), ' ', '')) IN (?)
			) sub
			ORDER BY kend_norm, tgl_sort DESC
		`, kendList).Scan(&stRows)

		for _, sr := range stRows {
			stMap[sr.KendNorm] = stInfo{
				NoST:   sr.NoSuratTugas,
				Trayek: sr.NamaTrayek,
			}
		}
	}

	// Gabungkan seluruh data di memori Go
	for i := range rawList {
		r := &rawList[i]

		// Nama Operasional dari opParamMap
		agenLower := strings.ToLower(strings.TrimSpace(r.AgenNama))
		idLower := strings.ToLower(strings.TrimSpace(r.BBMAgenID))
		idNoZeroLower := strings.ToLower(strings.TrimLeft(strings.TrimSpace(r.BBMAgenID), "0"))
		if v, ok := opParamMap["operasional_"+agenLower]; ok {
			r.OperasionalNama = v
		} else if v, ok := opParamMap["operasional_"+idLower]; ok {
			r.OperasionalNama = v
		} else if v, ok := opParamMap["operasional_"+idNoZeroLower]; ok {
			r.OperasionalNama = v
		}

		// Status Posting CashBank
		if cb, ok := cbMap[r.BBMID]; ok {
			r.CBID = cb.CBID
			r.CBNoJurnal = cb.CBNoJurnal
			r.CBAktifYN = cb.CBAktifYN
		} else {
			r.CBAktifYN = "Y"
		}

		// Surat Tugas & Trayek
		if r.NoSuratTugas == "" || r.NamaTrayek == "" {
			cleanKend := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(r.BBMKendID), " ", ""))
			if st, ok := stMap[cleanKend]; ok {
				if r.NoSuratTugas == "" {
					r.NoSuratTugas = st.NoST
				}
				if r.NamaTrayek == "" {
					r.NamaTrayek = st.Trayek
				}
			}
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"status": "success",
		"data":   rawList,
		"count":  len(rawList),
	})
}

// =========================================================================
// 2. GET MASTER PENGEMUDI / SOPIR (Dinamis dari glb_m_param Jabatan_Sopir)
// GET /operasional/pengisian-bbm/sopir-list
// =========================================================================
func GetSopirBBMList(c *gin.Context) {
	ptID, _ := c.Get("pt_id")
	ptStr := fmt.Sprintf("%v", ptID)
	if ptStr == "" || ptStr == "<nil>" {
		ptStr = "C"
	}
	database, ok := db.ResolveDB(ptStr)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Database tidak terhubung"})
		return
	}

	jabStr := getParamValue(database, "Jabatan_Sopir", "30,31")
	var jabCodes []string
	for _, j := range strings.Split(jabStr, ",") {
		if trimmed := strings.TrimSpace(j); trimmed != "" {
			jabCodes = append(jabCodes, trimmed)
		}
	}

	type SopirRow struct {
		NIP  string `gorm:"column:kry_nip" json:"kry_nip"`
		Nama string `gorm:"column:kry_nama" json:"kry_nama"`
	}
	var list []SopirRow
	database.Raw(`
		SELECT DISTINCT TRIM(kry_nip) AS kry_nip, TRIM(kry_nama) AS kry_nama
		FROM public.hrd_m_karyawan
		WHERE COALESCE(kry_aktifyn, 'Y') = 'Y'
		  AND TRIM(COALESCE(kry_jabcode, '')) IN ?
		ORDER BY kry_nama ASC
	`, jabCodes).Scan(&list)

	c.JSON(http.StatusOK, gin.H{"status": "success", "data": list})
}

type IsiBBMPayload struct {
	models.OprTIsiBBM
	NoSuratTugas string `json:"no_surat_tugas"`
	NamaTrayek   string `json:"nama_trayek"`
}

// =========================================================================
// 3. CREATE PENGISIAN BBM
// =========================================================================
func CreatePengisianBBM(c *gin.Context) {
	ptID, _ := c.Get("pt_id")
	username, _ := c.Get("username")
	database, ok := db.ResolveDB(fmt.Sprintf("%v", ptID))
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Database tidak terhubung"})
		return
	}

	var payload IsiBBMPayload
	if err := c.ShouldBindJSON(&payload); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Format data tidak valid: " + err.Error()})
		return
	}
	req := &payload.OprTIsiBBM

	if strings.TrimSpace(req.BBMAgenID) == "" {
		if tokenAgen, exists := c.Get("agen_id"); exists && tokenAgen != nil {
			val := strings.TrimSpace(fmt.Sprintf("%v", tokenAgen))
			if val != "" && val != "<nil>" {
				req.BBMAgenID = val
			}
		}
	}
	if strings.TrimSpace(req.BBMAgenID) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Cabang / Agen aktif wajib dipilih!"})
		return
	}

	now := time.Now()
	if strings.TrimSpace(req.BBMID) == "" || strings.TrimSpace(req.BBMID) == "-" {
		agenNoZero := strings.TrimLeft(strings.TrimSpace(req.BBMAgenID), "0")
		if agenNoZero == "" {
			agenNoZero = "1"
		}
		agen3 := fmt.Sprintf("%03s", agenNoZero)
		if len(agen3) > 3 {
			agen3 = agen3[len(agen3)-3:]
		}
		prefix := fmt.Sprintf("%s%s", agen3, now.Format("200601"))

		var lastID string
		database.Table("public.opr_t_isibbm").
			Select("TRIM(bbm_id)").
			Where("bbm_id LIKE ?", prefix+"%").
			Order("bbm_id DESC").
			Limit(1).
			Scan(&lastID)

		nextUrut := 1
		if len(lastID) > len(prefix) {
			if num, err := strconv.Atoi(lastID[len(prefix):]); err == nil {
				nextUrut = num + 1
			}
		}
		req.BBMID = fmt.Sprintf("%s%05d", prefix, nextUrut)

		// Generate otomatis Kode Voucher BBM: VB + YYYY + MM + 000001 (Contoh: VB202612000001)
		loc, _ := time.LoadLocation("Asia/Jakarta")
		voucherDate := now.In(loc)
		if len(req.BBMDate) >= 10 {
			if parsed, err := time.Parse("2006-01-02", req.BBMDate[:10]); err == nil {
				voucherDate = parsed
			}
		}
		req.BBMVoucherID = generateNextVoucherBBM(database, voucherDate)
	}

	if req.BBMDate == "" {
		req.BBMDate = now.Format("2006-01-02 15:04:05")
	}
	req.BBMTime = now.Format("15:04")
	req.BBMUpdateTime = now.Format("2006-01-02 15:04:05")
	req.BBMUpdateID = fmt.Sprintf("%v", username)
	req.BBMAktifYN = "Y"

	if err := database.Create(req).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal merekam transaksi pengisian BBM: " + err.Error()})
		return
	}

	ensureBBMExtraColumns(database)
	database.Exec(`
		UPDATE public.opr_t_isibbm 
		SET bbm_nosurattugas = ?, bbm_trayek = ? 
		WHERE TRIM(bbm_id) = TRIM(?)
	`, strings.ToUpper(strings.TrimSpace(payload.NoSuratTugas)), strings.ToUpper(strings.TrimSpace(payload.NamaTrayek)), req.BBMID)

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": "Transaksi pengisian BBM berhasil direkam!",
		"data":    req,
	})
}

// =========================================================================
// 4. UPDATE PENGISIAN BBM
// =========================================================================
func UpdatePengisianBBM(c *gin.Context) {
	ptID, _ := c.Get("pt_id")
	username, _ := c.Get("username")
	database, ok := db.ResolveDB(fmt.Sprintf("%v", ptID))
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Database tidak terhubung"})
		return
	}

	var payload IsiBBMPayload
	if err := c.ShouldBindJSON(&payload); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Input tidak valid: " + err.Error()})
		return
	}
	req := payload.OprTIsiBBM

	ensureBBMExtraColumns(database)
	now := time.Now().Format("2006-01-02 15:04:05")

	updateSQL := `
		UPDATE public.opr_t_isibbm 
		SET bbm_kendid = ?, 
		    bbm_km = ?, 
		    bbm_isi = ?, 
		    bbm_harga = ?, 
		    bbm_jenis = ?, 
		    bbm_voucherid = ?, 
		    bbm_lokasipengisian = ?, 
		    bbm_nipsopir1 = ?, 
		    bbm_nipsopir2 = ?, 
		    bbm_nosurattugas = ?,
		    bbm_trayek = ?,
		    bbm_updateid = ?, 
		    bbm_updatetime = ?
		WHERE TRIM(bbm_id) = TRIM(?)
	`

	if err := database.Exec(
		updateSQL,
		req.BBMKendID,
		req.BBMKm,
		req.BBMIsi,
		req.BBMHarga,
		req.BBMJenis,
		req.BBMVoucherID,
		req.BBMLokasiPengisian,
		req.BBMNipSopir1,
		req.BBMNipSopir2,
		strings.ToUpper(strings.TrimSpace(payload.NoSuratTugas)),
		strings.ToUpper(strings.TrimSpace(payload.NamaTrayek)),
		fmt.Sprintf("%v", username),
		now,
		req.BBMID,
	).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal mengupdate data BBM: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": "Data pengisian BBM berhasil diperbarui!",
	})
}

// =========================================================================
// 5. POSTING PENGISIAN BBM KE JURNAL & KAS KELUAR (p-opr_t_isibbm_e_confirm_post)
// POST /operasional/pengisian-bbm/posting
// =========================================================================
func PostingPengisianBBM(c *gin.Context) {
	ptID, _ := c.Get("pt_id")
	ptStr := fmt.Sprintf("%v", ptID)
	if ptStr == "" || ptStr == "<nil>" {
		ptStr = "C"
	}
	database, ok := db.ResolveDB(ptStr)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Database tidak terhubung"})
		return
	}

	var req struct {
		BBMID      string  `json:"bbm_id" binding:"required"`
		BBMDate    string  `json:"bbm_date"`
		KendID     string  `json:"bbm_kendid"`
		Kilometer  float64 `json:"bbm_km"`
		Harga      float64 `json:"bbm_harga"`
		AgenID     string  `json:"bbm_agenid"`
		KodeBiaya  string  `json:"kode_biaya"`
		NamaBiaya  string  `json:"nama_biaya"`
		SumberDana string  `json:"sumber_dana"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Payload posting tidak valid: " + err.Error()})
		return
	}

	bbmID := strings.TrimSpace(req.BBMID)

	// Cek apakah sudah pernah diposting sebelumnya
	var existCount int64
	database.Table("public.gl_t_cashbank").
		Where("cb_ket LIKE ? AND COALESCE(cb_aktifyn, 'Y') = 'Y'", "%"+bbmID+"%").
		Count(&existCount)
	if existCount > 0 {
		c.JSON(http.StatusConflict, gin.H{"status": "error", "message": fmt.Sprintf("Transaksi BBM %s sudah pernah diposting!", bbmID)})
		return
	}

	username := "OPERASIONAL"
	if userCtx, exists := c.Get("username"); exists && fmt.Sprintf("%v", userCtx) != "" && fmt.Sprintf("%v", userCtx) != "<nil>" {
		username = fmt.Sprintf("%v", userCtx)
	}

	loc, _ := time.LoadLocation("Asia/Jakarta")
	now := time.Now().In(loc)

	// Gunakan tanggal pengisian BBM untuk tanggal jurnal & kas keluar (fallback ke hari ini)
	transDate := now
	rawDate := strings.TrimSpace(req.BBMDate)
	if rawDate == "" {
		database.Table("public.opr_t_isibbm").
			Select("TO_CHAR(bbm_date, 'YYYY-MM-DD')").
			Where("TRIM(bbm_id) = TRIM(?)", bbmID).
			Scan(&rawDate)
	}
	if len(rawDate) >= 10 {
		if parsed, err := time.ParseInLocation("2006-01-02", rawDate[:10], loc); err == nil {
			transDate = time.Date(parsed.Year(), parsed.Month(), parsed.Day(), now.Hour(), now.Minute(), now.Second(), 0, loc)
		}
	}

	rawAgen := strings.TrimSpace(req.AgenID)
	if rawAgen == "" {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Cabang / Agen transaksi wajib diisi!"})
		return
	}
	agenNoZero := strings.TrimLeft(rawAgen, "0")
	if agenNoZero == "" {
		agenNoZero = "0"
	}

	agen3 := fmt.Sprintf("%03s", agenNoZero)
	if len(agen3) > 3 {
		agen3 = agen3[len(agen3)-3:]
	}

	kodeBiaya := strings.TrimSpace(req.KodeBiaya)
	if kodeBiaya == "" {
		kodeBiaya = getParamValue(database, "Akun_Biaya_BBM", "E101050050")
	}
	namaBiaya := strings.TrimSpace(req.NamaBiaya)
	if namaBiaya == "" {
		namaBiaya = getParamValue(database, "Nama_Biaya_BBM", "BIAYA BBM")
	}
	akunKas := getParamValue(database, "Akun_Kas_BBM", "A101010001")
	namaKas := getParamValue(database, "Nama_Kas_BBM", "KAS OPERASIONAL DK")

	// Format Keterangan Standar: 0062024110013 - B 9330 KXU - 309392 - BBM
	ketStandard := fmt.Sprintf("%s - %s - %.0f - BBM", bbmID, strings.ToUpper(strings.TrimSpace(req.KendID)), req.Kilometer)

	// 1. Generate Nomor Jurnal: [YY][MM][AGEN_3DIGIT]K[00001] -> contoh: 2612006K00039
	prefixJur := fmt.Sprintf("%s%sK", transDate.Format("0601"), agen3)
	var maxJur int
	database.Raw(`
		SELECT COALESCE(MAX(
			CAST(NULLIF(REGEXP_REPLACE(SUBSTR(TRIM(tjurh_no), ?), '[^0-9]', '', 'g'), '') AS BIGINT)
		), 0)
		FROM public.gl_t_jurnalh
		WHERE TRIM(tjurh_no) LIKE ?
	`, len(prefixJur)+1, prefixJur+"%").Scan(&maxJur)

	nextJur := maxJur + 1
	noJurnal := fmt.Sprintf("%s%05d", prefixJur, nextJur)
	for {
		var cnt int64
		if errCnt := database.Table("public.gl_t_jurnalh").Where("TRIM(tjurh_no) = ?", noJurnal).Count(&cnt).Error; errCnt != nil || cnt == 0 {
			break
		}
		nextJur++
		noJurnal = fmt.Sprintf("%s%05d", prefixJur, nextJur)
	}

	// 2. Generate Nomor Kas Keluar: [AGEN_3DIGIT][0000001]/[MM]/[YYYY]/BK
	suffixCB := fmt.Sprintf("/%s/%s/BK", transDate.Format("01"), transDate.Format("2006"))
	var maxCB int
	database.Raw(`
		SELECT COALESCE(MAX(
			CAST(NULLIF(REGEXP_REPLACE(SUBSTR(TRIM(cb_id), 4, 7), '[^0-9]', '', 'g'), '') AS BIGINT)
		), 0)
		FROM public.gl_t_cashbank
		WHERE TRIM(cb_id) LIKE ?
	`, agen3+"%"+suffixCB).Scan(&maxCB)

	nextCB := maxCB + 1
	noCB := fmt.Sprintf("%s%07d%s", agen3, nextCB, suffixCB)
	for {
		var cnt int64
		if errCnt := database.Table("public.gl_t_cashbank").Where("TRIM(cb_id) = ?", noCB).Count(&cnt).Error; errCnt != nil || cnt == 0 {
			break
		}
		nextCB++
		noCB = fmt.Sprintf("%s%07d%s", agen3, nextCB, suffixCB)
	}

	tx := database.Begin()

	// A. Insert Header Jurnal (gl_t_jurnalh) lengkap dengan tjurh_type & tjurh_deleteyn
	if err := tx.Table("public.gl_t_jurnalh").Create(map[string]interface{}{
		"tjurh_no":         noJurnal,
		"tjurh_tanggal":    transDate,
		"tjurh_type":       "K",
		"tjurh_keterangan": ketStandard,
		"tjurh_deleteyn":   "N",
		"tjurh_postyn":     "Y",
		"tjurh_updateid":   username,
		"tjurh_updatetime": now,
	}).Error; err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal membuat header jurnal: " + err.Error()})
		return
	}

	// B. Insert Detail Jurnal Baris 1 (DEBET: Biaya BBM) & Baris 2 (KREDIT: Kas Operasional DK)
	jurnalDetails := []map[string]interface{}{
		{
			"tjurd_tjurhno":    noJurnal,
			"tjurd_acccode":    kodeBiaya,
			"tjurd_agenid":     agenNoZero,
			"tjurd_keterangan": fmt.Sprintf("%s %s", strings.ToUpper(namaBiaya), ketStandard),
			"tjurd_debet":      req.Harga,
			"tjurd_kredit":     0,
		},
		{
			"tjurd_tjurhno":    noJurnal,
			"tjurd_acccode":    akunKas,
			"tjurd_agenid":     agenNoZero,
			"tjurd_keterangan": fmt.Sprintf("%s %s", namaKas, ketStandard),
			"tjurd_debet":      0,
			"tjurd_kredit":     req.Harga,
		},
	}
	for _, jd := range jurnalDetails {
		if err := tx.Table("public.gl_t_jurnald").Create(&jd).Error; err != nil {
			tx.Rollback()
			c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal membuat detail jurnal: " + err.Error()})
			return
		}
	}

	// C. Insert Header CashBank (gl_t_cashbank)
	if err := tx.Table("public.gl_t_cashbank").Create(map[string]interface{}{
		"cb_id":          noCB,
		"cb_agenid":      agen3,
		"cb_transagenid": agenNoZero,
		"cb_tanggal":     transDate,
		"cb_ket":         ketStandard,
		"cb_tipe":        "K",
		"cb_total":       req.Harga,
		"cb_nojurnal":    noJurnal,
		"cb_pembuat":     username,
		"cb_aktifyn":     "Y",
		"cb_postyn":      "Y",
		"cb_updateid":    username,
		"cb_updatetime":  now,
	}).Error; err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal membuat transaksi kas keluar: " + err.Error()})
		return
	}

	// D. Insert Detail CashBank (gl_t_cashbankdetil)
	if err := tx.Table("public.gl_t_cashbankdetil").Create(map[string]interface{}{
		"cbd_cbid":        noCB,
		"cbd_ket":         ketStandard,
		"cbd_itemid":      kodeBiaya,
		"cbd_quantity":    1,
		"cbd_hargasatuan": req.Harga,
	}).Error; err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal membuat detail kas keluar: " + err.Error()})
		return
	}

	if err := tx.Commit().Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal commit transaksi posting: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":      "success",
		"message":     fmt.Sprintf("Transaksi BBM %s berhasil diposting!", bbmID),
		"cb_id":       noCB,
		"cb_nojurnal": noJurnal,
	})
}

// =========================================================================
// 6. UNPOSTING PENGISIAN BBM (p-opr_t_isibbm_e_confirm_unpost)
// POST /operasional/pengisian-bbm/unposting
// =========================================================================
func UnpostingPengisianBBM(c *gin.Context) {
	ptID, _ := c.Get("pt_id")
	ptStr := fmt.Sprintf("%v", ptID)
	if ptStr == "" || ptStr == "<nil>" {
		ptStr = "C"
	}
	database, ok := db.ResolveDB(ptStr)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Database tidak terhubung"})
		return
	}

	var req struct {
		CBID     string `json:"cb_id" binding:"required"`
		NoJurnal string `json:"cb_nojurnal"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Parameter unposting tidak lengkap"})
		return
	}

	tx := database.Begin()

	// Non-aktifkan CashBank & Hapus Jurnal terkait (persis logika unpost ASP lawas)
	tx.Exec(`UPDATE public.gl_t_cashbank SET cb_aktifyn = 'N', cb_postyn = 'N', cb_updatetime = NOW() WHERE TRIM(cb_id) = TRIM(?)`, req.CBID)
	if strings.TrimSpace(req.NoJurnal) != "" {
		tx.Exec(`DELETE FROM public.gl_t_jurnald WHERE TRIM(tjurd_tjurhno) = TRIM(?)`, req.NoJurnal)
		tx.Exec(`DELETE FROM public.gl_t_jurnalh WHERE TRIM(tjurh_no) = TRIM(?)`, req.NoJurnal)
	}

	tx.Commit()

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": "Posting transaksi BBM berhasil dibatalkan (Unposting)!",
	})
}

// =========================================================================
// 7. GET DETAIL CETAK JURNAL & KAS KELUAR
// GET /operasional/pengisian-bbm/print-voucher?cb_id=...&no_jurnal=...
// =========================================================================
func GetBBMVoucherPrintDetail(c *gin.Context) {
	ptID, _ := c.Get("pt_id")
	ptStr := fmt.Sprintf("%v", ptID)
	if ptStr == "" || ptStr == "<nil>" {
		ptStr = "C"
	}
	database, ok := db.ResolveDB(ptStr)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Database tidak terhubung"})
		return
	}

	ptNama := getDynamicPTName(database, ptStr)

	cbID := strings.TrimSpace(c.Query("cb_id"))
	noJurnal := strings.TrimSpace(c.Query("no_jurnal"))

	var cbHeader map[string]interface{}
	if cbID != "" {
		database.Raw(`
			SELECT 
				? AS pt_nama,
				TRIM(cb.cb_id) AS cb_id,
				COALESCE(TRIM(cb.cb_agenid::varchar), '') AS cb_agenid,
				TRIM(cb.cb_nojurnal) AS cb_nojurnal,
				TO_CHAR(cb.cb_tanggal, 'DD/MM/YYYY') AS cb_tanggal,
				COALESCE(cb.cb_ket, '') AS cb_ket,
				COALESCE(cb.cb_total, 0) AS cb_total,
				COALESCE(cb.cb_pembuat, 'ADMIN') AS cb_pembuat,
				COALESCE(NULLIF(TRIM(a.agen_nama), ''), '') AS agen_nama,
				COALESCE(NULLIF(TRIM(a.agen_alamat), ''), '') AS agen_alamat,
				COALESCE(NULLIF(TRIM(a.agen_kota), ''), '') AS agen_kota,
				TRIM(BOTH ' / ' FROM CONCAT_WS(' / ',
					NULLIF(TRIM(to_jsonb(a)->>'agen_phone1'), ''),
					NULLIF(TRIM(to_jsonb(a)->>'agen_phone2'), ''),
					NULLIF(TRIM(to_jsonb(a)->>'agen_telp1'), ''),
					NULLIF(TRIM(to_jsonb(a)->>'agen_telp'), '')
				)) AS agen_phone,
				COALESCE(kp.kasir_nama, '') AS kasir_nama
			FROM public.gl_t_cashbank cb
			LEFT JOIN public.glb_m_agen a 
				ON LTRIM(TRIM(cb.cb_agenid::varchar), '0') = LTRIM(TRIM(a.agen_id::varchar), '0')
			LEFT JOIN LATERAL (
				SELECT TRIM(p.set_varvalue) AS kasir_nama
				FROM public.glb_m_param p
				WHERE LOWER(TRIM(p.set_varname)) IN (
					'kasir_' || LOWER(TRIM(COALESCE(a.agen_nama, ''))),
					'kasir_' || LOWER(TRIM(COALESCE(cb.cb_agenid::varchar, ''))),
					'kasir_' || LOWER(LTRIM(TRIM(COALESCE(cb.cb_agenid::varchar, '')), '0'))
				)
				  AND TRIM(COALESCE(p.set_varvalue, '')) <> ''
				ORDER BY p.id DESC
				LIMIT 1
			) kp ON true
			WHERE TRIM(cb.cb_id) = TRIM(?)
			LIMIT 1
		`, ptNama, cbID).Scan(&cbHeader)
	}

	if noJurnal == "" && len(cbHeader) > 0 && cbHeader["cb_nojurnal"] != nil {
		noJurnal = strings.TrimSpace(fmt.Sprintf("%v", cbHeader["cb_nojurnal"]))
	}

	// Fallback jika cbHeader kosong, ambil dari header jurnal (gl_t_jurnalh)
	if len(cbHeader) == 0 && noJurnal != "" {
		database.Raw(`
			SELECT 
				? AS pt_nama,
				'' AS cb_id,
				TRIM(tjurh_no) AS cb_nojurnal,
				TO_CHAR(tjurh_tanggal, 'DD/MM/YYYY') AS cb_tanggal,
				COALESCE(tjurh_keterangan, '') AS cb_ket,
				0 AS cb_total,
				COALESCE(tjurh_updateid, 'ADMIN') AS cb_pembuat,
				'' AS agen_nama,
				'' AS agen_alamat,
				'' AS agen_kota,
				'' AS agen_phone
			FROM public.gl_t_jurnalh
			WHERE TRIM(tjurh_no) = TRIM(?)
			LIMIT 1
		`, ptNama, noJurnal).Scan(&cbHeader)
	}

	var cbDetails []map[string]interface{}
	if cbID != "" {
		database.Raw(`
			SELECT 
				COALESCE(cbd_ket, '') AS cbd_ket,
				COALESCE(cbd_itemid, '') AS cbd_itemid,
				COALESCE(cbd_hargasatuan, 0) AS cbd_hargasatuan
			FROM public.gl_t_cashbankdetil
			WHERE TRIM(cbd_cbid) = TRIM(?)
		`, cbID).Scan(&cbDetails)
	}

	var jurnalDetails []map[string]interface{}
	if noJurnal != "" {
		database.Raw(`
			SELECT 
				TRIM(d.tjurd_acccode) AS acc_code,
				COALESCE(TRIM(d.tjurd_agenid), '') AS cc,
				COALESCE(ca.ca_name, '') AS acc_name,
				COALESCE(d.tjurd_keterangan, '') AS keterangan,
				COALESCE(d.tjurd_debet, 0) AS debet,
				COALESCE(d.tjurd_kredit, 0) AS kredit
			FROM public.gl_t_jurnald d
			LEFT JOIN public.gl_m_chartaccount ca ON TRIM(d.tjurd_acccode) = TRIM(ca.ca_id)
			WHERE TRIM(d.tjurd_tjurhno) = TRIM(?)
			ORDER BY d.tjurd_debet ASC, d.tjurd_acccode ASC
		`, noJurnal).Scan(&jurnalDetails)
	}

	c.JSON(http.StatusOK, gin.H{
		"status":         "success",
		"cashbank":       cbHeader,
		"cb_details":     cbDetails,
		"jurnal_details": jurnalDetails,
	})
}

// =========================================================================
// 8. DELETE PENGISIAN BBM
// =========================================================================
func DeletePengisianBBM(c *gin.Context) {
	ptID, _ := c.Get("pt_id")
	database, ok := db.ResolveDB(fmt.Sprintf("%v", ptID))
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Database tidak terhubung"})
		return
	}

	bbmID := strings.TrimSpace(c.Query("bbm_id"))
	if bbmID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Parameter bbm_id wajib diisi"})
		return
	}

	deleteSQL := `DELETE FROM public.opr_t_isibbm WHERE TRIM(bbm_id) = TRIM(?)`
	if err := database.Exec(deleteSQL, bbmID).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal menghapus data BBM: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": "Data pengisian BBM berhasil dihapus!",
	})
}

// Helper ambil Nama Kasir per Agen dari Tabel Manajemen Konfigurasi
// Helper ambil Nama Kasir per Agen dari Tabel public.glb_m_param
func getKasirByAgenFromConfig(database *gorm.DB, agenID string, agenNama string) string {
	cleanID := strings.ToLower(strings.TrimSpace(agenID))
	cleanIDNoZero := strings.TrimLeft(cleanID, "0")
	if cleanIDNoZero == "" {
		cleanIDNoZero = "0"
	}
	cleanNama := strings.ToLower(strings.TrimSpace(agenNama))

	var kasirVal string
	database.Raw(`
		SELECT COALESCE(TRIM(set_varvalue), '')
		FROM public.glb_m_param
		WHERE LOWER(TRIM(set_varname)) IN (?, ?, ?)
		  AND TRIM(COALESCE(set_varvalue, '')) <> ''
		ORDER BY 
			CASE 
				WHEN LOWER(TRIM(set_varname)) = ? THEN 0
				WHEN LOWER(TRIM(set_varname)) = ? THEN 1
				ELSE 2
			END,
			id DESC
		LIMIT 1
	`,
		"kasir_"+cleanNama,
		"kasir_"+cleanID,
		"kasir_"+cleanIDNoZero,
		"kasir_"+cleanNama,
		"kasir_"+cleanID,
	).Scan(&kasirVal)

	return strings.TrimSpace(kasirVal)
}

// =========================================================================
// 2B. GET SUGGESTION NOMOR KENDARAAN (Master Kendaraan + Riwayat BBM)
// GET /operasional/pengisian-bbm/kendaraan-list
// =========================================================================
func GetKendaraanBBMList(c *gin.Context) {
	ptID, _ := c.Get("pt_id")
	ptStr := fmt.Sprintf("%v", ptID)
	if ptStr == "" || ptStr == "<nil>" {
		ptStr = "C"
	}
	database, ok := db.ResolveDB(ptStr)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Database tidak terhubung"})
		return
	}

	type KendRow struct {
		NoPol string `gorm:"column:no_pol" json:"no_pol"`
		Ket   string `gorm:"column:ket" json:"ket"`
	}

	// Cek tabel master kendaraan yang tersedia di schema public
	var masterTbl string
	database.Raw(`
		SELECT table_name 
		FROM information_schema.tables 
		WHERE table_schema = 'public' 
		  AND table_name IN ('opr_m_kendaraan', 'glb_m_kendaraan', 'mst_kendaraan', 'hrd_m_kendaraan')
		LIMIT 1
	`).Scan(&masterTbl)

	var list []KendRow
	if masterTbl != "" {
		q := fmt.Sprintf(`
			SELECT DISTINCT no_pol, MAX(ket) AS ket
			FROM (
				SELECT 
					UPPER(TRIM(COALESCE(
						to_jsonb(k)->>'kend_id',
						to_jsonb(k)->>'kend_nopol',
						to_jsonb(k)->>'no_pol',
						''
					))) AS no_pol,
					TRIM(COALESCE(
						to_jsonb(k)->>'kend_jenis',
						to_jsonb(k)->>'kend_merk',
						to_jsonb(k)->>'kend_ket',
						''
					)) AS ket
				FROM public.%s k
				WHERE COALESCE(to_jsonb(k)->>'kend_aktifyn', 'Y') = 'Y'
				UNION ALL
				SELECT DISTINCT UPPER(TRIM(bbm_kendid)) AS no_pol, '' AS ket
				FROM public.opr_t_isibbm
				WHERE TRIM(COALESCE(bbm_kendid, '')) <> ''
			) u
			WHERE u.no_pol <> ''
			GROUP BY no_pol
			ORDER BY no_pol ASC
		`, masterTbl)
		database.Raw(q).Scan(&list)
	} else {
		database.Raw(`
			SELECT DISTINCT UPPER(TRIM(bbm_kendid)) AS no_pol, '' AS ket
			FROM public.opr_t_isibbm
			WHERE TRIM(COALESCE(bbm_kendid, '')) <> ''
			ORDER BY no_pol ASC
		`).Scan(&list)
	}

	c.JSON(http.StatusOK, gin.H{"status": "success", "data": list})
}

// =========================================================================
// 2C. PREVIEW KODE VOUCHER BBM BERIKUTNYA (Format: VB + YYYY + MM + 000001)
// GET /operasional/pengisian-bbm/next-voucher?tanggal=YYYY-MM-DD
// =========================================================================
func generateNextVoucherBBM(database *gorm.DB, refDate time.Time) string {
	prefix := fmt.Sprintf("VB%s", refDate.Format("200601")) // Contoh: VB202612
	var maxUrut int
	database.Raw(`
		SELECT COALESCE(MAX(
			CAST(NULLIF(REGEXP_REPLACE(SUBSTR(TRIM(bbm_voucherid), ?), '[^0-9]', '', 'g'), '') AS BIGINT)
		), 0)
		FROM public.opr_t_isibbm
		WHERE UPPER(TRIM(bbm_voucherid)) LIKE ?
	`, len(prefix)+1, prefix+"%").Scan(&maxUrut)

	nextUrut := maxUrut + 1
	kode := fmt.Sprintf("%s%06d", prefix, nextUrut)
	for {
		var cnt int64
		if err := database.Table("public.opr_t_isibbm").
			Where("UPPER(TRIM(bbm_voucherid)) = ?", kode).
			Count(&cnt).Error; err != nil || cnt == 0 {
			break
		}
		nextUrut++
		kode = fmt.Sprintf("%s%06d", prefix, nextUrut)
	}
	return kode
}

func GetNextVoucherBBM(c *gin.Context) {
	ptID, _ := c.Get("pt_id")
	ptStr := fmt.Sprintf("%v", ptID)
	if ptStr == "" || ptStr == "<nil>" {
		ptStr = "C"
	}
	database, ok := db.ResolveDB(ptStr)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Database tidak terhubung"})
		return
	}

	loc, _ := time.LoadLocation("Asia/Jakarta")
	refDate := time.Now().In(loc)
	if tglStr := strings.TrimSpace(c.Query("tanggal")); tglStr != "" {
		if parsed, err := time.Parse("2006-01-02", tglStr[:min(10, len(tglStr))]); err == nil {
			refDate = parsed
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"status":     "success",
		"voucher_id": generateNextVoucherBBM(database, refDate),
	})
}

// Helper ambil parameter dari glb_m_param berdasarkan set_varname
func getParamValue(database *gorm.DB, varName string, defaultVal string) string {
	var val string
	database.Raw(`
		SELECT COALESCE(TRIM(set_varvalue), '')
		FROM public.glb_m_param
		WHERE LOWER(TRIM(set_varname)) = LOWER(TRIM(?))
		  AND TRIM(COALESCE(set_varvalue, '')) <> ''
		ORDER BY id DESC
		LIMIT 1
	`, varName).Scan(&val)
	if strings.TrimSpace(val) == "" {
		return defaultVal
	}
	return strings.TrimSpace(val)
}

// Helper ambil Nama PT secara dinamis (dari glb_m_pt / glb_m_perusahaan / glb_m_param)
func getDynamicPTName(database *gorm.DB, ptID string) string {
	ptClean := strings.ToUpper(strings.TrimSpace(ptID))
	var ptName string

	// 1. Cek di glb_m_param jika ada variabel PT_<ptID>
	ptName = getParamValue(database, "PT_"+ptClean, "")
	if ptName != "" {
		return ptName
	}

	// 2. Cek di tabel master perusahaan/PT jika tersedia
	var tbl string
	database.Raw(`
		SELECT table_name FROM information_schema.tables 
		WHERE table_schema = 'public' 
		  AND table_name IN ('glb_m_pt', 'glb_m_perusahaan', 'sys_m_pt', 'mst_pt')
		LIMIT 1
	`).Scan(&tbl)

	if tbl != "" {
		q := fmt.Sprintf(`
			SELECT COALESCE(
				NULLIF(TRIM(to_jsonb(p)->>'pt_nama'), ''),
				NULLIF(TRIM(to_jsonb(p)->>'nama_pt'), ''),
				NULLIF(TRIM(to_jsonb(p)->>'perusahaan_nama'), ''),
				''
			)
			FROM public.%s p
			WHERE UPPER(TRIM(COALESCE(
				to_jsonb(p)->>'pt_id',
				to_jsonb(p)->>'kode_pt',
				to_jsonb(p)->>'id',
				''
			))) = ?
			LIMIT 1
		`, tbl)
		database.Raw(q, ptClean).Scan(&ptName)
	}
	return strings.TrimSpace(ptName)
}

// GET /operasional/pengisian-bbm/surat-tugas-info?kend_id=...&tanggal=...
func GetSuratTugasByKendaraan(c *gin.Context) {
	ptID, _ := c.Get("pt_id")
	ptStr := fmt.Sprintf("%v", ptID)
	if ptStr == "" || ptStr == "<nil>" {
		ptStr = "C"
	}
	database, ok := db.ResolveDB(ptStr)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Database tidak terhubung"})
		return
	}

	kendID := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(c.Query("kend_id")), " ", ""))
	tgl := strings.TrimSpace(c.Query("tanggal"))
	if kendID == "" {
		c.JSON(http.StatusOK, gin.H{"status": "success", "data": nil})
		return
	}

	var res map[string]interface{}
	database.Raw(`
		SELECT 
			TRIM(COALESCE(to_jsonb(s)->>'esj_id', to_jsonb(s)->>'sj_id', '')) AS no_surat_tugas,
			TRIM(COALESCE(
				to_jsonb(t)->>'trh_nama',
				to_jsonb(t)->>'trayek_nama',
				to_jsonb(t)->>'tr_nama',
				to_jsonb(s)->>'esj_trayek',
				''
			)) AS nama_trayek,
			TRIM(COALESCE(to_jsonb(s)->>'esj_nipsopir1', to_jsonb(s)->>'sj_nipsopir1', '')) AS nip_sopir1,
			TRIM(COALESCE(to_jsonb(s)->>'esj_nipsopir2', to_jsonb(s)->>'sj_nipsopir2', '')) AS nip_sopir2
		FROM public.opr_t_esuratjalan s
		LEFT JOIN public.opr_m_trayekh t 
			ON TRIM(COALESCE(to_jsonb(s)->>'esj_trayekid', to_jsonb(s)->>'sj_trayekid', to_jsonb(s)->>'esj_trhid', '')) 
			 = TRIM(COALESCE(to_jsonb(t)->>'trh_id', to_jsonb(t)->>'trayek_id', to_jsonb(t)->>'tr_id', ''))
		WHERE UPPER(REPLACE(TRIM(COALESCE(to_jsonb(s)->>'esj_kendid', to_jsonb(s)->>'sj_kendid', to_jsonb(s)->>'esj_nopol', '')), ' ', '')) = ?
		  AND (? = '' OR CAST(COALESCE(NULLIF(to_jsonb(s)->>'esj_tanggal', ''), NULLIF(to_jsonb(s)->>'sj_tanggal', ''), ?) AS DATE) <= CAST(? AS DATE))
		ORDER BY COALESCE(NULLIF(to_jsonb(s)->>'esj_tanggal', ''), NULLIF(to_jsonb(s)->>'sj_tanggal', '')) DESC
		LIMIT 1
	`, kendID, tgl, tgl, tgl).Scan(&res)

	c.JSON(http.StatusOK, gin.H{"status": "success", "data": res})
}

// Helper deteksi tabel Surat Tugas & Trayek secara dinamis agar tidak pernah error 42P01
func resolveSuratTugasJoin(database *gorm.DB) (selectCols string, joinClause string) {
	var stTable string
	database.Raw(`
		SELECT table_name 
		FROM information_schema.tables 
		WHERE table_schema = 'public' 
		  AND (
			table_name IN ('opr_t_surattugassupir', 'opr_t_surattugas', 'opr_t_sts', 'opr_t_sp', 'opr_t_suratjalan')
			OR table_name LIKE 'opr_t_surat%'
		  )
		ORDER BY CASE 
			WHEN table_name = 'opr_t_surattugassupir' THEN 0
			WHEN table_name = 'opr_t_surattugas' THEN 1
			WHEN table_name = 'opr_t_sts' THEN 2
			ELSE 3
		END
		LIMIT 1
	`).Scan(&stTable)

	if stTable == "" {
		// Fallback aman jika tabel surat tugas belum ada di schema public
		return `
			COALESCE(NULLIF(TRIM(to_jsonb(b)->>'bbm_stsid'), ''), NULLIF(TRIM(to_jsonb(b)->>'bbm_nosurattugas'), ''), '') AS no_surat_tugas,
			COALESCE(NULLIF(TRIM(to_jsonb(b)->>'bbm_trayek'), ''), '') AS nama_trayek,
		`, ""
	}

	var trayekTable string
	database.Raw(`
		SELECT table_name 
		FROM information_schema.tables 
		WHERE table_schema = 'public' 
		  AND (table_name IN ('opr_m_trayek', 'glb_m_trayek', 'mst_trayek') OR table_name LIKE '%_m_trayek')
		LIMIT 1
	`).Scan(&trayekTable)

	trayekJoin := ""
	trayekExpr := `TRIM(COALESCE(to_jsonb(s)->>'sts_trayek', to_jsonb(s)->>'sp_trayek', to_jsonb(s)->>'trayek_nama', ''))`
	if trayekTable != "" {
		trayekJoin = fmt.Sprintf(`
			LEFT JOIN public.%s t 
				ON TRIM(COALESCE(to_jsonb(s)->>'sts_trayekid', to_jsonb(s)->>'sp_trayekid', to_jsonb(s)->>'trayek_id', '')) 
				 = TRIM(COALESCE(to_jsonb(t)->>'trayek_id', to_jsonb(t)->>'tr_id', ''))
		`, trayekTable)
		trayekExpr = `TRIM(COALESCE(
			to_jsonb(t)->>'trayek_nama',
			to_jsonb(t)->>'tr_nama',
			to_jsonb(s)->>'sts_trayek',
			to_jsonb(s)->>'sp_trayek',
			''
		))`
	}

	selectCols = `
		COALESCE(
			NULLIF(TRIM(to_jsonb(b)->>'bbm_stsid'), ''),
			NULLIF(TRIM(to_jsonb(b)->>'bbm_nosurattugas'), ''),
			st.no_surat_tugas,
			''
		) AS no_surat_tugas,
		COALESCE(
			NULLIF(TRIM(to_jsonb(b)->>'bbm_trayek'), ''),
			st.nama_trayek,
			''
		) AS nama_trayek,
	`

	joinClause = fmt.Sprintf(`
		LEFT OUTER JOIN LATERAL (
			SELECT 
				TRIM(COALESCE(to_jsonb(s)->>'sts_id', to_jsonb(s)->>'sp_id', to_jsonb(s)->>'st_id', '')) AS no_surat_tugas,
				%s AS nama_trayek
			FROM public.%s s
			%s
			WHERE UPPER(REPLACE(TRIM(COALESCE(to_jsonb(s)->>'sts_kendid', to_jsonb(s)->>'sp_kendid', to_jsonb(s)->>'kend_id', '')), ' ', '')) = UPPER(REPLACE(TRIM(b.bbm_kendid), ' ', ''))
			  AND CAST(COALESCE(NULLIF(to_jsonb(s)->>'sts_tanggal', ''), NULLIF(to_jsonb(s)->>'sp_tanggal', ''), NULLIF(to_jsonb(s)->>'st_tanggal', ''), b.bbm_date::text) AS DATE) <= CAST(b.bbm_date AS DATE)
			ORDER BY COALESCE(NULLIF(to_jsonb(s)->>'sts_tanggal', ''), NULLIF(to_jsonb(s)->>'sp_tanggal', ''), NULLIF(to_jsonb(s)->>'st_tanggal', '')) DESC
			LIMIT 1
		) st ON true
	`, trayekExpr, stTable, trayekJoin)

	return selectCols, joinClause
}

func ensureBBMExtraColumns(database *gorm.DB) {
	database.Exec(`ALTER TABLE public.opr_t_isibbm ADD COLUMN IF NOT EXISTS bbm_nosurattugas VARCHAR(50) DEFAULT ''`)
	database.Exec(`ALTER TABLE public.opr_t_isibbm ADD COLUMN IF NOT EXISTS bbm_trayek VARCHAR(150) DEFAULT ''`)
}

// =========================================================================
// GET SUGGESTION DAFTAR SURAT TUGAS SUPIR (Untuk Autocomplete Form BBM)
// GET /operasional/pengisian-bbm/surat-tugas-list?agen_id=...
// =========================================================================
func GetSuratTugasBBMList(c *gin.Context) {
	ptID, _ := c.Get("pt_id")
	ptStr := fmt.Sprintf("%v", ptID)
	if ptStr == "" || ptStr == "<nil>" {
		ptStr = "C"
	}
	database, ok := db.ResolveDB(ptStr)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Database tidak terhubung"})
		return
	}

	qParam := strings.ToUpper(strings.TrimSpace(c.Query("q")))

	type SuratTugasRow struct {
		NoSuratTugas string `gorm:"column:no_surat_tugas" json:"no_surat_tugas"`
		NoMobil      string `gorm:"column:no_mobil" json:"no_mobil"`
		NamaTrayek   string `gorm:"column:nama_trayek" json:"nama_trayek"`
		NipSopir1    string `gorm:"column:nip_sopir1" json:"nip_sopir1"`
		NipSopir2    string `gorm:"column:nip_sopir2" json:"nip_sopir2"`
		Sopir1Nama   string `gorm:"column:sopir1_nama" json:"sopir1_nama"`
	}

	list := make([]SuratTugasRow, 0)
	database.Raw(`
		SELECT * FROM (
			SELECT 
				UPPER(TRIM(COALESCE(
					NULLIF(to_jsonb(s)->>'esj_id', ''),
					NULLIF(to_jsonb(s)->>'sj_id', ''),
					NULLIF(to_jsonb(s)->>'sp_id', ''),
					NULLIF(to_jsonb(s)->>'st_id', ''),
					NULLIF(to_jsonb(s)->>'sts_id', ''),
					NULLIF(to_jsonb(s)->>'suratjalan_id', ''),
					(SELECT v FROM jsonb_each_text(to_jsonb(s)) WHERE k LIKE '%id' AND v ~ '^[0-9]{3}[A-Z]{2}[0-9]+' LIMIT 1),
					''
				))) AS no_surat_tugas,
				UPPER(REPLACE(TRIM(COALESCE(
					NULLIF(to_jsonb(s)->>'esj_kendid', ''),
					NULLIF(to_jsonb(s)->>'sj_kendid', ''),
					NULLIF(to_jsonb(s)->>'sp_kendid', ''),
					NULLIF(to_jsonb(s)->>'esj_nopol', ''),
					NULLIF(to_jsonb(s)->>'kend_id', ''),
					(SELECT v FROM jsonb_each_text(to_jsonb(s)) WHERE (k LIKE '%kend%' OR k LIKE '%nopol%' OR k LIKE '%mobil%') AND v ~ '^[A-Z]{1,2}\s*[0-9]{1,4}' LIMIT 1),
					''
				)), ' ', '')) AS no_mobil,
				UPPER(TRIM(COALESCE(
					NULLIF(to_jsonb(t)->>'trh_nama', ''),
					NULLIF(to_jsonb(t)->>'trayek_nama', ''),
					NULLIF(to_jsonb(s)->>'esj_tugas', ''),
					NULLIF(to_jsonb(s)->>'sp_tugas', ''),
					NULLIF(to_jsonb(s)->>'esj_ket', ''),
					NULLIF(to_jsonb(s)->>'sp_ket', ''),
					''
				))) AS nama_trayek,
				TRIM(COALESCE(
					NULLIF(to_jsonb(s)->>'esj_nipsopir1', ''),
					NULLIF(to_jsonb(s)->>'sj_nipsopir1', ''),
					NULLIF(to_jsonb(s)->>'sp_nipsopir1', ''),
					''
				)) AS nip_sopir1,
				TRIM(COALESCE(
					NULLIF(to_jsonb(s)->>'esj_nipsopir2', ''),
					NULLIF(to_jsonb(s)->>'sj_nipsopir2', ''),
					NULLIF(to_jsonb(s)->>'sp_nipsopir2', ''),
					''
				)) AS nip_sopir2,
				COALESCE(TRIM(k1.kry_nama), '') AS sopir1_nama
			FROM public.opr_t_esuratjalan s
			LEFT JOIN public.opr_m_trayekh t 
				ON TRIM(COALESCE(
					NULLIF(to_jsonb(s)->>'esj_trayekid', ''),
					NULLIF(to_jsonb(s)->>'sj_trayekid', ''),
					NULLIF(to_jsonb(s)->>'sp_trayekid', ''),
					NULLIF(to_jsonb(s)->>'esj_trhid', ''),
					''
				)) = TRIM(COALESCE(to_jsonb(t)->>'trh_id', to_jsonb(t)->>'trayek_id', ''))
			LEFT JOIN public.hrd_m_karyawan k1
				ON TRIM(COALESCE(
					NULLIF(to_jsonb(s)->>'esj_nipsopir1', ''),
					NULLIF(to_jsonb(s)->>'sj_nipsopir1', ''),
					NULLIF(to_jsonb(s)->>'sp_nipsopir1', ''),
					''
				)) = TRIM(k1.kry_nip)
		) sub
		WHERE sub.no_surat_tugas <> ''
		  AND (? = '' OR sub.no_surat_tugas LIKE '%' || ? || '%')
		ORDER BY sub.no_surat_tugas DESC
		LIMIT 200
	`, qParam, qParam).Scan(&list)

	c.JSON(http.StatusOK, gin.H{"status": "success", "data": list})
}
