package employeedata

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"hris/internal/config"
	"hris/internal/core"
	"hris/internal/db"
)

// Sumber karyawan papan grouping dibatasi periode payroll: start_date paling
// awal riwayat kerja karyawan harus on/before end_date periode.
func TestGroupingIndexFiltersEmployeesByPeriodStartDate(t *testing.T) {
	if os.Getenv("HRIS_EMP_IT") != "1" {
		t.Skip("set HRIS_EMP_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	h := &handler{deps: &core.Deps{DB: gdb, Cfg: cfg}}
	now := time.Now().Format("2006-01-02 15:04:05")
	suffix := time.Now().UnixNano()
	tag := fmt.Sprintf("%06d", suffix%1000000)
	year := 2100 + int(suffix%90)
	month := int(suffix%12) + 1
	periodCode := fmt.Sprintf("%04d-%02d", year, month)
	periodStart := fmt.Sprintf("%04d-%02d-01", year, month)
	periodEnd := fmt.Sprintf("%04d-%02d-28", year, month)
	nextMonthYear, nextMonth := year, month+1
	if nextMonth > 12 {
		nextMonth = 1
		nextMonthYear++
	}
	lateStart := fmt.Sprintf("%04d-%02d-01", nextMonthYear, nextMonth)

	wbCode := "ZP" + tag
	if err := gdb.Exec(`INSERT INTO work_bases (uuid, code, name, type, is_active, created_at, updated_at)
		VALUES (?, ?, 'ZZ Period WB', 'branch', 1, ?, ?)`, uuid4(), wbCode, now, now).Error; err != nil {
		t.Fatalf("insert work base: %v", err)
	}
	var wbID int64
	gdb.Raw(`SELECT id FROM work_bases WHERE code = ?`, wbCode).Scan(&wbID)

	if err := gdb.Exec(`INSERT INTO pay_periods
		(uuid, name, period_year, period_month, status, start_date, end_date, created_at, updated_at)
		VALUES (?, ?, ?, ?, 'active', ?, ?, ?, ?)`,
		uuid4(), fmt.Sprintf("ZZ Period %s", periodCode), year, month,
		periodStart, periodEnd, now, now).Error; err != nil {
		t.Fatalf("insert period: %v", err)
	}
	var periodID int64
	gdb.Raw(`SELECT id FROM pay_periods WHERE period_year = ? AND period_month = ?`, year, month).Scan(&periodID)

	type seeded struct {
		empID     int64
		startDate string
	}
	seeds := []seeded{}
	for i, startDate := range []string{periodStart, lateStart} {
		code := fmt.Sprintf("ZPE%d%s", i, tag)
		nip := fmt.Sprintf("96%d%d", suffix%1000000, i)
		if err := gdb.Exec(`INSERT INTO employees (uuid, employee_code, nip, name, is_active, created_at, updated_at)
			VALUES (?, ?, ?, ?, 1, ?, ?)`,
			uuid4(), code, nip, fmt.Sprintf("ZZ Period Employee %d", i), now, now).Error; err != nil {
			t.Fatalf("insert employee: %v", err)
		}
		var empID int64
		gdb.Raw(`SELECT id FROM employees WHERE employee_code = ?`, code).Scan(&empID)
		if err := gdb.Exec(`INSERT INTO employee_work_histories
			(uuid, employee_id, work_base_id, start_date, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?)`,
			uuid4(), empID, wbID, startDate, now, now).Error; err != nil {
			t.Fatalf("insert work history: %v", err)
		}
		seeds = append(seeds, seeded{empID: empID, startDate: startDate})
	}
	t.Cleanup(func() {
		for _, s := range seeds {
			gdb.Exec(`DELETE FROM employee_work_histories WHERE employee_id = ?`, s.empID)
			gdb.Exec(`DELETE FROM employees WHERE id = ?`, s.empID)
		}
		gdb.Exec(`DELETE FROM pay_periods WHERE id = ?`, periodID)
		gdb.Exec(`DELETE FROM work_bases WHERE id = ?`, wbID)
	})

	req := httptest.NewRequest(http.MethodGet,
		fmt.Sprintf("/api/v1/employees/grouping?work_base_id=%d&period=%s", wbID, periodCode), nil)
	rec := httptest.NewRecorder()
	h.groupingIndex(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Data struct {
			Period struct {
				Code string `json:"code"`
			} `json:"period"`
			Periods []struct {
				Code string `json:"code"`
			} `json:"periods"`
			Employees []struct {
				ID int64 `json:"id"`
			} `json:"employees"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.Data.Period.Code != periodCode {
		t.Fatalf("period.code = %q, want %q", resp.Data.Period.Code, periodCode)
	}
	if len(resp.Data.Periods) == 0 {
		t.Fatalf("periods is empty")
	}
	got := map[int64]bool{}
	for _, e := range resp.Data.Employees {
		got[e.ID] = true
	}
	if !got[seeds[0].empID] {
		t.Fatalf("employee with start_date %s should appear in period %s", seeds[0].startDate, periodCode)
	}
	if got[seeds[1].empID] {
		t.Fatalf("employee with start_date %s should not appear in period %s (end %s)",
			seeds[1].startDate, periodCode, periodEnd)
	}
}
