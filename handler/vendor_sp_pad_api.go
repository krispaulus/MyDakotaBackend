package handler

import (
	"fmt"
	"net/http"
	"strings"

	"dakotagroup/business-insight-be/db"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// Middleware autentikasi API Key khusus Vendor Ekspedisi Lain
// Middleware autentikasi API Key khusus Vendor Ekspedisi Lain (dari Manajemen Configurasi / glb_m_param)
func VendorAPIKeyAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		apiKey := strings.TrimSpace(c.GetHeader("X-API-Key"))
		if apiKey == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"status":  "error",
				"message": "Header X-API-Key wajib disertakan",
			})
			return
		}

		database, ok := db.ResolveDB("C")
		if !ok || database == nil {
			database = db.GetDB()
		}

		var cfg struct {
			VarName string `gorm:"column:var_name"`
			Desc    string `gorm:"column:var_desc"`
		}

		// Parameterized query ke public.glb_m_param (aman dari SQL injection)
		err := database.Raw(`
			SELECT 
				TRIM(set_varname) AS var_name,
				COALESCE(NULLIF(TRIM(set_description), ''), TRIM(set_varname)) AS var_desc
			FROM public.glb_m_param
			WHERE UPPER(TRIM(set_varname)) LIKE 'VENDOR_API_%'
			  AND TRIM(set_varvalue) = ?
			LIMIT 1
		`, apiKey).Scan(&cfg).Error

		if err != nil || cfg.VarName == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"status":  "error",
				"message": "API Key tidak valid atau belum terdaftar di Manajemen Configurasi",
			})
			return
		}

		// Ambil nama vendor dari nama variabel (contoh: VENDOR_API_LSJ -> LSJ)
		vendorLabel := strings.TrimPrefix(strings.ToUpper(cfg.VarName), "VENDOR_API_")
		c.Set("vendor_name", vendorLabel)
		c.Next()
	}
}

func resolveVendorDB() *gorm.DB {
	database, ok := db.ResolveDB("C")
	if !ok || database == nil {
		return db.GetDB()
	}
	return database
}

// 1. ENDPOINT GET SP-PAD BY NOMOR SP-PAD (Hasil Scan QR)
// GET /api/vendor/sp-pad/:no_sp_pad
func VendorGetSPPAD(c *gin.Context) {
	noSP := strings.ToUpper(strings.TrimSpace(c.Param("no_sp_pad")))
	if noSP == "" {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Nomor SP-PAD wajib diisi"})
		return
	}

	database := resolveVendorDB()

	var header struct {
		NoSPPAD      string `gorm:"column:no_sp_pad" json:"no_sp_pad"`
		TanggalSP    string `gorm:"column:tanggal_sp" json:"tanggal_sp"`
		CabangAsal   string `gorm:"column:cabang_asal" json:"cabang_asal"`
		ExpedisiLain string `gorm:"column:expedisi_lain" json:"expedisi_lain"`
		NoMobil      string `gorm:"column:no_mobil" json:"no_mobil"`
		SuratTugas   string `gorm:"column:surat_tugas" json:"surat_tugas"`
		StatusAktif  string `gorm:"column:status_aktif" json:"status_aktif"`
	}

	err := database.Raw(`
		SELECT 
			TRIM(h.spp_eid) AS no_sp_pad,
			TO_CHAR(h.spp_tanggal, 'YYYY-MM-DD HH24:MI:SS') AS tanggal_sp,
			COALESCE(TRIM(a.agen_nama), '-') AS cabang_asal,
			COALESCE(TRIM(h.spp_expedisilain), '-') AS expedisi_lain,
			COALESCE(TRIM(sj.sjh_kendid), '-') AS no_mobil,
			COALESCE(TRIM(h.spp_surattugas), '-') AS surat_tugas,
			COALESCE(TRIM(h.spp_aktifyn), 'Y') AS status_aktif
		FROM public.opr_t_esp_pad h
		LEFT JOIN public.glb_m_agen a ON TRIM(h.spp_asalagenid::varchar) = TRIM(a.agen_id::varchar)
		LEFT JOIN public.opr_t_esuratjalan sj ON TRIM(h.spp_surattugas) = TRIM(sj.sjh_id)
		WHERE UPPER(TRIM(h.spp_eid)) = ?
		LIMIT 1
	`, noSP).Scan(&header).Error

	if err != nil || header.NoSPPAD == "" {
		c.JSON(http.StatusNotFound, gin.H{"status": "error", "message": "Nomor SP-PAD tidak ditemukan"})
		return
	}

	vendorName := fmt.Sprintf("%v", c.MustGet("vendor_name"))
	if !isVendorAuthorizedForSP(header.ExpedisiLain, vendorName) {
		c.JSON(http.StatusForbidden, gin.H{
			"status":  "error",
			"message": fmt.Sprintf("Akses ditolak: SP-PAD ini bukan untuk vendor %s", vendorName),
		})
		return
	}

	type BTTBrief struct {
		NoBTT    string `gorm:"column:no_btt" json:"no_btt"`
		NoSJ     string `gorm:"column:no_sj" json:"no_sj"`
		Penerima string `gorm:"column:penerima" json:"penerima"`
		Kota     string `gorm:"column:kota" json:"kota"`
		Koli     int    `gorm:"column:koli" json:"koli"`
	}

	bttList := make([]BTTBrief, 0)
	database.Raw(`
		SELECT 
			TRIM(pd.sppd_bttid) AS no_btt,
			COALESCE(NULLIF(TRIM(e.bttt_nosuratjalan), ''), '-') AS no_sj,
			COALESCE(TRIM(e.bttt_tujuannama), '-') AS penerima,
			COALESCE(TRIM(e.bttt_tujuankota), '-') AS kota,
			COALESCE(NULLIF(e.bttt_jmlunit, 0), 1)::int AS koli
		FROM public.opr_t_esp_paddetil pd
		LEFT JOIN public.mkt_t_econote e ON LEFT(TRIM(pd.sppd_bttid), 16) = LEFT(TRIM(e.bttt_id), 16)
		WHERE UPPER(TRIM(pd.sppd_esptid)) = ?
		ORDER BY pd.sppd_bttid ASC
	`, noSP).Scan(&bttList)

	c.JSON(http.StatusOK, gin.H{
		"status":     "success",
		"sp_pad":     header,
		"total_btt":  len(bttList),
		"daftar_btt": bttList,
	})
}

// 2. ENDPOINT GET DETAIL BTT (Koli, Berat, Volume, Ukuran, Isi, Pengirim, Penerima)
// GET /api/vendor/btt/:no_btt
func VendorGetBTTDetail(c *gin.Context) {
	noBTT := strings.ToUpper(strings.TrimSpace(c.Param("no_btt")))
	if len(noBTT) > 16 {
		noBTT = noBTT[:16]
	}
	if noBTT == "" {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Nomor BTT wajib diisi"})
		return
	}

	database := resolveVendorDB()

	var detail struct {
		NoBTT          string  `gorm:"column:no_btt" json:"no_btt"`
		NoSuratJalan   string  `gorm:"column:no_surat_jalan" json:"no_surat_jalan"`
		TanggalBTT     string  `gorm:"column:tanggal_btt" json:"tanggal_btt"`
		Koli           int     `gorm:"column:koli" json:"koli"`
		BeratAsli      float64 `gorm:"column:berat_asli" json:"berat_asli"`
		BeratVolume    float64 `gorm:"column:berat_volume" json:"berat_volume"`
		Ukuran         string  `gorm:"column:ukuran" json:"ukuran"`
		IsiKiriman     string  `gorm:"column:isi_kiriman" json:"isi_kiriman"`
		PengirimNama   string  `gorm:"column:pengirim_nama" json:"pengirim_nama"`
		PengirimAlamat string  `gorm:"column:pengirim_alamat" json:"pengirim_alamat"`
		PengirimKota   string  `gorm:"column:pengirim_kota" json:"pengirim_kota"`
		PengirimTelp   string  `gorm:"column:pengirim_telp" json:"pengirim_telp"`
		PenerimaNama   string  `gorm:"column:penerima_nama" json:"penerima_nama"`
		PenerimaAlamat string  `gorm:"column:penerima_alamat" json:"penerima_alamat"`
		PenerimaKota   string  `gorm:"column:penerima_kota" json:"penerima_kota"`
		PenerimaTelp   string  `gorm:"column:penerima_telp" json:"penerima_telp"`
	}

	vendorName := strings.ToUpper(strings.TrimSpace(fmt.Sprintf("%v", c.MustGet("vendor_name"))))

	// Di dalam VendorGetBTTDetail:
	err := database.Raw(`
		SELECT 
			TRIM(e.bttt_id) AS no_btt,
			COALESCE(NULLIF(TRIM(e.bttt_nosuratjalan), ''), '-') AS no_surat_jalan,
			COALESCE(TO_CHAR(e.bttt_tanggal, 'YYYY-MM-DD'), '-') AS tanggal_btt,
			COALESCE(NULLIF(e.bttt_jmlunit, 0), 1)::int AS koli,
			COALESCE(e.bttt_berat, 0) AS berat_asli,
			COALESCE(e.bttt_beratvol, 0) AS berat_volume,
			COALESCE(NULLIF(TRIM(e.bttt_ukuran::varchar), ''), '-') AS ukuran,
			COALESCE(
				NULLIF(TRIM(e.bttt_isikiriman), ''),
				NULLIF(TRIM(e.bttt_namabarang), ''),
				NULLIF(TRIM(e.bttt_ket), ''),
				'-'
			) AS isi_kiriman,
			COALESCE(TRIM(e.bttt_asalname), '-') AS pengirim_nama,
			COALESCE(TRIM(e.bttt_asalalamat), '-') AS pengirim_alamat,
			COALESCE(TRIM(e.bttt_asalkota), '-') AS pengirim_kota,
			COALESCE(TRIM(e.bttt_asaltelp), '-') AS pengirim_telp,
			COALESCE(TRIM(e.bttt_tujuannama), '-') AS penerima_nama,
			COALESCE(TRIM(e.bttt_tujuanalamat), '-') AS penerima_alamat,
			COALESCE(TRIM(e.bttt_tujuankota), '-') AS penerima_kota,
			COALESCE(TRIM(e.bttt_tujuantelp), '-') AS penerima_telp
		FROM public.mkt_t_econote e
		INNER JOIN public.opr_t_esp_paddetil pd ON LEFT(TRIM(pd.sppd_bttid), 16) = LEFT(TRIM(e.bttt_id), 16)
		INNER JOIN public.opr_t_esp_pad h ON TRIM(h.spp_eid) = TRIM(pd.sppd_esptid)
		WHERE UPPER(LEFT(TRIM(e.bttt_id), 16)) = ?
		  AND UPPER(TRIM(h.spp_expedisilain)) LIKE ?
		LIMIT 1
	`, noBTT, "%"+vendorName+"%").Scan(&detail).Error

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Query error: " + err.Error()})
		return
	}
	if detail.NoBTT == "" {
		c.JSON(http.StatusNotFound, gin.H{"status": "error", "message": "Detail BTT tidak ditemukan atau tidak terdaftar pada SP-PAD"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status": "success",
		"data":   detail,
	})
}

// 3. ENDPOINT GET BARCODE KOLI PER BTT
// GET /api/vendor/btt/:no_btt/koli
func VendorGetBTTKoliBarcode(c *gin.Context) {
	noBTT := strings.ToUpper(strings.TrimSpace(c.Param("no_btt")))
	if len(noBTT) > 16 {
		noBTT = noBTT[:16]
	}
	if noBTT == "" {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Nomor BTT wajib diisi"})
		return
	}

	database := resolveVendorDB()
	vendorName := strings.ToUpper(strings.TrimSpace(fmt.Sprintf("%v", c.MustGet("vendor_name"))))

	// Validasi kepemilikan SP-PAD untuk BTT ini terlebih dahulu
	var allowed int64
	database.Raw(`
		SELECT COUNT(*)
		FROM public.opr_t_esp_paddetil pd
		INNER JOIN public.opr_t_esp_pad h ON TRIM(h.spp_eid) = TRIM(pd.sppd_esptid)
		WHERE UPPER(LEFT(TRIM(pd.sppd_bttid), 16)) = ?
		  AND UPPER(TRIM(h.spp_expedisilain)) LIKE ?
	`, noBTT, "%"+vendorName+"%").Scan(&allowed)

	if allowed == 0 {
		c.JSON(http.StatusForbidden, gin.H{
			"status":  "error",
			"message": "Akses ditolak: BTT tidak ditemukan atau bukan milik vendor Anda",
		})
		return
	}

	type KoliBarcode struct {
		BarcodeKoli string  `gorm:"column:barcode_koli" json:"barcode_koli"`
		UrutanKoli  int     `gorm:"column:urutan_koli" json:"urutan_koli"`
		BeratKoli   float64 `gorm:"column:berat_koli" json:"berat_koli"`
	}

	koliList := make([]KoliBarcode, 0)
	database.Raw(`
		SELECT DISTINCT
			TRIM(d.loadd_bttkoliid) AS barcode_koli,
			ROW_NUMBER() OVER (ORDER BY d.loadd_bttkoliid ASC)::int AS urutan_koli,
			0::numeric AS berat_koli
		FROM public.opr_t_loadingd d
		INNER JOIN public.opr_t_esp_paddetil pd ON LEFT(TRIM(pd.sppd_bttid), 16) = LEFT(TRIM(d.loadd_bttkoliid), 16)
		INNER JOIN public.opr_t_esp_pad h ON TRIM(h.spp_eid) = TRIM(pd.sppd_esptid)
		WHERE UPPER(LEFT(TRIM(d.loadd_bttkoliid), 16)) = ?
		  AND UPPER(TRIM(h.spp_expedisilain)) LIKE ?
		ORDER BY barcode_koli ASC
	`, noBTT, "%"+vendorName+"%").Scan(&koliList)

	c.JSON(http.StatusOK, gin.H{
		"status":     "success",
		"no_btt":     noBTT,
		"total_koli": len(koliList),
		"koli_list":  koliList,
	})
}

// 4. ENDPOINT FLAG SERAH TERIMA BARANG DI VENDOR (Saat Vendor Scan QR)
// POST /api/vendor/sp-pad/:no_sp_pad/ack
func VendorAcknowledgeSPPAD(c *gin.Context) {
	noSP := strings.ToUpper(strings.TrimSpace(c.Param("no_sp_pad")))
	vendorName, _ := c.Get("vendor_name")

	var req struct {
		PenerimaVendor string `json:"penerima_vendor"`
	}
	_ = c.ShouldBindJSON(&req)

	updateBy := strings.TrimSpace(fmt.Sprintf("%v", vendorName))
	if strings.TrimSpace(req.PenerimaVendor) != "" {
		updateBy = fmt.Sprintf("%s (%s)", updateBy, strings.ToUpper(strings.TrimSpace(req.PenerimaVendor)))
	}
	if len(updateBy) > 30 {
		updateBy = updateBy[:30]
	}

	database := resolveVendorDB()

	var spInfo struct {
		AktifYN      string `gorm:"column:aktif_yn"`
		ExpedisiLain string `gorm:"column:expedisi_lain"`
	}
	err := database.Raw(`
		SELECT COALESCE(TRIM(spp_aktifyn), 'Y') AS aktif_yn,
		       COALESCE(TRIM(spp_expedisilain), '') AS expedisi_lain
		FROM public.opr_t_esp_pad
		WHERE UPPER(TRIM(spp_eid)) = ?
		LIMIT 1
	`, noSP).Scan(&spInfo).Error

	if err != nil || spInfo.AktifYN == "" {
		c.JSON(http.StatusNotFound, gin.H{"status": "error", "message": "Nomor SP-PAD tidak ditemukan"})
		return
	}
	if !isVendorAuthorizedForSP(spInfo.ExpedisiLain, fmt.Sprintf("%v", vendorName)) {
		c.JSON(http.StatusForbidden, gin.H{"status": "error", "message": "Akses ditolak: SP-PAD ini bukan milik vendor Anda"})
		return
	}
	if spInfo.AktifYN == "N" {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "SP-PAD ini sudah berstatus Non-Aktif / Batal"})
		return
	}

	// Update langsung ke kolom existing spp_aktifyn = 'V' (Diterima Vendor)
	res := database.Exec(`
		UPDATE public.opr_t_esp_pad
		SET spp_aktifyn = 'V',
		    spp_updateid = ?,
		    spp_updatetime = CURRENT_TIMESTAMP
		WHERE UPPER(TRIM(spp_eid)) = ?
	`, updateBy, noSP)

	if res.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal update status SP-PAD: " + res.Error.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":      "success",
		"message":     "Barang pada SP-PAD berhasil ditandai Diterima Vendor",
		"no_sp_pad":   noSP,
		"status_sp":   "Diterima Vendor",
		"diterima_by": updateBy,
	})
}

// Helper cek kecocokan vendor pada header SP-PAD
func isVendorAuthorizedForSP(expedisiLain string, vendorLabel string) bool {
	exp := strings.ToUpper(strings.TrimSpace(expedisiLain))
	vnd := strings.ToUpper(strings.TrimSpace(vendorLabel))
	if exp == "" || vnd == "" {
		return false
	}
	return strings.Contains(exp, vnd)
}

// ENDPOINT ALL-IN-ONE: SCAN QR SP-PAD -> AUTO FLAG DITERIMA VENDOR + RETURN FULL DATA (HEADER + DETAIL BTT + BARCODE KOLI)
// POST /api/vendor/sp-pad/:no_sp_pad/scan
func VendorScanAllInOneSPPAD(c *gin.Context) {
	noSP := strings.ToUpper(strings.TrimSpace(c.Param("no_sp_pad")))
	if noSP == "" {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Nomor SP-PAD wajib diisi"})
		return
	}

	vendorName := strings.ToUpper(strings.TrimSpace(fmt.Sprintf("%v", c.MustGet("vendor_name"))))

	var req struct {
		PenerimaVendor string `json:"penerima_vendor"`
	}
	_ = c.ShouldBindJSON(&req)

	database := resolveVendorDB()

	// 1. Ambil Header SP-PAD & Validasi Kepemilikan Vendor
	var header struct {
		NoSPPAD      string `gorm:"column:no_sp_pad" json:"no_sp_pad"`
		TanggalSP    string `gorm:"column:tanggal_sp" json:"tanggal_sp"`
		CabangAsal   string `gorm:"column:cabang_asal" json:"cabang_asal"`
		ExpedisiLain string `gorm:"column:expedisi_lain" json:"expedisi_lain"`
		NoMobil      string `gorm:"column:no_mobil" json:"no_mobil"`
		SuratTugas   string `gorm:"column:surat_tugas" json:"surat_tugas"`
		StatusAktif  string `gorm:"column:status_aktif" json:"status_aktif"`
	}

	err := database.Raw(`
		SELECT 
			TRIM(h.spp_eid) AS no_sp_pad,
			TO_CHAR(h.spp_tanggal, 'YYYY-MM-DD HH24:MI:SS') AS tanggal_sp,
			COALESCE(TRIM(a.agen_nama), '-') AS cabang_asal,
			COALESCE(TRIM(h.spp_expedisilain), '-') AS expedisi_lain,
			COALESCE(TRIM(sj.sjh_kendid), '-') AS no_mobil,
			COALESCE(TRIM(h.spp_surattugas), '-') AS surat_tugas,
			COALESCE(TRIM(h.spp_aktifyn), 'Y') AS status_aktif
		FROM public.opr_t_esp_pad h
		LEFT JOIN public.glb_m_agen a ON TRIM(h.spp_asalagenid::varchar) = TRIM(a.agen_id::varchar)
		LEFT JOIN public.opr_t_esuratjalan sj ON TRIM(h.spp_surattugas) = TRIM(sj.sjh_id)
		WHERE UPPER(TRIM(h.spp_eid)) = ?
		LIMIT 1
	`, noSP).Scan(&header).Error

	if err != nil || header.NoSPPAD == "" {
		c.JSON(http.StatusNotFound, gin.H{"status": "error", "message": "Nomor SP-PAD tidak ditemukan"})
		return
	}
	if !isVendorAuthorizedForSP(header.ExpedisiLain, vendorName) {
		c.JSON(http.StatusForbidden, gin.H{
			"status":  "error",
			"message": fmt.Sprintf("Akses ditolak: SP-PAD ini bukan untuk vendor %s", vendorName),
		})
		return
	}
	if header.StatusAktif == "N" {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "SP-PAD ini sudah berstatus Non-Aktif / Batal"})
		return
	}

	// 2. Otomatis Set Flag Diterima Vendor ('V') saat QR di-scan (hanya jika belum 'V')
	updateBy := vendorName
	if strings.TrimSpace(req.PenerimaVendor) != "" {
		updateBy = fmt.Sprintf("%s (%s)", vendorName, strings.ToUpper(strings.TrimSpace(req.PenerimaVendor)))
	}
	if len(updateBy) > 30 {
		updateBy = updateBy[:30]
	}

	if header.StatusAktif != "V" {
		if err := database.Exec(`
			UPDATE public.opr_t_esp_pad
			SET spp_aktifyn = 'V',
			    spp_updateid = ?,
			    spp_updatetime = CURRENT_TIMESTAMP
			WHERE UPPER(TRIM(spp_eid)) = ?
		`, updateBy, noSP).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal mencatat status Diterima Vendor: " + err.Error()})
			return
		}
		header.StatusAktif = "V"
	}

	// 3. Tarik Seluruh Detail BTT dalam SP-PAD sekaligus
	type BTTFullDetail struct {
		NoBTT          string   `gorm:"column:no_btt" json:"no_btt"`
		NoSuratJalan   string   `gorm:"column:no_surat_jalan" json:"no_surat_jalan"`
		TanggalBTT     string   `gorm:"column:tanggal_btt" json:"tanggal_btt"`
		Koli           int      `gorm:"column:koli" json:"koli"`
		BeratAsli      float64  `gorm:"column:berat_asli" json:"berat_asli"`
		BeratVolume    float64  `gorm:"column:berat_volume" json:"berat_volume"`
		Ukuran         string   `gorm:"column:ukuran" json:"ukuran"`
		IsiKiriman     string   `gorm:"column:isi_kiriman" json:"isi_kiriman"`
		PengirimNama   string   `gorm:"column:pengirim_nama" json:"pengirim_nama"`
		PengirimAlamat string   `gorm:"column:pengirim_alamat" json:"pengirim_alamat"`
		PengirimKota   string   `gorm:"column:pengirim_kota" json:"pengirim_kota"`
		PengirimTelp   string   `gorm:"column:pengirim_telp" json:"pengirim_telp"`
		PenerimaNama   string   `gorm:"column:penerima_nama" json:"penerima_nama"`
		PenerimaAlamat string   `gorm:"column:penerima_alamat" json:"penerima_alamat"`
		PenerimaKota   string   `gorm:"column:penerima_kota" json:"penerima_kota"`
		PenerimaTelp   string   `gorm:"column:penerima_telp" json:"penerima_telp"`
		BarcodeKoli    []string `gorm:"-" json:"barcode_koli"`
	}

	bttList := make([]BTTFullDetail, 0)
	database.Raw(`
		SELECT 
			TRIM(pd.sppd_bttid) AS no_btt,
			COALESCE(NULLIF(TRIM(e.bttt_nosuratjalan), ''), '-') AS no_surat_jalan,
			COALESCE(TO_CHAR(e.bttt_tanggal, 'YYYY-MM-DD'), '-') AS tanggal_btt,
			COALESCE(NULLIF(e.bttt_jmlunit, 0), 1)::int AS koli,
			COALESCE(e.bttt_berat, 0) AS berat_asli,
			COALESCE(e.bttt_beratvol, 0) AS berat_volume,
			COALESCE(NULLIF(TRIM(e.bttt_ukuran::varchar), ''), '-') AS ukuran,
			COALESCE(
				NULLIF(TRIM(e.bttt_isikiriman), ''),
				NULLIF(TRIM(e.bttt_namabarang), ''),
				NULLIF(TRIM(e.bttt_ket), ''),
				'-'
			) AS isi_kiriman,
			COALESCE(TRIM(e.bttt_asalname), '-') AS pengirim_nama,
			COALESCE(TRIM(e.bttt_asalalamat), '-') AS pengirim_alamat,
			COALESCE(TRIM(e.bttt_asalkota), '-') AS pengirim_kota,
			COALESCE(TRIM(e.bttt_asaltelp), '-') AS pengirim_telp,
			COALESCE(TRIM(e.bttt_tujuannama), '-') AS penerima_nama,
			COALESCE(TRIM(e.bttt_tujuanalamat), '-') AS penerima_alamat,
			COALESCE(TRIM(e.bttt_tujuankota), '-') AS penerima_kota,
			COALESCE(TRIM(e.bttt_tujuantelp), '-') AS penerima_telp
		FROM public.opr_t_esp_paddetil pd
		LEFT JOIN public.mkt_t_econote e ON LEFT(TRIM(pd.sppd_bttid), 16) = LEFT(TRIM(e.bttt_id), 16)
		WHERE UPPER(TRIM(pd.sppd_esptid)) = ?
		ORDER BY pd.sppd_bttid ASC
	`, noSP).Scan(&bttList)

	// 4. Tarik Semua Barcode Koli untuk seluruh BTT di SP-PAD ini dalam 1 query, lalu pasangkan ke tiap BTT
	type KoliRow struct {
		NoBTT       string `gorm:"column:no_btt"`
		BarcodeKoli string `gorm:"column:barcode_koli"`
	}
	koliRows := make([]KoliRow, 0)
	database.Raw(`
		SELECT DISTINCT
			LEFT(TRIM(pd.sppd_bttid), 16) AS no_btt,
			TRIM(d.loadd_bttkoliid) AS barcode_koli
		FROM public.opr_t_esp_paddetil pd
		INNER JOIN public.opr_t_loadingd d ON LEFT(TRIM(pd.sppd_bttid), 16) = LEFT(TRIM(d.loadd_bttkoliid), 16)
		WHERE UPPER(TRIM(pd.sppd_esptid)) = ?
		ORDER BY barcode_koli ASC
	`, noSP).Scan(&koliRows)

	koliMap := make(map[string][]string)
	for _, kr := range koliRows {
		koliMap[kr.NoBTT] = append(koliMap[kr.NoBTT], kr.BarcodeKoli)
	}

	for i := range bttList {
		btt16 := bttList[i].NoBTT
		if len(btt16) > 16 {
			btt16 = btt16[:16]
		}
		if list, ok := koliMap[btt16]; ok {
			bttList[i].BarcodeKoli = list
		} else {
			bttList[i].BarcodeKoli = make([]string, 0)
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"status":      "success",
		"message":     "SP-PAD berhasil dipindai dan ditandai Diterima Vendor",
		"status_sp":   "Diterima Vendor",
		"diterima_by": updateBy,
		"sp_pad":      header,
		"total_btt":   len(bttList),
		"daftar_btt":  bttList,
	})
}

// 5. ENDPOINT PENOLAKAN SP-PAD OLEH VENDOR
// POST /api/vendor/sp-pad/:no_sp_pad/reject
func VendorRejectSPPAD(c *gin.Context) {
	noSP := strings.ToUpper(strings.TrimSpace(c.Param("no_sp_pad")))
	if noSP == "" {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Nomor SP-PAD wajib diisi"})
		return
	}

	vendorName := strings.ToUpper(strings.TrimSpace(fmt.Sprintf("%v", c.MustGet("vendor_name"))))

	var req struct {
		AlasanPenolakan string `json:"alasan_penolakan"`
		PetugasVendor   string `json:"petugas_vendor"`
	}
	_ = c.ShouldBindJSON(&req)

	alasan := strings.TrimSpace(req.AlasanPenolakan)
	if alasan == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"status":  "error",
			"message": "Field alasan_penolakan wajib diisi saat menolak SP-PAD",
		})
		return
	}

	database := resolveVendorDB()

	var spInfo struct {
		AktifYN      string `gorm:"column:aktif_yn"`
		ExpedisiLain string `gorm:"column:expedisi_lain"`
	}
	err := database.Raw(`
		SELECT COALESCE(TRIM(spp_aktifyn), 'Y') AS aktif_yn,
		       COALESCE(TRIM(spp_expedisilain), '') AS expedisi_lain
		FROM public.opr_t_esp_pad
		WHERE UPPER(TRIM(spp_eid)) = ?
		LIMIT 1
	`, noSP).Scan(&spInfo).Error

	if err != nil || spInfo.AktifYN == "" {
		c.JSON(http.StatusNotFound, gin.H{"status": "error", "message": "Nomor SP-PAD tidak ditemukan"})
		return
	}
	if !isVendorAuthorizedForSP(spInfo.ExpedisiLain, vendorName) {
		c.JSON(http.StatusForbidden, gin.H{"status": "error", "message": "Akses ditolak: SP-PAD ini bukan milik vendor Anda"})
		return
	}
	if spInfo.AktifYN == "N" {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "SP-PAD ini sudah berstatus Non-Aktif / Batal"})
		return
	}

	updateBy := vendorName
	if strings.TrimSpace(req.PetugasVendor) != "" {
		updateBy = fmt.Sprintf("%s (%s)", vendorName, strings.ToUpper(strings.TrimSpace(req.PetugasVendor)))
	}
	if len(updateBy) > 30 {
		updateBy = updateBy[:30]
	}

	catatanTolak := fmt.Sprintf(" [DITOLAK: %s]", strings.ToUpper(alasan))
	if strings.Contains(strings.ToUpper(spInfo.ExpedisiLain), "[DITOLAK:") {
		catatanTolak = ""
	}

	res := database.Exec(`
		UPDATE public.opr_t_esp_pad
		SET spp_aktifyn = 'R',
		    spp_expedisilain = LEFT(TRIM(spp_expedisilain) || ?, 150),
		    spp_updateid = ?,
		    spp_updatetime = CURRENT_TIMESTAMP
		WHERE UPPER(TRIM(spp_eid)) = ?
	`, catatanTolak, updateBy, noSP)

	if res.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal menyimpan status penolakan: " + res.Error.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":           "success",
		"message":          "SP-PAD berhasil ditandai Ditolak Vendor",
		"no_sp_pad":        noSP,
		"status_sp":        "Ditolak Vendor",
		"alasan_penolakan": alasan,
		"ditolak_by":       updateBy,
	})
}
