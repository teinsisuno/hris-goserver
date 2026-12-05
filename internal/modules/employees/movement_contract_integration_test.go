package employees

import (
	"os"
	"testing"

	"hris/internal/config"
	"hris/internal/core"
	"hris/internal/db"
)

// TestAppointmentAndDemotionWriteContracts verifies the two-table rule from
// karyawan.md: work history and contract rows are written together, the new
// contract starts the day after the previous end date, and the end date is
// start + duration months on the same day-of-month.
// Run with HRIS_EMP_IT=1.
func TestAppointmentAndDemotionWriteContracts(t *testing.T) {
	if os.Getenv("HRIS_EMP_IT") != "1" {
		t.Skip("set HRIS_EMP_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	if _, err := db.SeedKonstanta(gdb); err != nil {
		t.Fatalf("seed konstanta: %v", err)
	}
	h := &handler{deps: &core.Deps{DB: gdb, Cfg: cfg}}

	fx := newHistoricalFixture(t, gdb)
	t.Cleanup(func() {
		gdb.Exec(`DELETE FROM employee_contracts WHERE employee_id = ?`, fx.id)
		fx.cleanup()
	})

	if _, err := h.recordInitial(fx.id, map[string]any{
		"start_date": "2026-07-01", "employment_status": "contract", "contract_type": "pkwt",
	}, 1); err != nil {
		t.Fatalf("initial: %v", err)
	}
	if err := gdb.Exec(`INSERT INTO employee_contracts
		(uuid, employee_id, contract_number, contract_type, start_date, end_date,
		 duration_months, version, is_latest, status, created_at, updated_at)
		VALUES (UUID(), ?, 'TEST-OLD', 'pkwt', '2026-07-01', '2026-10-08', 3, 1, 1, 'active', NOW(), NOW())`,
		fx.id).Error; err != nil {
		t.Fatalf("seed contract: %v", err)
	}

	if _, err := h.recordMovement(fx.id, map[string]any{
		"change_reason":            "appointment",
		"effective_date":           "2026-10-09",
		"employment_status":        "contract",
		"contract_type":            "pkwt",
		"contract_duration_months": int64(3),
	}, 1); err != nil {
		t.Fatalf("appointment: %v", err)
	}

	var newContract struct {
		Number   string `gorm:"column:contract_number"`
		Start    string `gorm:"column:start_date"`
		End      string `gorm:"column:end_date"`
		Duration int    `gorm:"column:duration_months"`
		IsLatest int    `gorm:"column:is_latest"`
	}
	gdb.Raw(`SELECT contract_number, DATE_FORMAT(start_date,'%Y-%m-%d') AS start_date,
		DATE_FORMAT(end_date,'%Y-%m-%d') AS end_date, duration_months, is_latest
		FROM employee_contracts WHERE employee_id = ? AND is_latest = 1 AND deleted_at IS NULL`, fx.id).
		Scan(&newContract)
	if newContract.Start != "2026-10-09" || newContract.End != "2027-01-09" {
		t.Fatalf("new contract = %+v, want start 2026-10-09 end 2027-01-09", newContract)
	}
	if newContract.Duration != 3 || newContract.Number == "" || newContract.IsLatest != 1 {
		t.Fatalf("new contract = %+v, want duration 3, generated number, latest", newContract)
	}

	var oldEnd string
	var oldLatest int
	gdb.Raw(`SELECT DATE_FORMAT(end_date,'%Y-%m-%d'), is_latest FROM employee_contracts
		WHERE employee_id = ? AND contract_number = 'TEST-OLD'`, fx.id).Row().Scan(&oldEnd, &oldLatest)
	if oldEnd != "2026-10-08" || oldLatest != 0 {
		t.Fatalf("old contract end=%s latest=%d, want 2026-10-08 / 0", oldEnd, oldLatest)
	}

	if _, err := h.recordMovement(fx.id, map[string]any{
		"change_reason":     "demotion",
		"effective_date":    "2027-01-10",
		"employment_status": "permanent",
		"contract_type":     "pkwtt",
	}, 1); err != nil {
		t.Fatalf("demotion: %v", err)
	}
	var latest struct {
		Type string `gorm:"column:contract_type"`
		End  string `gorm:"column:end_date"`
	}
	gdb.Raw(`SELECT contract_type, COALESCE(DATE_FORMAT(end_date,'%Y-%m-%d'),'') AS end_date
		FROM employee_contracts WHERE employee_id = ? AND is_latest = 1 AND deleted_at IS NULL`, fx.id).
		Scan(&latest)
	if latest.Type != "pkwtt" || latest.End != "" {
		t.Fatalf("demotion contract = %+v, want pkwtt without end date", latest)
	}
}
