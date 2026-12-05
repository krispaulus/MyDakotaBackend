package handler

import (
	"dakotagroup/business-insight-be/db"
	"os"
	"testing"

	"github.com/joho/godotenv"
)

func TestSendEmailOnly(t *testing.T) {
	if err := godotenv.Load("../.env"); err != nil {
		t.Fatalf("Gagal load .env: %v", err)
	}
	if err := db.ConnectAll(); err != nil {
		t.Fatalf("Gagal koneksi database: %v", err)
	}

	// Ganti dengan alamat email tujuan testing Anda (agar tidak masuk ke email pihak luar)
	os.Setenv("MERCK_EMAIL_TO", "paulelono@gmail.com")

	msg, err := RunMerckWimsSync()
	if err != nil {
		t.Fatalf("Test gagal: %v", err)
	}
	t.Logf("Berhasil: %s", msg)
}
