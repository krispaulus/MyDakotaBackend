package handler

import (
	"bytes"
	"crypto/tls"
	"dakotagroup/business-insight-be/db"
	"encoding/base64"
	"encoding/csv"
	"fmt"
	"log"
	"net/http"
	"net/smtp"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

// Struct sesuai 7 kolom CSV WIMS Merck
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
	database, ok := db.ResolveDB("C")
	if !ok || database == nil {
		database = db.DB
	}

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
				ELSE 'In Progress'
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

	// 3. SIAPKAN NAMA FILE & COBA UPLOAD SFTP
	tanggalFile := time.Now().Format("02012006")
	uatFileName := fmt.Sprintf("UAT_File transfer to WIMS_%s.csv", tanggalFile)
	remoteUatPath, sftpErr := uploadToMerckSFTP(uatFileName, csvBytes)

	// 4. TETAP KIRIM EMAIL MESKIPUN SFTP GAGAL
	if errMail := sendMerckWimsEmail(len(rows), remoteUatPath, uatFileName, csvBytes); errMail != nil {
		log.Printf("[MERCK-WIMS EMAIL ERROR] Email gagal: %v (SFTP err: %v)", errMail, sftpErr)
		return "", fmt.Errorf("gagal kirim email: %w (SFTP err: %v)", errMail, sftpErr)
	}

	if sftpErr != nil {
		log.Printf("[MERCK-WIMS WARNING] Email terkirim, namun SFTP gagal: %v", sftpErr)
		return fmt.Sprintf("Email laporan (%d baris) terkirim, namun upload SFTP gagal: %v", len(rows), sftpErr), nil
	}

	msg := fmt.Sprintf("Sukses kirim %d baris (%d bytes) ke %s & laporan email terkirim!", len(rows), len(csvBytes), remoteUatPath)
	log.Println("[MERCK-WIMS]", msg)
	return msg, nil
}

// Helper khusus untuk koneksi & upload SFTP Merck
func uploadToMerckSFTP(uatFileName string, csvBytes []byte) (string, error) {
	host := os.Getenv("MERCK_SFTP_HOST")
	port := os.Getenv("MERCK_SFTP_PORT")
	user := os.Getenv("MERCK_SFTP_USER")
	pass := os.Getenv("MERCK_SFTP_PASS")
	remoteDir := os.Getenv("MERCK_SFTP_REMOTE_DIR")
	remoteUatPath := fmt.Sprintf("%s/%s", remoteDir, uatFileName)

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
		return remoteUatPath, fmt.Errorf("gagal koneksi SSH ke %s: %w", addr, err)
	}
	defer conn.Close()

	client, err := sftp.NewClient(conn)
	if err != nil {
		return remoteUatPath, fmt.Errorf("gagal inisialisasi SFTP client: %w", err)
	}
	defer client.Close()

	remoteFileUat, err := client.Create(remoteUatPath)
	if err != nil {
		return remoteUatPath, fmt.Errorf("gagal buat file remote %s: %w", remoteUatPath, err)
	}
	defer remoteFileUat.Close()

	if _, err := remoteFileUat.Write(csvBytes); err != nil {
		return remoteUatPath, fmt.Errorf("gagal menulis data ke SFTP (%s): %w", remoteUatPath, err)
	}

	remoteDefaultPath := fmt.Sprintf("%s/recuring_data.csv", remoteDir)
	if remoteFileDef, err := client.Create(remoteDefaultPath); err == nil {
		_, _ = remoteFileDef.Write(csvBytes)
		_ = remoteFileDef.Close()
	}

	return remoteUatPath, nil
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

// Helper kirim laporan & lampiran CSV via SMTP (Mendukung SSL Port 465 & STARTTLS Port 587)
func sendMerckWimsEmail(rowCount int, remotePath string, fileName string, csvBytes []byte) error {
	smtpHost := os.Getenv("SMTP_HOST")
	smtpPort := os.Getenv("SMTP_PORT")
	smtpUser := os.Getenv("SMTP_USER")
	smtpPass := os.Getenv("SMTP_PASS")
	fromName := os.Getenv("SMTP_FROM_NAME")
	if fromName == "" {
		fromName = "Dakota WIMS Sync"
	}

	rawTo := os.Getenv("MERCK_EMAIL_TO")
	var recipients []string
	for _, addr := range strings.Split(rawTo, ",") {
		if trimmed := strings.TrimSpace(addr); trimmed != "" {
			recipients = append(recipients, trimmed)
		}
	}
	if len(recipients) == 0 {
		return fmt.Errorf("MERCK_EMAIL_TO kosong atau tidak terbaca di .env")
	}

	waktuKirim := time.Now().Format("02-01-2006 15:04:05 WIB")
	subject := fmt.Sprintf("[WIMS MERCK] Sync SFTP Sukses - %d Data (%s)", rowCount, time.Now().Format("02/01/2006"))
	bodyText := fmt.Sprintf(
		"Halo Tim,\r\n\r\n"+
			"Pengiriman data recurring LSPB Merck ke server SFTP telah berhasil dilakukan.\r\n\r\n"+
			"- Waktu Kirim : %s\r\n"+
			"- Jumlah Data : %d baris (30 hari terakhir)\r\n"+
			"- Tujuan SFTP : %s\r\n"+
			"- Ukuran File : %d bytes\r\n\r\n"+
			"Terlampir salinan file %s yang dikirimkan.\r\n\r\n"+
			"Terima kasih,\r\nSistem Otomatis Dakota Cargo",
		waktuKirim, rowCount, remotePath, len(csvBytes), fileName,
	)

	// Susun email MIME Multipart (Body Teks + Lampiran CSV)
	boundary := "MERCK_WIMS_BOUNDARY_2026"
	var mailBuf bytes.Buffer

	mailBuf.WriteString(fmt.Sprintf("From: %s <%s>\r\n", fromName, smtpUser))
	mailBuf.WriteString(fmt.Sprintf("To: %s\r\n", strings.Join(recipients, ", ")))
	mailBuf.WriteString(fmt.Sprintf("Subject: %s\r\n", subject))
	mailBuf.WriteString("MIME-Version: 1.0\r\n")
	mailBuf.WriteString(fmt.Sprintf("Content-Type: multipart/mixed; boundary=%s\r\n\r\n", boundary))

	// Bagian 1: Isi Email
	mailBuf.WriteString(fmt.Sprintf("--%s\r\n", boundary))
	mailBuf.WriteString("Content-Type: text/plain; charset=utf-8\r\n\r\n")
	fmt.Fprintf(&mailBuf, "%s\r\n\r\n", bodyText)

	// Bagian 2: Attachment dinamis sesuai nama file
	mailBuf.WriteString(fmt.Sprintf("--%s\r\n", boundary))
	mailBuf.WriteString(fmt.Sprintf("Content-Type: text/csv; name=\"%s\"\r\n", fileName))
	mailBuf.WriteString("Content-Transfer-Encoding: base64\r\n")
	mailBuf.WriteString(fmt.Sprintf("Content-Disposition: attachment; filename=\"%s\"\r\n\r\n", fileName))

	encodedCSV := base64.StdEncoding.EncodeToString(csvBytes)
	for i := 0; i < len(encodedCSV); i += 76 {
		end := i + 76
		if end > len(encodedCSV) {
			end = len(encodedCSV)
		}
		fmt.Fprintf(&mailBuf, "%s\r\n", encodedCSV[i:end])
	}

	mailBuf.WriteString(fmt.Sprintf("--%s--\r\n", boundary))

	auth := smtp.PlainAuth("", smtpUser, smtpPass, smtpHost)
	addr := fmt.Sprintf("%s:%s", smtpHost, smtpPort)

	// Jika menggunakan port 465 (Implicit SSL/TLS seperti mail.dakotacargo.co.id)
	if smtpPort == "465" {
		tlsConfig := &tls.Config{
			InsecureSkipVerify: true,
			ServerName:         smtpHost,
		}

		conn, err := tls.Dial("tcp", addr, tlsConfig)
		if err != nil {
			return fmt.Errorf("gagal koneksi TLS ke %s: %w", addr, err)
		}
		defer conn.Close()

		client, err := smtp.NewClient(conn, smtpHost)
		if err != nil {
			return fmt.Errorf("gagal buat SMTP client: %w", err)
		}
		defer client.Close()

		if err := client.Auth(auth); err != nil {
			return fmt.Errorf("gagal autentikasi SMTP: %w", err)
		}
		if err := client.Mail(smtpUser); err != nil {
			return fmt.Errorf("gagal set sender SMTP: %w", err)
		}
		for _, rcpt := range recipients {
			if err := client.Rcpt(rcpt); err != nil {
				return fmt.Errorf("gagal set recipient %s: %w", rcpt, err)
			}
		}

		w, err := client.Data()
		if err != nil {
			return fmt.Errorf("gagal buka stream data SMTP: %w", err)
		}
		if _, err := w.Write(mailBuf.Bytes()); err != nil {
			return fmt.Errorf("gagal tulis body email: %w", err)
		}
		if err := w.Close(); err != nil {
			return fmt.Errorf("gagal tutup stream data SMTP: %w", err)
		}

		return client.Quit()
	}

	// Fallback jika suatu saat diganti ke port 587 (STARTTLS)
	return smtp.SendMail(addr, auth, smtpUser, recipients, mailBuf.Bytes())
}
