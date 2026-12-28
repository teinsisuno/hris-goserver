package reports

import (
	"os"
	"testing"

	"hris/internal/config"
	"hris/internal/core"
	"hris/internal/db"
	"hris/internal/httpx"
)

// HRIS_REPORT_IT=1 go test ./internal/modules/reports -run TestPayrollResumeIntegration -v
func TestPayrollResumeIntegration(t *testing.T) {
	if os.Getenv("HRIS_REPORT_IT") != "1" {
		t.Skip("set HRIS_REPORT_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	h := newHandler(&core.Deps{DB: gdb, Cfg: cfg})

	var periodID, workBaseID int64
	err = gdb.Raw(`SELECT pr.pay_period_id, m.work_base_id
		FROM pay_records pr
		JOIN employee_period_members m ON m.employee_id = pr.employee_id AND m.pay_period_id = pr.pay_period_id
		WHERE pr.deleted_at IS NULL AND m.work_base_id IS NOT NULL
		ORDER BY pr.pay_period_id DESC, pr.id LIMIT 1`).Row().Scan(&periodID, &workBaseID)
	if err != nil || periodID == 0 || workBaseID == 0 {
		t.Skip("no payroll record with a work base membership to test against")
	}
	p, err := h.loadPeriod(periodID)
	if err != nil {
		t.Fatalf("period: %v", err)
	}
	wb, err := h.loadWorkBase(workBaseID)
	if err != nil {
		t.Fatalf("work base: %v", err)
	}
	f := &filters{WorkBaseID: workBaseID, PeriodID: periodID, Period: p, WorkBase: wb}

	out := h.buildPayrollResume(f, "")
	sections, _ := out["sections"].([]httpx.H)
	if len(sections) != len(h.payrollSections()) {
		t.Fatalf("sections = %d, want %d (configured payroll sections)", len(sections), len(h.payrollSections()))
	}

	rowsTotal := 0
	hasExtras := false
	for _, section := range sections {
		rows, _ := section["data"].([]httpx.H)
		rowsTotal += len(rows)
		if len(rows) > 0 {
			t.Logf("section %s (%s): %d bagian", section["key"], section["label"], len(rows))
		}
		for _, row := range rows {
			if row["bagian"] == extraEmployeeResumeLabel {
				hasExtras = true
			}
		}
	}
	if rowsTotal == 0 {
		t.Fatalf("resume kosong untuk period %d work base %d", periodID, workBaseID)
	}
	var extraCount int64
	gdb.Table("extra_employees").
		Where("created_at IS NULL OR DATE(created_at) <= ?", p.EndDate).
		Count(&extraCount)
	if extraCount > 0 && !p.IsSplit && wb.ID == h.primaryWorkBaseID() && !hasExtras {
		t.Fatalf("baris %q (karyawan titipan) tidak muncul di resume work base utama", extraEmployeeResumeLabel)
	}
}
