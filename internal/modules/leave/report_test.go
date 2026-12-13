package leave

import (
	"bytes"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"

	"hris/internal/config"
	"hris/internal/db"
)

func TestMonthsBetween(t *testing.T) {
	cases := []struct {
		start, end string
		want       int
	}{
		{"2026-03-19", "2027-03-08", 11},
		{"2025-03-19", "2027-03-08", 23},
		{"2026-03-01", "2026-03-31", 0},
		{"2026-03-01", "2026-04-01", 1},
	}
	for _, c := range cases {
		start, _ := time.Parse("2006-01-02", c.start)
		end, _ := time.Parse("2006-01-02", c.end)
		if got := monthsBetween(start, end); got != c.want {
			t.Fatalf("monthsBetween(%s,%s) = %d, want %d", c.start, c.end, got, c.want)
		}
	}
}

func TestMonthRange(t *testing.T) {
	got := monthRange("2026-03-19", "2026-05-02")
	want := []string{"2026-03", "2026-04", "2026-05"}
	if len(got) != len(want) {
		t.Fatalf("monthRange = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("monthRange = %v, want %v", got, want)
		}
	}
}

// HRIS_LEAVE_REPORT_IT=1 go test ./internal/modules/leave -run TestBuildRecapReportIntegration -v
func TestBuildRecapReportIntegration(t *testing.T) {
	if os.Getenv("HRIS_LEAVE_REPORT_IT") != "1" {
		t.Skip("set HRIS_LEAVE_REPORT_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	periods, err := NewReadService(gdb).Periods()
	if err != nil || len(periods) == 0 {
		t.Skip("no periods")
	}
	period := periods[0]
	report, err := BuildRecapReport(gdb, &period, RecapFilter{PeriodID: period.ID})
	if err != nil {
		t.Fatalf("report: %v", err)
	}
	if len(report.Months) == 0 {
		t.Fatalf("months kosong")
	}
	if len(report.Employees) == 0 {
		t.Skip("no employees in scope")
	}
	for _, row := range report.Employees {
		if row.EmployeeID == 0 || row.Name == "" {
			t.Fatalf("row tidak lengkap: %+v", row)
		}
	}

	payload, err := buildRecapWorkbook(report, "PT Test", "", nil)
	if err != nil {
		t.Fatalf("workbook: %v", err)
	}
	if len(payload) == 0 {
		t.Fatal("workbook kosong")
	}
	xl, err := excelize.OpenReader(bytes.NewReader(payload))
	if err != nil {
		t.Fatalf("open workbook: %v", err)
	}
	defer xl.Close()
	idx, err := xl.GetSheetIndex("REKAP CUTI")
	if err != nil || idx < 0 {
		t.Fatalf("sheet REKAP CUTI tidak ada: %v", err)
	}

	var csvBuf bytes.Buffer
	if err := writeRecapCSV(&csvBuf, report); err != nil {
		t.Fatalf("csv: %v", err)
	}
	if !strings.Contains(csvBuf.String(), "NIP") || !strings.Contains(csvBuf.String(), report.Employees[0].Name) {
		t.Fatalf("csv tidak memuat header/nama: %.120s", csvBuf.String())
	}
}

// HRIS_LEAVE_REPORT_IT=1 go test ./internal/modules/leave -run TestBuildRecapReportOnlyEligibleIntegration -v
func TestBuildRecapReportOnlyEligibleIntegration(t *testing.T) {
	if os.Getenv("HRIS_LEAVE_REPORT_IT") != "1" {
		t.Skip("set HRIS_LEAVE_REPORT_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	period, err := NewReadService(gdb).ActivePeriod()
	if err != nil || period == nil {
		t.Skip("no active period")
	}
	report, err := BuildRecapReport(gdb, period, RecapFilter{PeriodID: period.ID})
	if err != nil {
		t.Fatalf("report: %v", err)
	}
	settings := NewLeaveSettings(gdb)
	ledger := NewLedger(gdb)
	rules := NewRuleService(gdb, settings, ledger)
	acc := NewAccrualService(gdb, settings, ledger, rules)
	var policy LeavePolicy
	if err := gdb.Table("leave_policies").
		Where("leave_type_id = (SELECT id FROM leave_types WHERE code = 'CT' AND deleted_at IS NULL) AND deleted_at IS NULL").
		Order("id").Take(&policy).Error; err != nil {
		t.Skip("no CT policy")
	}
	eligible := map[int64]bool{}
	for _, emp := range acc.eligibleEmployees(period, &policy, nil) {
		eligible[emp.ID] = true
	}
	for _, row := range report.Employees {
		if !eligible[row.EmployeeID] {
			t.Fatalf("laporan memuat karyawan yang belum berhak: employee=%d name=%s", row.EmployeeID, row.Name)
		}
	}
}
