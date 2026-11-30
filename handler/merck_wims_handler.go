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
	DeliveryNo            string `db:"delivery_no"`
	BillOfLoading         string `db:"bill_of_loading"`
	EstimatedDeliveryDate string `db:"est_delivery_date"`
	ActualDeliveryDate    string `db:"act_delivery_date"`
	Status                string `db:"status"`
	Receiver              string `db:"receiver"`
	ReceivedDate          string `db:"received_date"`
}

// Proses utama: Query DB -> Generate CSV (UTF-8 BOM) -> Upload SFTP Merck
func RunMerckWimsSync() (string, error) {
	// 1. QUERY DATABASE (30 hari terakhir, customer LIKE '%MERCK%')
	// SESUAIKAN nama tabel & kolom di bawah ini dengan query asli di function/lspb_wims_csv.asp
	query := `
		SELECT 
			delivery_no,
			bill_of_loading,
			DATE_FORMAT(est_delivery_date, '%Y%m%d') AS est_delivery_date,
			IFNULL(DATE_FORMAT(act_delivery_date, '%Y%m%d'), '') AS act_delivery_date,
			status,
			IFNULL(receiver, '') AS receiver,
			IFNULL(DATE_FORMAT(received_date, '%Y%m%d'), '') AS received_date
		FROM transaksi_pengiriman
		WHERE customer_name LIKE '%MERCK%'
		  AND tanggal_handover >= DATE_SUB(NOW(), INTERVAL 30 DAY)
	`

	var rows []MerckWimsRow
	// Gunakan koneksi DB dari package db Anda (misal db.DB.Select / db.Gorm.Raw)
	if err := db.DB.Select(&rows, query); err != nil {
		return "", fmt.Errorf("gagal query data Merck: %w", err)
	}

	// 2. SUSUN CSV DI MEMORY (UTF-8 WITH BOM)
	var buf bytes.Buffer
	// Tulis UTF-8 BOM (wajib agar sama persis dengan output ASP lama)
	buf.Write([]byte{0xEF, 0xBB, 0xBF})

	writer := csv.NewWriter(&buf)
	// Header 7 kolom persis seperti recuring_data.csv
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
		// Untuk produksi yang lebih ketat, bisa ganti dengan ssh.FixedHostKey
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
	remoteFile, err := client.Create(remoteFilePath) // client.Create otomatis overwrite file lama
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

// Handler HTTP jika ingin dipicu manual dari tombol React atau Task Scheduler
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

// Endpoint khusus untuk tes koneksi & upload file ke folder UAT Merck
func TestMerckSFTPUAT(c *gin.Context) {
	// 1. Susun CSV Dummy dengan UTF-8 BOM
	var buf bytes.Buffer
	buf.Write([]byte{0xEF, 0xBB, 0xBF}) // UTF-8 BOM

	writer := csv.NewWriter(&buf)
	_ = writer.Write([]string{
		"Delivery No",
		"Bill of Loading",
		"Estimated delivery date",
		"Actual delivery date",
		"Status",
		"Receiver",
		"Received Date",
	})
	// 1 baris data contoh (identik dengan format baris 2 file asli Anda)
	_ = writer.Write([]string{
		"TEST-UAT-001",
		"001112026C000001",
		"20261130",
		"20261130",
		"Success",
		"TTD",
		"20261130",
	})
	writer.Flush()

	// 2. Baca konfigurasi SFTP dari .env
	host := os.Getenv("MERCK_SFTP_HOST")
	port := os.Getenv("MERCK_SFTP_PORT")
	user := os.Getenv("MERCK_SFTP_USER")
	pass := os.Getenv("MERCK_SFTP_PASS")
	remoteDir := os.Getenv("MERCK_SFTP_REMOTE_DIR")

	sshConfig := &ssh.ClientConfig{
		User:            user,
		Auth:            []ssh.AuthMethod{ssh.Password(pass)},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         30 * time.Second,
	}

	addr := fmt.Sprintf("%s:%s", host, port)
	conn, err := ssh.Dial("tcp", addr, sshConfig)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"status":  "error",
			"step":    "SSH_DIAL",
			"message": fmt.Sprintf("Gagal konek ke %s: %v", addr, err),
		})
		return
	}
	defer conn.Close()

	client, err := sftp.NewClient(conn)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"status":  "error",
			"step":    "SFTP_CLIENT",
			"message": err.Error(),
		})
		return
	}
	defer client.Close()

	// 3. Upload ke folder UAT
	remoteFilePath := fmt.Sprintf("%s/recuring_data.csv", remoteDir)
	remoteFile, err := client.Create(remoteFilePath)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"status":  "error",
			"step":    "CREATE_REMOTE_FILE",
			"message": fmt.Sprintf("Gagal buat file di %s (cek izin folder/path): %v", remoteFilePath, err),
		})
		return
	}
	defer remoteFile.Close()

	if _, err := remoteFile.Write(buf.Bytes()); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"status":  "error",
			"step":    "WRITE_FILE",
			"message": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":      "ok",
		"remote_path": remoteFilePath,
		"bytes_sent":  buf.Len(),
		"message":     "Berhasil upload file UAT ke SFTP Merck!",
	})
}
