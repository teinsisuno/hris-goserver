package employeedata

import (
	"os"
	"testing"

	"hris/internal/config"
	"hris/internal/core"
	"hris/internal/db"
)

// TestContractPrintSettingsReadsPageSetting guards the page_settings read used
// by the print endpoint: the setting decides which template is printed, so a
// silent decode failure would always fall back to Ungaran.
//
// Run with: HRIS_CONTRACT_IT=1 go test ./internal/modules/employeedata -run TestContractPrintSettingsReadsPageSetting -v
func TestContractPrintSettingsReadsPageSetting(t *testing.T) {
	if os.Getenv("HRIS_CONTRACT_IT") != "1" {
		t.Skip("set HRIS_CONTRACT_IT=1 to run against the development database")
	}

	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	h := &handler{deps: &core.Deps{DB: gdb, Cfg: cfg}}

	const payload = `{"print_templates":["majalengka"]}`
	gdb.Exec(`INSERT INTO page_settings (uuid, page_key, settings, created_at, updated_at)
		VALUES (UUID(), ?, ?, NOW(), NOW())
		ON DUPLICATE KEY UPDATE settings = VALUES(settings), deleted_at = NULL`, contractPrintPageKey, payload)
	t.Cleanup(func() {
		gdb.Exec(`DELETE FROM page_settings WHERE page_key = ?`, contractPrintPageKey)
	})

	selected := contractPrintSelectedTemplates(h.contractPrintSettings())
	if len(selected) != 1 || selected[0].Key != "majalengka" {
		t.Fatalf("selected = %v, want [majalengka]", selected)
	}
}
