package handler

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"strconv"

	"dakotagroup/business-insight-be/db"

	"gorm.io/gorm"
)

func resolveInsentifDB(c *gin.Context) *gorm.DB {
	ptID, exists := c.Get("pt_id")
	if !exists || fmt.Sprintf("%v", ptID) == "" {
		ptID = c.Query("pt_id")
		if ptID == "" {
			ptID = "C"
		}
	}
	database, ok := db.ResolveDB(fmt.Sprintf("%v", ptID))
	if !ok {
		return db.DB
	}
	return database
}

func getUsernameContext(c *gin.Context) string {
	u, exists := c.Get("username")
	if !exists || fmt.Sprintf("%v", u) == "" {
		return "SYSTEM"
	}
	return strings.TrimSpace(fmt.Sprintf("%v", u))
}

func isSuperAdminContext(c *gin.Context) bool {
	for _, key := range []string{"usertype", "role", "role_akses"} {
		if v, exists := c.Get(key); exists {
			role := strings.ToUpper(strings.TrimSpace(fmt.Sprintf("%v", v)))
			if role == "S" || role == "SUPERADMIN" {
				return true
			}
		}
	}
	username := strings.ToLower(getUsernameContext(c))
	return strings.HasPrefix(username, "super") || username == "kholid"
}

// ============================================================================
//  1. GET /api/marketing/insentif-pic/options
//     Mengambil daftar Cabang aktif, Persen Insentif aktif, & Pencarian Karyawan PIC
//
// ============================================================================
func GetInsentifPICOptions(c *gin.Context) {
	database := resolveInsentifDB(c)
	q := strings.TrimSpace(c.Query("q"))

	// Jika ada parameter ?q=, lakukan autocomplete karyawan PIC
	if q != "" {
		var pics []map[string]interface{}
		err := database.Raw(`
			SELECT DISTINCT
				TRIM(k.kry_nip) AS nip,
				TRIM(k.kry_nama) AS nama
			FROM public.hrd_m_karyawan k
			INNER JOIN public.mkt_m_customer c
				ON TRIM(c.cust_pic) = TRIM(k.kry_nip)
			WHERE COALESCE(k.kry_aktifyn, 'Y') = 'Y'
			  AND TRIM(COALESCE(c.cust_pic, '')) <> ''
			  AND (TRIM(k.kry_nip) ILIKE ? OR TRIM(k.kry_nama) ILIKE ?)
			ORDER BY TRIM(k.kry_nama) ASC
			LIMIT 25
		`, "%"+q+"%", "%"+q+"%").Scan(&pics).Error

		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "success", "data": pics})
		return
	}

	// Ambil daftar cabang aktif (filter kode numerik saja agar tidak duplikat dengan kode bandara/agen lama)
	var cabangs []map[string]interface{}
	database.Raw(`
		SELECT DISTINCT TRIM(agen_id) AS agen_id, TRIM(agen_nama) AS agen_nama
		FROM public.glb_m_agen
		WHERE COALESCE(agen_aktifyn, 'Y') = 'Y'
		  AND TRIM(agen_id) ~ '^[0-9]+$'
		  AND TRIM(COALESCE(agen_nama, '')) <> ''
		ORDER BY TRIM(agen_nama) ASC
	`).Scan(&cabangs)

	// Ambil parameter persen INSENTIF_PIC
	var persenParam string
	database.Raw(`
		SELECT TRIM(set_varvalue)
		FROM public.glb_m_param
		WHERE UPPER(TRIM(set_varname)) = 'INSENTIF_PIC'
		ORDER BY CASE WHEN TRIM(set_cabid) = '1' THEN 0 ELSE 1 END ASC
		LIMIT 1
	`).Scan(&persenParam)

	c.JSON(http.StatusOK, gin.H{
		"status":       "success",
		"cabangs":      cabangs,
		"persen_param": persenParam,
	})
}

// ============================================================================
//  2. GET /api/marketing/insentif-pic
//     List Dokumen Insentif PIC / Superadmin dengan Filter
//
// ============================================================================
func GetInsentifPICList(c *gin.Context) {
	database := resolveInsentifDB(c)

	tgl1 := strings.TrimSpace(c.Query("tgl1"))
	tgl2 := strings.TrimSpace(c.Query("tgl2"))
	agenID := strings.TrimSpace(c.Query("agenid"))
	picNama := strings.TrimSpace(c.Query("picnama"))
	status := strings.TrimSpace(c.Query("status"))

	var conds []string
	var args []interface{}

	conds = append(conds, "COALESCE(h.ipich_deleteyn, 'N') = 'N'")

	if tgl1 != "" && tgl2 != "" {
		conds = append(conds, "h.ipich_periodeawal <= ?::timestamp AND h.ipich_periodeakhir >= ?::timestamp")
		args = append(args, tgl2+" 23:59:59", tgl1+" 00:00:00")
	} else if tgl1 != "" {
		conds = append(conds, "h.ipich_periodeakhir >= ?::timestamp")
		args = append(args, tgl1+" 00:00:00")
	} else if tgl2 != "" {
		conds = append(conds, "h.ipich_periodeawal <= ?::timestamp")
		args = append(args, tgl2+" 23:59:59")
	}

	if agenID != "" {
		paddedAgen := fmt.Sprintf("%03s", agenID)
		if len(paddedAgen) > 3 {
			paddedAgen = paddedAgen[len(paddedAgen)-3:]
		}
		conds = append(conds, "TRIM(h.ipich_agenid) = ?")
		args = append(args, paddedAgen)
	}

	if picNama != "" {
		conds = append(conds, "(h.ipich_picnama ILIKE ? OR k.kry_nama ILIKE ?)")
		args = append(args, "%"+picNama+"%", "%"+picNama+"%")
	}

	if status != "" {
		conds = append(conds, "UPPER(TRIM(h.ipich_status)) = UPPER(?)")
		args = append(args, status)
	}

	whereClause := strings.Join(conds, " AND ")

	query := fmt.Sprintf(`
		SELECT 
			TRIM(h.ipich_no) AS ipich_no,
			TO_CHAR(h.ipich_tanggal, 'YYYY-MM-DD') AS ipich_tanggal,
			TRIM(h.ipich_picnama) AS ipich_picnama,
			COALESCE(TRIM(k.kry_nama), '') AS pic_kry_nama,
			TO_CHAR(h.ipich_periodeawal, 'YYYY-MM-DD') AS ipich_periodeawal,
			TO_CHAR(h.ipich_periodeakhir, 'YYYY-MM-DD') AS ipich_periodeakhir,
			TRIM(h.ipich_agenid) AS ipich_agenid,
			COALESCE(h.ipich_perseninsentif, 0) AS ipich_perseninsentif,
			COALESCE(h.ipich_totalbiayakirim, 0) AS ipich_totalbiayakirim,
			COALESCE(h.ipich_totalinsentifkotor, 0) AS ipich_totalinsentifkotor,
			COALESCE(h.ipich_totalpenguranganklaim, 0) AS ipich_totalpenguranganklaim,
			COALESCE(h.ipich_totalpenguranganinsentif, 0) AS ipich_totalpenguranganinsentif,
			COALESCE(h.ipich_totalinsentifbersih, 0) AS ipich_totalinsentifbersih,
			UPPER(TRIM(COALESCE(h.ipich_status, 'DRAFT'))) AS ipich_status
		FROM public.mkt_t_insentifpich h
		LEFT JOIN public.hrd_m_karyawan k ON TRIM(k.kry_nip) = TRIM(h.ipich_picnama)
		WHERE %s
		ORDER BY h.ipich_tanggal DESC, h.ipich_no DESC
		LIMIT 500
	`, whereClause)

	var results []map[string]interface{}
	if err := database.Raw(query, args...).Scan(&results).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal memuat daftar insentif: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "success", "data": results})
}

// ============================================================================
//  3. GET /api/marketing/insentif-pic/detail/:no
//     Mengambil Header, Detail BTT (Summary Atas + Saran Perbaikan),
//     Klaim Pengurang (Summary Bawah), dan Rekap per Customer
//
// ============================================================================
func GetInsentifPICDetail(c *gin.Context) {
	database := resolveInsentifDB(c)
	noDok := strings.TrimSpace(c.Param("no"))

	if noDok == "" {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "No. Dokumen tidak valid"})
		return
	}

	// 1. Header
	var header map[string]interface{}
	err := database.Raw(`
		SELECT 
			TRIM(h.ipich_no) AS ipich_no,
			TO_CHAR(h.ipich_tanggal, 'YYYY-MM-DD') AS ipich_tanggal,
			TRIM(h.ipich_picnama) AS ipich_picnama,
			COALESCE(TRIM(k.kry_nama), '') AS pic_kry_nama,
			TO_CHAR(h.ipich_periodeawal, 'YYYY-MM-DD') AS ipich_periodeawal,
			TO_CHAR(h.ipich_periodeakhir, 'YYYY-MM-DD') AS ipich_periodeakhir,
			TRIM(h.ipich_agenid) AS ipich_agenid,
			COALESCE(h.ipich_perseninsentif, 0) AS ipich_perseninsentif,
			COALESCE(h.ipich_totalbiayakirim, 0) AS ipich_totalbiayakirim,
			COALESCE(h.ipich_totalinsentifkotor, 0) AS ipich_totalinsentifkotor,
			COALESCE(h.ipich_totalpenguranganklaim, 0) AS ipich_totalpenguranganklaim,
			COALESCE(h.ipich_totalpenguranganinsentif, 0) AS ipich_totalpenguranganinsentif,
			COALESCE(h.ipich_totalinsentifbersih, 0) AS ipich_totalinsentifbersih,
			UPPER(TRIM(COALESCE(h.ipich_status, 'DRAFT'))) AS ipich_status
		FROM public.mkt_t_insentifpich h
		LEFT JOIN public.hrd_m_karyawan k ON TRIM(k.kry_nip) = TRIM(h.ipich_picnama)
		WHERE TRIM(h.ipich_no) = ? AND COALESCE(h.ipich_deleteyn, 'N') = 'N'
		LIMIT 1
	`, noDok).Scan(&header).Error

	if err != nil || len(header) == 0 {
		c.JSON(http.StatusNotFound, gin.H{"status": "error", "message": "Dokumen Insentif tidak ditemukan"})
		return
	}

	// 2. Detail BTT (Summary Atas) + Live Diagnosa LSPB untuk Saran Perbaikan
	var details []map[string]interface{}
	err = database.Raw(`
		SELECT 
			d.ipicd_id,
			TRIM(d.ipicd_bttid) AS ipicd_bttid,
			TRIM(COALESCE(d.ipicd_artihid, '')) AS ipicd_artihid,
			TRIM(COALESCE(d.ipicd_custid, '')) AS ipicd_custid,
			TRIM(COALESCE(d.ipicd_custname, '')) AS ipicd_custname,
			COALESCE(NULLIF(TRIM(e.bttt_tujuankota), ''), '-') AS kota_tujuan,
			COALESCE(bbl.bbl_penerima, '') AS nama_penerima,
			CASE TRIM(COALESCE(e.bttt_servid::text, ''))
				WHEN '1' THEN 'Darat'
				WHEN '2' THEN 'Laut'
				WHEN '3' THEN 'Udara'
				ELSE ''
			END AS layanan,
			CASE UPPER(TRIM(COALESCE(e.bttt_service, '')))
				WHEN 'R' THEN 'Reguler'
				WHEN 'C' THEN 'Charter'
				ELSE ''
			END AS jenis_kiriman,
			COALESCE(TO_CHAR(d.ipicd_tgllunas, 'YYYY-MM-DD'), '') AS ipicd_tgllunas,
			COALESCE(d.ipicd_biayakirim, 0) AS ipicd_biayakirim,
			COALESCE(e.bttt_biayapenerus, 0) AS biaya_penerus,
			COALESCE(p.pck_biaya, 0) AS biaya_packing,
			(COALESCE(d.ipicd_biayakirim, 0) + COALESCE(e.bttt_biayapenerus, 0) + COALESCE(p.pck_biaya, 0)) AS total_tagihan,
			COALESCE(d.ipicd_perseninsentif, 0) AS ipicd_perseninsentif,
			COALESCE(d.ipicd_nilaiinsentif, 0) AS ipicd_nilaiinsentif,
			COALESCE(TO_CHAR(d.ipicd_tglwajibkembali, 'YYYY-MM-DD'), '') AS ipicd_tglwajibkembali,
			COALESCE(TO_CHAR(d.ipicd_tglkembali, 'YYYY-MM-DD'), '') AS ipicd_tglkembali,
			TRIM(COALESCE(d.ipicd_keterangan, '')) AS ipicd_keterangan
		FROM public.mkt_t_insetifpicd d
		LEFT JOIN public.mkt_t_econote e ON TRIM(e.bttt_id) = TRIM(d.ipicd_bttid)
		LEFT JOIN public.pck_t_packing p ON TRIM(p.pck_id) = TRIM(e.bttt_packingid)
		LEFT JOIN LATERAL (
			SELECT COALESCE(NULLIF(TRIM(to_jsonb(b)->>'bbl_penerima'), ''), NULLIF(TRIM(to_jsonb(b)->>'bbl_namapenerima'), ''), '') AS bbl_penerima
			FROM public.opr_t_ebbl b
			WHERE TRIM(b.bbl_bttid) = TRIM(d.ipicd_bttid)
			  AND COALESCE(b.bbl_aktifyn, 'Y') = 'Y'
			  AND UPPER(COALESCE(b.bbl_terimayn, '')) = 'Y'
			ORDER BY b.bbl_tanggal DESC
			LIMIT 1
		) bbl ON TRUE
		WHERE TRIM(d.ipicd_ipichno) = ?
		ORDER BY d.ipicd_custname ASC, d.ipicd_bttid ASC
	`, noDok).Scan(&details).Error

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal memuat detail BTT: " + err.Error()})
		return
	}

	// Tambahkan diagnosa Saran Perbaikan untuk BTT dengan nilai insentif == 0 (porting dari saranPerbaikan.asp)
	statusDok := fmt.Sprintf("%v", header["ipich_status"])
	for i := range details {
		nilaiIns, _ := strconv.ParseFloat(fmt.Sprintf("%v", details[i]["ipicd_nilaiinsentif"]), 64)
		if nilaiIns != 0 {
			details[i]["saran_perbaikan"] = ""
			continue
		}

		bttID := fmt.Sprintf("%v", details[i]["ipicd_bttid"])
		ket := fmt.Sprintf("%v", details[i]["ipicd_keterangan"])
		twk := fmt.Sprintf("%v", details[i]["ipicd_tglwajibkembali"])
		tk := fmt.Sprintf("%v", details[i]["ipicd_tglkembali"])
		biaya, _ := strconv.ParseFloat(fmt.Sprintf("%v", details[i]["ipicd_biayakirim"]), 64)
		persen, _ := strconv.ParseFloat(fmt.Sprintf("%v", details[i]["ipicd_perseninsentif"]), 64)

		var penyebab []string
		var saran []string

		if ket != "" {
			type lspbRow struct {
				DnOdSj     string  `gorm:"column:dn_od_sj"`
				TglHO      *string `gorm:"column:tanggal_handover"`
				TglKembali *string `gorm:"column:tgl_kembali"`
			}
			var lRows []lspbRow
			database.Raw(`
				SELECT 
					TRIM(t.dn_od_sj) AS dn_od_sj,
					NULLIF(TRIM(t.tanggal_handover::text), '') AS tanggal_handover,
					(
						SELECT MAX(h.mkt_t_kembalisj_tanggal)::text
						FROM public.mkt_t_kembalisj_h h
						INNER JOIN public.mkt_t_kembalisj_d d ON h.mkt_t_kembalisj_id = d.mkt_t_kembalisj_id_h
						WHERE TRIM(d.mkt_t_kembalisj_nosj) = TRIM(t.dn_od_sj)
					) AS tgl_kembali
				FROM public.opr_t_transportlspb t
				WHERE TRIM(COALESCE(t.dn_od_sj, '')) <> '' AND TRIM(t.nomorbtt) = ?
			`, bttID).Scan(&lRows)

			if len(lRows) == 0 {
				penyebab = append(penyebab, "BTT ini tidak ditemukan di LAPORAN LSPB (belum punya No. DN/OD/SJ), jadi tanggal dokumen wajib kembali tidak bisa dihitung.")
				saran = append(saran, "Pastikan No. DN/OD/SJ dan Tanggal Hand Over BTT ini sudah diinput sampai muncul di LAPORAN LSPB, lalu catat pengembalian dokumen di menu PENGEMBALIAN SURAT JALAN.")
			} else {
				var sjHoKosong, sjBelumKembali []string
				for _, r := range lRows {
					if r.TglHO == nil || *r.TglHO == "" {
						sjHoKosong = append(sjHoKosong, r.DnOdSj)
					}
					if r.TglKembali == nil || *r.TglKembali == "" {
						sjBelumKembali = append(sjBelumKembali, r.DnOdSj)
					}
				}
				if len(sjHoKosong) > 0 {
					penyebab = append(penyebab, fmt.Sprintf("Tanggal Hand Over kosong di LSPB untuk DN/OD/SJ: %s.", strings.Join(sjHoKosong, ", ")))
					saran = append(saran, "Lengkapi Tanggal Hand Over DN/OD/SJ tersebut di menu LAPORAN LSPB.")
				}
				if len(sjBelumKembali) > 0 {
					penyebab = append(penyebab, fmt.Sprintf("Dokumen DN/OD/SJ berikut belum dicatat kembali: %s. Semua DN/OD/SJ milik BTT harus kembali tepat waktu.", strings.Join(sjBelumKembali, ", ")))
					saran = append(saran, "Catat pengembalian dokumen di menu PENGEMBALIAN SURAT JALAN CUSTOMER sesuai tanggal fisik diterima.")
				}
			}

			if twk != "" && tk != "" && tk > twk {
				penyebab = append(penyebab, fmt.Sprintf("Dokumen kembali tgl %s, melewati batas wajib kembali tgl %s.", tk, twk))
				saran = append(saran, "Insentif BTT hangus karena terlambat kembali. Jika salah input tanggal, koreksi di menu PENGEMBALIAN SURAT JALAN.")
			}

			if len(penyebab) == 0 {
				penyebab = append(penyebab, "Saat dokumen digenerate, data LSPB / pengembalian dokumen BTT ini belum lengkap atau salah satu DN/OD/SJ terlambat.")
				saran = append(saran, "Periksa tanggal kembali tiap DN/OD/SJ BTT ini di menu LAPORAN LSPB.")
			}
		} else {
			if biaya == 0 {
				penyebab = append(penyebab, "Biaya Kirim BTT ini = 0, jadi insentif (Biaya Kirim x %) = 0.")
				saran = append(saran, "Periksa dan koreksi tarif / biaya kirim di BTT ini.")
			} else if persen == 0 {
				penyebab = append(penyebab, "Persen insentif saat generate = 0%.")
				saran = append(saran, "Isi parameter INSENTIF_PIC di menu KONFIGURASI.")
			} else {
				penyebab = append(penyebab, "Hasil Biaya Kirim x % terlalu kecil sehingga dibulatkan menjadi 0.")
			}
		}

		if statusDok == "DRAFT" {
			saran = append(saran, "Setelah data diperbaiki, HAPUS dokumen draft ini lalu GENERATE ulang.")
		} else {
			saran = append(saran, "Dokumen sudah FINAL, perbaikan data tidak lagi mengubah nilai di dokumen ini.")
		}

		details[i]["saran_perbaikan"] = "Penyebab: " + strings.Join(penyebab, " ") + " | Saran: " + strings.Join(saran, " ")
	}

	// 3. Klaim Pengurang (Summary Bawah)
	var klaims []map[string]interface{}
	database.Raw(`
		SELECT 
			TRIM(ipicdk_klmhno) AS ipicdk_klmhno,
			TRIM(COALESCE(ipicdk_bttid, '')) AS ipicdk_bttid,
			TRIM(COALESCE(ipicdk_custname, '')) AS ipicdk_custname,
			TRIM(COALESCE(ipicdk_keterangan, '')) AS ipicdk_keterangan,
			COALESCE(ipicdk_nilaipotong, 0) AS ipicdk_nilaipotong,
			COALESCE(ipicdk_penguranganinsentif, 0) AS pengurangan_insentif
		FROM public.mkt_t_insetifpicdklaim
		WHERE TRIM(ipicdk_ipichno) = ?
		ORDER BY ipicdk_custname ASC, ipicdk_klmhno ASC
	`, noDok).Scan(&klaims)

	// 4. Rekap per Customer
	var rekaps []map[string]interface{}
	database.Raw(`
		SELECT 
			b.cust_name,
			b.jml_btt,
			b.total_biaya_kirim,
			b.total_insentif_kotor,
			b.jml_btt_lewat,
			COALESCE(k.jml_klaim, 0) AS jml_klaim,
			COALESCE(k.total_nilai_potong, 0) AS total_nilai_potong,
			COALESCE(k.total_pengurang_insentif, 0) AS total_pengurang_insentif,
			(b.total_insentif_kotor + COALESCE(k.total_pengurang_insentif, 0)) AS insentif_bersih
		FROM (
			SELECT 
				TRIM(ipicd_custid) AS cust_id,
				TRIM(ipicd_custname) AS cust_name,
				COUNT(*) AS jml_btt,
				SUM(COALESCE(ipicd_biayakirim, 0)) AS total_biaya_kirim,
				SUM(COALESCE(ipicd_nilaiinsentif, 0)) AS total_insentif_kotor,
				SUM(CASE WHEN NULLIF(TRIM(COALESCE(ipicd_keterangan, '')), '') IS NOT NULL THEN 1 ELSE 0 END) AS jml_btt_lewat
			FROM public.mkt_t_insetifpicd
			WHERE TRIM(ipicd_ipichno) = ?
			GROUP BY TRIM(ipicd_custid), TRIM(ipicd_custname)
		) b
		LEFT JOIN (
			SELECT 
				TRIM(ipicdk_custid) AS cust_id,
				COUNT(*) AS jml_klaim,
				SUM(COALESCE(ipicdk_nilaipotong, 0)) AS total_nilai_potong,
				SUM(COALESCE(ipicdk_penguranganinsentif, 0)) AS total_pengurang_insentif
			FROM public.mkt_t_insetifpicdklaim
			WHERE TRIM(ipicdk_ipichno) = ?
			GROUP BY TRIM(ipicdk_custid)
		) k ON k.cust_id = b.cust_id
		ORDER BY b.cust_name ASC
	`, noDok, noDok).Scan(&rekaps)

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"header":  header,
		"details": details,
		"klaims":  klaims,
		"rekaps":  rekaps,
	})
}

// Helper hitung tanggal wajib kembali di Go (identik dengan IPIC_EstDateRecv di ASP)
func hitungTglWajibKembali(tglHO time.Time, estHari int, liburMap map[string]bool) time.Time {
	leadtime := (estHari * 2) + 1
	if leadtime < 1 {
		leadtime = 1
	}

	// Fungsi bantu tambah hari kerja (skip Sabtu/Minggu)
	tambahHariKerja := func(start time.Time, jumlahHari int) time.Time {
		curr := start
		added := 0
		for added < jumlahHari {
			curr = curr.AddDate(0, 0, 1)
			wd := curr.Weekday()
			if wd != time.Saturday && wd != time.Sunday {
				added++
			}
		}
		return curr
	}

	tglEstAwal := tambahHariKerja(tglHO, leadtime)

	// Hitung hari libur nasional yang jatuh di hari kerja antara tglHO s/d tglEstAwal
	jumLibur := 0
	for d := tglHO; !d.After(tglEstAwal); d = d.AddDate(0, 0, 1) {
		wd := d.Weekday()
		if wd != time.Saturday && wd != time.Sunday {
			if liburMap[d.Format("2006-01-02")] {
				jumLibur++
			}
		}
	}

	return tambahHariKerja(tglHO, leadtime+jumLibur)
}

// ============================================================================
//  4. POST /api/marketing/insentif-pic/generate
//     Generate Dokumen Insentif Baru (SP Generate + Validasi LSPB & Pengurang Klaim)
//
// ============================================================================
func GenerateInsentifPIC(c *gin.Context) {
	if !isSuperAdminContext(c) {
		c.JSON(http.StatusForbidden, gin.H{
			"status":  "error",
			"message": "Akses ditolak: hanya Superadmin yang dapat melakukan aksi ini.",
		})
		return
	}
	database := resolveInsentifDB(c)
	userID := getUsernameContext(c)

	var req struct {
		PicNama      string  `json:"picnama"`
		PeriodeAwal  string  `json:"periodeawal"`
		PeriodeAkhir string  `json:"periodeakhir"`
		AgenID       string  `json:"agenid"`
		PersenCustom float64 `json:"persen_custom"` // Opsional: fitur override khusus Superadmin
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Payload tidak valid: " + err.Error()})
		return
	}

	picNIP := strings.TrimSpace(req.PicNama)
	tglAwal := strings.TrimSpace(req.PeriodeAwal)
	tglAkhir := strings.TrimSpace(req.PeriodeAkhir)
	agenID := strings.TrimSpace(req.AgenID)

	if picNIP == "" || tglAwal == "" || tglAkhir == "" || agenID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Nama PIC, periode, dan cabang wajib diisi."})
		return
	}

	tAwal, err1 := time.Parse("2006-01-02", tglAwal)
	tAkhir, err2 := time.Parse("2006-01-02", tglAkhir)
	if err1 != nil || err2 != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Format tanggal periode tidak valid (YYYY-MM-DD)."})
		return
	}
	if tAwal.After(tAkhir) {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Periode Dari tidak boleh lebih besar dari Periode S/D."})
		return
	}

	// 1. Cek apakah ada customer dengan Cust_PIC = NIP ini
	var jmlCust int64
	database.Raw(`SELECT COUNT(*) FROM public.mkt_m_customer WHERE TRIM(cust_pic) = ?`, picNIP).Scan(&jmlCust)
	if jmlCust == 0 {
		c.JSON(http.StatusBadRequest, gin.H{
			"status":  "error",
			"message": fmt.Sprintf("Tidak ada customer yang PIC-nya NIP %s. Silakan periksa Master Customer dan pilih ulang PIC dari daftar karyawan.", picNIP),
		})
		return
	}

	// 2. Panggil Stored Procedure / Function PostgreSQL sp_generateipich
	var spRes struct {
		ID           string `gorm:"column:id"`
		ErrorMessage string `gorm:"column:errormessage"`
	}
	err := database.Raw(`
		SELECT * FROM public.sp_generateipich(?, ?::timestamp, ?::timestamp, ?, ?)
	`, picNIP, tglAwal+" 00:00:00", tglAkhir+" 23:59:59", agenID, userID).Scan(&spRes).Error

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal eksekusi generate: " + err.Error()})
		return
	}

	if spRes.ID == "" || strings.ToUpper(spRes.ID) == "ERROR" {
		c.JSON(http.StatusBadRequest, gin.H{
			"status":  "error",
			"message": fmt.Sprintf("Gagal generate: %s [PIC %s, periode %s s/d %s, cabang %s]", spRes.ErrorMessage, picNIP, tglAwal, tglAkhir, agenID),
		})
		return
	}

	newNo := strings.TrimSpace(spRes.ID)

	// 3. Cek syarat pengembalian dokumen (LSPB) & Update batch IPICD
	const failText = "MELEWATI TANGGAL DOKUMEN KEMBALI"

	// Preload kalender libur
	var liburDates []string
	database.Raw(`SELECT TO_CHAR(tanggal, 'YYYY-MM-DD') FROM public.opr_m_harilibur`).Scan(&liburDates)
	liburMap := make(map[string]bool)
	for _, ld := range liburDates {
		liburMap[ld] = true
	}

	type bttItem struct {
		ID    int    `gorm:"column:ipicd_id"`
		BttID string `gorm:"column:ipicd_bttid"`
	}
	var bttList []bttItem
	database.Raw(`SELECT ipicd_id, TRIM(ipicd_bttid) AS ipicd_bttid FROM public.mkt_t_insetifpicd WHERE TRIM(ipicd_ipichno) = ?`, newNo).Scan(&bttList)

	if len(bttList) > 0 {
		var bttIDs []string
		for _, b := range bttList {
			bttIDs = append(bttIDs, b.BttID)
		}

		type lspbCheckRow struct {
			NomorBTT   string  `gorm:"column:nomorbtt"`
			DnOdSj     string  `gorm:"column:dn_od_sj"`
			TglHO      *string `gorm:"column:tgl_ho"`
			ServName   string  `gorm:"column:serv_name"`
			Darat      int     `gorm:"column:darat"`
			Laut       int     `gorm:"column:laut"`
			Udara      int     `gorm:"column:udara"`
			TglKembali *string `gorm:"column:tgl_kembali"`
		}
		var lspbRows []lspbCheckRow
		database.Raw(`
			SELECT 
				TRIM(t.nomorbtt) AS nomorbtt,
				TRIM(t.dn_od_sj) AS dn_od_sj,
				CASE
					WHEN NULLIF(TRIM(COALESCE(t.tanggal_handover::text, '')), '') IS NULL THEN NULL
					WHEN SPLIT_PART(TRIM(t.tanggal_handover::text), ' ', 1) ~ '^[0-9]{4}-[0-9]{2}-[0-9]{2}$'
						THEN SPLIT_PART(TRIM(t.tanggal_handover::text), ' ', 1)
					WHEN SPLIT_PART(TRIM(t.tanggal_handover::text), ' ', 1) ~ '^[0-9]{1,2}/[0-9]{1,2}/[0-9]{4}$'
						THEN CASE
							WHEN SPLIT_PART(SPLIT_PART(TRIM(t.tanggal_handover::text), ' ', 1), '/', 1)::int > 12
								THEN TO_CHAR(TO_DATE(SPLIT_PART(TRIM(t.tanggal_handover::text), ' ', 1), 'DD/MM/YYYY'), 'YYYY-MM-DD')
							ELSE TO_CHAR(TO_DATE(SPLIT_PART(TRIM(t.tanggal_handover::text), ' ', 1), 'MM/DD/YYYY'), 'YYYY-MM-DD')
						END
					ELSE NULL
				END AS tgl_ho,
				UPPER(COALESCE(NULLIF(TRIM(s.serv_name), ''), 'DARAT')) AS serv_name,
				COALESCE(lt.darat, 0) AS darat,
				COALESCE(lt.laut, 0) AS laut,
				COALESCE(lt.udara, 0) AS udara,
				COALESCE(
					(
						SELECT TO_CHAR(MAX(h.mkt_t_kembalisj_tanggal), 'YYYY-MM-DD')
						FROM public.mkt_t_kembalisj_h h
						INNER JOIN public.mkt_t_kembalisj_d d ON h.mkt_t_kembalisj_id = d.mkt_t_kembalisj_id_h
						WHERE TRIM(d.mkt_t_kembalisj_nosj) = TRIM(t.dn_od_sj)
					),
					CASE
						WHEN NULLIF(TRIM(COALESCE(t.tanggal_dokumenkembali::text, '')), '') IS NULL THEN NULL
						WHEN SPLIT_PART(TRIM(t.tanggal_dokumenkembali::text), ' ', 1) ~ '^[0-9]{4}-[0-9]{2}-[0-9]{2}$'
							THEN SPLIT_PART(TRIM(t.tanggal_dokumenkembali::text), ' ', 1)
						WHEN SPLIT_PART(TRIM(t.tanggal_dokumenkembali::text), ' ', 1) ~ '^[0-9]{1,2}/[0-9]{1,2}/[0-9]{4}$'
							THEN CASE
								WHEN SPLIT_PART(SPLIT_PART(TRIM(t.tanggal_dokumenkembali::text), ' ', 1), '/', 1)::int > 12
									THEN TO_CHAR(TO_DATE(SPLIT_PART(TRIM(t.tanggal_dokumenkembali::text), ' ', 1), 'DD/MM/YYYY'), 'YYYY-MM-DD')
								ELSE TO_CHAR(TO_DATE(SPLIT_PART(TRIM(t.tanggal_dokumenkembali::text), ' ', 1), 'MM/DD/YYYY'), 'YYYY-MM-DD')
							END
						ELSE NULL
					END
				) AS tgl_kembali
			FROM public.opr_t_transportlspb t
			LEFT JOIN public.mkt_t_econote e ON TRIM(e.bttt_id) = TRIM(t.nomorbtt)
			LEFT JOIN public.mkt_m_service s ON s.serv_id::text = COALESCE(e.bttt_servid::text, '')
			LEFT JOIN LATERAL (
				SELECT COALESCE(l.darat,0) AS darat, COALESCE(l.laut,0) AS laut, COALESCE(l.udara,0) AS udara
				FROM public.opr_t_transportplanningleadtime l
				WHERE TRIM(l.customer_id) = COALESCE(NULLIF(TRIM(e.bttt_asalcustid), ''), TRIM(t.customerid))
				  AND TRIM(REGEXP_REPLACE(
						REGEXP_REPLACE(UPPER(COALESCE(l.kota_tujuan, '')), '^(KAB\.|KABUPATEN|KOTA)\s+|\s+(KAB\.|KABUPATEN|KOTA)$', '', 'g'),
						'\s+', ' ', 'g'
					  ))
					= TRIM(REGEXP_REPLACE(
						REGEXP_REPLACE(UPPER(COALESCE(e.bttt_tujuankota, '')), '^(KAB\.|KABUPATEN|KOTA)\s+|\s+(KAB\.|KABUPATEN|KOTA)$', '', 'g'),
						'\s+', ' ', 'g'
					  ))
				LIMIT 1
			) lt ON TRUE
			WHERE TRIM(COALESCE(t.dn_od_sj, '')) <> ''
			  AND TRIM(t.nomorbtt) IN ?
		`, bttIDs).Scan(&lspbRows)

		hasRow := make(map[string]bool)
		passMap := make(map[string]bool)
		maxTdwkMap := make(map[string]string)
		maxTkMap := make(map[string]string)

		for _, r := range lspbRows {
			hasRow[r.NomorBTT] = true
			if _, ok := passMap[r.NomorBTT]; !ok {
				passMap[r.NomorBTT] = true
			}

			estHari := r.Darat
			if r.ServName == "LAUT" {
				estHari = r.Laut
			} else if r.ServName == "UDARA" {
				estHari = r.Udara
			}
			if estHari < 0 || estHari > 3650 {
				estHari = 0
			}

			var tdwkStr string
			if r.TglHO == nil || *r.TglHO == "" {
				passMap[r.NomorBTT] = false
			} else if parsedHO, err := time.Parse("2006-01-02", *r.TglHO); err == nil {
				tdwk := hitungTglWajibKembali(parsedHO, estHari, liburMap)
				tdwkStr = tdwk.Format("2006-01-02")
				if cur, exists := maxTdwkMap[r.NomorBTT]; !exists || tdwkStr > cur {
					maxTdwkMap[r.NomorBTT] = tdwkStr
				}
			} else {
				passMap[r.NomorBTT] = false
			}

			if r.TglKembali != nil && *r.TglKembali != "" {
				tkStr := *r.TglKembali
				if cur, exists := maxTkMap[r.NomorBTT]; !exists || tkStr > cur {
					maxTkMap[r.NomorBTT] = tkStr
				}
				if tdwkStr != "" && tkStr > tdwkStr {
					passMap[r.NomorBTT] = false
				}
			} else {
				passMap[r.NomorBTT] = false
			}
		}

		// Update per baris IPICD
		for _, b := range bttList {
			var twkVal interface{} = nil
			var tkVal interface{} = nil
			if v, ok := maxTdwkMap[b.BttID]; ok && v != "" {
				twkVal = v
			}
			if v, ok := maxTkMap[b.BttID]; ok && v != "" {
				tkVal = v
			}

			if hasRow[b.BttID] && passMap[b.BttID] {
				database.Exec(`
					UPDATE public.mkt_t_insetifpicd
					SET ipicd_tglwajibkembali = ?::timestamp, ipicd_tglkembali = ?::timestamp, ipicd_keterangan = NULL
					WHERE ipicd_id = ?
				`, twkVal, tkVal, b.ID)
			} else {
				database.Exec(`
					UPDATE public.mkt_t_insetifpicd
					SET ipicd_tglwajibkembali = ?::timestamp, ipicd_tglkembali = ?::timestamp, ipicd_keterangan = ?, ipicd_nilaiinsentif = 0
					WHERE ipicd_id = ?
				`, twkVal, tkVal, failText, b.ID)
			}
		}
	}

	// 4. Jaring Pengaman (Defense in Depth)
	database.Exec(`
		UPDATE public.mkt_t_insetifpicd
		SET ipicd_nilaiinsentif = 0,
		    ipicd_keterangan = COALESCE(NULLIF(TRIM(ipicd_keterangan), ''), ?)
		WHERE TRIM(ipicd_ipichno) = ?
		  AND (ipicd_tglwajibkembali IS NULL OR ipicd_tglkembali IS NULL OR ipicd_tglkembali > ipicd_tglwajibkembali)
		  AND (COALESCE(ipicd_nilaiinsentif, 0) <> 0 OR NULLIF(TRIM(COALESCE(ipicd_keterangan, '')), '') IS NULL)
	`, failText, newNo)

	// 5. Hitung Nilai Pengurang Insentif per baris Klaim (-1 * Nilai Insentif BTT terkait)
	database.Exec(`
		UPDATE public.mkt_t_insetifpicdklaim dk
		SET ipicdk_penguranganinsentif = -COALESCE((
			SELECT SUM(COALESCE(d.ipicd_nilaiinsentif, 0))
			FROM public.mkt_t_insetifpicd d
			WHERE TRIM(d.ipicd_ipichno) = TRIM(dk.ipicdk_ipichno)
			  AND TRIM(d.ipicd_bttid) = TRIM(dk.ipicdk_bttid)
		), 0)
		WHERE TRIM(dk.ipicdk_ipichno) = ?
	`, newNo)

	// 6. Recalculate Total Header
	// 6. Recalculate Total Header (lengkap sesuai insetif_pic.md §4.1 & §5.1)
	database.Exec(`
		UPDATE public.mkt_t_insentifpich h
		SET ipich_totalbiayakirim = COALESCE((SELECT SUM(COALESCE(ipicd_biayakirim, 0)) FROM public.mkt_t_insetifpicd WHERE TRIM(ipicd_ipichno) = TRIM(h.ipich_no)), 0),
		    ipich_totalinsentifkotor = COALESCE((SELECT SUM(COALESCE(ipicd_nilaiinsentif, 0)) FROM public.mkt_t_insetifpicd WHERE TRIM(ipicd_ipichno) = TRIM(h.ipich_no)), 0),
		    ipich_totalpenguranganklaim = COALESCE((SELECT SUM(COALESCE(ipicdk_nilaipotong, 0)) FROM public.mkt_t_insetifpicdklaim WHERE TRIM(ipicdk_ipichno) = TRIM(h.ipich_no)), 0),
		    ipich_totalpenguranganinsentif = COALESCE((SELECT SUM(COALESCE(ipicdk_penguranganinsentif, 0)) FROM public.mkt_t_insetifpicdklaim WHERE TRIM(ipicdk_ipichno) = TRIM(h.ipich_no)), 0),
		    ipich_totalinsentifbersih = GREATEST(
				COALESCE((SELECT SUM(COALESCE(ipicd_nilaiinsentif, 0)) FROM public.mkt_t_insetifpicd WHERE TRIM(ipicd_ipichno) = TRIM(h.ipich_no)), 0) +
				COALESCE((SELECT SUM(COALESCE(ipicdk_penguranganinsentif, 0)) FROM public.mkt_t_insetifpicdklaim WHERE TRIM(ipicdk_ipichno) = TRIM(h.ipich_no)), 0),
				0
			)
		WHERE TRIM(h.ipich_no) = ?
	`, newNo)

	c.JSON(http.StatusOK, gin.H{
		"status":   "success",
		"message":  fmt.Sprintf("Dokumen Insentif %s berhasil digenerate.", newNo),
		"ipich_no": newNo,
	})
}

// ============================================================================
//  5. POST /api/marketing/insentif-pic/finalisasi/:no
//     Finalisasi Dokumen Insentif (DRAFT -> FINAL)
//
// ============================================================================
func FinalisasiInsentifPIC(c *gin.Context) {
	if !isSuperAdminContext(c) {
		c.JSON(http.StatusForbidden, gin.H{
			"status":  "error",
			"message": "Akses ditolak: hanya Superadmin yang dapat melakukan aksi ini.",
		})
		return
	}
	database := resolveInsentifDB(c)
	userID := getUsernameContext(c)
	noDok := strings.TrimSpace(c.Param("no"))

	if noDok == "" {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "No. Dokumen tidak valid"})
		return
	}

	if err := database.Exec(`SELECT public.sp_finalisasiipich(?, ?)`, noDok, userID).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal finalisasi dokumen: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": fmt.Sprintf("Dokumen %s berhasil difinalisasi.", noDok),
	})
}

// ============================================================================
//  6. DELETE /api/marketing/insentif-pic/:no
//     Soft Delete Dokumen Insentif (Hanya berlaku jika DRAFT)
//
// ============================================================================
func DeleteInsentifPIC(c *gin.Context) {
	if !isSuperAdminContext(c) {
		c.JSON(http.StatusForbidden, gin.H{
			"status":  "error",
			"message": "Akses ditolak: hanya Superadmin yang dapat melakukan aksi ini.",
		})
		return
	}
	database := resolveInsentifDB(c)
	noDok := strings.TrimSpace(c.Param("no"))

	if noDok == "" {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "No. Dokumen tidak valid"})
		return
	}

	if err := database.Exec(`SELECT public.sp_softdeleteipich(?)`, noDok).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal menghapus dokumen: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": fmt.Sprintf("Dokumen %s berhasil dihapus.", noDok),
	})
}

// POST /api/marketing/insentif-pic/migrate-legacy
// Body JSON: { "legacy_url": "https://dakotacargo.co.id/api/export_insentif_pic.asp", "api_key": "KEY_ANDA" }
func MigrateInsentifPICFromLegacy(c *gin.Context) {
	if !isSuperAdminContext(c) {
		c.JSON(http.StatusForbidden, gin.H{
			"status":  "error",
			"message": "Akses ditolak: hanya Superadmin yang dapat melakukan aksi ini.",
		})
		return
	}
	database := resolveInsentifDB(c)

	var req struct {
		LegacyURL string `json:"legacy_url"`
		APIKey    string `json:"api_key"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Payload tidak valid"})
		return
	}

	baseURL := strings.TrimRight(strings.TrimSpace(req.LegacyURL), "/")
	apiKey := strings.TrimSpace(req.APIKey)
	if baseURL == "" || apiKey == "" {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "legacy_url dan api_key wajib diisi"})
		return
	}

	client := &http.Client{Timeout: 60 * time.Second}

	fetchPage := func(table string, page int) ([]map[string]interface{}, int, error) {
		url := fmt.Sprintf("%s?table=%s&pageof=%d", baseURL, table, page)
		httpReq, _ := http.NewRequest("GET", url, nil)
		httpReq.Header.Set("X-API-KEY", apiKey)

		resp, err := client.Do(httpReq)
		if err != nil {
			return nil, 0, err
		}
		defer resp.Body.Close()

		bodyBytes, _ := io.ReadAll(resp.Body)
		var parsed struct {
			Status     string                   `json:"status"`
			Message    string                   `json:"message"`
			Data       []map[string]interface{} `json:"data"`
			Pagination struct {
				TotalPages int `json:"total_pages"`
			} `json:"pagination"`
		}
		if err := json.Unmarshal(bodyBytes, &parsed); err != nil {
			return nil, 0, fmt.Errorf("gagal parse JSON dari %s: %v", url, err)
		}
		if parsed.Status != "success" {
			return nil, 0, fmt.Errorf("API lawas error: %s", parsed.Message)
		}
		return parsed.Data, parsed.Pagination.TotalPages, nil
	}

	nullDate := func(v interface{}) interface{} {
		s := strings.TrimSpace(fmt.Sprintf("%v", v))
		if s == "" || s == "<nil>" {
			return nil
		}
		return s
	}

	totalHeader, totalDetail, totalKlaim := 0, 0, 0

	// 1. Migrasi HEADER
	for page := 1; ; page++ {
		rows, totalPages, err := fetchPage("header", page)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": err.Error()})
			return
		}
		for _, r := range rows {
			database.Exec(`
				INSERT INTO public.mkt_t_insentifpich (
					ipich_no, ipich_tanggal, ipich_picnama, ipich_periodeawal, ipich_periodeakhir,
					ipich_agenid, ipich_perseninsentif, ipich_totalbiayakirim, ipich_totalinsentifkotor,
					ipich_totalpenguranganklaim, ipich_totalpenguranganinsentif, ipich_totalinsentifbersih,
					ipich_status, ipich_deleteyn, ipich_updateid, ipich_updatetime
				) VALUES (?, ?::timestamp, ?, ?::timestamp, ?::timestamp, ?, ?, ?, ?, ?, ?, ?, ?, 'N', 'MIGRASI', NOW())
				ON CONFLICT (ipich_no) DO UPDATE SET
					ipich_status = EXCLUDED.ipich_status,
					ipich_totalbiayakirim = EXCLUDED.ipich_totalbiayakirim,
					ipich_totalinsentifkotor = EXCLUDED.ipich_totalinsentifkotor,
					ipich_totalpenguranganklaim = EXCLUDED.ipich_totalpenguranganklaim,
					ipich_totalpenguranganinsentif = EXCLUDED.ipich_totalpenguranganinsentif,
					ipich_totalinsentifbersih = EXCLUDED.ipich_totalinsentifbersih,
					ipich_updatetime = NOW()
			`,
				r["ipich_no"], nullDate(r["ipich_tanggal"]), r["ipich_picnama"],
				nullDate(r["ipich_periodeawal"]), nullDate(r["ipich_periodeakhir"]),
				r["ipich_agenid"], r["ipich_perseninsentif"], r["ipich_totalbiayakirim"],
				r["ipich_totalinsentifkotor"], r["ipich_totalpenguranganklaim"],
				r["ipich_totalpenguranganinsentif"], r["ipich_totalinsentifbersih"], r["ipich_status"],
			)
			totalHeader++
		}
		if page >= totalPages {
			break
		}
	}

	// Bersihkan detail & klaim lama sebelum re-insert agar idempotent (aman dijalankan ulang)
	database.Exec(`TRUNCATE TABLE public.mkt_t_insetifpicd RESTART IDENTITY`)
	database.Exec(`TRUNCATE TABLE public.mkt_t_insetifpicdklaim RESTART IDENTITY`)

	// 2. Migrasi DETAIL BTT
	for page := 1; ; page++ {
		rows, totalPages, err := fetchPage("detail", page)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": err.Error()})
			return
		}
		for _, r := range rows {
			database.Exec(`
				INSERT INTO public.mkt_t_insetifpicd (
					ipicd_ipichno, ipicd_bttid, ipicd_artihid, ipicd_custid, ipicd_custname,
					ipicd_tgllunas, ipicd_biayakirim, ipicd_perseninsentif, ipicd_nilaiinsentif,
					ipicd_tglwajibkembali, ipicd_tglkembali, ipicd_keterangan
				) VALUES (?, ?, ?, ?, ?, ?::timestamp, ?, ?, ?, ?::timestamp, ?::timestamp, NULLIF(?, ''))
			`,
				r["ipicd_ipichno"], r["ipicd_bttid"], r["ipicd_artihid"], r["ipicd_custid"], r["ipicd_custname"],
				nullDate(r["ipicd_tgllunas"]), r["ipicd_biayakirim"], r["ipicd_perseninsentif"], r["ipicd_nilaiinsentif"],
				nullDate(r["ipicd_tglwajibkembali"]), nullDate(r["ipicd_tglkembali"]), r["ipicd_keterangan"],
			)
			totalDetail++
		}
		if page >= totalPages {
			break
		}
	}

	// 3. Migrasi KLAIM PENGURANG
	for page := 1; ; page++ {
		rows, totalPages, err := fetchPage("klaim", page)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": err.Error()})
			return
		}
		for _, r := range rows {
			database.Exec(`
				INSERT INTO public.mkt_t_insetifpicdklaim (
					ipicdk_ipichno, ipicdk_klmhno, ipicdk_bttid, ipicdk_custid, ipicdk_custname,
					ipicdk_keterangan, ipicdk_nilaipotong, ipicdk_penguranganinsentif
				) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
			`,
				r["ipicdk_ipichno"], r["ipicdk_klmhno"], r["ipicdk_bttid"], r["ipicdk_custid"], r["ipicdk_custname"],
				r["ipicdk_keterangan"], r["ipicdk_nilaipotong"], r["ipicdk_penguranganinsentif"],
			)
			totalKlaim++
		}
		if page >= totalPages {
			break
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": fmt.Sprintf("Migrasi selesai! Header: %d, Detail BTT: %d, Klaim: %d", totalHeader, totalDetail, totalKlaim),
	})
}
