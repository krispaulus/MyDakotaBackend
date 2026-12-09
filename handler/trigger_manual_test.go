package handler

import (
	"dakotagroup/business-insight-be/db"
	"testing"

	"github.com/joho/godotenv"
)

func TestManualKirimSekarang(t *testing.T) {
	_ = godotenv.Load("../.env")
	if err := db.ConnectAll(); err != nil {
		t.Fatalf("Gagal koneksi DB: %v", err)
	}

	msg, err := RunMerckWimsSync()
	if err != nil {
		t.Fatalf("Error: %v", err)
	}
	t.Logf("Hasil: %s", msg)
}
