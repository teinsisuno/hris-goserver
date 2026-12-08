package reports

import (
	"math"
	"os"
	"testing"

	"hris/internal/config"
	"hris/internal/core"
	"hris/internal/db"
	payrollread "hris/internal/modules/payroll/readservice"
)

// HRIS_REPORT_IT=1 go test ./internal/modules/reports -run TestKirimAllReconcilesPayRecords -v
func TestKirimAllReconcilesPayRecords(t *testing.T) {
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
		ORDER BY pr.id LIMIT 1`).Row().Scan(&periodID, &workBaseID)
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
	f := &filters{PeriodID: periodID, WorkBaseID: workBaseID, Period: p, WorkBase: wb}

	data, segment := h.buildKirimAll(f, "")
	if len(data) == 0 {
		t.Skip("kirim-all has no participating employees in the sampled period")
	}

	employees := h.loadEmployees(p, workBaseID)
	byID := map[int64]*employeeInfo{}
	ids := make([]int64, 0, len(employees))
	for i := range employees {
		byID[employees[i].ID] = &employees[i]
		ids = append(ids, employees[i].ID)
	}
	records, err := payrollread.NewReadService(gdb).ReportRecords(periodID, ids, segment)
	if err != nil {
		t.Fatalf("records: %v", err)
	}
	included := h.payrollIncluded()
	expected := 0.0
	for _, rec := range records {
		emp := byID[rec.EmployeeID]
		if emp == nil || !includesGroups(groupCodesOf(emp), included) {
			continue
		}
		expected += rec.GajiBersih
	}

	actual := 0.0
	for _, row := range data {
		value, _ := row["gaji_bersih"].(float64)
		actual += value
	}
	if math.Abs(actual-expected) > 0.01 {
		t.Fatalf("kirim-all total = %.2f, want %.2f (period %d, work base %d)", actual, expected, periodID, workBaseID)
	}
}
