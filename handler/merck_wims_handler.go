package handler

import (
	"bytes"
	"dakotagroup/business-insight-be/db"
	"encoding/csv"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

// Struct sesuai 7 kolom recuring_data.csv
type MerckWimsRow struct {
	DeliveryNo            string `gorm:"column:delivery_no"`
	BillOfLoading         string `gorm:"column:bill_of_loading"`
	EstimatedDeliveryDate string `gorm:"column:est_delivery_date"`
	ActualDeliveryDate    string `gorm:"column:act_delivery_date"`
	Status                string `gorm:"column:status"`
	Receiver              string `gorm:"column:receiver"`
	ReceivedDate          string `gorm:"column:received_date"`
}

// Proses utama: Query DB PostgreSQL (30 hari terakhir, customer %MERCK%) -> Generate CSV (UTF-8 BOM) -> Upload SFTP Merck
func RunMerckWimsSync() (string, error) {
	// Gunakan koneksi database utama PT C (sesuai pola di lspb_handler.go)
	database, ok := db.ResolveDB("C")
	if !ok || database == nil {
		database = db.DB
	}

	// Query diselaraskan 100% dengan GetLSPBReportList di lspb_handler.go
	query := `
		WITH base_lspb AS (
			SELECT 
				TRIM(t.dn_od_sj) AS dn_od_sj,
				COALESCE(
					e.bttt_tanggal::date,
					CASE 
						WHEN COALESCE(t.tanggal_handover::text, v."Tanggal_HandOver"::text) LIKE '%/%/%' 
							THEN TO_DATE(SPLIT_PART(COALESCE(t.tanggal_handover::text, v."Tanggal_HandOver"::text), ' ', 1), 'MM/DD/YYYY')
						WHEN NULLIF(SPLIT_PART(COALESCE(t.tanggal_handover::text, v."Tanggal_HandOver"::text, ''), ' ', 1), '') IS NOT NULL 
							THEN SPLIT_PART(COALESCE(t.tanggal_handover::text, v."Tanggal_HandOver"::text), ' ', 1)::date
						ELSE NULL
					END
				) AS dt_handover,
				COALESCE(NULLIF(TRIM(t.nomorbtt), ''), TRIM(v."nomorbtt"), '') AS nomorbtt,
				UPPER(COALESCE(NULLIF(TRIM(s.serv_name), ''), NULLIF(TRIM(v."Serv_Name"), ''), 'DARAT')) AS serv_name,
				COALESCE(NULLIF(lt.darat, 0), v."Darat", 0)::int AS darat,
				COALESCE(NULLIF(lt.laut, 0), v."Laut", 0)::int AS laut,
				COALESCE(NULLIF(lt.udara, 0), v."Udara", 0)::int AS udara,
				CASE 
					WHEN NULLIF(TRIM(COALESCE(t.tanggal_diterima::text, v."Tanggal_Diterima"::text, '')), '') IS NOT NULL THEN
						CASE 
							WHEN COALESCE(t.tanggal_diterima::text, v."Tanggal_Diterima"::text) LIKE '%/%/%' 
								THEN TO_DATE(SPLIT_PART(COALESCE(t.tanggal_diterima::text, v."Tanggal_Diterima"::text), ' ', 1), 'MM/DD/YYYY')
							ELSE SPLIT_PART(COALESCE(t.tanggal_diterima::text, v."Tanggal_Diterima"::text), ' ', 1)::date
						END
					ELSE NULL
				END AS dt_diterima,
				COALESCE(NULLIF(TRIM(t.nama_penerima), ''), NULLIF(TRIM(v."Nama_Penerima"), ''), '') AS nama_penerima,
				CASE 
					WHEN UPPER(COALESCE(NULLIF(TRIM(t.keterangan), ''), v."Keterangan", '')) LIKE '%GAGAL%' THEN 1
					ELSE 0
				END AS is_gagal
			FROM public.opr_t_transportlspb t
			LEFT JOIN public.mkt_t_econote e 
				ON e.bttt_id = t.nomorbtt
			LEFT JOIN vw_transport_lspb v
				ON v."DN_OD_SJ" = t.dn_od_sj
			LEFT JOIN public.mkt_m_service s
				ON s.serv_id::text = COALESCE(e.bttt_servid::text, v."bttt_servid"::text, '')
			LEFT JOIN public.mkt_m_customer m 
				ON m.cust_id = COALESCE(NULLIF(TRIM(e.bttt_asalcustid), ''), TRIM(t.customerid))
			LEFT JOIN LATERAL (
				SELECT l.darat, l.laut, l.udara
				FROM public.opr_t_transportplanningleadtime l
				WHERE l.customer_id = COALESCE(NULLIF(TRIM(e.bttt_asalcustid), ''), TRIM(t.customerid), '')
				  AND (
					  UPPER(l.kota_tujuan) = UPPER(COALESCE(NULLIF(TRIM(e.bttt_tujuankota), ''), NULLIF(TRIM(v."BTTT_TujuanKota"), ''), ''))
					  OR UPPER(l.kabupaten) = UPPER(COALESCE(NULLIF(TRIM(e.bttt_tujuankota), ''), NULLIF(TRIM(v."BTTT_TujuanKota"), ''), ''))
					  OR REGEXP_REPLACE(UPPER(l.kota_tujuan), '^(KAB\.|KABUPATEN|KOTA)\s+', '') = REGEXP_REPLACE(UPPER(COALESCE(NULLIF(TRIM(e.bttt_tujuankota), ''), NULLIF(TRIM(v."BTTT_TujuanKota"), ''), '')), '^(KAB\.|KABUPATEN|KOTA)\s+', '')
				  )
				ORDER BY 
					CASE WHEN UPPER(l.kota_asal) = UPPER(COALESCE(NULLIF(TRIM(e.bttt_asalkota), ''), 'BEKASI')) THEN 0 ELSE 1 END ASC
				LIMIT 1
			) lt ON TRUE
			WHERE t.dn_od_sj IS NOT NULL AND t.dn_od_sj <> ''
			  AND (m.cust_name ILIKE '%MERCK%' OR e.bttt_asalname ILIKE '%MERCK%' OR v."Cust_Name" ILIKE '%MERCK%')
			  AND COALESCE(
					e.bttt_tanggal::date,
					CASE 
						WHEN COALESCE(t.tanggal_handover::text, v."Tanggal_HandOver"::text) LIKE '%/%/%' 
							THEN TO_DATE(SPLIT_PART(COALESCE(t.tanggal_handover::text, v."Tanggal_HandOver"::text), ' ', 1), 'MM/DD/YYYY')
						WHEN NULLIF(SPLIT_PART(COALESCE(t.tanggal_handover::text, v."Tanggal_HandOver"::text, ''), ' ', 1), '') IS NOT NULL 
							THEN SPLIT_PART(COALESCE(t.tanggal_handover::text, v."Tanggal_HandOver"::text), ' ', 1)::date
						ELSE NULL
					END
				  ) BETWEEN (CURRENT_DATE - INTERVAL '30 days')::date AND CURRENT_DATE
		),
		calc_lspb AS (
			SELECT
				b.*,
				CASE 
					WHEN b.serv_name = 'LAUT' AND b.laut > 0 THEN b.laut
					WHEN b.serv_name = 'UDARA' AND b.udara > 0 THEN b.udara
					WHEN b.darat > 0 THEN b.darat
					ELSE GREATEST(b.darat, b.laut, b.udara, 1)
				END AS leadtime_aktif
			FROM base_lspb b
		),
		estimasi_lspb AS (
			SELECT
				c.*,
				CASE 
					WHEN c.dt_handover IS NULL THEN NULL
					ELSE COALESCE((
						SELECT gs::date
						FROM generate_series(
							c.dt_handover + 1,
							c.dt_handover + (c.leadtime_aktif * 3) + 15,
							'1 day'::interval
						) gs
						WHERE EXTRACT(ISODOW FROM gs) NOT IN (6, 7)
						  AND NOT EXISTS (
							  SELECT 1 FROM public.opr_m_harilibur hl WHERE hl.tanggal = gs::date
						  )
						ORDER BY gs ASC
						OFFSET (c.leadtime_aktif - 1)
						LIMIT 1
					), c.dt_handover + c.leadtime_aktif)
				END AS dt_estimasi_tiba
			FROM calc_lspb c
		)
		SELECT
			dn_od_sj AS delivery_no,
			nomorbtt AS bill_of_loading,
			COALESCE(TO_CHAR(dt_estimasi_tiba, 'YYYYMMDD'), '') AS est_delivery_date,
			COALESCE(TO_CHAR(dt_diterima, 'YYYYMMDD'), '') AS act_delivery_date,
			CASE 
				WHEN is_gagal = 1 THEN 'Failed'
				WHEN dt_diterima IS NOT NULL THEN 'Success'
				ELSE 'In Transit'
			END AS status,
			nama_penerima AS receiver,
			COALESCE(TO_CHAR(dt_diterima, 'YYYYMMDD'), '') AS received_date
		FROM estimasi_lspb
		ORDER BY dt_handover DESC NULLS LAST, dn_od_sj ASC
	`

	var rows []MerckWimsRow
	if err := database.Raw(query).Scan(&rows).Error; err != nil {
		return "", fmt.Errorf("gagal query data Merck: %w", err)
	}

	// 2. SUSUN CSV DI MEMORY (UTF-8 WITH BOM)
	var buf bytes.Buffer
	buf.Write([]byte{0xEF, 0xBB, 0xBF})

	writer := csv.NewWriter(&buf)
	header := []string{
		"Delivery No",
		"Bill of Loading",
		"Estimated delivery date",
		"Actual delivery date",
		"Status",
		"Receiver",
		"Received Date",
	}
	if err := writer.Write(header); err != nil {
		return "", fmt.Errorf("gagal tulis header CSV: %w", err)
	}

	for _, r := range rows {
		record := []string{
			r.DeliveryNo,
			r.BillOfLoading,
			r.EstimatedDeliveryDate,
			r.ActualDeliveryDate,
			r.Status,
			r.Receiver,
			r.ReceivedDate,
		}
		if err := writer.Write(record); err != nil {
			return "", fmt.Errorf("gagal tulis baris CSV: %w", err)
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return "", fmt.Errorf("error flush CSV: %w", err)
	}

	csvBytes := buf.Bytes()

	// 3. KONEKSI KE SFTP MERCK
	host := os.Getenv("MERCK_SFTP_HOST")
	port := os.Getenv("MERCK_SFTP_PORT")
	user := os.Getenv("MERCK_SFTP_USER")
	pass := os.Getenv("MERCK_SFTP_PASS")
	remoteDir := os.Getenv("MERCK_SFTP_REMOTE_DIR")

	sshConfig := &ssh.ClientConfig{
		User: user,
		Auth: []ssh.AuthMethod{
			ssh.Password(pass),
		},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         30 * time.Second,
	}

	addr := fmt.Sprintf("%s:%s", host, port)
	conn, err := ssh.Dial("tcp", addr, sshConfig)
	if err != nil {
		return "", fmt.Errorf("gagal koneksi SSH ke %s: %w", addr, err)
	}
	defer conn.Close()

	client, err := sftp.NewClient(conn)
	if err != nil {
		return "", fmt.Errorf("gagal inisialisasi SFTP client: %w", err)
	}
	defer client.Close()

	// 4. UPLOAD & OVERWRITE recuring_data.csv
	remoteFilePath := fmt.Sprintf("%s/recuring_data.csv", remoteDir)
	remoteFile, err := client.Create(remoteFilePath)
	if err != nil {
		return "", fmt.Errorf("gagal buat file remote %s: %w", remoteFilePath, err)
	}
	defer remoteFile.Close()

	if _, err := remoteFile.Write(csvBytes); err != nil {
		return "", fmt.Errorf("gagal menulis data ke SFTP: %w", err)
	}

	msg := fmt.Sprintf("Sukses kirim %d baris (%d bytes) ke %s", len(rows), len(csvBytes), remoteFilePath)
	log.Println("[MERCK-WIMS]", msg)
	return msg, nil
}

// Handler HTTP untuk trigger manual dari tombol React (POST /api/integration/merck-wims/sync)
func TriggerMerckWimsSync(c *gin.Context) {
	msg, err := RunMerckWimsSync()
	if err != nil {
		log.Println("[MERCK-WIMS ERROR]", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"status":  "error",
			"message": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "ok",
		"message": msg,
	})
}
