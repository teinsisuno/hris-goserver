package employees

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"gorm.io/gorm"

	"hris/internal/auth"
	"hris/internal/config"
	"hris/internal/core"
	"hris/internal/db"
)

type rehireFixture struct {
	employeeID int64
	workBaseID int64
	periodID   int64
	cleanup    func()
}

func newRehireFixture(t *testing.T, gdb *gorm.DB, active bool) rehireFixture {
	t.Helper()

	var workBaseID int64
	gdb.Raw(`SELECT id FROM work_bases WHERE deleted_at IS NULL ORDER BY id LIMIT 1`).Scan(&workBaseID)
	if workBaseID == 0 {
		t.Skip("no work base in development database")
	}

	code := fmt.Sprintf("ZZREHIRE%d", time.Now().UnixNano())
	if err := gdb.Exec(`INSERT INTO employees (uuid, employee_code, name, is_active, created_at, updated_at)
		VALUES (UUID(), ?, ?, ?, NOW(), NOW())`, code, "ZZ Rehire Test", active).Error; err != nil {
		t.Fatalf("insert employee: %v", err)
	}
	var employeeID int64
	gdb.Raw(`SELECT id FROM employees WHERE employee_code = ?`, code).Scan(&employeeID)
	if employeeID == 0 {
		t.Fatal("test employee not found")
	}

	if err := gdb.Exec(`INSERT INTO employee_work_histories
		(uuid, employee_id, work_base_id, employment_status, contract_type, start_date, end_date,
		 tenure_start_date, change_reason, periode_aktif, created_at, updated_at)
		VALUES (UUID(), ?, ?, 'resign', 'pkwt', '2025-01-01', '2025-12-31', '2025-01-01', 'initial', 0, NOW(), NOW())`,
		employeeID, workBaseID).Error; err != nil {
		t.Fatalf("insert work history: %v", err)
	}
	var periodID int64
	gdb.Raw(`SELECT id FROM employee_work_histories WHERE employee_id = ? ORDER BY id DESC LIMIT 1`, employeeID).Scan(&periodID)

	if err := gdb.Exec(`INSERT INTO employee_terminations
		(uuid, employee_id, work_history_id, termination_type, termination_date, effective_date,
		 is_eligible_for_rehire, clearance_asset, clearance_finance, clearance_it, approval_status,
		 created_at, updated_at)
		VALUES (UUID(), ?, ?, 'resign', '2025-12-31', '2025-12-31', 0, 0, 0, 0, 'approved', NOW(), NOW())`,
		employeeID, periodID).Error; err != nil {
		t.Fatalf("insert termination: %v", err)
	}

	return rehireFixture{
		employeeID: employeeID,
		workBaseID: workBaseID,
		periodID:   periodID,
		cleanup: func() {
			gdb.Exec(`DELETE FROM employee_contracts WHERE employee_id = ?`, employeeID)
			gdb.Exec(`DELETE FROM employee_terminations WHERE employee_id = ?`, employeeID)
			gdb.Exec(`DELETE FROM employee_work_histories WHERE employee_id = ?`, employeeID)
			gdb.Exec(`DELETE FROM employees WHERE id = ?`, employeeID)
		},
	}
}

func rehireData(fx rehireFixture) map[string]any {
	return map[string]any{
		"start_date":               "2026-01-01",
		"work_base_id":             fx.workBaseID,
		"employment_status":        "contract",
		"contract_type":            "pkwt",
		"contract_duration_months": 12,
	}
}

func TestRecordRehire(t *testing.T) {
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

	t.Run("rehires inactive employee", func(t *testing.T) {
		fx := newRehireFixture(t, gdb, false)
		defer fx.cleanup()

		if err := gdb.Exec(`INSERT INTO employee_contracts
			(uuid, employee_id, work_history_id, contract_number, contract_type, start_date, end_date,
			 duration_months, version, is_latest, status, created_at, updated_at)
			VALUES (UUID(), ?, ?, ?, 'pkwt', '2025-01-01', '2025-12-31', 12, 1, 1, 'expired', NOW(), NOW())`,
			fx.employeeID, fx.periodID, fmt.Sprintf("ZZ-REHIRE-OLD-%d", fx.employeeID)).Error; err != nil {
			t.Fatalf("old contract: %v", err)
		}

		id, err := h.recordRehire(fx.employeeID, rehireData(fx), 1)
		if err != nil {
			t.Fatalf("recordRehire: %v", err)
		}
		if id == 0 {
			t.Fatal("recordRehire returned zero id")
		}

		var wh struct {
			ChangeReason string        `gorm:"column:change_reason"`
			Tenure       string        `gorm:"column:tenure_start_date"`
			EndDate      string        `gorm:"column:end_date"`
			WorkBaseID   sql.NullInt64 `gorm:"column:work_base_id"`
			Active       int64         `gorm:"column:periode_aktif"`
		}
		gdb.Raw(`SELECT change_reason, DATE_FORMAT(tenure_start_date,'%Y-%m-%d') AS tenure_start_date,
				COALESCE(DATE_FORMAT(end_date,'%Y-%m-%d'),'') AS end_date, work_base_id, periode_aktif
			FROM employee_work_histories WHERE id = ?`, id).Scan(&wh)
		if wh.ChangeReason != "rehire" {
			t.Errorf("change_reason = %q, want rehire", wh.ChangeReason)
		}
		if wh.Tenure != "2026-01-01" {
			t.Errorf("tenure_start_date = %q, want 2026-01-01", wh.Tenure)
		}
		if wh.EndDate != "" {
			t.Errorf("end_date = %q, want open period", wh.EndDate)
		}
		if wh.Active != 1 {
			t.Errorf("periode_aktif = %d, want 1", wh.Active)
		}
		if !wh.WorkBaseID.Valid || wh.WorkBaseID.Int64 != fx.workBaseID {
			t.Errorf("work_base_id = %+v, want %d", wh.WorkBaseID, fx.workBaseID)
		}

		var latestCount int64
		gdb.Raw(`SELECT COUNT(*) FROM employee_contracts
			WHERE employee_id = ? AND is_latest = 1 AND deleted_at IS NULL`, fx.employeeID).Scan(&latestCount)
		if latestCount != 1 {
			t.Errorf("latest contracts = %d, want exactly 1", latestCount)
		}

		var c struct {
			ContractType string        `gorm:"column:contract_type"`
			StartDate    string        `gorm:"column:start_date"`
			EndDate      string        `gorm:"column:end_date"`
			Duration     sql.NullInt64 `gorm:"column:duration_months"`
			Version      int64         `gorm:"column:version"`
			IsLatest     bool          `gorm:"column:is_latest"`
			Status       string        `gorm:"column:status"`
			WorkHistory  sql.NullInt64 `gorm:"column:work_history_id"`
		}
		gdb.Raw(`SELECT contract_type, DATE_FORMAT(start_date,'%Y-%m-%d') AS start_date,
				DATE_FORMAT(end_date,'%Y-%m-%d') AS end_date, duration_months, version, is_latest,
				status, work_history_id
			FROM employee_contracts WHERE employee_id = ? AND is_latest = 1 AND deleted_at IS NULL
			ORDER BY start_date DESC, id DESC LIMIT 1`, fx.employeeID).Scan(&c)
		if c.ContractType != "pkwt" {
			t.Errorf("contract_type = %q, want pkwt", c.ContractType)
		}
		if c.StartDate != "2026-01-01" || c.EndDate != "2027-01-01" {
			t.Errorf("contract dates = %s..%s, want 2026-01-01..2027-01-01", c.StartDate, c.EndDate)
		}
		if !c.Duration.Valid || c.Duration.Int64 != 12 {
			t.Errorf("duration_months = %+v, want 12", c.Duration)
		}
		if c.Version != 2 {
			t.Errorf("version = %d, want 2 (old contract version 1)", c.Version)
		}
		if !c.IsLatest {
			t.Error("new contract is not latest")
		}
		if c.Status != "active" {
			t.Errorf("status = %q, want active", c.Status)
		}
		if !c.WorkHistory.Valid || c.WorkHistory.Int64 != id {
			t.Errorf("work_history_id = %+v, want %d", c.WorkHistory, id)
		}

		var active bool
		gdb.Raw(`SELECT is_active FROM employees WHERE id = ?`, fx.employeeID).Scan(&active)
		if !active {
			t.Error("employee should be active after rehire")
		}
	})

	t.Run("keeps exactly one latest contract when two old ones are active", func(t *testing.T) {
		fx := newRehireFixture(t, gdb, false)
		defer fx.cleanup()

		// Status and is_latest are independent: two old contracts may both be
		// `active`, but only one may carry is_latest = 1.
		for i, latest := range []int{1, 0} {
			if err := gdb.Exec(`INSERT INTO employee_contracts
				(uuid, employee_id, work_history_id, contract_number, contract_type, start_date, end_date,
				 duration_months, version, is_latest, status, created_at, updated_at)
				VALUES (UUID(), ?, ?, ?, 'pkwt', '2025-01-01', '2025-12-31', 12, ?, ?, 'active', NOW(), NOW())`,
				fx.employeeID, fx.periodID, fmt.Sprintf("ZZ-REHIRE-ACTIVE-%d-%d", fx.employeeID, i),
				i+1, latest).Error; err != nil {
				t.Fatalf("old contract %d: %v", i, err)
			}
		}

		if _, err := h.recordRehire(fx.employeeID, rehireData(fx), 1); err != nil {
			t.Fatalf("recordRehire: %v", err)
		}

		var latestCount int64
		gdb.Raw(`SELECT COUNT(*) FROM employee_contracts
			WHERE employee_id = ? AND is_latest = 1 AND deleted_at IS NULL`, fx.employeeID).Scan(&latestCount)
		if latestCount != 1 {
			t.Errorf("latest contracts = %d, want exactly 1", latestCount)
		}

		var version int64
		gdb.Raw(`SELECT version FROM employee_contracts
			WHERE employee_id = ? AND is_latest = 1 AND deleted_at IS NULL`, fx.employeeID).Scan(&version)
		if version != 3 {
			t.Errorf("version = %d, want 3 (two old contracts)", version)
		}
	})

	t.Run("rejects active employee", func(t *testing.T) {
		fx := newRehireFixture(t, gdb, true)
		defer fx.cleanup()

		if _, err := h.recordRehire(fx.employeeID, rehireData(fx), 1); err == nil {
			t.Fatal("expected active employee to be rejected")
		}
	})

	t.Run("rejects start inside previous period", func(t *testing.T) {
		fx := newRehireFixture(t, gdb, false)
		defer fx.cleanup()

		data := rehireData(fx)
		data["start_date"] = "2025-12-31"
		if _, err := h.recordRehire(fx.employeeID, data, 1); err == nil {
			t.Fatal("expected start inside previous period to be rejected")
		}
	})

	t.Run("rejects pkwt without duration", func(t *testing.T) {
		fx := newRehireFixture(t, gdb, false)
		defer fx.cleanup()

		data := rehireData(fx)
		delete(data, "contract_duration_months")
		if _, err := h.recordRehire(fx.employeeID, data, 1); err == nil {
			t.Fatal("expected pkwt without duration to be rejected")
		}
	})

	t.Run("rejects open last period", func(t *testing.T) {
		fx := newRehireFixture(t, gdb, false)
		defer fx.cleanup()

		if err := gdb.Exec(`UPDATE employee_work_histories SET end_date = NULL WHERE id = ?`, fx.periodID).Error; err != nil {
			t.Fatalf("open period: %v", err)
		}
		if _, err := h.recordRehire(fx.employeeID, rehireData(fx), 1); err == nil {
			t.Fatal("expected open last period to be rejected")
		}
	})
}

func TestLatestTerminationsKeepsOlderPeriodTermination(t *testing.T) {
	if os.Getenv("HRIS_EMP_IT") != "1" {
		t.Skip("set HRIS_EMP_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	h := &handler{deps: &core.Deps{DB: gdb, Cfg: cfg}}

	fx := newRehireFixture(t, gdb, false)
	defer fx.cleanup()

	// Import artifact: a newer period exists without its own termination, while
	// the termination still points at the older period. The employee is
	// inactive, so the termination is still in effect and must stay visible.
	if err := gdb.Exec(`INSERT INTO employee_work_histories
		(uuid, employee_id, work_base_id, employment_status, contract_type, start_date, end_date,
		 tenure_start_date, change_reason, periode_aktif, created_at, updated_at)
		VALUES (UUID(), ?, ?, 'contract', 'pkwt', '2026-01-01', NULL, '2026-01-01', 'import', 1, NOW(), NOW())`,
		fx.employeeID, fx.workBaseID).Error; err != nil {
		t.Fatalf("insert newer period: %v", err)
	}

	if _, ok := h.latestTerminations([]int64{fx.employeeID})[fx.employeeID]; !ok {
		t.Fatal("termination closing an older period disappeared")
	}
}

func TestLatestTerminationsHidesReplacedTermination(t *testing.T) {
	if os.Getenv("HRIS_EMP_IT") != "1" {
		t.Skip("set HRIS_EMP_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	h := &handler{deps: &core.Deps{DB: gdb, Cfg: cfg}}

	fx := newRehireFixture(t, gdb, false)
	defer fx.cleanup()

	if _, ok := h.latestTerminations([]int64{fx.employeeID})[fx.employeeID]; !ok {
		t.Fatal("expected the fixture termination before rehire")
	}

	if _, err := h.recordRehire(fx.employeeID, rehireData(fx), 1); err != nil {
		t.Fatalf("recordRehire: %v", err)
	}

	if _, ok := h.latestTerminations([]int64{fx.employeeID})[fx.employeeID]; ok {
		t.Fatal("termination still shown after the employee was rehired")
	}
}

// rehireRequest builds the request the route middleware would normally hand to
// rehireStore: the chi URL param plus the authenticated user in the context.
func rehireRequest(t *testing.T, employeeID int64, body string, user *auth.User) *http.Request {
	t.Helper()

	req := httptest.NewRequest(http.MethodPost,
		fmt.Sprintf("/api/v1/employees/%d/rehire", employeeID), strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("employee", fmt.Sprint(employeeID))
	ctx := context.WithValue(req.Context(), chi.RouteCtxKey, rctx)
	if user != nil {
		ctx = auth.WithUser(ctx, user)
	}
	return req.WithContext(ctx)
}

func TestRehireStoreHandler(t *testing.T) {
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

	movementsOnly := &auth.User{ID: 1, IsActive: true,
		Scopes: map[string]auth.Scope{"employee_movements": auth.ScopeCreate}}
	contractsOnly := &auth.User{ID: 1, IsActive: true,
		Scopes: map[string]auth.Scope{"employee_contracts": auth.ScopeCreate}}

	t.Run("forbids without contract create", func(t *testing.T) {
		fx := newRehireFixture(t, gdb, false)
		defer fx.cleanup()

		rec := httptest.NewRecorder()
		h.rehireStore(rec, rehireRequest(t, fx.employeeID, `{}`, movementsOnly))

		if rec.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want 403", rec.Code)
		}
	})

	t.Run("validates required fields", func(t *testing.T) {
		fx := newRehireFixture(t, gdb, false)
		defer fx.cleanup()

		rec := httptest.NewRecorder()
		h.rehireStore(rec, rehireRequest(t, fx.employeeID, `{}`, contractsOnly))

		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("status = %d, want 422", rec.Code)
		}
	})

	t.Run("creates the rehire period and contract", func(t *testing.T) {
		fx := newRehireFixture(t, gdb, false)
		defer fx.cleanup()

		number := fmt.Sprintf("ZZ-REHIRE-HANDLER-%d", fx.employeeID)
		body := fmt.Sprintf(`{"start_date":"2026-01-01","work_base_id":%d,
			"employment_status":"contract","contract_type":"pkwt",
			"contract_duration_months":12,"contract_number":%q}`, fx.workBaseID, number)

		rec := httptest.NewRecorder()
		h.rehireStore(rec, rehireRequest(t, fx.employeeID, body, contractsOnly))

		if rec.Code != http.StatusCreated {
			t.Fatalf("status = %d, want 201; body: %s", rec.Code, rec.Body.String())
		}

		var contract struct {
			ID         int64         `gorm:"column:id"`
			ContractNo string        `gorm:"column:contract_number"`
			Duration   sql.NullInt64 `gorm:"column:duration_months"`
		}
		gdb.Raw(`SELECT id, contract_number, duration_months FROM employee_contracts
			WHERE employee_id = ? AND is_latest = 1 AND deleted_at IS NULL`, fx.employeeID).Scan(&contract)
		if contract.ID == 0 || contract.ContractNo != number {
			t.Fatalf("latest contract = %+v, want %s", contract, number)
		}
		if !contract.Duration.Valid || contract.Duration.Int64 != 12 {
			t.Errorf("duration_months = %+v, want 12", contract.Duration)
		}
	})
}
