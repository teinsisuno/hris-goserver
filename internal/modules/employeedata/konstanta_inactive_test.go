package employeedata

import (
	"os"
	"testing"

	"hris/internal/config"
	"hris/internal/core"
	"hris/internal/db"
)

func TestLoadConstantsResolvesInactiveLabels(t *testing.T) {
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

	if err := tx.Exec("UPDATE konstanta SET is_active = 0 WHERE grup = 'contract_type' AND kode = 'pkwt'").Error; err != nil {
		t.Fatalf("nonaktifkan: %v", err)
	}
	h := &handler{deps: &core.Deps{DB: tx, Cfg: cfg}}
	cs := h.loadConstants("contract_type")

	if got := cs.label("contract_type", "pkwt"); got != "PKWT" {
		t.Errorf("label(pkwt) = %v, want PKWT", got)
	}
	for _, opt := range cs.options["contract_type"] {
		if opt["value"] == "pkwt" {
			t.Error("pkwt nonaktif tidak boleh muncul di options")
		}
	}
}
