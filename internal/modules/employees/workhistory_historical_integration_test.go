package employees

import (
	"database/sql"
	"fmt"
	"os"
	"testing"
	"time"

	"gorm.io/gorm"

	"hris/internal/config"
	"hris/internal/core"
	"hris/internal/db"
)

// Task 3 adds `database/sql` to this import block for sql.NullTime.

type historicalFixture struct {
	id      int64
	cleanup func()
}

func newHistoricalFixture(t *testing.T, gdb *gorm.DB) historicalFixture {
	t.Helper()
	code := fmt.Sprintf("ZZHIST%d", time.Now().UnixNano())
	if err := gdb.Exec(`INSERT INTO employees (uuid, employee_code, name, is_active, created_at, updated_at)
		VALUES (UUID(), ?, ?, 1, NOW(), NOW())`, code, "ZZ Historical Test").Error; err != nil {
		t.Fatalf("insert employee: %v", err)
	}
	var id int64
	gdb.Raw(`SELECT id FROM employees WHERE employee_code = ?`, code).Scan(&id)
	if id == 0 {
		t.Fatal("test employee not found")
	}
	return historicalFixture{id: id, cleanup: func() {
		gdb.Exec(`DELETE FROM employee_work_histories WHERE employee_id = ?`, id)
		gdb.Exec(`DELETE FROM employees WHERE id = ?`, id)
	}}
}

func TestRecordHistoricalPeriod(t *testing.T) {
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
	defer fx.cleanup()

	if _, err := h.recordInitial(fx.id, map[string]any{
		"start_date": "2026-06-25", "employment_status": "contract", "contract_type": "pkwt",
	}, 1); err != nil {
		t.Fatalf("initial period: %v", err)
	}

	rejected := []struct {
		name string
		data map[string]any
	}{
		{"end date required", map[string]any{
			"start_date": "2026-04-08", "employment_status": "contract",
		}},
		{"overlap at successor start", map[string]any{
			"start_date": "2026-04-08", "end_date": "2026-06-25", "employment_status": "contract",
		}},
		{"tenure after start", map[string]any{
			"start_date": "2026-04-08", "end_date": "2026-06-24",
			"employment_status": "contract", "tenure_start_date": "2026-05-01",
		}},
	}
	for _, tc := range rejected {
		if _, err := h.recordHistorical(fx.id, tc.data, 1); err == nil {
			t.Errorf("%s: expected error", tc.name)
		}
	}

	id, err := h.recordHistorical(fx.id, map[string]any{
		"start_date": "2026-04-08", "end_date": "2026-06-24",
		"employment_status": "contract", "contract_type": "harian_lepas",
	}, 1)
	if err != nil {
		t.Fatalf("blank-tenure historical insert: %v", err)
	}
	row := h.loadPeriod(id)
	if row.TenureStartDate != "2026-04-08" {
		t.Errorf("tenure = %q, want start_date 2026-04-08", row.TenureStartDate)
	}
	if row.ChangeReason != "historical" {
		t.Errorf("change_reason = %q, want historical", row.ChangeReason)
	}

	manualID, err := h.recordHistorical(fx.id, map[string]any{
		"start_date": "2021-06-24", "end_date": "2026-04-07",
		"employment_status": "contract", "contract_type": "pkwt",
		"tenure_start_date": "2021-06-24",
	}, 1)
	if err != nil {
		t.Fatalf("manual-tenure historical insert: %v", err)
	}
	if got := h.loadPeriod(manualID).TenureStartDate; got != "2021-06-24" {
		t.Errorf("manual tenure = %q, want 2021-06-24", got)
	}
}

func TestHistoricalPeriodAllowsInactiveAndHL(t *testing.T) {
	if os.Getenv("HRIS_EMP_IT") != "1" {
		t.Skip("set HRIS_EMP_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	h := &handler{deps: &core.Deps{DB: gdb, Cfg: cfg}}

	fx := newHistoricalFixture(t, gdb)
	defer fx.cleanup()

	if _, err := h.recordInitial(fx.id, map[string]any{
		"start_date": "2026-06-25", "employment_status": "contract", "contract_type": "pkwt",
	}, 1); err != nil {
		t.Fatalf("initial period: %v", err)
	}
	if err := gdb.Exec(`UPDATE employees SET is_active = 0 WHERE id = ?`, fx.id).Error; err != nil {
		t.Fatalf("deactivate test employee: %v", err)
	}

	// HL and an earlier tenure are guidance for HR, not a server rule: both are accepted.
	if _, err := h.recordHistorical(fx.id, map[string]any{
		"start_date": "2026-04-08", "end_date": "2026-06-24",
		"employment_status": "contract", "contract_type": "harian_lepas",
		"tenure_start_date": "2021-06-24",
	}, 1); err != nil {
		t.Fatalf("inactive/HL historical insert: %v", err)
	}
}

func TestCorrectPeriodRejectsHistoricalReason(t *testing.T) {
	if os.Getenv("HRIS_EMP_IT") != "1" {
		t.Skip("set HRIS_EMP_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	h := &handler{deps: &core.Deps{DB: gdb, Cfg: cfg}}

	fx := newHistoricalFixture(t, gdb)
	defer fx.cleanup()

	id, err := h.recordInitial(fx.id, map[string]any{
		"start_date": "2026-06-25", "employment_status": "contract", "contract_type": "pkwt",
	}, 1)
	if err != nil {
		t.Fatalf("initial period: %v", err)
	}
	if _, err := h.correctPeriod(fx.id, id, map[string]any{"change_reason": "historical"}, 1); err == nil {
		t.Fatal("expected historical reason to be rejected via Koreksi")
	}
}

func TestDeleteHistoricalPeriodWithSuccessor(t *testing.T) {
	if os.Getenv("HRIS_EMP_IT") != "1" {
		t.Skip("set HRIS_EMP_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	h := &handler{deps: &core.Deps{DB: gdb, Cfg: cfg}}

	fx := newHistoricalFixture(t, gdb)
	defer fx.cleanup()

	if _, err := h.recordInitial(fx.id, map[string]any{
		"start_date": "2026-06-25", "employment_status": "contract", "contract_type": "pkwt",
	}, 1); err != nil {
		t.Fatalf("initial period: %v", err)
	}
	histID, err := h.recordHistorical(fx.id, map[string]any{
		"start_date": "2026-04-08", "end_date": "2026-06-24", "employment_status": "contract",
	}, 1)
	if err != nil {
		t.Fatalf("historical insert: %v", err)
	}

	if err := h.deletePeriod(fx.id, histID, 1); err != nil {
		t.Fatalf("historical delete with successor should succeed: %v", err)
	}
	var deletedAt sql.NullTime
	gdb.Raw(`SELECT deleted_at FROM employee_work_histories WHERE id = ?`, histID).Scan(&deletedAt)
	if !deletedAt.Valid {
		t.Fatal("historical period was not soft-deleted")
	}

	if err := gdb.Exec(`INSERT INTO employee_work_histories
		(uuid, employee_id, start_date, end_date, change_reason, employment_status, created_at, updated_at)
		VALUES (UUID(), ?, '2026-01-01', '2026-02-01', 'promotion', 'contract', NOW(), NOW())`, fx.id).Error; err != nil {
		t.Fatalf("insert non-historical middle period: %v", err)
	}
	var promoID int64
	gdb.Raw(`SELECT id FROM employee_work_histories WHERE employee_id = ? AND change_reason = 'promotion' ORDER BY id DESC LIMIT 1`, fx.id).Scan(&promoID)
	if err := h.deletePeriod(fx.id, promoID, 1); err == nil {
		t.Fatal("non-historical middle period must still be rejected")
	}
}
