package readservice

import (
	"os"
	"testing"

	"hris/internal/config"
	"hris/internal/db"
)

// HRIS_PPH_IT=1 go test ./internal/modules/pph/readservice -v
func TestReadServiceIntegration(t *testing.T) {
	if os.Getenv("HRIS_PPH_IT") != "1" {
		t.Skip("set HRIS_PPH_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	svc := NewReadService(gdb)

	current, err := svc.ConfigForDate("2026-12-31")
	if err != nil {
		t.Fatalf("ConfigForDate: %v", err)
	}
	if current == nil || current.ID == 0 {
		t.Fatalf("ConfigForDate 2026-12-31 = %#v, want config 1", current)
	}

	before, err := svc.ConfigForDate("2023-12-31")
	if err != nil {
		t.Fatalf("ConfigForDate before: %v", err)
	}
	if before != nil {
		t.Fatalf("ConfigForDate 2023-12-31 = %#v, want nil", before)
	}

	ptkp, err := svc.PtkpRates(current.ID)
	if err != nil {
		t.Fatalf("PtkpRates: %v", err)
	}
	if len(ptkp) == 0 {
		t.Fatal("PtkpRates kosong")
	}

	ter, err := svc.TerRates(current.ID, "A")
	if err != nil {
		t.Fatalf("TerRates: %v", err)
	}
	if len(ter) == 0 {
		t.Fatal("TerRates A kosong")
	}

	progressive, err := svc.ProgressiveRates(current.ID)
	if err != nil {
		t.Fatalf("ProgressiveRates: %v", err)
	}
	if len(progressive) == 0 {
		t.Fatal("ProgressiveRates kosong")
	}

	rows, err := svc.ForPeriod(11, 1, []int64{1, 2})
	if err != nil {
		t.Fatalf("ForPeriod: %v", err)
	}
	if rows == nil {
		t.Fatal("ForPeriod mengembalikan nil map")
	}
}
