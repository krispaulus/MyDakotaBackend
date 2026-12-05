package handler

import (
	"dakotagroup/business-insight-be/db"
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// =========================================================================
// 🔎 ENDPOINT HISTORY LISTER: MENAMPILKAN DAFTAR SURAT LOPER BARANG (DYNAMIC)
// =========================================================================
func GetHistoryLoper(c *gin.Context) {
	// 1. Ambil Identitas Tenant / Branch Active dari JWT Context
	ptID, _ := c.Get("pt_id")
	currentTenant := fmt.Sprintf("%v", ptID)
	currentDatabase, _ := db.ResolveDB(currentTenant)

	// 2. Tangkap Parameter Filter dari Frontend Query String (mendukung tgla/tgle & tgl_awal/tgl_akhir)
	tglAwal := strings.TrimSpace(c.Query("tgla"))
	if tglAwal == "" {
		tglAwal = strings.TrimSpace(c.Query("tgl_awal"))
	}
	tglAkhir := strings.TrimSpace(c.Query("tgle"))
	if tglAkhir == "" {
		tglAkhir = strings.TrimSpace(c.Query("tgl_akhir"))
	}

	noLoper := strings.TrimSpace(c.Query("loper_id"))
	if noLoper == "" {
		noLoper = strings.TrimSpace(c.Query("no_loper"))
	}
	noMobil := strings.TrimSpace(c.Query("no_mobil"))
	sopir := strings.TrimSpace(c.Query("sopir"))
	kerani := strings.TrimSpace(c.Query("kerani"))
	noBTT := strings.TrimSpace(c.Query("no_btt"))

	// 3. Rancang Query Utama dengan Pembersih Tipe Data ::text & Penjaga Duplikasi JOIN
	baseQuery := currentDatabase.Table("public.opr_t_eloper AS l").
		Select(`
			l.loper_eid,
			TO_CHAR(l.loper_tanggal::timestamp, 'YYYY-MM-DD HH24:MI:SS') AS loper_tanggal,
			l.loper_nomobil,
			l.loper_nipsopir,
			l.loper_nipkerani,
			l.loper_updateid,
			l.loper_aktifyn,
			l.loper_keraniyn,
			COALESCE(k_sopir.kry_nama, 'TANPA SOPIR') AS sopir_nama,
			COALESCE(k_kerani.kry_nama, 'TANPA KERANI') AS kerani_nama,
			COALESCE(SUM(c.bttt_tagihtujuan::numeric), 0) AS total_cod,
			COUNT(DISTINCT d.loperd_bttid) AS jumlah_btt
		`).
		Joins("LEFT JOIN public.opr_t_eloperdetail d ON l.loper_eid::text = d.loperd_eloperid::text").
		Joins("LEFT JOIN public.mkt_t_econote c ON d.loperd_bttid::text = c.bttt_id::text").
		Joins("LEFT JOIN public.hrd_m_karyawan k_sopir ON l.loper_nipsopir::text = k_sopir.kry_nip::text").
		Joins("LEFT JOIN public.hrd_m_karyawan k_kerani ON l.loper_nipkerani::text = k_kerani.kry_nip::text")

	// 4. Injeksi Filter Dinamis
	if tglAwal != "" && tglAkhir != "" {
		baseQuery = baseQuery.Where("l.loper_tanggal::timestamp::date BETWEEN ? AND ?", tglAwal, tglAkhir)
	}
	if noLoper != "" {
		baseQuery = baseQuery.Where("l.loper_eid ILIKE ?", "%"+noLoper+"%")
	}
	if noMobil != "" {
		baseQuery = baseQuery.Where("l.loper_nomobil ILIKE ?", "%"+noMobil+"%")
	}
	if sopir != "" {
		baseQuery = baseQuery.Where("(k_sopir.kry_nama ILIKE ? OR l.loper_nipsopir ILIKE ?)", "%"+sopir+"%", "%"+sopir+"%")
	}
	if kerani != "" {
		baseQuery = baseQuery.Where("(k_kerani.kry_nama ILIKE ? OR l.loper_nipkerani ILIKE ?)", "%"+kerani+"%", "%"+kerani+"%")
	}
	if noBTT != "" {
		baseQuery = baseQuery.Where(`EXISTS (
			SELECT 1 FROM public.opr_t_eloperdetail d_flt
			WHERE TRIM(d_flt.loperd_eloperid::text) = TRIM(l.loper_eid::text)
			  AND TRIM(d_flt.loperd_bttid::text) ILIKE ?
		)`, "%"+noBTT+"%")
	}

	// 5. Eksekusi Pengelompokan (Group By) & Urutan Data Terbaru
	var results []map[string]interface{}
	err := baseQuery.Group("l.loper_eid, l.loper_tanggal, l.loper_nomobil, l.loper_nipsopir, l.loper_nipkerani, l.loper_updateid, l.loper_aktifyn, l.loper_keraniyn, k_sopir.kry_nama, k_kerani.kry_nama").
		Order("l.loper_tanggal DESC, l.loper_eid DESC").
		Find(&results).Error

	// 6. Response Handlers
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal memuat history Loper: " + err.Error()})
		return
	}

	if len(results) == 0 {
		c.JSON(http.StatusOK, []map[string]interface{}{})
		return
	}

	c.JSON(http.StatusOK, results)
}
