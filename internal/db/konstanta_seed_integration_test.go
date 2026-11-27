package db

import (
	"os"
	"testing"

	"hris/internal/config"
)

func TestSeedKonstantaIdempotentAndNonOverwrite(t *testing.T) {
	if os.Getenv("HRIS_EMP_IT") != "1" {
		t.Skip("set HRIS_EMP_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}

	tx := gdb.Begin()
	if tx.Error != nil {
		t.Fatalf("begin: %v", tx.Error)
	}
	defer tx.Rollback()

	// Hapus satu grup, lalu seed harus mengisinya kembali.
	if err := tx.Exec("DELETE FROM konstanta WHERE grup = 'salary_change_type'").Error; err != nil {
		t.Fatalf("delete: %v", err)
	}
	n, err := SeedKonstanta(tx)
	if err != nil {
		t.Fatalf("seed: %v", err)
	}
	if n != 4 {
		t.Errorf("inserted = %d, want 4", n)
	}
	var count int64
	tx.Table("konstanta").Where("grup = ?", "salary_change_type").Count(&count)
	if count != 4 {
		t.Errorf("rows = %d, want 4", count)
	}

	// Run kedua tidak menambah apa pun.
	n, err = SeedKonstanta(tx)
	if err != nil {
		t.Fatalf("seed kedua: %v", err)
	}
	if n != 0 {
		t.Errorf("inserted kedua = %d, want 0", n)
	}

	// Label yang sudah diedit tidak ditimpa.
	if err := tx.Exec("UPDATE konstanta SET label = 'ZZ HR EDIT' WHERE grup = 'employment_status' AND kode = 'permanent'").Error; err != nil {
		t.Fatalf("update: %v", err)
	}
	if _, err := SeedKonstanta(tx); err != nil {
		t.Fatalf("seed ketiga: %v", err)
	}
	var label string
	tx.Raw("SELECT label FROM konstanta WHERE grup = 'employment_status' AND kode = 'permanent'").Scan(&label)
	if label != "ZZ HR EDIT" {
		t.Errorf("label = %q, ingin tetap 'ZZ HR EDIT'", label)
	}
}
