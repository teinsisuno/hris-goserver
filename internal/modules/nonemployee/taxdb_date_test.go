package nonemployee

import (
	"os"
	"testing"

	"hris/internal/config"
	"hris/internal/db"
)

// HRIS_PPH_IT=1 go test ./internal/modules/nonemployee -run TestLoadTaxConfigForDate -v
func TestLoadTaxConfigForDate(t *testing.T) {
	if os.Getenv("HRIS_PPH_IT") != "1" {
		t.Skip("set HRIS_PPH_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}

	before, err := loadTaxConfigForDate(gdb, "2023-12-31")
	if err != nil {
		t.Fatalf("load before: %v", err)
	}
	if before != nil {
		t.Fatalf("config 2023-12-31 = %#v, want nil", before)
	}

	current, err := loadTaxConfigForDate(gdb, "2026-12-31")
	if err != nil {
		t.Fatalf("load current: %v", err)
	}
	if current == nil || current.ID == 0 {
		t.Fatalf("config 2026-12-31 = %#v, want active config", current)
	}
}
