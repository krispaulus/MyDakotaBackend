package handler

import (
	"dakotagroup/business-insight-be/db"
	"os"
	"testing"

	"github.com/joho/godotenv"
)

func TestSendEmailOnly(t *testing.T) {
	_ = godotenv.Load("../.env")
	if err := db.ConnectAll(); err != nil {
		t.Fatalf("Gagal koneksi DB: %v", err)
	}

	// Ganti dengan email kamu sendiri untuk tes
	os.Setenv("MERCK_EMAIL_TO", "paulelono@gmail.com")

	msg, err := RunMerckWimsSync()
	if err != nil {
		t.Fatalf("Gagal: %v", err)
	}
	t.Logf("SUKSES: %s", msg)
}
