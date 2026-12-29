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

type CashBankDetailReq struct {
	ItemID      string  `json:"item_id"`
	Keterangan  string  `json:"keterangan"`
	Quantity    float64 `json:"quantity"`
	HargaSatuan float64 `json:"harga_satuan"`
}

type CreateCashBankReq struct {
	CBID        string              `json:"cb_id"`
	CBTanggal   string              `json:"cb_tanggal" binding:"required"`
	CBTipe      string              `json:"cb_tipe" binding:"required"` // 'T' = Terima, 'K' = Keluar
	CBTransAgen string              `json:"cb_transagenid"`
	CBKet       string              `json:"cb_ket"`
	CBPostYN    string              `json:"cb_postyn"`
	Nominal     float64             `json:"nominal"`
	Details     []CashBankDetailReq `json:"details"`
}

type BPLKHeaderResponse struct {
	SJHID           string               `json:"sjh_id"`
	SJHKendID       string               `json:"sjh_kendid"`
	SJHKeterangan   string               `json:"sjh_keterangan"`
	AssNama         string               `json:"ass_nama"`
	NmSopir1        string               `json:"nm_sopir1"`
	NmSopir2        string               `json:"nm_sopir2"`
	RuteUtama       string               `json:"rute_utama"`
	RuteCadangan    string               `json:"rute_cadangan"`
	TotalUangMuka   float64              `json:"total_uang_muka"`
	ItemDebet       []BPLKDebetItem      `json:"item_debet"`
	AkunKredit      []BPLKAkunKreditItem `json:"akun_kredit"`
	DaftarKasKeluar []BPLKKasKeluarItem  `json:"daftar_kas_keluar"`
}

type BPLKDebetItem struct {
	ItemName string  `json:"item_name"`
	ItemID   string  `json:"item_id"`
	Nominal  float64 `json:"nominal"`
}

type BPLKAkunKreditItem struct {
	AccCode string `json:"acc_code"`
	AccName string `json:"acc_name"`
}

type BPLKKasKeluarItem struct {
	CBTanggal  string  `json:"cb_tanggal"`
	AgenNama   string  `json:"agen_nama"`
	CBID       string  `json:"cb_id"`
	CBNoJurnal string  `json:"cb_nojurnal"`
	Nominal    float64 `json:"nominal"`
}

type ProsesUangMukaBPLKReq struct {
	SJHID      string            `json:"sjh_id" binding:"required"`
	Tanggal    string            `json:"tanggal"`
	DebetList  []BPLKDebetItem   `json:"debet_list" binding:"required"`
	KreditList []InputKreditItem `json:"kredit_list" binding:"required"`
}

type InputKreditItem struct {
	AccCode string  `json:"acc_code"`
	AccName string  `json:"acc_name"`
	Nominal float64 `json:"nominal"`
}

type CashBankListModel struct {
	CBID        string  `json:"cb_id" gorm:"column:cb_id"`
	CBTanggal   string  `json:"cb_tanggal" gorm:"column:cb_tanggal"`
	CBTipe      string  `json:"cb_tipe" gorm:"column:cb_tipe"`
	CBKet       string  `json:"cb_ket" gorm:"column:cb_ket"`
	CBAktifYN   string  `json:"cb_aktifyn" gorm:"column:cb_aktifyn"`
	CBNoJurnal  string  `json:"cb_nojurnal" gorm:"column:cb_nojurnal"`
	CBPostYN    string  `json:"cb_postyn" gorm:"column:cb_postyn"`
	AgenNama    string  `json:"agen_nama" gorm:"column:agen_nama"`
	TotalAmount float64 `json:"total_amount" gorm:"column:total_amount"`
}

// type PostCashBankReq struct {
// 	CBID         string `json:"cb_id" binding:"required"`
// 	SumberDana   string `json:"sumber_dana" binding:"required"` // KAS OPS DK, KAS OPS LK, BCA FLEET, BANK, E-TOLL
// 	BankAccount  string `json:"bank_account"`
// 	EtollAccount string `json:"etoll_account"`
// }

type ItemBiayaModel struct {
	ItemID   string `json:"item_id" gorm:"column:item_id"`
	ItemName string `json:"item_name" gorm:"column:item_name"`
	ItemCAID string `json:"item_caid" gorm:"column:item_caid"`
}

//start ================================

// =========================================================================
// STRUCT TAMBAHAN UNTUK REALISASI BPLK LENGKAP
// =========================================================================
type BBMVoucherItem struct {
	BBMID     string  `gorm:"column:bbm_id" json:"bbm_id"`
	Tanggal   string  `gorm:"column:tanggal" json:"tanggal"`
	VoucherID string  `gorm:"column:voucher_id" json:"voucher_id"`
	Lokasi    string  `gorm:"column:lokasi" json:"lokasi"`
	Kendaraan string  `gorm:"column:kendaraan" json:"kendaraan"`
	Sopir1    string  `gorm:"column:sopir1" json:"sopir1"`
	Sopir2    string  `gorm:"column:sopir2" json:"sopir2"`
	JenisBBM  string  `gorm:"column:jenis_bbm" json:"jenis_bbm"`
	Km        float64 `gorm:"column:km" json:"km"`
	Isi       float64 `gorm:"column:isi" json:"isi"`
	Harga     float64 `gorm:"column:harga" json:"harga"`
}

type KomisiBPLKItem struct {
	No         string  `gorm:"column:no" json:"no"`
	NoBTT      string  `gorm:"column:no_btt" json:"noBTT"`
	Layanan    string  `gorm:"column:layanan" json:"layanan"`
	BiayaKirim float64 `gorm:"column:biaya_kirim" json:"biayaKirim"`
	Tarif      float64 `gorm:"column:tarif" json:"tarif"`
	AsalKota   string  `gorm:"column:asalkota" json:"asalKota"`
	TujuanKota string  `gorm:"column:tujuankota" json:"tujuanKota"`
	BeratBTT   float64 `gorm:"column:beratkg" json:"beratBTT"`
	Komisi     float64 `gorm:"column:komisi" json:"komisi"`
	Source     string  `gorm:"column:source" json:"source"` // "AUTO" (SP/Loper) atau "MANUAL" (eKomisiTemp)
}

type RealisasiRincianItem struct {
	ItemID    string  `gorm:"column:item_id" json:"item_id"`
	ItemName  string  `gorm:"column:item_name" json:"item_name"`
	Ket       string  `gorm:"column:ket" json:"ket"`
	Nominal   float64 `gorm:"column:nominal" json:"nominal"`
	NominalUM float64 `gorm:"column:nominal_um" json:"nominal_um"`
	AccCode   string  `gorm:"column:acc_code" json:"acc_code"`
}

// Helper format jenis BBM sesuai ASP
func mapJenisBBM(kode string) string {
	switch strings.ToUpper(strings.TrimSpace(kode)) {
	case "P":
		return "Premium"
	case "U":
		return "Pertalite"
	case "L":
		return "Pertamax"
	case "T":
		return "Pertamax Turbo"
	case "D":
		return "Solar"
	case "X":
		return "Dexlite"
	case "S":
		return "Pertamina Dex"
	default:
		return "-"
	}
}

// Helper cek provinsi Sumatera untuk Jasa Handling (sesuai IsSumatera_komisi di ASP)
func isSumateraPropinsi(prop string) bool {
	p := strings.ToUpper(strings.TrimSpace(prop))
	return strings.Contains(p, "SUMATERA") ||
		strings.Contains(p, "ACEH") ||
		p == "RIAU" || p == "KEPULAUAN RIAU" ||
		p == "JAMBI" || p == "BENGKULU" ||
		p == "LAMPUNG" || strings.Contains(p, "BANGKA")
}

// =========================================================================
// GET /api/gl/cashbank/bplk/realisasi?st=...
// Menggabungkan: Uang Muka, Pengisian BBM, Komisi (SP + Loper + Manual),
// Rincian Realisasi (Auto-reset ke UM jika total 0), dan Status Jurnal
// =========================================================================
func GetBPLKRealisasiHandler(c *gin.Context) {
	database := getCashBankDB(c)
	stNumber := strings.TrimSpace(c.Query("st"))
	if stNumber == "" {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Nomor Surat Tugas wajib diisi"})
		return
	}

	// 1. Ambil info Surat Jalan (Kendaraan, Trayek, Driver, Tanggal Berangkat & Kembali)
	var sjInfo struct {
		SJHID        string `gorm:"column:sjh_id"`
		KendID       string `gorm:"column:sjh_kendid"`
		JnsKendNama  string `gorm:"column:jnskend_nama"`
		TrayekID     string `gorm:"column:sjh_trayekid"`
		TrayekNama   string `gorm:"column:trh_name"`
		Sopir1NIP    string `gorm:"column:sopir1_nip"`
		NmSopir1     string `gorm:"column:nm_sopir1"`
		Sopir2NIP    string `gorm:"column:sopir2_nip"`
		NmSopir2     string `gorm:"column:nm_sopir2"`
		TglBerangkat string `gorm:"column:tgl_berangkat"`
		TglKembali   string `gorm:"column:tgl_kembali"`
		ApproveYN    string `gorm:"column:sjh_approve"`
	}
	errSJ := database.Raw(`
		SELECT 
			TRIM(sj.sjh_id) AS sjh_id,
			TRIM(COALESCE(sj.sjh_kendid, '')) AS sjh_kendid,
			COALESCE(TRIM(jk.jnskend_nama), '') AS jnskend_nama,
			TRIM(COALESCE(sj.sjh_trayekid, '')) AS sjh_trayekid,
			COALESCE(TRIM(th.trh_name), '') AS trh_name,
			TRIM(COALESCE(sj.sjh_sopir1_nip, '')) AS sopir1_nip,
			COALESCE(TRIM(s1.kry_nama), '') AS nm_sopir1,
			TRIM(COALESCE(sj.sjh_sopir2_nip, '')) AS sopir2_nip,
			COALESCE(TRIM(s2.kry_nama), '') AS nm_sopir2,
			TO_CHAR(sj.sjh_tanggal, 'YYYY-MM-DD') AS tgl_berangkat,
			TO_CHAR(COALESCE(sj.sjh_tanggalkembali, CURRENT_DATE), 'YYYY-MM-DD') AS tgl_kembali,
			COALESCE(sj.sjh_approve, 'N') AS sjh_approve
		FROM public.opr_t_esuratjalan sj
		LEFT JOIN public.opr_m_trayekh th ON TRIM(th.trh_id) = TRIM(sj.sjh_trayekid)
		LEFT JOIN public.glb_m_kendaraan k ON UPPER(REPLACE(TRIM(k.kend_id), ' ', '')) = UPPER(REPLACE(TRIM(sj.sjh_kendid), ' ', ''))
		LEFT JOIN public.glb_m_jnskend jk ON TRIM(jk.jnskend_id::varchar) = TRIM(k.kend_jenis::varchar)
		LEFT JOIN public.hrd_m_karyawan s1 ON TRIM(s1.kry_nip) = TRIM(sj.sjh_sopir1_nip)
		LEFT JOIN public.hrd_m_karyawan s2 ON TRIM(s2.kry_nip) = TRIM(sj.sjh_sopir2_nip)
		WHERE UPPER(TRIM(sj.sjh_id)) = UPPER(TRIM(?))
		LIMIT 1
	`, stNumber).Scan(&sjInfo).Error

	if errSJ != nil || sjInfo.SJHID == "" {
		c.JSON(http.StatusNotFound, gin.H{"status": "error", "message": "Data Surat Tugas tidak ditemukan!"})
		return
	}

	// 2. Ambil Uang Muka dari Master Trayek BPLK (atau fallback ke CashBank yang sudah cair)
	type UMItem struct {
		ItemID   string  `gorm:"column:item_id" json:"item_id"`
		ItemName string  `gorm:"column:item_name" json:"item_name"`
		Nominal  float64 `gorm:"column:nominal" json:"nominal"`
	}

	var uangMukaList []UMItem
	database.Raw(`
		SELECT 
			TRIM(COALESCE(NULLIF(TRIM(tb.tri_bplksubid), ''), tb.tri_bplkid)) AS item_id,
			COALESCE(
				NULLIF(TRIM(it.item_name), ''),
				NULLIF(TRIM(b.bplk_nama), ''),
				'Biaya Operasional'
			) AS item_name,
			COALESCE(tb.tri_nominal, 0) AS nominal
		FROM public.opr_m_trayekbplk tb
		LEFT JOIN public.opr_m_bplk b ON TRIM(b.bplk_id) = TRIM(tb.tri_bplkid)
		LEFT JOIN public.gl_m_item it ON 
			(LEFT(LTRIM(TRIM(it.item_id::varchar), E'\uFEFF'), 3) || LPAD(SUBSTRING(LTRIM(TRIM(it.item_id::varchar), E'\uFEFF') FROM 4), 10, '0'))
			=
			(LEFT(TRIM(COALESCE(NULLIF(TRIM(tb.tri_bplksubid), ''), tb.tri_bplkid)), 3) || LPAD(SUBSTRING(TRIM(COALESCE(NULLIF(TRIM(tb.tri_bplksubid), ''), tb.tri_bplkid)) FROM 4), 10, '0'))
		WHERE TRIM(tb.tri_hid) = TRIM(?)
		  AND UPPER(TRIM(COALESCE(tb.tri_umyn, 'Y'))) = 'Y'
		ORDER BY tb.tri_umyn DESC, item_name ASC
	`, sjInfo.TrayekID).Scan(&uangMukaList)

	if len(uangMukaList) == 0 {
		database.Raw(`
			SELECT 
				TRIM(cbd.cbd_itemid) AS item_id,
				COALESCE(it.item_name, cbd.cbd_ket, 'Biaya Operasional') AS item_name,
				SUM(COALESCE(cbd.cbd_quantity, 1) * COALESCE(cbd.cbd_hargasatuan, 0)) AS nominal
			FROM public.opr_t_esuratjalancashbank sjc
			JOIN public.gl_t_cashbank cb ON TRIM(cb.cb_id) = TRIM(sjc.sjc_cbid)
			JOIN public.gl_t_cashbankdetil cbd ON TRIM(cbd.cbd_cbid) = TRIM(cb.cb_id)
			LEFT JOIN public.gl_m_item it ON TRIM(it.item_id) = TRIM(cbd.cbd_itemid)
			WHERE UPPER(TRIM(sjc.sjc_sjhid)) = UPPER(TRIM(?))
			  AND COALESCE(cb.cb_aktifyn, 'Y') = 'Y'
			GROUP BY cbd.cbd_itemid, it.item_name, cbd.cbd_ket
			ORDER BY item_name ASC
		`, stNumber).Scan(&uangMukaList)
	}

	if len(uangMukaList) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{
			"status":  "error",
			"message": "Template uang muka belum dibuat untuk Surat Tugas ini!",
		})
		return
	}

	// Bersihkan baris ringkasan UANG MUKA OPERASIONAL (A104010200) terlebih dahulu,
	// termasuk baris dengan sjr_bplkid kosong
	database.Exec(`
		DELETE FROM public.opr_t_esuratjalanrealisasi r
		WHERE UPPER(TRIM(r.sjr_sjhid)) = UPPER(TRIM(?))
		  AND (
			UPPER(TRIM(COALESCE(r.sjr_ket, ''))) LIKE '%UANG MUKA%'
			OR EXISTS (
				SELECT 1 FROM public.gl_m_item it
				WHERE (LEFT(LTRIM(TRIM(it.item_id::varchar), E'\uFEFF'), 3) || LPAD(SUBSTRING(LTRIM(TRIM(it.item_id::varchar), E'\uFEFF') FROM 4), 10, '0'))
				    = (LEFT(TRIM(r.sjr_bplkid::varchar), 3) || LPAD(SUBSTRING(TRIM(r.sjr_bplkid::varchar) FROM 4), 10, '0'))
				  AND (
					UPPER(TRIM(COALESCE(it.item_name, ''))) LIKE '%UANG MUKA%'
					OR TRIM(COALESCE(to_jsonb(it)->>'item_owncaid', to_jsonb(it)->>'item_caid', '')) = 'A104010200'
				  )
			)
		  )
	`, stNumber)

	// 3. Logika ASP: Jika total nominal realisasi = 0 dan ada template UM, reset & isi otomatis dari UM
	var totalNomRealisasi float64
	database.Table("public.opr_t_esuratjalanrealisasi").
		Select("COALESCE(SUM(sjr_nominal), 0)").
		Where("UPPER(TRIM(sjr_sjhid)) = UPPER(TRIM(?))", stNumber).
		Scan(&totalNomRealisasi)

	if totalNomRealisasi == 0 && len(uangMukaList) > 0 {
		database.Exec(`DELETE FROM public.opr_t_esuratjalanrealisasi WHERE UPPER(TRIM(sjr_sjhid)) = UPPER(TRIM(?))`, stNumber)
		for _, um := range uangMukaList {
			database.Table("public.opr_t_esuratjalanrealisasi").Create(map[string]interface{}{
				"sjr_sjhid":     sjInfo.SJHID,
				"sjr_ket":       um.ItemName,
				"sjr_bplkid":    um.ItemID,
				"sjr_nominal":   um.Nominal, // Default disamakan dengan UM saat init awal
				"sjr_bplkidum":  um.ItemID,
				"sjr_nominalum": um.Nominal,
			})
		}
	}

	// Ambil Rincian Realisasi terbaru (hanya komponen biaya, bukan akun Uang Muka)
	var rincianRealisasi []RealisasiRincianItem
	database.Raw(`
		SELECT 
			TRIM(r.sjr_bplkid) AS item_id,
			COALESCE(
				NULLIF(TRIM(bu.bplku_nama), ''),
				NULLIF(TRIM(b.bplk_nama), ''),
				NULLIF(TRIM(it.item_name), ''),
				NULLIF(TRIM(r.sjr_ket), ''),
				'Biaya Operasional'
			) AS item_name,
			COALESCE(
				NULLIF(TRIM(bu.bplku_nama), ''),
				NULLIF(TRIM(r.sjr_ket), ''),
				NULLIF(TRIM(it.item_name), ''),
				''
			) AS ket,
			COALESCE(r.sjr_nominal, 0) AS nominal,
			COALESCE(r.sjr_nominalum, 0) AS nominal_um,
			TRIM(COALESCE(
				NULLIF(TRIM(to_jsonb(it)->>'item_owncaid'), ''),
				NULLIF(TRIM(to_jsonb(it)->>'item_caid'), ''),
				'E101040030'
			)) AS acc_code
		FROM public.opr_t_esuratjalanrealisasi r
		LEFT JOIN public.opr_m_bplk_urut bu ON TRIM(bu.bplku_id) = TRIM(r.sjr_bplkid::varchar)
		LEFT JOIN public.opr_m_bplk b ON TRIM(b.bplk_id) = TRIM(r.sjr_bplkid::varchar)
		LEFT JOIN public.gl_m_item it ON 
			(LEFT(LTRIM(TRIM(it.item_id::varchar), E'\uFEFF'), 3) || LPAD(SUBSTRING(LTRIM(TRIM(it.item_id::varchar), E'\uFEFF') FROM 4), 10, '0'))
			=
			(LEFT(TRIM(r.sjr_bplkid::varchar), 3) || LPAD(SUBSTRING(TRIM(r.sjr_bplkid::varchar) FROM 4), 10, '0'))
		WHERE UPPER(TRIM(r.sjr_sjhid)) = UPPER(TRIM(?))
		  AND UPPER(TRIM(COALESCE(it.item_name, r.sjr_ket, ''))) NOT LIKE '%UANG MUKA%'
		  AND TRIM(COALESCE(to_jsonb(it)->>'item_owncaid', to_jsonb(it)->>'item_caid', '')) <> 'A104010200'
		ORDER BY item_id ASC
	`, stNumber).Scan(&rincianRealisasi)

	// 4. Ambil Daftar Pengisian BBM (OPR_T_IsiBBM) yang terhubung ke Surat Tugas atau Kendaraan dalam rentang ST
	var rawBBM []struct {
		BBMID     string  `gorm:"column:bbm_id"`
		Tanggal   string  `gorm:"column:tanggal"`
		VoucherID string  `gorm:"column:bbm_voucherid"`
		Lokasi    string  `gorm:"column:bbm_lokasipengisian"`
		KendID    string  `gorm:"column:bbm_kendid"`
		Nip1      string  `gorm:"column:bbm_nipsopir1"`
		Nama1     string  `gorm:"column:namasopir1"`
		Nip2      string  `gorm:"column:bbm_nipsopir2"`
		Nama2     string  `gorm:"column:namasopir2"`
		Jenis     string  `gorm:"column:bbm_jenis"`
		Km        float64 `gorm:"column:bbm_km"`
		Isi       float64 `gorm:"column:bbm_isi"`
		Harga     float64 `gorm:"column:bbm_harga"`
	}

	database.Raw(`
		SELECT 
			TRIM(b.bbm_id) AS bbm_id,
			TO_CHAR(b.bbm_date, 'DD/MM/YYYY') AS tanggal,
			COALESCE(NULLIF(TRIM(b.bbm_voucherid), ''), '-') AS bbm_voucherid,
			COALESCE(NULLIF(TRIM(b.bbm_lokasipengisian), ''), '-') AS bbm_lokasipengisian,
			UPPER(TRIM(COALESCE(b.bbm_kendid, '-'))) AS bbm_kendid,
			COALESCE(TRIM(b.bbm_nipsopir1), '') AS bbm_nipsopir1,
			COALESCE(TRIM(k1.kry_nama), '') AS namasopir1,
			COALESCE(TRIM(b.bbm_nipsopir2), '') AS bbm_nipsopir2,
			COALESCE(TRIM(k2.kry_nama), '') AS namasopir2,
			COALESCE(TRIM(b.bbm_jenis), 'D') AS bbm_jenis,
			COALESCE(b.bbm_km, 0) AS bbm_km,
			COALESCE(b.bbm_isi, 0) AS bbm_isi,
			COALESCE(b.bbm_harga, 0) AS bbm_harga
		FROM public.opr_t_isibbm b
		LEFT JOIN public.hrd_m_karyawan k1 
			ON TRIM(b.bbm_nipsopir1) <> '' AND TRIM(b.bbm_nipsopir1) = TRIM(k1.kry_nip)
		LEFT JOIN public.hrd_m_karyawan k2 
			ON TRIM(b.bbm_nipsopir2) <> '' AND TRIM(b.bbm_nipsopir2) = TRIM(k2.kry_nip)
		WHERE COALESCE(TRIM(b.bbm_aktifyn), 'Y') = 'Y'
		  AND (
			-- Cocok langsung via kolom No. Surat Tugas di opr_t_isibbm
			UPPER(TRIM(COALESCE(
				NULLIF(to_jsonb(b)->>'bbm_nosurattugas', ''),
				NULLIF(to_jsonb(b)->>'bbm_stsid', ''),
				''
			))) = UPPER(TRIM(?))
			OR (
				-- Fallback cocok via Nomor Kendaraan dalam rentang tanggal Surat Jalan
				UPPER(REPLACE(TRIM(COALESCE(b.bbm_kendid, '')), ' ', '')) = UPPER(REPLACE(TRIM(?), ' ', ''))
				AND b.bbm_date::date BETWEEN ?::date AND ?::date
			)
		  )
		ORDER BY b.bbm_date ASC, b.bbm_time ASC, b.bbm_id ASC
	`, sjInfo.SJHID, sjInfo.KendID, sjInfo.TglBerangkat, sjInfo.TglKembali).Scan(&rawBBM)

	bbmList := make([]BBMVoucherItem, 0, len(rawBBM))
	for _, b := range rawBBM {
		s1 := "-"
		if b.Nip1 != "" && b.Nama1 != "" {
			s1 = fmt.Sprintf("(%s) %s", b.Nip1, b.Nama1)
		}
		s2 := "-"
		if b.Nip2 != "" && b.Nama2 != "" {
			s2 = fmt.Sprintf("(%s) %s", b.Nip2, b.Nama2)
		}
		bbmList = append(bbmList, BBMVoucherItem{
			BBMID:     b.BBMID,
			Tanggal:   b.Tanggal,
			VoucherID: b.VoucherID,
			Lokasi:    b.Lokasi,
			Kendaraan: b.KendID,
			Sopir1:    s1,
			Sopir2:    s2,
			JenisBBM:  mapJenisBBM(b.Jenis),
			Km:        b.Km,
			Isi:       b.Isi,
			Harga:     b.Harga,
		})
	}

	// 5. Ambil Daftar Komisi Otomatis (SP Terima + eLoper) + Komisi Manual (opr_t_ekomisitemp)
	komisiList := make([]KomisiBPLKItem, 0)

	// Preload dictionary Kota->Propinsi dan Tarif Handling untuk BTT Series A/B
	type kpRow struct {
		Kota     string `gorm:"column:kotakabupaten"`
		Propinsi string `gorm:"column:propinsi"`
	}
	var kpRows []kpRow
	database.Raw(`SELECT DISTINCT UPPER(TRIM(kotakabupaten)) AS kotakabupaten, UPPER(TRIM(propinsi)) AS propinsi FROM public.glb_m_ekodepos WHERE kotakabupaten IS NOT NULL AND propinsi IS NOT NULL`).Scan(&kpRows)
	kotaPropMap := make(map[string]string)
	for _, r := range kpRows {
		if r.Kota != "" {
			kotaPropMap[r.Kota] = r.Propinsi
		}
	}

	type thRow struct {
		Propinsi      string  `gorm:"column:propinsi"`
		ProsentaseYN  string  `gorm:"column:prosentaseyn"`
		ProsentaseVal float64 `gorm:"column:prosentaseval"`
		TarifYN       string  `gorm:"column:tarifyn"`
		TarifVal      float64 `gorm:"column:tarifval"`
	}
	var thRows []thRow
	database.Raw(`SELECT UPPER(TRIM(propinsi)) AS propinsi, COALESCE(prosentaseyn,'N') AS prosentaseyn, COALESCE(prosentaseval,0) AS prosentaseval, COALESCE(tarifyn,'N') AS tarifyn, COALESCE(tarifval,0) AS tarifval FROM public.opr_m_tarifhandlingbypropinsi`).Scan(&thRows)
	tarifHandlingMap := make(map[string]thRow)
	for _, t := range thRows {
		tarifHandlingMap[t.Propinsi] = t
	}

	hitungJasaHandling := func(asalKota, tujuanKota string, biayaKirim, beratKg float64) float64 {
		asal := strings.ToUpper(strings.TrimSpace(asalKota))
		tujuan := strings.ToUpper(strings.TrimSpace(tujuanKota))
		propAsal := kotaPropMap[asal]
		propTujuan := kotaPropMap[tujuan]

		if asal != "" && asal == tujuan {
			return 0.05 * biayaKirim
		}
		if propAsal != "" && isSumateraPropinsi(propAsal) {
			return 0.30 * biayaKirim
		}
		if tr, ok := tarifHandlingMap[propTujuan]; ok {
			var jh float64
			if tr.ProsentaseYN == "Y" {
				jh += (tr.ProsentaseVal / 100.0) * biayaKirim
			}
			if tr.TarifYN == "Y" {
				jh += tr.TarifVal * beratKg
			}
			return jh
		}
		return 0
	}

	// 5A. Komisi dari SP Terima (OPR_T_eSP_Terima)
	type spBTT struct {
		SPTID       string  `gorm:"column:spt_eid"`
		SPTService  int     `gorm:"column:spt_service"`
		AsalKota    string  `gorm:"column:asal_kota"`
		TujuanKota  string  `gorm:"column:tujuan_kota"`
		BTTID       string  `gorm:"column:bttt_id"`
		Berat       float64 `gorm:"column:bttt_berat"`
		Harga       float64 `gorm:"column:bttt_harga"`
		BTTAsalKota string  `gorm:"column:btt_asal_kota"`
		BTTTujKota  string  `gorm:"column:bttt_tujuankota"`
	}

	var spList []spBTT
	database.Raw(`
		SELECT 
			TRIM(sp.spt_eid::varchar) AS spt_eid,
			CASE 
				WHEN TRIM(COALESCE(sp.spt_service::varchar, '')) ~ '^[0-9]+$' 
				THEN TRIM(sp.spt_service::varchar)::int 
				ELSE 0 
			END AS spt_service,
			UPPER(TRIM(COALESCE(ag1.agen_kota, ''))) AS asal_kota,
			UPPER(TRIM(COALESCE(ag2.agen_kota, ''))) AS tujuan_kota,
			TRIM(c.bttt_id::varchar) AS bttt_id,
			COALESCE(c.bttt_berat, 0) AS bttt_berat,
			COALESCE(c.bttt_harga, 0) AS bttt_harga,
			UPPER(TRIM(COALESCE(agbtt.agen_kota, c.bttt_asalkota, ''))) AS btt_asal_kota,
			UPPER(TRIM(COALESCE(c.bttt_tujuankota, ''))) AS bttt_tujuankota
		FROM public.opr_t_esp_terima sp
		JOIN public.opr_t_esp_terimadetil spd ON TRIM(spd.sptd_esptid::varchar) = TRIM(sp.spt_eid::varchar)
		JOIN public.mkt_t_econote c ON TRIM(c.bttt_id::varchar) = TRIM(spd.sptd_bttid::varchar)
		LEFT JOIN public.glb_m_agen ag1 ON LTRIM(TRIM(ag1.agen_id::varchar), '0') = LTRIM(TRIM(sp.spt_asalagenid::varchar), '0')
		LEFT JOIN public.glb_m_agen ag2 ON LTRIM(TRIM(ag2.agen_id::varchar), '0') = LTRIM(TRIM(sp.spt_tujuanagenid::varchar), '0')
		LEFT JOIN public.glb_m_agen agbtt ON LTRIM(TRIM(agbtt.agen_id::varchar), '0') = LTRIM(TRIM(c.bttt_asalagenid::varchar), '0')
		WHERE UPPER(REPLACE(TRIM(COALESCE(sp.spt_nomobil::varchar, '')), ' ', '')) = UPPER(REPLACE(TRIM(?), ' ', ''))
		  AND (
			UPPER(TRIM(COALESCE(sp.spt_surattugas::varchar, ''))) = UPPER(TRIM(?))
			OR sp.spt_tanggal::date BETWEEN ?::date AND ?::date
		  )
		ORDER BY sp.spt_eid ASC, c.bttt_id ASC
	`, sjInfo.KendID, stNumber, sjInfo.TglBerangkat, sjInfo.TglKembali).Scan(&spList)

	// Catat BTT yang sudah terinput manual di opr_t_ekomisitemp supaya tidak dobel
	manualBTTMap := make(map[string]bool)
	var existingManualBTT []string
	database.Raw(`
		SELECT UPPER(TRIM(COALESCE(no_btt, '')))
		FROM public.opr_t_ekomisitemp
		WHERE UPPER(TRIM(sj_id)) = UPPER(TRIM(?))
	`, stNumber).Scan(&existingManualBTT)
	for _, btt := range existingManualBTT {
		if btt != "" {
			manualBTTMap[btt] = true
		}
	}

	seenBTT := make(map[string]bool)
	for _, item := range spList {
		upBTT := strings.ToUpper(strings.TrimSpace(item.BTTID))
		if manualBTTMap[upBTT] || seenBTT[upBTT] {
			continue
		}
		seenBTT[upBTT] = true

		if strings.Contains(upBTT, "A") || strings.Contains(upBTT, "B") {
			jh := hitungJasaHandling(item.BTTAsalKota, item.BTTTujKota, item.Harga, item.Berat)
			komisiList = append(komisiList, KomisiBPLKItem{
				No:         item.SPTID,
				NoBTT:      item.BTTID,
				Layanan:    "JASA HANDLING",
				BiayaKirim: item.Harga,
				Tarif:      0,
				AsalKota:   item.BTTAsalKota,
				TujuanKota: item.BTTTujKota,
				BeratBTT:   item.Berat,
				Komisi:     jh,
				Source:     "AUTO",
			})
		} else {
			var tarifTransit float64
			database.Raw(`
				SELECT COALESCE(tr_nominal, 0)
				FROM public.opr_m_tariftransit
				WHERE UPPER(TRIM(tr_kotaasal)) = ? AND UPPER(TRIM(tr_kotatujuan)) = ?
				  AND tr_kategori = 0 AND tr_servicetype = ?
				LIMIT 1
			`, item.AsalKota, item.TujuanKota, item.SPTService).Scan(&tarifTransit)

			// Fallback tarif jika kategori 0 / servicetype tidak cocok (sesuai logika suggestion)
			// Di bagian 5A (setelah query tr_kategori = 0 arah normal)
			if tarifTransit <= 0 {
				database.Raw(`
				SELECT COALESCE(tr_nominal, 0)
				FROM public.opr_m_tariftransit
				WHERE UPPER(TRIM(tr_kotaasal)) = ? AND UPPER(TRIM(tr_kotatujuan)) = ?
				AND tr_kategori = 0 AND tr_servicetype = ?
				LIMIT 1
			`, item.TujuanKota, item.AsalKota, item.SPTService).Scan(&tarifTransit)
			}

			layananLabel := "PAKET"
			if tarifTransit <= 0 {
				layananLabel = "PAKET (BELUM ADA TARIF)"
			}
			komisiList = append(komisiList, KomisiBPLKItem{
				No:         item.SPTID,
				NoBTT:      item.BTTID,
				Layanan:    layananLabel,
				BiayaKirim: item.Harga,
				Tarif:      tarifTransit,
				AsalKota:   item.AsalKota,
				TujuanKota: item.TujuanKota,
				BeratBTT:   item.Berat,
				Komisi:     item.Berat * tarifTransit,
				Source:     "AUTO",
			})
		}
	}

	// 5B. Komisi dari eLoper (via opr_t_loadingh -> opr_t_eloper -> opr_t_eloperdetail)
	type loperBTT struct {
		LoperID     string  `gorm:"column:loper_eid"`
		BTTID       string  `gorm:"column:bttt_id"`
		Berat       float64 `gorm:"column:bttt_berat"`
		Harga       float64 `gorm:"column:bttt_harga"`
		PaketYN     string  `gorm:"column:bttt_paketyn"`
		ServID      int     `gorm:"column:bttt_servid"`
		Series      string  `gorm:"column:bttt_series"`
		BTTAsalKota string  `gorm:"column:asal_kota"`
		BTTTujKota  string  `gorm:"column:tujuan_kota"`
	}

	var loperList []loperBTT
	database.Raw(`
		SELECT DISTINCT
			TRIM(el.loper_eid::varchar) AS loper_eid,
			TRIM(c.bttt_id::varchar) AS bttt_id,
			COALESCE(c.bttt_berat, 0) AS bttt_berat,
			COALESCE(c.bttt_harga, 0) AS bttt_harga,
			UPPER(TRIM(COALESCE(c.bttt_paketyn, 'Y'))) AS bttt_paketyn,
			CASE 
				WHEN TRIM(COALESCE(c.bttt_servid::varchar, '')) ~ '^[0-9]+$' 
				THEN TRIM(c.bttt_servid::varchar)::int 
				ELSE 0 
			END AS bttt_servid,
			UPPER(TRIM(COALESCE(to_jsonb(c)->>'bttt_series', ''))) AS bttt_series,
			UPPER(TRIM(COALESCE(ag.agen_kota, c.bttt_asalkota, ''))) AS asal_kota,
			UPPER(TRIM(COALESCE(c.bttt_tujuankota, ''))) AS tujuan_kota
		FROM public.opr_t_eloper el
		JOIN public.opr_t_loadingh lh ON TRIM(lh.loadh_id::varchar) = TRIM(el.loper_loadhid::varchar)
		JOIN public.opr_t_eloperdetail ld ON TRIM(ld.loperd_eloperid::varchar) = TRIM(el.loper_eid::varchar)
		JOIN public.mkt_t_econote c ON TRIM(c.bttt_id::varchar) = TRIM(ld.loperd_bttid::varchar)
		LEFT JOIN public.opr_t_ebbl eb ON TRIM(eb.bbl_bttid::varchar) = TRIM(ld.loperd_bttid::varchar)
		LEFT JOIN public.glb_m_agen ag ON LTRIM(TRIM(ag.agen_id::varchar), '0') = LTRIM(TRIM(c.bttt_asalagenid::varchar), '0')
		WHERE UPPER(TRIM(lh.loadh_sjhid::varchar)) = UPPER(TRIM(?))
		  AND UPPER(TRIM(COALESCE(el.loper_aktifyn, 'Y'))) = 'Y'
		ORDER BY loper_eid ASC, bttt_id ASC
	`, stNumber).Scan(&loperList)

	for _, item := range loperList {
		upBTT := strings.ToUpper(strings.TrimSpace(item.BTTID))
		if manualBTTMap[upBTT] || seenBTT[upBTT] {
			continue
		}
		seenBTT[upBTT] = true

		if item.Series == "A" || item.Series == "B" {
			jh := hitungJasaHandling(item.BTTAsalKota, item.BTTTujKota, item.Harga, item.Berat)
			komisiList = append(komisiList, KomisiBPLKItem{
				No:         item.LoperID,
				NoBTT:      item.BTTID,
				Layanan:    "JASA HANDLING (" + item.Series + ")",
				BiayaKirim: item.Harga,
				Tarif:      0,
				AsalKota:   item.BTTAsalKota,
				TujuanKota: item.BTTTujKota,
				BeratBTT:   item.Berat,
				Komisi:     jh,
				Source:     "AUTO",
			})
		} else if item.PaketYN == "N" {
			komisiList = append(komisiList, KomisiBPLKItem{
				No:         item.LoperID,
				NoBTT:      item.BTTID,
				Layanan:    "Carter",
				BiayaKirim: item.Harga,
				Tarif:      0.03,
				AsalKota:   "-",
				TujuanKota: "-",
				BeratBTT:   0,
				Komisi:     item.Harga * 0.03,
				Source:     "AUTO",
			})
		} else {
			var tarifLoper float64
			database.Raw(`
				SELECT COALESCE(tr_nominal, 0)
				FROM public.opr_m_tariftransit
				WHERE UPPER(TRIM(tr_kotaasal)) = ? AND UPPER(TRIM(tr_kotatujuan)) = ?
				  AND tr_kategori = 1 AND tr_servicetype = ?
				LIMIT 1
			`, item.BTTAsalKota, item.BTTTujKota, item.ServID).Scan(&tarifLoper)

			if tarifLoper <= 0 {
				database.Raw(`
					SELECT COALESCE(tr_nominal, 0)
					FROM public.opr_m_tariftransit
					WHERE UPPER(TRIM(tr_kotaasal)) = ? AND UPPER(TRIM(tr_kotatujuan)) = ?
					  AND tr_kategori = 1
					LIMIT 1
				`, item.BTTAsalKota, item.BTTTujKota).Scan(&tarifLoper)
			}

			layananLabel := "Regular"
			if tarifLoper <= 0 {
				layananLabel = "Regular (BELUM ADA TARIF)"
			}
			komisiList = append(komisiList, KomisiBPLKItem{
				No:         item.LoperID,
				NoBTT:      item.BTTID,
				Layanan:    layananLabel,
				BiayaKirim: item.Harga,
				Tarif:      tarifLoper,
				AsalKota:   item.BTTAsalKota,
				TujuanKota: item.BTTTujKota,
				BeratBTT:   item.Berat,
				Komisi:     item.Berat * tarifLoper,
				Source:     "AUTO",
			})
		}
	}

	// 5C. Komisi Manual dari opr_t_ekomisitemp
	var manualKomisi []KomisiBPLKItem
	database.Raw(`
		SELECT 
			COALESCE(no::text, '') AS no,
			COALESCE(no_btt, '') AS no_btt,
			COALESCE(layanan, 'Regular') AS layanan,
			COALESCE(biaya_kirim, 0) AS biaya_kirim,
			COALESCE(tarif, 0) AS tarif,
			COALESCE(asalkota, '-') AS asalkota,
			COALESCE(tujuankota, '-') AS tujuankota,
			COALESCE(beratkg, 0) AS beratkg,
			COALESCE(komisi, 0) AS komisi,
			'MANUAL' AS source
		FROM public.opr_t_ekomisitemp
		WHERE UPPER(TRIM(sj_id)) = UPPER(TRIM(?))
	`, stNumber).Scan(&manualKomisi)

	komisiList = append(komisiList, manualKomisi...)

	// 6. Cek Status Posting & Nomor Jurnal di GL_T_JurnalD (sesuai logika ASP)
	var noJurnalKomisi string
	database.Raw(`
		SELECT jd.tjurd_tjurhno
		FROM public.gl_t_jurnald jd
		JOIN public.gl_t_jurnalh jh ON jh.tjurh_no = jd.tjurd_tjurhno
		WHERE jd.tjurd_keterangan LIKE ?
		  AND (jd.tjurd_debet > 0 OR jd.tjurd_kredit > 0)
		  AND COALESCE(jh.tjurh_deleteyn, 'N') = 'N'
		LIMIT 1
	`, "%PENUNJANG BPLK "+sjInfo.SJHID+"%").Scan(&noJurnalKomisi)

	postingKomisi := "N"
	if strings.TrimSpace(noJurnalKomisi) != "" {
		postingKomisi = "Y"
	} else {
		noJurnalKomisi = "-"
	}

	var noJurnalRealisasi string
	database.Raw(`
		SELECT jd.tjurd_tjurhno
		FROM public.gl_t_jurnald jd
		JOIN public.gl_t_jurnalh jh ON jh.tjurh_no = jd.tjurd_tjurhno
		WHERE jd.tjurd_keterangan LIKE ?
		  AND (jd.tjurd_debet > 0 OR jd.tjurd_kredit > 0)
		  AND COALESCE(jh.tjurh_deleteyn, 'N') = 'N'
		LIMIT 1
	`, "%BPLK REALISASI "+sjInfo.SJHID+"%").Scan(&noJurnalRealisasi)

	postingRealisasi := "N"
	if strings.TrimSpace(noJurnalRealisasi) != "" {
		postingRealisasi = "Y"
	} else {
		noJurnalRealisasi = "-"
	}

	var dirOpsNama string
	if err := database.Raw(`
		SELECT COALESCE(TRIM(set_varvalue), '')
		FROM public.glb_m_param
		WHERE UPPER(REPLACE(TRIM(set_varname), '_', ' ')) = 'DIREKTUR OPERASIONAL'
		ORDER BY CASE WHEN TRIM(COALESCE(set_cabid::text, '')) IN ('1', '001') THEN 0 ELSE 1 END
		LIMIT 1
	`).Scan(&dirOpsNama).Error; err != nil {
		fmt.Println("ERR ambil DIREKTUR OPERASIONAL:", err)
	}

	c.JSON(http.StatusOK, gin.H{
		"status": "success",
		"data": gin.H{
			"sjh_id":              sjInfo.SJHID,
			"trayek_id":           sjInfo.TrayekID,
			"kend_id":             sjInfo.KendID,
			"approve_yn":          sjInfo.ApproveYN,
			"uang_muka":           uangMukaList,
			"bbm_list":            bbmList,
			"komisi_list":         komisiList,
			"rincian_realisasi":   rincianRealisasi,
			"posting_komisi":      postingKomisi,
			"no_jurnal_komisi":    noJurnalKomisi,
			"posting_realisasi":   postingRealisasi,
			"no_jurnal_realisasi": noJurnalRealisasi,
			"trayek_nama":         sjInfo.TrayekNama,
			"jnskend_nama":        sjInfo.JnsKendNama,
			"sopir1_nip":          sjInfo.Sopir1NIP,
			"nm_sopir1":           sjInfo.NmSopir1,
			"sopir2_nip":          sjInfo.Sopir2NIP,
			"nm_sopir2":           sjInfo.NmSopir2,
			"tgl_berangkat":       sjInfo.TglBerangkat,
			"tgl_kembali":         sjInfo.TglKembali,
			"dir_ops_nama":        dirOpsNama,
		},
	})
}

// =========================================================================
// POST /api/gl/cashbank/bplk/hapus-komisi (HAPUS KOMISI MANUAL DARI DB)
// =========================================================================
func HapusKomisiBPLKHandler(c *gin.Context) {
	database := getCashBankDB(c)
	var req struct {
		SJID    string `json:"sjId" binding:"required"`
		No      string `json:"no"`
		NoBTT   string `json:"noBTT"`
		Layanan string `json:"layanan"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
		return
	}

	err := database.Exec(`
		DELETE FROM public.opr_t_ekomisitemp
		WHERE UPPER(TRIM(sj_id)) = UPPER(TRIM(?))
		  AND TRIM(no::text) = TRIM(?)
		  AND TRIM(no_btt) = TRIM(?)
		  AND TRIM(layanan) = TRIM(?)
	`, req.SJID, req.No, req.NoBTT, req.Layanan).Error

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal menghapus data komisi: " + err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "success", "message": "Data komisi berhasil dihapus!"})
}

// =========================================================================
// POST /api/gl/cashbank/bplk/realisasi/save-item (TAMBAH / EDIT / HAPUS RINCIAN REALISASI)
// =========================================================================
func SaveRincianRealisasiBPLKHandler(c *gin.Context) {
	database := getCashBankDB(c)
	var req struct {
		SJID    string  `json:"sjId" binding:"required"`
		Action  string  `json:"action" binding:"required"` // "ADD", "EDIT", "DELETE"
		ItemID  string  `json:"item_id" binding:"required"`
		Ket     string  `json:"ket"`
		Nominal float64 `json:"nominal"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
		return
	}

	cleanSJ := strings.TrimSpace(req.SJID)
	cleanItem := strings.TrimSpace(req.ItemID)

	// Cek apakah sudah di-ACC
	var approveYN string
	database.Table("public.opr_t_esuratjalan").
		Select("COALESCE(sjh_approve, 'N')").
		Where("UPPER(TRIM(sjh_id)) = UPPER(?)", cleanSJ).
		Scan(&approveYN)

	if strings.ToUpper(strings.TrimSpace(approveYN)) == "Y" {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Realisasi ini sudah di-ACC, tidak dapat diubah!"})
		return
	}

	switch strings.ToUpper(req.Action) {
	case "ADD":
		ket := strings.TrimSpace(req.Ket)
		if ket == "" {
			database.Table("public.gl_m_item").Select("item_name").Where("TRIM(item_id) = ?", cleanItem).Scan(&ket)
		}
		err := database.Table("public.opr_t_esuratjalanrealisasi").Create(map[string]interface{}{
			"sjr_sjhid":     cleanSJ,
			"sjr_bplkid":    cleanItem,
			"sjr_ket":       ket,
			"sjr_nominal":   req.Nominal,
			"sjr_bplkidum":  "",
			"sjr_nominalum": 0,
		}).Error
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": err.Error()})
			return
		}
	case "EDIT":
		err := database.Exec(`
			UPDATE public.opr_t_esuratjalanrealisasi
			SET sjr_nominal = ?
			WHERE UPPER(TRIM(sjr_sjhid)) = UPPER(?) AND TRIM(sjr_bplkid) = ?
		`, req.Nominal, cleanSJ, cleanItem).Error
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": err.Error()})
			return
		}
	case "DELETE":
		err := database.Exec(`
			DELETE FROM public.opr_t_esuratjalanrealisasi
			WHERE UPPER(TRIM(sjr_sjhid)) = UPPER(?) AND TRIM(sjr_bplkid) = ? AND COALESCE(sjr_nominalum, 0) = 0
		`, cleanSJ, cleanItem).Error
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": err.Error()})
			return
		}
	}

	c.JSON(http.StatusOK, gin.H{"status": "success", "message": "Rincian realisasi berhasil diperbarui!"})
}

// =========================================================================
// 9. POST /api/gl/cashbank/bplk/posting-komisi (SESUAI IMAGE 2: VOUCHER PENGELUARAN KAS)
// Debet : E101040030 (BIAYA OPERASIONAL LK)
// Kredit: A101010003 (KAS OPERASIONAL LK)
// =========================================================================
func PostingKomisiBPLKHandler(c *gin.Context) {
	database := getCashBankDB(c)
	username, _ := c.Get("username")
	userStr := fmt.Sprintf("%v", username)
	if userStr == "" || userStr == "<nil>" {
		userStr = "SYSTEM"
	}

	var req struct {
		SJID           string  `json:"sjId" binding:"required"`
		TotalKomisi    float64 `json:"totalKomisi"`
		TanggalPosting string  `json:"tanggalPosting"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
		return
	}

	cleanSJID := strings.TrimSpace(req.SJID)
	tglPost := time.Now()
	if req.TanggalPosting != "" {
		if t, err := time.Parse("2006-01-02", req.TanggalPosting); err == nil {
			tglPost = t
		}
	}

	// Ambil detail kendaraan, trayek, dan tanggal berangkat surat jalan
	var sj struct {
		KendID   string `gorm:"column:sjh_kendid"`
		TrayekID string `gorm:"column:sjh_trayekid"`
		TglSJ    string `gorm:"column:tgl_sj"`
	}
	database.Raw(`
		SELECT 
			TRIM(COALESCE(sjh_kendid, '')) AS sjh_kendid,
			TRIM(COALESCE(sjh_trayekid, '')) AS sjh_trayekid,
			TO_CHAR(sjh_tanggal, 'MM/DD/YYYY HH12:MI:SS AM') AS tgl_sj
		FROM public.opr_t_esuratjalan
		WHERE UPPER(TRIM(sjh_id)) = UPPER(?)
		LIMIT 1
	`, cleanSJID).Scan(&sj)

	tx := database.Begin()
	noJurnal := generateNoJurnalBPLK(tx, tglPost, "K")

	ketHeader := strings.TrimSpace(fmt.Sprintf("PENUNJANG BPLK %s %s %s", cleanSJID, sj.KendID, sj.TrayekID))
	ketDetail := strings.TrimSpace(fmt.Sprintf("%s %s", ketHeader, sj.TglSJ))

	tx.Table("public.gl_t_jurnalh").Create(map[string]interface{}{
		"tjurh_no":         noJurnal,
		"tjurh_tanggal":    tglPost,
		"tjurh_type":       "K",
		"tjurh_keterangan": ketHeader,
		"tjurh_postyn":     "Y",
		"tjurh_deleteyn":   "N",
		"tjurh_updateid":   userStr,
		"tjurh_updatetime": time.Now(),
	})

	// Kredit: A101010003 (KAS OPERASIONAL LK)
	tx.Table("public.gl_t_jurnald").Create(map[string]interface{}{
		"tjurd_tjurhno":    noJurnal,
		"tjurd_acccode":    "A101010003",
		"tjurd_agenid":     "1",
		"tjurd_keterangan": ketDetail,
		"tjurd_debet":      0,
		"tjurd_kredit":     req.TotalKomisi,
	})

	// Debet: E101040030 (BIAYA OPERASIONAL LK)
	tx.Table("public.gl_t_jurnald").Create(map[string]interface{}{
		"tjurd_tjurhno":    noJurnal,
		"tjurd_acccode":    "E101040030",
		"tjurd_agenid":     "1",
		"tjurd_keterangan": ketDetail,
		"tjurd_debet":      req.TotalKomisi,
		"tjurd_kredit":     0,
	})

	if err := tx.Commit().Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal posting komisi: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":    "success",
		"message":   fmt.Sprintf("Komisi BPLK berhasil diposting! No Jurnal: %s", noJurnal),
		"no_jurnal": noJurnal,
	})
}

// =========================================================================
// 11. POST /api/gl/cashbank/bplk/posting-realisasi (SESUAI IMAGE 3)
// Debet : Akun masing-masing biaya (BBM, Tol, Bongkar Muat, dll)
// Kredit: A104010200 (UANG MUKA PERJALANAN DINAS = Total UM)
// Selisih: A101010003 (KAS OPERASIONAL LK = Selisih Realisasi vs UM)
// =========================================================================
func PostingRealisasiBPLKHandler(c *gin.Context) {
	database := getCashBankDB(c)
	username, _ := c.Get("username")
	userStr := fmt.Sprintf("%v", username)
	if userStr == "" || userStr == "<nil>" {
		userStr = "SYSTEM"
	}

	var req struct {
		SJID           string `json:"sjId" binding:"required"`
		TanggalPosting string `json:"tanggalPosting"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
		return
	}

	cleanSJID := strings.TrimSpace(req.SJID)
	tglPost := time.Now()
	if req.TanggalPosting != "" {
		if t, err := time.Parse("2006-01-02", req.TanggalPosting); err == nil {
			tglPost = t
		}
	}

	var sj struct {
		KendID   string `gorm:"column:sjh_kendid"`
		TrayekID string `gorm:"column:sjh_trayekid"`
		TglSJ    string `gorm:"column:tgl_sj"`
	}
	database.Raw(`
		SELECT 
			TRIM(COALESCE(sjh_kendid, '')) AS sjh_kendid,
			TRIM(COALESCE(sjh_trayekid, '')) AS sjh_trayekid,
			TO_CHAR(sjh_tanggal, 'MM/DD/YYYY HH12:MI:SS AM') AS tgl_sj
		FROM public.opr_t_esuratjalan
		WHERE UPPER(TRIM(sjh_id)) = UPPER(?)
		LIMIT 1
	`, cleanSJID).Scan(&sj)

	type rowRealisasi struct {
		AccCode   string  `gorm:"column:acc_code"`
		Nominal   float64 `gorm:"column:nominal"`
		NominalUM float64 `gorm:"column:nominal_um"`
	}

	var rows []rowRealisasi
	database.Raw(`
		SELECT 
			TRIM(COALESCE(
				NULLIF(TRIM(to_jsonb(it)->>'item_owncaid'), ''),
				NULLIF(TRIM(to_jsonb(it)->>'item_caid'), ''),
				'E101040030'
			)) AS acc_code,
			COALESCE(r.sjr_nominal, 0) AS nominal,
			COALESCE(r.sjr_nominalum, 0) AS nominal_um
		FROM public.opr_t_esuratjalanrealisasi r
		LEFT JOIN public.gl_m_item it ON 
			(LEFT(LTRIM(TRIM(it.item_id::varchar), E'\uFEFF'), 3) || LPAD(SUBSTRING(LTRIM(TRIM(it.item_id::varchar), E'\uFEFF') FROM 4), 10, '0'))
			=
			(LEFT(TRIM(r.sjr_bplkid::varchar), 3) || LPAD(SUBSTRING(TRIM(r.sjr_bplkid::varchar) FROM 4), 10, '0'))
		WHERE UPPER(TRIM(r.sjr_sjhid)) = UPPER(?)
		  AND UPPER(TRIM(COALESCE(it.item_name, r.sjr_ket, ''))) NOT LIKE '%UANG MUKA%'
		  AND TRIM(COALESCE(to_jsonb(it)->>'item_owncaid', to_jsonb(it)->>'item_caid', '')) <> 'A104010200'
	`, cleanSJID).Scan(&rows)

	var totalRealisasi, totalUM float64
	for _, r := range rows {
		totalRealisasi += r.Nominal
		totalUM += r.NominalUM
	}

	if totalRealisasi <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Nominal realisasi kosong atau 0!"})
		return
	}

	tx := database.Begin()
	noJurnal := generateNoJurnalBPLK(tx, tglPost, "K")

	ketHeader := strings.TrimSpace(fmt.Sprintf("BPLK REALISASI %s %s %s", cleanSJID, sj.KendID, sj.TrayekID))
	ketDetail := strings.TrimSpace(fmt.Sprintf("%s %s", ketHeader, sj.TglSJ))

	tx.Table("public.gl_t_jurnalh").Create(map[string]interface{}{
		"tjurh_no":         noJurnal,
		"tjurh_tanggal":    tglPost,
		"tjurh_type":       "K",
		"tjurh_keterangan": ketHeader,
		"tjurh_postyn":     "Y",
		"tjurh_deleteyn":   "N",
		"tjurh_updateid":   userStr,
		"tjurh_updatetime": time.Now(),
	})

	// 1. Selisih Realisasi vs Uang Muka -> A101010003 (KAS OPERASIONAL LK)
	selisih := totalRealisasi - totalUM
	if selisih > 0 {
		// Realisasi > UM (Kurang Bayar -> Kas Keluar / Kredit)
		tx.Table("public.gl_t_jurnald").Create(map[string]interface{}{
			"tjurd_tjurhno":    noJurnal,
			"tjurd_acccode":    "A101010003",
			"tjurd_agenid":     "1",
			"tjurd_keterangan": ketDetail,
			"tjurd_debet":      0,
			"tjurd_kredit":     selisih,
		})
	} else if selisih < 0 {
		// Realisasi < UM (Lebih Bayar -> Kas Masuk / Debet)
		tx.Table("public.gl_t_jurnald").Create(map[string]interface{}{
			"tjurd_tjurhno":    noJurnal,
			"tjurd_acccode":    "A101010003",
			"tjurd_agenid":     "1",
			"tjurd_keterangan": ketDetail,
			"tjurd_debet":      -selisih,
			"tjurd_kredit":     0,
		})
	}

	// 2. Kredit: A104010200 (UANG MUKA PERJALANAN DINAS) sebesar Total UM
	if totalUM > 0 {
		tx.Table("public.gl_t_jurnald").Create(map[string]interface{}{
			"tjurd_tjurhno":    noJurnal,
			"tjurd_acccode":    "A104010200",
			"tjurd_agenid":     "1",
			"tjurd_keterangan": ketDetail,
			"tjurd_debet":      0,
			"tjurd_kredit":     totalUM,
		})
	}

	// 3. Debet: Masing-masing beban biaya realisasi
	for _, r := range rows {
		if r.Nominal > 0 {
			tx.Table("public.gl_t_jurnald").Create(map[string]interface{}{
				"tjurd_tjurhno":    noJurnal,
				"tjurd_acccode":    r.AccCode,
				"tjurd_agenid":     "1",
				"tjurd_keterangan": ketDetail,
				"tjurd_debet":      r.Nominal,
				"tjurd_kredit":     0,
			})
		}
	}

	// Update status SJH_Posting = 'Y' di OPR_T_eSuratJalan
	tx.Exec(`UPDATE public.opr_t_esuratjalan SET sjh_posting = 'Y' WHERE UPPER(TRIM(sjh_id)) = UPPER(?)`, cleanSJID)

	if err := tx.Commit().Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal posting realisasi: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":    "success",
		"message":   fmt.Sprintf("Realisasi BPLK berhasil diposting! No Jurnal: %s", noJurnal),
		"no_jurnal": noJurnal,
	})
}

// end ================================

func getCashBankDB(c *gin.Context) *gorm.DB {
	ptID := strings.TrimSpace(c.Query("pt_id"))
	if ptID == "" {
		if val, exists := c.Get("pt_id"); exists && val != nil {
			ptID = strings.TrimSpace(fmt.Sprintf("%v", val))
		}
	}

	// 💡 Mapping kode PT jika resolver kamu mendaftarkan dengan key khusus
	if ptID != "" {
		// Coba langsung dengan ptID (misal "C", "B", "L")
		if database, ok := db.ResolveDB(ptID); ok && database != nil {
			return database
		}
		// Coba mapping lowercase (misal "C" -> "dli", "B" -> "dbs")
		dbMap := map[string]string{
			"c": "dli", "C": "dli", "holding": "dli", "dli": "dli",
			"b": "dbs", "B": "dbs", "dbs": "dbs",
			"l": "dlb", "L": "dlb", "dlb": "dlb",
		}
		if targetKey, found := dbMap[ptID]; found {
			if database, ok := db.ResolveDB(targetKey); ok && database != nil {
				return database
			}
		}
	}

	// Fallback ke DLI jika default belum ketemu
	if dliDB, ok := db.ResolveDB("dli"); ok && dliDB != nil {
		return dliDB
	}

	return db.GetDB()
}

// =========================================================================
// 1. GET /api/gl/cashbank (READ LIST TRANS KAS / BANK)
// =========================================================================
// =========================================================================
// 1. GET /api/gl/cashbank (READ LIST TRANS KAS / BANK)
// =========================================================================
func GetCashBankListHandler(c *gin.Context) {
	database := getCashBankDB(c)

	startDate := c.Query("start_date")
	endDate := c.Query("end_date")
	tipe := c.Query("tipe")
	noTrans := c.Query("no_trans")
	cabangNama := strings.TrimSpace(c.Query("cabang_nama"))
	agenID := strings.TrimSpace(c.Query("agen_id"))
	if agenID == "" {
		if tokenAgen, exists := c.Get("agen_id"); exists && tokenAgen != nil {
			agenID = strings.TrimSpace(fmt.Sprintf("%v", tokenAgen))
		}
	}
	aktifYN := c.Query("aktif_yn")
	postingYN := c.Query("posting_yn")
	noJurnal := c.Query("no_jurnal")
	pageStr := c.DefaultQuery("page", "1")
	limitStr := c.DefaultQuery("limit", "500")

	page, _ := strconv.Atoi(pageStr)
	limit, _ := strconv.Atoi(limitStr)
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 500
	}
	offset := (page - 1) * limit

	// 1. Cek status Pusat/Holding secara DINAMIS dari master public.glb_m_agen (tanpa hardcode ID)
	isPusat := agenID == "" || strings.EqualFold(agenID, "ALL")
	if !isPusat {
		var agenInfo struct {
			IsPusat string `gorm:"column:is_pusat"`
		}
		database.Raw(`
			SELECT 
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
		}
	}

	query := database.Table("public.gl_t_cashbank cb").
		Select(`
			cb.cb_id, 
			TO_CHAR(cb.cb_tanggal, 'YYYY-MM-DD') AS cb_tanggal, 
			cb.cb_tipe, 
			COALESCE(cb.cb_ket, '-') AS cb_ket, 
			COALESCE(cb.cb_aktifyn, 'Y') AS cb_aktifyn, 
			COALESCE(cb.cb_nojurnal, '-') AS cb_nojurnal, 
			COALESCE(cb.cb_postyn, 'N') AS cb_postyn, 
			COALESCE(a.agen_nama, '-') AS agen_nama, 
			COALESCE(cb.cb_total, SUM(cbd.cbd_quantity * cbd.cbd_hargasatuan), 0) AS total_amount
		`).
		Joins("LEFT JOIN public.gl_t_cashbankdetil cbd ON TRIM(BOTH FROM CAST(cb.cb_id AS VARCHAR)) = TRIM(BOTH FROM CAST(cbd.cbd_cbid AS VARCHAR))").
		Joins("LEFT JOIN public.glb_m_agen a ON TRIM(BOTH FROM a.agen_id::varchar) = TRIM(BOTH FROM COALESCE(cb.cb_transagenid, cb.cb_agenid, '')::varchar)").
		Where("COALESCE(cb.cb_id, '') <> ''")

	if startDate != "" && endDate != "" {
		query = query.Where("cb.cb_tanggal BETWEEN ? AND ?", startDate+" 00:00:00", endDate+" 23:59:59")
	}
	if tipe != "" {
		query = query.Where("cb.cb_tipe = ?", tipe)
	}
	if noTrans != "" {
		query = query.Where("cb.cb_id ILIKE ?", "%"+noTrans+"%")
	}

	// 2. Filter spesifik sesuai agen / cabang (tidak dicampur)
	if !isPusat && agenID != "" {
		agenNoZero := strings.TrimLeft(agenID, "0")
		if agenNoZero == "" {
			agenNoZero = "0"
		}
		agen3Digit := fmt.Sprintf("%03s", agenNoZero)
		query = query.Where(`(
			LEFT(TRIM(cb.cb_id), 3) = ?
			OR TRIM(BOTH FROM COALESCE(cb.cb_transagenid, cb.cb_agenid, '')::varchar) IN (?, ?, ?)
		)`, agen3Digit, agenID, agenNoZero, agen3Digit)
	} else if cabangNama != "" && !strings.EqualFold(cabangNama, "ALL") && cabangNama != "-- SEMUA CABANG --" {
		// Filter berdasarkan nama cabang yang dipilih di dropdown
		var targetAgenID string
		database.Raw(`
			SELECT TRIM(agen_id::varchar)
			FROM public.glb_m_agen
			WHERE UPPER(TRIM(agen_nama)) = UPPER(TRIM(?))
			LIMIT 1
		`, cabangNama).Scan(&targetAgenID)

		if targetAgenID != "" {
			targetNoZero := strings.TrimLeft(targetAgenID, "0")
			if targetNoZero == "" {
				targetNoZero = "0"
			}
			target3Digit := fmt.Sprintf("%03s", targetNoZero)
			query = query.Where(`(
				LEFT(TRIM(cb.cb_id), 3) = ?
				OR TRIM(BOTH FROM COALESCE(cb.cb_transagenid, cb.cb_agenid, '')::varchar) IN (?, ?, ?)
			)`, target3Digit, targetAgenID, targetNoZero, target3Digit)
		} else {
			query = query.Where("UPPER(TRIM(a.agen_nama)) = UPPER(?)", cabangNama)
		}
	} else if isPusat && agenID != "" && !strings.EqualFold(cabangNama, "ALL") {
		// Saat Pusat/Holding tidak memilih "ALL", tetap tampilkan khusus agen aktif (misal DLI PUSAT -> 001)
		agenNoZero := strings.TrimLeft(agenID, "0")
		if agenNoZero == "" {
			agenNoZero = "0"
		}
		agen3Digit := fmt.Sprintf("%03s", agenNoZero)
		query = query.Where(`(
			LEFT(TRIM(cb.cb_id), 3) = ?
			OR TRIM(BOTH FROM COALESCE(cb.cb_transagenid, cb.cb_agenid, '')::varchar) IN (?, ?, ?)
		)`, agen3Digit, agenID, agenNoZero, agen3Digit)
	}

	if aktifYN != "" {
		query = query.Where("cb.cb_aktifyn = ?", aktifYN)
	} else {
		query = query.Where("cb.cb_aktifyn = 'Y'")
	}
	if postingYN != "" {
		query = query.Where("cb.cb_postyn = ?", postingYN)
	}
	if noJurnal != "" {
		query = query.Where("cb.cb_nojurnal ILIKE ?", "%"+noJurnal+"%")
	}

	query = query.Group("cb.cb_id, cb.cb_tanggal, cb.cb_tipe, cb.cb_ket, cb.cb_total, cb.cb_aktifyn, cb.cb_nojurnal, cb.cb_postyn, a.agen_nama")

	var totalRecords int64
	database.Table("(?) AS count_tbl", query).Count(&totalRecords)

	var list []CashBankListModel
	err := query.Order("cb.cb_tanggal DESC, cb.cb_id DESC").Limit(limit).Offset(offset).Scan(&list).Error
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":        "success",
		"data":          list,
		"total_records": totalRecords,
	})
}

// =========================================================================
// 2. POST /api/gl/cashbank/create (INPUT TRANS KAS / BANK)
// =========================================================================
func CreateCashBankHandler(c *gin.Context) {
	database := getCashBankDB(c)
	userID, _ := c.Get("username")
	userAgenID, _ := c.Get("agen_id")

	var req CreateCashBankReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
		return
	}

	// Resolve Agen ID Dinamis
	agenIDFinal := strings.TrimSpace(req.CBTransAgen)
	if agenIDFinal == "" && userAgenID != nil {
		agenIDFinal = strings.TrimSpace(fmt.Sprintf("%v", userAgenID))
	}
	if agenIDFinal == "" {
		agenIDFinal = "1"
	}

	// Parse Tanggal Transaksi
	tglTrans, errDate := time.Parse("2006-01-02", req.CBTanggal)
	if errDate != nil {
		tglTrans = time.Now()
	}

	// Auto-generate No Transaksi Kas Standar Format Legacy: [AGEN_3DIGIT][URUTAN_6DIGIT]/[MM]/[YYYY]/[BK/BT]
	suffixTipe := "BK"
	if strings.ToUpper(req.CBTipe) == "T" {
		suffixTipe = "BT"
	}

	agen3Digit := fmt.Sprintf("%03s", agenIDFinal)
	if len(agen3Digit) > 3 {
		agen3Digit = agen3Digit[len(agen3Digit)-3:]
	}

	bulanTahun := tglTrans.Format("01/2006")
	patternSearch := fmt.Sprintf("%s%%/%s/%s", agen3Digit, bulanTahun, suffixTipe)

	var nextUrut int = 1
	var lastCBID string
	database.Table("public.gl_t_cashbank").
		Select("cb_id").
		Where("cb_id LIKE ?", patternSearch).
		Order("cb_id DESC").
		Limit(1).
		Scan(&lastCBID)

	if lastCBID != "" && len(lastCBID) >= 9 {
		urutStr := lastCBID[3:9]
		if num, err := strconv.Atoi(urutStr); err == nil {
			nextUrut = num + 1
		}
	}

	if req.CBID == "" {
		req.CBID = fmt.Sprintf("%s%06d/%s/%s", agen3Digit, nextUrut, bulanTahun, suffixTipe)
	}

	insertHeader := map[string]interface{}{
		"cb_id":          strings.TrimSpace(req.CBID),
		"cb_nourut":      nextUrut,
		"cb_tanggal":     req.CBTanggal + " " + time.Now().Format("15:04:05"),
		"cb_tipe":        strings.ToUpper(req.CBTipe),
		"cb_agenid":      agenIDFinal,
		"cb_transagenid": agenIDFinal,
		"cb_ket":         req.CBKet,
		"cb_total":       req.Nominal,
		"cb_postyn":      "N",
		"cb_aktifyn":     "Y",
		"cb_updateid":    fmt.Sprintf("%v", userID),
		"cb_updatetime":  time.Now(),
	}

	if err := database.Table("public.gl_t_cashbank").Create(insertHeader).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal menyimpan Kas/Bank: " + err.Error()})
		return
	}

	// Insert Detail rincian ke public.gl_t_cashbankdetil (100% dari req.Details)
	if len(req.Details) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{
			"status":  "error",
			"message": "Rincian item biaya tidak boleh kosong!",
		})
		return
	}

	for _, d := range req.Details {
		cleanItemID := strings.TrimSpace(d.ItemID)
		if cleanItemID == "" {
			c.JSON(http.StatusBadRequest, gin.H{
				"status":  "error",
				"message": "Kode Item (item_id) pada rincian kas tidak boleh kosong!",
			})
			return
		}

		qty := d.Quantity
		if qty <= 0 {
			qty = 1
		}

		ketDetail := strings.TrimSpace(d.Keterangan)
		if ketDetail == "" {
			ketDetail = req.CBKet
		}

		insertDetail := map[string]interface{}{
			"cbd_cbid":        strings.TrimSpace(req.CBID),
			"cbd_itemid":      cleanItemID,
			"cbd_ket":         ketDetail,
			"cbd_quantity":    qty,
			"cbd_hargasatuan": d.HargaSatuan,
			"cbd_agenid":      agenIDFinal,
			"cbd_susutyn":     "N",
		}
		if err := database.Table("public.gl_t_cashbankdetil").Create(insertDetail).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{
				"status":  "error",
				"message": "Gagal menyimpan rincian kas: " + err.Error(),
			})
			return
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": fmt.Sprintf("Pencatatan Kas/Bank No %s Berhasil Disimpan!", req.CBID),
		"cb_id":   req.CBID,
	})
}

// =========================================================================
// 3. DELETE /api/gl/cashbank/:id (BATALKAN / VOID TRANS KAS)
// =========================================================================
func DeleteCashBankHandler(c *gin.Context) {
	// Ambil param id dan bersihkan leading slash jika ada
	cbID := strings.TrimPrefix(c.Param("id"), "/")
	database := getCashBankDB(c)

	err := database.Table("public.gl_t_cashbank").
		Where("cb_id = ?", cbID).
		Update("cb_aktifyn", "N").Error

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal membatalkan transaksi: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": fmt.Sprintf("Transaksi Kas/Bank No %s berhasil dibatalkan!", cbID),
	})
}

// =========================================================================
// 4. POST /api/gl/cashbank/update (UPDATE / UNPOSTING TRANS KAS)
// =========================================================================
func UpdateCashBankHandler(c *gin.Context) {
	database := getCashBankDB(c)
	userID, _ := c.Get("username")

	var req CreateCashBankReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
		return
	}

	if strings.TrimSpace(req.CBID) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Nomor transaksi tidak boleh kosong!"})
		return
	}

	postYN := "N"
	if strings.ToUpper(strings.TrimSpace(req.CBPostYN)) == "Y" {
		postYN = "Y"
	}

	updateHeader := map[string]interface{}{
		"cb_tanggal":    req.CBTanggal + " " + time.Now().Format("15:04:05"),
		"cb_tipe":       strings.ToUpper(req.CBTipe),
		"cb_ket":        req.CBKet,
		"cb_total":      req.Nominal,
		"cb_postyn":     postYN,
		"cb_updateid":   fmt.Sprintf("%v", userID),
		"cb_updatetime": time.Now(),
	}

	// 💡 Jika status diubah menjadi UNPOSTING ('N'), kosongkan nomor jurnal terkait
	if postYN == "N" {
		updateHeader["cb_nojurnal"] = "-"
	}

	if err := database.Table("public.gl_t_cashbank").
		Where("cb_id = ?", strings.TrimSpace(req.CBID)).
		Updates(updateHeader).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal update transaksi: " + err.Error()})
		return
	}

	// Ambil agen_id transaksi yang sedang diedit
	var cbAgenID string
	database.Table("public.gl_t_cashbank").
		Select("COALESCE(NULLIF(TRIM(cb_transagenid), ''), NULLIF(TRIM(cb_agenid), ''), '')").
		Where("cb_id = ?", strings.TrimSpace(req.CBID)).
		Scan(&cbAgenID)

	if strings.TrimSpace(req.CBTransAgen) != "" {
		cbAgenID = strings.TrimSpace(req.CBTransAgen)
	}

	// Sinkronkan rincian item di public.gl_t_cashbankdetil
	if len(req.Details) > 0 {
		// Hapus detail lama lalu insert ulang sesuai list rincian terbaru dari form
		database.Table("public.gl_t_cashbankdetil").
			Where("TRIM(cbd_cbid) = ?", strings.TrimSpace(req.CBID)).
			Delete(nil)

		for _, d := range req.Details {
			cleanItemID := strings.TrimSpace(d.ItemID)
			if cleanItemID == "" {
				c.JSON(http.StatusBadRequest, gin.H{
					"status":  "error",
					"message": "Kode Item (item_id) pada rincian kas tidak boleh kosong!",
				})
				return
			}

			qty := d.Quantity
			if qty <= 0 {
				qty = 1
			}

			ketDetail := strings.TrimSpace(d.Keterangan)
			if ketDetail == "" {
				ketDetail = req.CBKet
			}

			insertDetail := map[string]interface{}{
				"cbd_cbid":        strings.TrimSpace(req.CBID),
				"cbd_itemid":      cleanItemID,
				"cbd_ket":         ketDetail,
				"cbd_quantity":    qty,
				"cbd_hargasatuan": d.HargaSatuan,
				"cbd_agenid":      cbAgenID,
				"cbd_susutyn":     "N",
			}
			if err := database.Table("public.gl_t_cashbankdetil").Create(insertDetail).Error; err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{
					"status":  "error",
					"message": "Gagal memperbarui rincian kas: " + err.Error(),
				})
				return
			}
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": fmt.Sprintf("Transaksi Kas/Bank %s berhasil diupdate (Status Posting: %s)!", req.CBID, postYN),
	})
}

// =========================================================================
// 5. POST /api/gl/cashbank/post (POSTING DENGAN KONFIRMASI SUMBER DANA)
// =========================================================================
// func PostCashBankHandler(c *gin.Context) {
// 	database := getCashBankDB(c)
// 	userID, _ := c.Get("username")

// 	var req PostCashBankReq
// 	if err := c.ShouldBindJSON(&req); err != nil {
// 		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
// 		return
// 	}

// 	// 1. Ambil data Header CashBank menggunakan Map
// 	var cbMap map[string]interface{}
// 	if err := database.Table("public.gl_t_cashbank").Where("cb_id = ?", req.CBID).Take(&cbMap).Error; err != nil {
// 		c.JSON(http.StatusNotFound, gin.H{"status": "error", "message": "Data transaksi kas tidak ditemukan"})
// 		return
// 	}

// 	cbNoJurnal := fmt.Sprintf("%v", cbMap["cb_nojurnal"])
// 	cbTipe := fmt.Sprintf("%v", cbMap["cb_tipe"])
// 	cbAgenID := fmt.Sprintf("%v", cbMap["cb_agenid"])
// 	cbKet := fmt.Sprintf("%v", cbMap["cb_ket"])

// 	// Parse Tanggal Transaksi
// 	var tglTrans time.Time
// 	if rawTgl, ok := cbMap["cb_tanggal"].(time.Time); ok {
// 		tglTrans = rawTgl
// 	} else {
// 		tglStr := fmt.Sprintf("%v", cbMap["cb_tanggal"])
// 		tglTrans, _ = time.Parse("2006-01-02 15:04:05", tglStr)
// 		if tglTrans.IsZero() {
// 			tglTrans = time.Now()
// 		}
// 	}

// 	// 2. Generate Nomor Jurnal Otomatis jika belum ada: [YY][MM][AGEN_3DIGIT][TIPE][URUTAN_5DIGIT]
// 	noJurnal := cbNoJurnal
// 	if strings.TrimSpace(noJurnal) == "" || noJurnal == "-" || noJurnal == "<nil>" {
// 		agen3Digit := fmt.Sprintf("%03s", cbAgenID)
// 		if len(agen3Digit) > 3 {
// 			agen3Digit = agen3Digit[len(agen3Digit)-3:]
// 		}

// 		prefixJurnal := fmt.Sprintf("%s%s%s", tglTrans.Format("0601"), agen3Digit, cbTipe)

// 		var lastJurnal string
// 		database.Table("public.gl_t_jurnalh").
// 			Select("tjurh_no").
// 			Where("tjurh_no LIKE ?", prefixJurnal+"%").
// 			Order("tjurh_no DESC").
// 			Limit(1).
// 			Scan(&lastJurnal)

// 		nextUrut := 1
// 		if lastJurnal != "" && len(lastJurnal) >= len(prefixJurnal)+5 {
// 			if num, err := strconv.Atoi(lastJurnal[len(prefixJurnal):]); err == nil {
// 				nextUrut = num + 1
// 			}
// 		}

// 		noJurnal = fmt.Sprintf("%s%05d", prefixJurnal, nextUrut)

// 		// Simpan Header Jurnal Otomatis
// 		insertJurnalH := map[string]interface{}{
// 			"tjurh_no":         noJurnal,
// 			"tjurh_tanggal":    tglTrans,
// 			"tjurh_type":       cbTipe,
// 			"tjurh_keterangan": fmt.Sprintf("%s (SUMBER: %s)", cbKet, req.SumberDana),
// 			"tjurh_postyn":     "Y",
// 			"tjurh_deleteyn":   "N",
// 			"tjurh_updateid":   fmt.Sprintf("%v", userID),
// 			"tjurh_updatetime": time.Now(),
// 		}
// 		database.Table("public.gl_t_jurnalh").Create(insertJurnalH)
// 	}

// 	// 3. Update Status Posting KasBank menjadi 'Y'
// 	updateData := map[string]interface{}{
// 		"cb_postyn":     "Y",
// 		"cb_nojurnal":   noJurnal,
// 		"cb_updateid":   fmt.Sprintf("%v", userID),
// 		"cb_updatetime": time.Now(),
// 	}

// 	if err := database.Table("public.gl_t_cashbank").Where("cb_id = ?", req.CBID).Updates(updateData).Error; err != nil {
// 		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal posting transaksi kas: " + err.Error()})
// 		return
// 	}

// 	c.JSON(http.StatusOK, gin.H{
// 		"status":    "success",
// 		"message":   fmt.Sprintf("Transaksi Kas %s Berhasil Diposting ke Jurnal %s (Sumber: %s)!", req.CBID, noJurnal, req.SumberDana),
// 		"no_jurnal": noJurnal,
// 	})
// }

// =========================================================================
// 6. POST /api/gl/cashbank/unpost (UNPOSTING TRANS KAS)
// =========================================================================
func UnpostCashBankHandler(c *gin.Context) {
	database := getCashBankDB(c)
	userID, _ := c.Get("username")

	var req struct {
		CBID string `json:"cb_id" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
		return
	}

	updateData := map[string]interface{}{
		"cb_postyn":     "N",
		"cb_updateid":   fmt.Sprintf("%v", userID),
		"cb_updatetime": time.Now(),
	}

	if err := database.Table("public.gl_t_cashbank").Where("cb_id = ?", req.CBID).Updates(updateData).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal unposting transaksi: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": fmt.Sprintf("Transaksi Kas %s berhasil di-unposting!", req.CBID),
	})
}

// =========================================================================
// 7. GET /api/gl/cashbank/items (PENCARIAN AUTOCOMPLETE MASTER BIAYA)
// =========================================================================
func GetMasterItemBiayaHandler(c *gin.Context) {
	database := getCashBankDB(c)
	keyword := strings.TrimSpace(c.Query("q"))

	type ItemResult struct {
		ItemID   string `json:"item_id" gorm:"column:item_id"`
		ItemName string `json:"item_name" gorm:"column:item_name"`
	}

	var list []ItemResult
	query := database.Table("public.gl_m_item").
		Select("item_id, item_name").
		Where("COALESCE(item_aktifyn, 'Y') = 'Y'")

	if keyword != "" {
		query = query.Where("item_name ILIKE ? OR item_id ILIKE ?", "%"+keyword+"%", "%"+keyword+"%").Limit(30)
	}

	if err := query.Order("item_name ASC").Scan(&list).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status": "success",
		"data":   list,
	})
}

// Struct untuk Laporan Cash Flow
type CashFlowReportItem struct {
	CBDKet         string  `json:"cbd_ket"`
	ItemOwnCAID    string  `json:"item_owncaid"`
	ItemTipe       string  `json:"item_tipe"` // 'K' = Kredit, 'T'/'D' = Debet
	CBDHargaSatuan float64 `json:"cbd_hargasatuan"`
	Debet          float64 `json:"debet"`
	Kredit         float64 `json:"kredit"`
}

type CashFlowReportHeader struct {
	CBID      string               `json:"cb_id"`
	CBTanggal string               `json:"cb_tanggal"`
	CBKet     string               `json:"cb_ket"`
	CBTipe    string               `json:"cb_tipe"`
	SubDebet  float64              `json:"sub_debet"`
	SubKredit float64              `json:"sub_kredit"`
	Details   []CashFlowReportItem `json:"details"`
}

// GET /api/gl/cashbank/laporan-cashflow
func GetLaporanCashFlowHandler(c *gin.Context) {
	database := getCashBankDB(c)
	startDate := strings.TrimSpace(c.Query("start_date"))
	endDate := strings.TrimSpace(c.Query("end_date"))
	cabangNama := strings.TrimSpace(c.Query("cabang_nama"))

	query := database.Table("public.gl_t_cashbank cb").
		Select(`
			TRIM(BOTH FROM CAST(cb.cb_id AS VARCHAR)) AS cb_id, 
			TO_CHAR(cb.cb_tanggal, 'YYYY-MM-DD') AS cb_tanggal, 
			cb.cb_tipe, 
			COALESCE(cb.cb_ket, '-') AS cb_ket
		`).
		Joins("LEFT JOIN public.glb_m_agen a ON TRIM(BOTH FROM a.agen_id::varchar) = TRIM(BOTH FROM COALESCE(cb.cb_transagenid, cb.cb_agenid, '1')::varchar)").
		Where("COALESCE(cb.cb_aktifyn, 'Y') = 'Y'")

	if startDate != "" && endDate != "" {
		query = query.Where("cb.cb_tanggal BETWEEN ? AND ?", startDate+" 00:00:00", endDate+" 23:59:59")
	}
	if cabangNama != "" && cabangNama != "-- SEMUA CABANG --" {
		query = query.Where("a.agen_nama = ?", cabangNama)
	}

	type RawHeader struct {
		CBID      string `gorm:"column:cb_id"`
		CBTanggal string `gorm:"column:cb_tanggal"`
		CBTipe    string `gorm:"column:cb_tipe"`
		CBKet     string `gorm:"column:cb_ket"`
	}

	var headers []RawHeader
	if err := query.Order("cb.cb_tanggal ASC, cb.cb_id ASC").Scan(&headers).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal query header: " + err.Error()})
		return
	}

	var reportList []CashFlowReportHeader
	var grandTotalDebet, grandTotalKredit float64

	for _, h := range headers {
		type RawDetail struct {
			CBDKet         string  `gorm:"column:cbd_ket"`
			ItemCAID       string  `gorm:"column:item_caid"`
			CBDQuantity    float64 `gorm:"column:cbd_quantity"`
			CBDHargaSatuan float64 `gorm:"column:cbd_hargasatuan"`
		}

		var rawDetails []RawDetail
		// Query detail aman dengan CAST VARCHAR dan COALESCE
		database.Table("public.gl_t_cashbankdetil cbd").
			Select(`
				COALESCE(cbd.cbd_ket, '') AS cbd_ket,
				COALESCE(it.item_caid, '') AS item_caid,
				COALESCE(cbd.cbd_quantity, 1) AS cbd_quantity,
				COALESCE(cbd.cbd_hargasatuan, 0) AS cbd_hargasatuan
			`).
			Joins("LEFT JOIN public.gl_m_item it ON TRIM(BOTH FROM it.item_id::varchar) = TRIM(BOTH FROM cbd.cbd_itemid::varchar)").
			Where("TRIM(BOTH FROM CAST(cbd.cbd_cbid AS VARCHAR)) = ?", h.CBID).
			Scan(&rawDetails)

		var details []CashFlowReportItem
		var subDebet, subKredit float64

		for _, d := range rawDetails {
			nominal := d.CBDQuantity * d.CBDHargaSatuan
			if nominal <= 0 {
				nominal = d.CBDHargaSatuan
			}

			var debet, kredit float64
			// Sesuai kaidah kas: Tipe 'K' (Keluar Kas) = Kredit, Tipe 'T' (Terima Kas) = Debit
			if strings.ToUpper(h.CBTipe) == "K" {
				kredit = nominal
				debet = 0
			} else {
				debet = nominal
				kredit = 0
			}

			subDebet += debet
			subKredit += kredit

			details = append(details, CashFlowReportItem{
				CBDKet:         d.CBDKet,
				ItemOwnCAID:    d.ItemCAID,
				ItemTipe:       h.CBTipe,
				CBDHargaSatuan: nominal,
				Debet:          debet,
				Kredit:         kredit,
			})
		}

		grandTotalDebet += subDebet
		grandTotalKredit += subKredit

		reportList = append(reportList, CashFlowReportHeader{
			CBID:      h.CBID,
			CBTanggal: h.CBTanggal,
			CBKet:     h.CBKet,
			CBTipe:    h.CBTipe,
			SubDebet:  subDebet,
			SubKredit: subKredit,
			Details:   details,
		})
	}

	c.JSON(http.StatusOK, gin.H{
		"status":             "success",
		"data":               reportList,
		"grand_total_debet":  grandTotalDebet,
		"grand_total_kredit": grandTotalKredit,
		"sisa_kas":           grandTotalDebet - grandTotalKredit,
	})
}

func GetBPLKDetailHandler(c *gin.Context) {
	database := getCashBankDB(c)
	stNumber := strings.TrimSpace(c.Query("st"))
	if stNumber == "" {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Nomor Surat Tugas wajib diisi"})
		return
	}

	// 1. Query Data Header Surat Jalan
	type RawHeader struct {
		SJHID         string `gorm:"column:sjh_id"`
		SJHKendID     string `gorm:"column:sjh_kendid"`
		SJHKeterangan string `gorm:"column:sjh_keterangan"`
		TrayekID      string `gorm:"column:sjh_trayekid"`
		AssNama       string `gorm:"column:ass_nama"`
		NmSopir1      string `gorm:"column:nmsopir1"`
		NmSopir2      string `gorm:"column:nmsopir2"`
	}
	var rh RawHeader

	queryHeader := `
		SELECT 
			sj.sjh_id,
			sj.sjh_kendid,
			COALESCE(sj.sjh_keterangan, '-') AS sjh_keterangan,
			sj.sjh_trayekid,
			COALESCE(ass.ass_nama, 'Luar Kota') AS ass_nama,
			COALESCE(s1.kry_nama, '-') AS nmsopir1,
			COALESCE(s2.kry_nama, '') AS nmsopir2
		FROM public.opr_t_esuratjalan sj
		LEFT JOIN public.opr_m_assignment ass ON ass.ass_id = COALESCE(sj.sjh_assid, 'AS009')
		LEFT JOIN public.hrd_m_karyawan s1 ON s1.kry_nip = sj.sjh_sopir1_nip
		LEFT JOIN public.hrd_m_karyawan s2 ON s2.kry_nip = sj.sjh_sopir2_nip
		WHERE UPPER(TRIM(sj.sjh_id)) = UPPER(TRIM(?))
		LIMIT 1
	`
	if err := database.Raw(queryHeader, stNumber).Scan(&rh).Error; err != nil || rh.SJHID == "" {
		c.JSON(http.StatusNotFound, gin.H{"status": "error", "message": fmt.Sprintf("Surat Tugas %s tidak ditemukan!", stNumber)})
		return
	}

	// 2. Query Rute Utama & Rute Cadangan Trayek
	var ruteUtamaList []string
	database.Raw(`
		SELECT ag.agen_nama 
		FROM public.opr_m_trayekd td
		JOIN public.glb_m_agen ag ON ag.agen_id = td.trd_agenid
		WHERE td.trd_hid = ? AND td.trd_jenis = 'U'
		ORDER BY td.trd_status, td.trd_urut
	`, rh.TrayekID).Scan(&ruteUtamaList)

	var ruteCadanganList []string
	database.Raw(`
		SELECT ag.agen_nama 
		FROM public.opr_m_trayekd td
		JOIN public.glb_m_agen ag ON ag.agen_id = td.trd_agenid
		WHERE td.trd_hid = ? AND td.trd_jenis = 'C'
		ORDER BY td.trd_status, td.trd_urut
	`, rh.TrayekID).Scan(&ruteCadanganList)

	// 3. Query Rincian Uang Muka Debet Standar dari OPR_M_TrayekBPLK
	debetItems := make([]BPLKDebetItem, 0)

	if strings.TrimSpace(rh.TrayekID) != "" {
		database.Raw(`
			SELECT 
				TRIM(COALESCE(NULLIF(TRIM(tb.tri_bplksubid), ''), tb.tri_bplkid)) AS item_id,
				COALESCE(
					NULLIF(TRIM(bu.bplku_nama), ''),
					NULLIF(TRIM(b.bplk_nama), ''),
					NULLIF(TRIM(i.item_name), ''),
					'BIAYA OPERASIONAL ' || TRIM(COALESCE(NULLIF(TRIM(tb.tri_bplksubid), ''), tb.tri_bplkid))
				) AS item_name,
				COALESCE(tb.tri_nominal, 0) AS nominal
			FROM public.opr_m_trayekbplk tb
			LEFT JOIN public.opr_m_bplk_urut bu ON TRIM(bu.bplku_id) = TRIM(tb.tri_bplksubid)
			LEFT JOIN public.opr_m_bplk b ON TRIM(b.bplk_id) = TRIM(tb.tri_bplksubid)
			LEFT JOIN public.gl_m_item i ON TRIM(i.item_id) = TRIM(tb.tri_bplksubid)
			WHERE TRIM(tb.tri_hid) = TRIM(?)
			  AND COALESCE(UPPER(TRIM(tb.tri_umyn)), 'Y') = 'Y'
			  AND COALESCE(tb.tri_nominal, 0) > 0
			ORDER BY tb.tri_bplksubid ASC
		`, rh.TrayekID).Scan(&debetItems)
	}

	// Fallback jika belum ada di OPR_M_TrayekBPLK, buat template default
	if len(debetItems) == 0 {
		database.Raw(`
			SELECT 
				TRIM(COALESCE(NULLIF(TRIM(r.sjr_bplkidum), ''), r.sjr_bplkid, '')) AS item_id,
				COALESCE(
					NULLIF(TRIM(bu.bplku_nama), ''),
					NULLIF(TRIM(b.bplk_nama), ''),
					NULLIF(TRIM(it.item_name), ''),
					NULLIF(TRIM(r.sjr_ket), ''),
					'BIAYA OPERASIONAL'
				) AS item_name,
				COALESCE(NULLIF(r.sjr_nominalum, 0), r.sjr_nominal, 0) AS nominal
			FROM public.opr_t_esuratjalanrealisasi r
			LEFT JOIN public.opr_m_bplk_urut bu ON TRIM(bu.bplku_id) = TRIM(COALESCE(NULLIF(TRIM(r.sjr_bplkidum), ''), r.sjr_bplkid))
			LEFT JOIN public.opr_m_bplk b ON TRIM(b.bplk_id) = TRIM(COALESCE(NULLIF(TRIM(r.sjr_bplkidum), ''), r.sjr_bplkid))
			LEFT JOIN public.gl_m_item it ON TRIM(it.item_id) = TRIM(COALESCE(NULLIF(TRIM(r.sjr_bplkidum), ''), r.sjr_bplkid))
			WHERE UPPER(TRIM(r.sjr_sjhid)) = UPPER(TRIM(?))
			  AND COALESCE(NULLIF(r.sjr_nominalum, 0), r.sjr_nominal, 0) > 0
			ORDER BY item_id ASC
		`, rh.SJHID).Scan(&debetItems)
	}

	var totalDebet float64
	for _, d := range debetItems {
		totalDebet += d.Nominal
	}

	// 4. Akun Kredit Standar Pencairan Uang Muka
	akunKredit := []BPLKAkunKreditItem{
		{AccCode: "A101010003", AccName: "KAS OPERASIONAL LK"},
		{AccCode: "A101020008", AccName: "BCA DROPPING-9246"},
		{AccCode: "A101020001", AccName: "GIRO BCA"},
	}

	// 5. Query Riwayat Daftar Kas Keluar yang sudah pernah dibuat untuk Surat Tugas ini
	var kasKeluarList []BPLKKasKeluarItem
	database.Raw(`
		SELECT 
			TO_CHAR(cb.cb_tanggal, 'MM/DD/YYYY') AS cb_tanggal,
			COALESCE(ag.agen_nama, 'DLI PUSAT') AS agen_nama,
			TRIM(cb.cb_id) AS cb_id,
			COALESCE(NULLIF(TRIM(cb.cb_nojurnal), ''), '-') AS cb_nojurnal,
			COALESCE(cb.cb_total, 0) AS nominal
		FROM public.opr_t_esuratjalancashbank sjc
		JOIN public.gl_t_cashbank cb ON TRIM(cb.cb_id) = TRIM(sjc.sjc_cbid)
		LEFT JOIN public.glb_m_agen ag ON TRIM(ag.agen_id::varchar) = TRIM(cb.cb_agenid::varchar)
		WHERE UPPER(TRIM(sjc.sjc_sjhid)) = UPPER(TRIM(?))
		  AND COALESCE(cb.cb_aktifyn, 'Y') = 'Y'
		ORDER BY cb.cb_tanggal ASC
	`, rh.SJHID).Scan(&kasKeluarList)

	c.JSON(http.StatusOK, gin.H{
		"status": "success",
		"data": BPLKHeaderResponse{
			SJHID:           rh.SJHID,
			SJHKendID:       rh.SJHKendID,
			SJHKeterangan:   rh.SJHKeterangan,
			AssNama:         rh.AssNama,
			NmSopir1:        rh.NmSopir1,
			NmSopir2:        rh.NmSopir2,
			RuteUtama:       strings.Join(ruteUtamaList, " -- "),
			RuteCadangan:    strings.Join(ruteCadanganList, "; "),
			TotalUangMuka:   totalDebet,
			ItemDebet:       debetItems,
			AkunKredit:      akunKredit,
			DaftarKasKeluar: kasKeluarList,
		},
	})
}

func ProsesUangMukaBPLKHandler(c *gin.Context) {
	database := getCashBankDB(c)
	username, _ := c.Get("username")
	userStr := fmt.Sprintf("%v", username)
	if userStr == "" || userStr == "<nil>" {
		userStr = "RAHMAT_1"
	}

	var req ProsesUangMukaBPLKReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
		return
	}

	// Hitung Total Kredit Input
	var totalKredit float64
	for _, k := range req.KreditList {
		totalKredit += k.Nominal
	}

	if totalKredit <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Nominal kredit pencairan belum diisi!"})
		return
	}

	// Ambil Data Surat Jalan untuk nomor kendaraan & tanggal
	var sj struct {
		KendID   string `gorm:"column:sjh_kendid"`
		TrayekID string `gorm:"column:sjh_trayekid"`
	}
	database.Table("public.opr_t_esuratjalan").
		Select("sjh_kendid, sjh_trayekid").
		Where("sjh_id = ?", req.SJHID).
		Scan(&sj)

	tglTrans := time.Now()
	if req.Tanggal != "" {
		if t, err := time.Parse("2006-01-02", req.Tanggal); err == nil {
			tglTrans = t
		}
	}

	tx := database.Begin()
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
		}
	}()

	// 1. Generate No Kas Keluar: [001][URUT_6DIGIT]/[MM]/[YYYY]/BK
	agen3Digit := "001"
	bulanTahun := tglTrans.Format("01/2006")
	patternSearch := fmt.Sprintf("%s%%/%s/BK", agen3Digit, bulanTahun)

	var nextUrut int = 1
	var lastCBID string
	tx.Table("public.gl_t_cashbank").
		Select("cb_id").
		Where("cb_id LIKE ?", patternSearch).
		Order("cb_id DESC").
		Limit(1).
		Scan(&lastCBID)

	if lastCBID != "" && len(lastCBID) >= 9 {
		if num, err := strconv.Atoi(lastCBID[3:9]); err == nil {
			nextUrut = num + 1
		}
	}
	newCBID := fmt.Sprintf("%s%06d/%s/BK", agen3Digit, nextUrut, bulanTahun)

	// 2. Generate No Jurnal: YYMM + 001 + K + [URUT_5DIGIT] (sudah pakai pg_advisory_xact_lock)
	newNoJurnal := generateNoJurnalBPLK(tx, tglTrans, "K")

	keteranganJurnal := strings.TrimSpace(fmt.Sprintf("BPLK UANG MUKA %s %s", req.SJHID, sj.KendID))

	// 3. Simpan Header Kas/Bank (gl_t_cashbank)
	cbHeader := map[string]interface{}{
		"cb_id":          newCBID,
		"cb_nourut":      nextUrut,
		"cb_tanggal":     tglTrans,
		"cb_tipe":        "K",
		"cb_agenid":      "1",
		"cb_transagenid": "1",
		"cb_ket":         keteranganJurnal,
		"cb_total":       totalKredit,
		"cb_nojurnal":    newNoJurnal,
		"cb_postyn":      "Y",
		"cb_aktifyn":     "Y",
		"cb_pembuat":     userStr,
		"cb_updateid":    userStr,
		"cb_updatetime":  time.Now(),
	}
	if err := tx.Table("public.gl_t_cashbank").Create(&cbHeader).Error; err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal simpan kas: " + err.Error()})
		return
	}

	// 4. Simpan Rincian Biaya Kas (gl_t_cashbankdetil)
	for _, d := range req.DebetList {
		cbDetail := map[string]interface{}{
			"cbd_cbid":        newCBID,
			"cbd_itemid":      d.ItemID,
			"cbd_ket":         d.ItemName,
			"cbd_quantity":    1,
			"cbd_hargasatuan": d.Nominal,
			"cbd_agenid":      "1",
			"cbd_susutyn":     "N",
		}
		if err := tx.Table("public.gl_t_cashbankdetil").Create(&cbDetail).Error; err != nil {
			tx.Rollback()
			c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal simpan rincian biaya: " + err.Error()})
			return
		}
	}

	// 5. Simpan Relasi Surat Jalan ke Kas (opr_t_esuratjalancashbank)
	cleanSJHID := strings.TrimSpace(req.SJHID)
	var existingCount int64
	tx.Table("public.opr_t_esuratjalancashbank").
		Where("TRIM(sjc_sjhid) = ?", cleanSJHID).
		Count(&existingCount)

	primaryFlag := "Y"
	if existingCount > 0 {
		primaryFlag = "N"
	}

	tx.Exec(`
		SELECT setval(
			pg_get_serial_sequence('public.opr_t_esuratjalancashbank', 'id'),
			COALESCE((SELECT MAX(id) FROM public.opr_t_esuratjalancashbank), 0) + 1,
			false
		)
	`)

	sjcRow := map[string]interface{}{
		"sjc_sjhid":   cleanSJHID,
		"sjc_cbid":    newCBID,
		"sjc_jenis":   "1",
		"sjc_primary": primaryFlag,
	}
	if err := tx.Table("public.opr_t_esuratjalancashbank").Create(&sjcRow).Error; err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal simpan relasi ST-Kas: " + err.Error()})
		return
	}

	// 6. Simpan Header Jurnal Memorial (gl_t_jurnalh)
	jhRow := map[string]interface{}{
		"tjurh_no":         newNoJurnal,
		"tjurh_tanggal":    tglTrans,
		"tjurh_type":       "K",
		"tjurh_keterangan": keteranganJurnal,
		"tjurh_postyn":     "Y",
		"tjurh_deleteyn":   "N",
		"tjurh_updateid":   userStr,
		"tjurh_updatetime": time.Now(),
	}
	if err := tx.Table("public.gl_t_jurnalh").Create(&jhRow).Error; err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal simpan header jurnal: " + err.Error()})
		return
	}

	// 7. Simpan Detail Jurnal (gl_t_jurnald)
	jdDebet := map[string]interface{}{
		"tjurd_tjurhno":    newNoJurnal,
		"tjurd_acccode":    "A104010200",
		"tjurd_agenid":     "1",
		"tjurd_keterangan": keteranganJurnal,
		"tjurd_debet":      totalKredit,
		"tjurd_kredit":     0,
	}
	if err := tx.Table("public.gl_t_jurnald").Create(&jdDebet).Error; err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal simpan jurnal debet: " + err.Error()})
		return
	}

	for _, k := range req.KreditList {
		if k.Nominal > 0 {
			jdKredit := map[string]interface{}{
				"tjurd_tjurhno":    newNoJurnal,
				"tjurd_acccode":    k.AccCode,
				"tjurd_agenid":     "1",
				"tjurd_keterangan": keteranganJurnal,
				"tjurd_debet":      0,
				"tjurd_kredit":     k.Nominal,
			}
			if err := tx.Table("public.gl_t_jurnald").Create(&jdKredit).Error; err != nil {
				tx.Rollback()
				c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal simpan jurnal kredit: " + err.Error()})
				return
			}
		}
	}

	// 8. Auto-insert / update template anggaran di opr_t_esuratjalanrealisasi
	for _, d := range req.DebetList {
		var existCnt int64
		tx.Table("public.opr_t_esuratjalanrealisasi").
			Where("TRIM(sjr_sjhid) = TRIM(?) AND TRIM(sjr_bplkid) = TRIM(?)", req.SJHID, d.ItemID).
			Count(&existCnt)

		if existCnt > 0 {
			if err := tx.Exec(`
				UPDATE public.opr_t_esuratjalanrealisasi
				SET sjr_nominalum = COALESCE(sjr_nominalum, 0) + ?
				WHERE TRIM(sjr_sjhid) = TRIM(?) AND TRIM(sjr_bplkid) = TRIM(?)
			`, d.Nominal, req.SJHID, d.ItemID).Error; err != nil {
				tx.Rollback()
				c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal update template realisasi: " + err.Error()})
				return
			}
		} else {
			if err := tx.Table("public.opr_t_esuratjalanrealisasi").Create(map[string]interface{}{
				"sjr_sjhid":     strings.TrimSpace(req.SJHID),
				"sjr_bplkid":    d.ItemID,
				"sjr_bplkidum":  d.ItemID,
				"sjr_nominalum": d.Nominal,
				"sjr_nominal":   d.Nominal,
			}).Error; err != nil {
				tx.Rollback()
				c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal buat template realisasi: " + err.Error()})
				return
			}
		}
	}

	if err := tx.Commit().Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal commit transaksi BPLK: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":    "success",
		"message":   fmt.Sprintf("Pencairan Uang Muka BPLK berhasil diproses! No Kas: %s, No Jurnal: %s", newCBID, newNoJurnal),
		"cb_id":     newCBID,
		"no_jurnal": newNoJurnal,
		"total":     totalKredit,
	})
}

//===========Kueri Menampilkan Daftar Nomor Surat Tugas Terbaru yang Siap Dipakai
//Kueri ini mengambil data Surat Tugas lengkap dengan nomor kendaraan, nama driver, trayek rute, serta status apakah sudah pernah dicairkan uang mukanya atau belum:

// SELECT
//     sj.sjh_id AS nomor_surat_tugas,
//     TO_CHAR(sj.sjh_tanggal, 'DD/MM/YYYY') AS tanggal_st,
//     sj.sjh_kendid AS no_kendaraan,
//     COALESCE(ass.ass_nama, 'Luar Kota') AS jenis_tugas,
//     COALESCE(s1.kry_nama, '-') AS sopir_1,
//     COALESCE(s2.kry_nama, '-') AS sopir_2,
//     COALESCE(th.trh_name, sj.sjh_trayekid) AS trayek_rute,
//     sj.sjh_keterangan,
//     -- Hitung berapa kali sudah dibuatkan kas keluar / uang muka
//     COUNT(sjc.sjc_cbid) AS jumlah_kas_keluar
// FROM public.opr_t_esuratjalan sj
// LEFT JOIN public.opr_m_assignment ass ON ass.ass_id = COALESCE(sj.sjh_assid, 'AS009')
// LEFT JOIN public.hrd_m_karyawan s1 ON s1.kry_nip = sj.sjh_sopir1_nip
// LEFT JOIN public.hrd_m_karyawan s2 ON s2.kry_nip = sj.sjh_sopir2_nip
// LEFT JOIN public.opr_m_trayekh th ON th.trh_id = sj.sjh_trayekid
// LEFT JOIN public.opr_t_esuratjalancashbank sjc ON sjc.sjc_sjhid = sj.sjh_id
// GROUP BY
//     sj.sjh_id, sj.sjh_tanggal, sj.sjh_kendid, ass.ass_nama,
//     s1.kry_nama, s2.kry_nama, th.trh_name, sj.sjh_trayekid, sj.sjh_keterangan
// ORDER BY sj.sjh_tanggal DESC, sj.sjh_id DESC
// LIMIT 20;

// end

// 2. Kueri Khusus: Surat Tugas yang Belum Pernah Dicairkan Uang Mukanya
// Untuk mencari nomor surat tugas yang belum memiliki pencatatan kas keluar sama sekali:
// SELECT
//     sj.sjh_id AS nomor_surat_tugas,
//     TO_CHAR(sj.sjh_tanggal, 'DD/MM/YYYY') AS tanggal_st,
//     sj.sjh_kendid AS no_kendaraan,
//     COALESCE(s1.kry_nama, '-') AS driver,
//     COALESCE(th.trh_name, sj.sjh_trayekid) AS rute
// FROM public.opr_t_esuratjalan sj
// LEFT JOIN public.hrd_m_karyawan s1 ON s1.kry_nip = sj.sjh_sopir1_nip
// LEFT JOIN public.opr_m_trayekh th ON th.trh_id = sj.sjh_trayekid
// WHERE NOT EXISTS (
//     SELECT 1
//     FROM public.opr_t_esuratjalancashbank sjc
//     WHERE sjc.sjc_sjhid = sj.sjh_id
// )
// ORDER BY sj.sjh_tanggal DESC
// LIMIT 10;

// 3. Kueri Pencarian Berdasarkan Nomor / Kendaraan Tertentu
// SELECT
//     sj.sjh_id AS nomor_surat_tugas,
//     sj.sjh_kendid AS no_kendaraan,
//     sj.sjh_tanggal,
//     s1.kry_nama AS driver,
//     sj.sjh_trayekid
// FROM public.opr_t_esuratjalan sj
// LEFT JOIN public.hrd_m_karyawan s1 ON s1.kry_nip = sj.sjh_sopir1_nip
// WHERE UPPER(sj.sjh_id) LIKE '%2026%'
//    OR UPPER(sj.sjh_kendid) LIKE '%B9340%'
// ORDER BY sj.sjh_id DESC
// LIMIT 5;

// =========================================================================
// 8. POST /api/gl/cashbank/bplk/simpan-komisi
// =========================================================================
func SimpanKomisiBPLKHandler(c *gin.Context) {
	database := getCashBankDB(c)

	var req struct {
		SJID       string `json:"sjId" binding:"required"`
		KomisiData []struct {
			No         string  `json:"no"`
			NoBTT      string  `json:"noBTT"`
			Layanan    string  `json:"layanan"`
			BeratBTT   float64 `json:"beratBTT"`
			Tarif      float64 `json:"tarif"`
			BiayaKirim float64 `json:"biayaKirim"`
			AsalKota   string  `json:"asalKota"`
			TujuanKota string  `json:"tujuanKota"`
			Komisi     float64 `json:"komisi"`
		} `json:"komisiData" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Payload tidak valid: " + err.Error()})
		return
	}

	tx := database.Begin()
	for _, item := range req.KomisiData {
		row := map[string]interface{}{
			"sj_id":       strings.TrimSpace(req.SJID),
			"no":          strings.TrimSpace(item.No),
			"no_btt":      strings.TrimSpace(item.NoBTT),
			"layanan":     strings.TrimSpace(item.Layanan),
			"beratkg":     item.BeratBTT,
			"tarif":       item.Tarif,
			"biaya_kirim": item.BiayaKirim,
			"asalkota":    strings.TrimSpace(item.AsalKota),
			"tujuankota":  strings.TrimSpace(item.TujuanKota),
			"komisi":      item.Komisi,
		}
		if err := tx.Table("public.opr_t_ekomisitemp").Create(&row).Error; err != nil {
			tx.Rollback()
			c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal menyimpan komisi: " + err.Error()})
			return
		}
	}

	if err := tx.Commit().Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "Gagal commit simpan komisi: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": "Data komisi tambahan berhasil disimpan ke database!",
	})
}

// =========================================================================
// 10. POST /api/gl/cashbank/bplk/unposting-komisi
// =========================================================================
func UnpostingKomisiBPLKHandler(c *gin.Context) {
	database := getCashBankDB(c)

	var req struct {
		SJID string `json:"sjId" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
		return
	}

	cleanSJ := strings.TrimSpace(req.SJID)
	database.Exec(`
		UPDATE public.gl_t_jurnalh
		SET tjurh_postyn = 'N', tjurh_deleteyn = 'Y'
		WHERE (tjurh_keterangan LIKE ? OR tjurh_keterangan LIKE ?)
		  AND COALESCE(tjurh_deleteyn, 'N') = 'N'
	`, "%PENUNJANG BPLK "+cleanSJ+"%", "%KOMISI SUPIR BPLK "+cleanSJ+"%")

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": "Unposting komisi BPLK berhasil!",
	})
}

// =========================================================================
// 12. POST /api/gl/cashbank/bplk/unposting-realisasi
// =========================================================================
func UnpostingRealisasiBPLKHandler(c *gin.Context) {
	database := getCashBankDB(c)

	var req struct {
		SJID string `json:"sjId" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": err.Error()})
		return
	}

	cleanSJ := strings.TrimSpace(req.SJID)
	tx := database.Begin()
	tx.Exec(`
		UPDATE public.gl_t_jurnalh
		SET tjurh_postyn = 'N', tjurh_deleteyn = 'Y'
		WHERE (tjurh_keterangan LIKE ? OR tjurh_keterangan LIKE ?)
		  AND COALESCE(tjurh_deleteyn, 'N') = 'N'
	`, "%BPLK REALISASI "+cleanSJ+"%", "%REALISASI BPLK "+cleanSJ+"%")

	tx.Exec(`UPDATE public.opr_t_esuratjalan SET sjh_posting = 'N' WHERE UPPER(TRIM(sjh_id)) = UPPER(?)`, cleanSJ)
	tx.Commit()

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": "Unposting realisasi BPLK berhasil!",
	})
}

func ensureKomisiTempTable(database *gorm.DB) {
	database.Exec(`
		CREATE TABLE IF NOT EXISTS public.opr_t_ekomisitemp (
			id SERIAL PRIMARY KEY,
			sj_id VARCHAR(50),
			no VARCHAR(100),
			no_btt VARCHAR(100),
			layanan VARCHAR(50),
			biaya_kirim NUMERIC(18,2) DEFAULT 0,
			tarif NUMERIC(18,4) DEFAULT 0,
			asalkota VARCHAR(100),
			tujuankota VARCHAR(100),
			beratkg NUMERIC(18,2) DEFAULT 0,
			komisi NUMERIC(18,2) DEFAULT 0
		)
	`)
}

// =========================================================================
// GET /api/gl/cashbank/bplk/komisi-suggestions?st=...&kend_id=...&q=...
// Mengambil suggestion No SP/Loper, No BTT (beserta berat/harga/kota/tarif), dan Daftar Kota
// =========================================================================
func GetKomisiSuggestionsHandler(c *gin.Context) {
	database := getCashBankDB(c)
	stNumber := strings.TrimSpace(c.Query("st"))
	kendID := strings.TrimSpace(c.Query("kend_id"))
	q := strings.ToUpper(strings.TrimSpace(c.Query("q")))

	// 1. Suggestion No Loper / SP / SPPAD (dari SP Terima berdasarkan ST / Kendaraan)
	type DocSuggestion struct {
		Nomor string `gorm:"column:nomor" json:"nomor"`
		Tipe  string `gorm:"column:tipe" json:"tipe"`
		Rute  string `gorm:"column:rute" json:"rute"`
	}
	docList := make([]DocSuggestion, 0)
	database.Raw(`
		SELECT DISTINCT
			TRIM(sp.spt_eid::varchar) AS nomor,
			'SP TERIMA' AS tipe,
			TRIM(COALESCE(ag1.agen_kota, '') || ' -> ' || COALESCE(ag2.agen_kota, '')) AS rute
		FROM public.opr_t_esp_terima sp
		LEFT JOIN public.glb_m_agen ag1 ON LTRIM(TRIM(ag1.agen_id::varchar), '0') = LTRIM(TRIM(sp.spt_asalagenid::varchar), '0')
		LEFT JOIN public.glb_m_agen ag2 ON LTRIM(TRIM(ag2.agen_id::varchar), '0') = LTRIM(TRIM(sp.spt_tujuanagenid::varchar), '0')
		WHERE (
			UPPER(TRIM(COALESCE(sp.spt_surattugas::varchar, ''))) = UPPER(TRIM(?))
			OR UPPER(REPLACE(TRIM(COALESCE(sp.spt_nomobil::varchar, '')), ' ', '')) = UPPER(REPLACE(TRIM(?), ' ', ''))
		)
		ORDER BY nomor DESC
		LIMIT 50
	`, stNumber, kendID).Scan(&docList)

	// 2. Suggestion No BTT (jika user mengetik q, cari di mkt_t_econote; jika kosong, ambil BTT dari SP terkait)
	type BTTSuggestion struct {
		NoBTT      string  `gorm:"column:no_btt" json:"no_btt"`
		NoDoc      string  `gorm:"column:no_doc" json:"no_doc"`
		Layanan    string  `gorm:"column:layanan" json:"layanan"`
		Berat      float64 `gorm:"column:berat" json:"berat"`
		BiayaKirim float64 `gorm:"column:biaya_kirim" json:"biaya_kirim"`
		AsalKota   string  `gorm:"column:asal_kota" json:"asal_kota"`
		TujuanKota string  `gorm:"column:tujuan_kota" json:"tujuan_kota"`
		Tarif      float64 `gorm:"column:tarif" json:"tarif"`
	}
	bttList := make([]BTTSuggestion, 0)

	if len(q) >= 3 {
		database.Raw(`
			SELECT 
				TRIM(c.bttt_id::varchar) AS no_btt,
				COALESCE(TRIM(spd.sptd_esptid::varchar), '') AS no_doc,
				CASE WHEN UPPER(TRIM(COALESCE(c.bttt_paketyn, 'Y'))) = 'N' THEN 'Carter' ELSE 'Regular' END AS layanan,
				COALESCE(c.bttt_berat, 0) AS berat,
				COALESCE(c.bttt_harga, 0) AS biaya_kirim,
				UPPER(TRIM(COALESCE(ag.agen_kota, c.bttt_asalkota, ''))) AS asal_kota,
				UPPER(TRIM(COALESCE(c.bttt_tujuankota, ''))) AS tujuan_kota,
				COALESCE((
					SELECT tr.tr_nominal 
					FROM public.opr_m_tariftransit tr
					WHERE UPPER(TRIM(tr.tr_kotaasal)) = UPPER(TRIM(COALESCE(ag.agen_kota, c.bttt_asalkota, '')))
					  AND UPPER(TRIM(tr.tr_kotatujuan)) = UPPER(TRIM(COALESCE(c.bttt_tujuankota, '')))
					LIMIT 1
				), 0) AS tarif
			FROM public.mkt_t_econote c
			LEFT JOIN public.glb_m_agen ag ON LTRIM(TRIM(ag.agen_id::varchar), '0') = LTRIM(TRIM(c.bttt_asalagenid::varchar), '0')
			LEFT JOIN public.opr_t_esp_terimadetil spd ON TRIM(spd.sptd_bttid::varchar) = TRIM(c.bttt_id::varchar)
			WHERE UPPER(TRIM(c.bttt_id::varchar)) LIKE ?
			ORDER BY c.bttt_id DESC
			LIMIT 20
		`, "%"+q+"%").Scan(&bttList)
	} else {
		database.Raw(`
			SELECT 
				TRIM(c.bttt_id::varchar) AS no_btt,
				TRIM(sp.spt_eid::varchar) AS no_doc,
				CASE WHEN UPPER(TRIM(COALESCE(c.bttt_paketyn, 'Y'))) = 'N' THEN 'Carter' ELSE 'Regular' END AS layanan,
				COALESCE(c.bttt_berat, 0) AS berat,
				COALESCE(c.bttt_harga, 0) AS biaya_kirim,
				UPPER(TRIM(COALESCE(ag1.agen_kota, c.bttt_asalkota, ''))) AS asal_kota,
				UPPER(TRIM(COALESCE(ag2.agen_kota, c.bttt_tujuankota, ''))) AS tujuan_kota,
				COALESCE((
					SELECT tr.tr_nominal 
					FROM public.opr_m_tariftransit tr
					WHERE UPPER(TRIM(tr.tr_kotaasal)) = UPPER(TRIM(COALESCE(ag1.agen_kota, c.bttt_asalkota, '')))
					  AND UPPER(TRIM(tr.tr_kotatujuan)) = UPPER(TRIM(COALESCE(ag2.agen_kota, c.bttt_tujuankota, '')))
					LIMIT 1
				), 0) AS tarif
			FROM public.opr_t_esp_terima sp
			JOIN public.opr_t_esp_terimadetil spd ON TRIM(spd.sptd_esptid::varchar) = TRIM(sp.spt_eid::varchar)
			JOIN public.mkt_t_econote c ON TRIM(c.bttt_id::varchar) = TRIM(spd.sptd_bttid::varchar)
			LEFT JOIN public.glb_m_agen ag1 ON LTRIM(TRIM(ag1.agen_id::varchar), '0') = LTRIM(TRIM(sp.spt_asalagenid::varchar), '0')
			LEFT JOIN public.glb_m_agen ag2 ON LTRIM(TRIM(ag2.agen_id::varchar), '0') = LTRIM(TRIM(sp.spt_tujuanagenid::varchar), '0')
			WHERE (
				UPPER(TRIM(COALESCE(sp.spt_surattugas::varchar, ''))) = UPPER(TRIM(?))
				OR UPPER(REPLACE(TRIM(COALESCE(sp.spt_nomobil::varchar, '')), ' ', '')) = UPPER(REPLACE(TRIM(?), ' ', ''))
			)
			LIMIT 50
		`, stNumber, kendID).Scan(&bttList)
	}

	// 3. Suggestion Daftar Kota (dari Master Agen & Kode Pos)
	var kotaList []string
	database.Raw(`
		SELECT DISTINCT kota FROM (
			SELECT UPPER(TRIM(agen_kota)) AS kota FROM public.glb_m_agen WHERE TRIM(COALESCE(agen_kota, '')) <> ''
			UNION
			SELECT UPPER(TRIM(kotakabupaten)) AS kota FROM public.glb_m_ekodepos WHERE TRIM(COALESCE(kotakabupaten, '')) <> ''
		) k
		WHERE kota <> ''
		ORDER BY kota ASC
	`).Scan(&kotaList)

	c.JSON(http.StatusOK, gin.H{
		"status":    "success",
		"doc_list":  docList,
		"btt_list":  bttList,
		"kota_list": kotaList,
	})
}

func generateNoJurnalBPLK(tx *gorm.DB, tgl time.Time, tipe string) string {
	prefix := fmt.Sprintf("%s001%s", tgl.Format("0601"), strings.ToUpper(tipe))
	tx.Exec("SELECT pg_advisory_xact_lock(hashtext(?))", "jurnal_"+prefix)

	var lastNo string
	tx.Table("public.gl_t_jurnalh").
		Select("tjurh_no").
		Where("tjurh_no LIKE ?", prefix+"%").
		Order("tjurh_no DESC").
		Limit(1).
		Scan(&lastNo)

	nextUrut := 1
	if lastNo != "" && len(lastNo) >= len(prefix)+5 {
		if num, err := strconv.Atoi(lastNo[len(prefix):]); err == nil {
			nextUrut = num + 1
		}
	}
	return fmt.Sprintf("%s%05d", prefix, nextUrut)
}
