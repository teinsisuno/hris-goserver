package payroll

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"gorm.io/gorm"

	"hris/internal/config"
	"hris/internal/core"
	"hris/internal/db"
)

func payrollTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	if os.Getenv("HRIS_PAYROLL_IT") != "1" {
		t.Skip("set HRIS_PAYROLL_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	return gdb
}

func TestPayrollMembersPeriod11(t *testing.T) {
	gdb := payrollTestDB(t)
	ids := payrollMemberIDs(gdb, 11, 1)
	if len(ids) != 149 {
		t.Fatalf("payroll members = %d, want 149", len(ids))
	}
}

func TestSelectThrConfigBracket(t *testing.T) {
	gdb := payrollTestDB(t)
	cfg, err := selectThrConfig(gdb, 6)
	if err != nil {
		t.Fatalf("config: %v", err)
	}
	if cfg == nil || cfg.MinMonths > 6 {
		t.Fatalf("config tidak cocok: %#v", cfg)
	}
}

func TestThrGenerateRollback(t *testing.T) {
	gdb := payrollTestDB(t)
	tx := gdb.Begin()
	if tx.Error != nil {
		t.Fatalf("begin: %v", tx.Error)
	}
	defer tx.Rollback()
	h := &handler{deps: &core.Deps{DB: tx}}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/payroll/thr/generate",
		strings.NewReader(`{"thr_year":2026,"reference_date":"2026-05-20","work_base_id":1}`))
	rec := httptest.NewRecorder()
	h.thrGenerate(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var n int64
	if err := tx.Table("employee_thr").Where("thr_year = ? AND deleted_at IS NULL", 2026).Count(&n).Error; err != nil {
		t.Fatalf("count: %v", err)
	}
	if n == 0 {
		t.Fatal("tidak ada baris THR yang dihasilkan")
	}
}
