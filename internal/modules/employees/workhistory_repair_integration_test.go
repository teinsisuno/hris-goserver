package employees

import (
	"os"
	"testing"

	"gorm.io/gorm"

	"hris/internal/config"
	"hris/internal/core"
	"hris/internal/db"
)

func newRepairFixture(t *testing.T) (*handler, *gorm.DB, historicalFixture) {
	t.Helper()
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
		gdb.Exec(`DELETE FROM audit_logs WHERE model_type = 'employee_work_histories'
			AND model_id IN (SELECT id FROM employee_work_histories WHERE employee_id = ?)`, fx.id)
		gdb.Exec(`DELETE FROM employee_terminations WHERE employee_id = ?`, fx.id)
		fx.cleanup()
	})
	return h, gdb, fx
}

func TestRepairPeriodDataKeepsOnlyAllowedFields(t *testing.T) {
	p := &payload{values: map[string]any{
		"employment_status": "permanent",
		"actual_end":        "2026-12-20",
		"periode_aktif":     true,
		"work_base_id":      float64(99),
		"notes":             "diabaikan",
	}}
	data := repairPeriodData(p)

	if _, ok := data["work_base_id"]; ok {
		t.Fatal("work_base_id tidak boleh lolos ke endpoint repair")
	}
	if _, ok := data["notes"]; ok {
		t.Fatal("notes tidak boleh lolos ke endpoint repair")
	}
	if data["employment_status"] != "permanent" || data["actual_end"] != "2026-12-20" || data["periode_aktif"] != true {
		t.Fatalf("field yang diizinkan hilang/berubah: %#v", data)
	}
}

func TestRepairPeriodUpdatesAllFieldsAndAudits(t *testing.T) {
	h, gdb, fx := newRepairFixture(t)
	id, err := h.recordInitial(fx.id, map[string]any{
		"start_date": "2026-06-01", "employment_status": "contract", "contract_type": "pkwt",
	}, 1)
	if err != nil {
		t.Fatalf("initial period: %v", err)
	}

	updated, err := h.repairPeriod(fx.id, id, map[string]any{
		"employment_status": "permanent",
		"contract_type":     "pkwtt",
		"payroll_cycle":     "monthly",
		"start_date":        "2026-06-01",
		"end_date":          "2026-12-31",
		"actual_end":        "2026-12-20",
		"tenure_start_date": "2025-06-01",
		"periode_aktif":     false,
	}, 1)
	if err != nil {
		t.Fatalf("repair period: %v", err)
	}

	checks := []struct{ name, got, want string }{
		{"employment_status", updated.EmploymentStatus, "permanent"},
		{"contract_type", updated.ContractType, "pkwtt"},
		{"payroll_cycle", updated.PayrollCycle, "monthly"},
		{"start_date", updated.StartDate, "2026-06-01"},
		{"end_date", updated.EndDate, "2026-12-31"},
		{"actual_end", updated.ActualEnd, "2026-12-20"},
		{"tenure_start_date", updated.TenureStartDate, "2025-06-01"},
	}
	for _, c := range checks {
		if c.got != c.want {
			t.Errorf("%s = %q, want %q", c.name, c.got, c.want)
		}
	}
	if updated.PeriodeAktif != 0 {
		t.Errorf("periode_aktif = %d, want 0", updated.PeriodeAktif)
	}

	var auditCount int64
	gdb.Raw(`SELECT COUNT(*) FROM audit_logs WHERE model_type = 'employee_work_histories'
		AND model_id = ? AND action = 'employee.work_history.repair'`, id).Scan(&auditCount)
	if auditCount != 1 {
		t.Fatalf("audit rows = %d, want 1", auditCount)
	}
}

func TestRepairPeriodBypassesTerminationBlocker(t *testing.T) {
	h, gdb, fx := newRepairFixture(t)
	id, err := h.recordInitial(fx.id, map[string]any{
		"start_date": "2026-06-01", "employment_status": "contract", "contract_type": "pkwt",
	}, 1)
	if err != nil {
		t.Fatalf("initial period: %v", err)
	}
	if err := gdb.Exec(`INSERT INTO employee_terminations
		(uuid, employee_id, work_history_id, termination_type, termination_date, effective_date,
		 is_eligible_for_rehire, clearance_asset, clearance_finance, clearance_it, approval_status,
		 created_at, updated_at)
		VALUES (UUID(), ?, ?, 'contract_end', '2026-09-13', '2026-09-13', 0, 0, 0, 0, 'approved', NOW(), NOW())`,
		fx.id, id).Error; err != nil {
		t.Fatalf("insert termination: %v", err)
	}

	if _, err := h.correctPeriod(fx.id, id, map[string]any{"end_date": "2026-12-31"}, 1); err == nil {
		t.Fatal("correctPeriod seharusnya menolak periode yang sudah diakhiri")
	}

	updated, err := h.repairPeriod(fx.id, id, map[string]any{
		"end_date": "2026-12-31", "actual_end": "2026-12-20", "employment_status": "contract_end",
	}, 1)
	if err != nil {
		t.Fatalf("repair harus melewati blocker pengakhiran: %v", err)
	}
	if updated.EndDate != "2026-12-31" || updated.ActualEnd != "2026-12-20" || updated.EmploymentStatus != "contract_end" {
		t.Fatalf("periode tidak diperbarui: %#v", updated)
	}
}

func TestRepairPeriodRejectsSecondActive(t *testing.T) {
	h, gdb, fx := newRepairFixture(t)
	firstID, err := h.recordInitial(fx.id, map[string]any{
		"start_date": "2026-06-01", "employment_status": "contract", "contract_type": "pkwt",
	}, 1)
	if err != nil {
		t.Fatalf("initial period: %v", err)
	}
	if err := gdb.Exec(`INSERT INTO employee_work_histories
		(uuid, employee_id, start_date, end_date, employment_status, contract_type, change_reason,
		 tenure_start_date, periode_aktif, created_at, updated_at)
		VALUES (UUID(), ?, '2027-01-01', '2027-06-30', 'contract', 'pkwt', 'historical', '2026-06-01', 0, NOW(), NOW())`,
		fx.id).Error; err != nil {
		t.Fatalf("insert second period: %v", err)
	}
	var secondID int64
	gdb.Raw(`SELECT id FROM employee_work_histories WHERE employee_id = ? AND start_date = '2027-01-01'`, fx.id).Scan(&secondID)

	if _, err := h.repairPeriod(fx.id, secondID, map[string]any{"periode_aktif": true}, 1); err == nil {
		t.Fatal("periode aktif kedua harus ditolak")
	}

	if _, err := h.repairPeriod(fx.id, firstID, map[string]any{"periode_aktif": false}, 1); err != nil {
		t.Fatalf("nonaktifkan periode pertama: %v", err)
	}
	updated, err := h.repairPeriod(fx.id, secondID, map[string]any{"periode_aktif": true}, 1)
	if err != nil {
		t.Fatalf("aktifkan periode kedua setelah yang pertama nonaktif: %v", err)
	}
	if updated.PeriodeAktif != 1 {
		t.Fatalf("periode_aktif = %d, want 1", updated.PeriodeAktif)
	}
}

func TestRepairPeriodValidatesDates(t *testing.T) {
	h, _, fx := newRepairFixture(t)
	id, err := h.recordInitial(fx.id, map[string]any{
		"start_date": "2026-06-01", "employment_status": "contract", "contract_type": "pkwt",
	}, 1)
	if err != nil {
		t.Fatalf("initial period: %v", err)
	}

	cases := []struct {
		name string
		data map[string]any
	}{
		{"end sebelum start", map[string]any{"end_date": "2026-05-01"}},
		{"actual setelah end", map[string]any{"end_date": "2026-12-31", "actual_end": "2027-01-01"}},
		{"actual tanpa end", map[string]any{"actual_end": "2026-06-15"}},
		{"tenure setelah start", map[string]any{"tenure_start_date": "2026-06-02"}},
		{"start kosong", map[string]any{"start_date": nil}},
	}
	for _, tc := range cases {
		if _, err := h.repairPeriod(fx.id, id, tc.data, 1); err == nil {
			t.Errorf("%s: expected error", tc.name)
		}
	}
}

func TestRepairPeriodRejectsOverlap(t *testing.T) {
	h, _, fx := newRepairFixture(t)
	id, err := h.recordInitial(fx.id, map[string]any{
		"start_date": "2026-06-01", "employment_status": "contract", "contract_type": "pkwt",
	}, 1)
	if err != nil {
		t.Fatalf("initial period: %v", err)
	}
	if _, err := h.recordHistorical(fx.id, map[string]any{
		"start_date": "2026-01-01", "end_date": "2026-03-31", "employment_status": "contract",
	}, 1); err != nil {
		t.Fatalf("historical period: %v", err)
	}

	if _, err := h.repairPeriod(fx.id, id, map[string]any{"start_date": "2026-03-01"}, 1); err == nil {
		t.Fatal("overlap harus ditolak")
	}
	if got := h.loadPeriod(id).StartDate; got != "2026-06-01" {
		t.Fatalf("start_date berubah menjadi %q setelah penolakan", got)
	}
}

func TestRepairPeriodIgnoresUnsupportedFields(t *testing.T) {
	h, _, fx := newRepairFixture(t)
	id, err := h.recordInitial(fx.id, map[string]any{
		"start_date": "2026-06-01", "employment_status": "contract", "contract_type": "pkwt",
	}, 1)
	if err != nil {
		t.Fatalf("initial period: %v", err)
	}

	updated, err := h.repairPeriod(fx.id, id, map[string]any{
		"employment_status": "contract",
		"work_base_id":      int64(999),
		"company_id":        int64(999),
		"notes":             "tidak boleh tersimpan",
	}, 1)
	if err != nil {
		t.Fatalf("repair period: %v", err)
	}
	if updated.WorkBaseID.Valid {
		t.Error("work_base_id tidak boleh berubah")
	}
	if updated.CompanyID.Valid {
		t.Error("company_id tidak boleh berubah")
	}
	if updated.Notes != "" {
		t.Errorf("notes = %q, want kosong", updated.Notes)
	}
}

func TestRepairPeriodAllowsStatusFixOnAlreadyOpenInactivePeriod(t *testing.T) {
	h, gdb, fx := newRepairFixture(t)
	id, err := h.recordInitial(fx.id, map[string]any{
		"start_date": "2026-06-01", "employment_status": "contract", "contract_type": "pkwt",
	}, 1)
	if err != nil {
		t.Fatalf("initial period: %v", err)
	}

	// Broken import state: the employee is inactive while the period is open.
	if err := gdb.Exec(`UPDATE employees SET is_active = 0 WHERE id = ?`, fx.id).Error; err != nil {
		t.Fatalf("deactivate employee: %v", err)
	}

	updated, err := h.repairPeriod(fx.id, id, map[string]any{"employment_status": "contract"}, 1)
	if err != nil {
		t.Fatalf("status-only repair on already-open inactive period: %v", err)
	}
	if updated.EmploymentStatus != "contract" {
		t.Fatalf("employment_status = %q, want contract", updated.EmploymentStatus)
	}
}
