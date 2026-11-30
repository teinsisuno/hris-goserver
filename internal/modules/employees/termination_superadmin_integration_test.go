package employees

import (
	"os"
	"testing"

	"hris/internal/config"
	"hris/internal/core"
	"hris/internal/db"
)

// TestSuperadminTerminationRelinksExistingRecord reproduces the import damage:
// the employee is inactive, a newer open period exists, and the live termination
// still points at the older closed period. A superadmin termination must close
// the newest period and re-point the existing row, not insert a duplicate.
func TestSuperadminTerminationRelinksExistingRecord(t *testing.T) {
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
	defer func() {
		gdb.Exec(`DELETE FROM employee_terminations WHERE employee_id = ?`, fx.id)
		fx.cleanup()
	}()

	oldID, err := h.recordInitial(fx.id, map[string]any{
		"start_date": "2026-06-01", "employment_status": "contract", "contract_type": "pkwt",
	}, 1)
	if err != nil {
		t.Fatalf("initial period: %v", err)
	}

	// Import damage: close the old period and add a newer open period.
	if err := gdb.Exec(`UPDATE employee_work_histories SET end_date = '2026-06-30' WHERE id = ?`, oldID).Error; err != nil {
		t.Fatalf("close old period: %v", err)
	}
	if err := gdb.Exec(`INSERT INTO employee_work_histories
		(uuid, employee_id, start_date, end_date, employment_status, contract_type, change_reason, tenure_start_date, created_at, updated_at)
		VALUES (UUID(), ?, '2026-07-01', NULL, 'contract', 'pkwt', 'appointment', '2026-06-01', NOW(), NOW())`, fx.id).Error; err != nil {
		t.Fatalf("insert newer period: %v", err)
	}
	var newID int64
	gdb.Raw(`SELECT id FROM employee_work_histories WHERE employee_id = ?
		ORDER BY start_date DESC, id DESC LIMIT 1`, fx.id).Scan(&newID)

	// The old termination still points at the closed period, and the employee is
	// already inactive — the state that hides the Pengakhiran button.
	if err := gdb.Exec(`INSERT INTO employee_terminations
		(uuid, employee_id, work_history_id, termination_type, termination_date, effective_date,
		 is_eligible_for_rehire, clearance_asset, clearance_finance, clearance_it, approval_status,
		 created_at, updated_at)
		VALUES (UUID(), ?, ?, 'contract_end', '2026-09-13', '2026-09-13', 0, 0, 0, 0, 'approved', NOW(), NOW())`,
		fx.id, oldID).Error; err != nil {
		t.Fatalf("insert stale termination: %v", err)
	}
	if err := gdb.Exec(`UPDATE employees SET is_active = 0 WHERE id = ?`, fx.id).Error; err != nil {
		t.Fatalf("deactivate employee: %v", err)
	}

	if _, err := h.recordTermination(fx.id, map[string]any{
		"termination_type": "contract_end",
		"termination_date": "2026-09-13",
		"effective_date":   "2026-09-13",
		"reason":           "Habis Kontrak",
	}, 1, true); err != nil {
		t.Fatalf("superadmin termination: %v", err)
	}

	var count int64
	gdb.Raw(`SELECT COUNT(*) FROM employee_terminations WHERE employee_id = ? AND deleted_at IS NULL`, fx.id).Scan(&count)
	if count != 1 {
		t.Fatalf("want 1 termination row (relinked), got %d", count)
	}

	var term struct {
		ID            int64 `gorm:"column:id"`
		WorkHistoryID int64 `gorm:"column:work_history_id"`
	}
	gdb.Raw(`SELECT id, work_history_id FROM employee_terminations
		WHERE employee_id = ? AND deleted_at IS NULL`, fx.id).Scan(&term)
	if term.WorkHistoryID != newID {
		t.Fatalf("termination should point at newest period %d, got %d", newID, term.WorkHistoryID)
	}

	var wh struct {
		EndDate          string `gorm:"column:end_date"`
		ActualEnd        string `gorm:"column:actual_end"`
		EmploymentStatus string `gorm:"column:employment_status"`
	}
	gdb.Raw(`SELECT COALESCE(DATE_FORMAT(end_date,'%Y-%m-%d'),'') AS end_date,
		COALESCE(DATE_FORMAT(actual_end,'%Y-%m-%d'),'') AS actual_end,
		COALESCE(employment_status,'') AS employment_status
		FROM employee_work_histories WHERE id = ?`, newID).Scan(&wh)
	if wh.EndDate == "" || wh.ActualEnd != "2026-09-13" {
		t.Fatalf("newest period not closed: end_date=%q actual_end=%q", wh.EndDate, wh.ActualEnd)
	}
	if wh.EmploymentStatus != "contract_end" {
		t.Fatalf("newest period status = %q, want contract_end", wh.EmploymentStatus)
	}

	var active bool
	gdb.Raw(`SELECT is_active FROM employees WHERE id = ?`, fx.id).Scan(&active)
	if active {
		t.Fatal("employee should stay inactive after termination")
	}
}
