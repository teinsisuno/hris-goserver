package employees

import (
	"os"
	"testing"

	"hris/internal/config"
	"hris/internal/db"
)

func TestLoadKonstantaResolvesInactiveLabels(t *testing.T) {
	if os.Getenv("HRIS_EMP_IT") != "1" {
		t.Skip("set HRIS_EMP_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	tx := gdb.Begin()
	if tx.Error != nil {
		t.Fatalf("begin: %v", tx.Error)
	}
	defer tx.Rollback()

	if err := tx.Exec("UPDATE konstanta SET is_active = 0 WHERE grup = 'employment_status' AND kode = 'permanent'").Error; err != nil {
		t.Fatalf("nonaktifkan: %v", err)
	}
	set := loadKonstanta(tx, grupEmploymentStatus)

	if got := set.labelFor("permanent"); got != "Tetap" {
		t.Errorf("labelFor(permanent) = %v, want Tetap", got)
	}
	if !set.has("permanent") {
		t.Error("has(permanent) harus tetap true untuk data lama")
	}
	for _, opt := range set.options() {
		if opt["value"] == "permanent" {
			t.Error("permanent nonaktif tidak boleh muncul di options")
		}
	}
}
