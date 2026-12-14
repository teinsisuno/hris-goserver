package employees

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"gorm.io/gorm"

	"hris/internal/config"
	"hris/internal/core"
	"hris/internal/db"
)

// TestPeriodCheckOptions is the development integration test for the dropdown
// options of the period-check page. Run with:
// HRIS_EMP_IT=1 go test ./internal/modules/employees -run TestPeriodCheckOptions -v
func TestPeriodCheckOptions(t *testing.T) {
	if os.Getenv("HRIS_EMP_IT") != "1" {
		t.Skip("set HRIS_EMP_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	h := &handler{deps: &core.Deps{DB: gdb, Cfg: cfg}}

	activeWB, inactiveWB, older, newer := seedPeriodCheckOptions(t, gdb)

	rec := httptest.NewRecorder()
	h.periodCheckOptions(rec, httptest.NewRequest(http.MethodGet, "/api/v1/employees/period-check/options", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}

	var body struct {
		Data struct {
			WorkBases []struct {
				ID   int64  `json:"id"`
				Code string `json:"code"`
				Name string `json:"name"`
			} `json:"work_bases"`
			Periods []struct {
				ID         int64  `json:"id"`
				Name       string `json:"name"`
				PeriodCode string `json:"period_code"`
				StartDate  string `json:"start_date"`
				EndDate    string `json:"end_date"`
			} `json:"periods"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v (%s)", err, rec.Body.String())
	}

	wbIndex := map[int64]int{}
	for i, wb := range body.Data.WorkBases {
		wbIndex[wb.ID] = i
	}
	if _, ok := wbIndex[activeWB]; !ok {
		t.Errorf("active work base %d missing from %+v", activeWB, body.Data.WorkBases)
	}
	if _, ok := wbIndex[inactiveWB]; ok {
		t.Errorf("inactive work base %d must not appear in %+v", inactiveWB, body.Data.WorkBases)
	}

	periodIndex := map[int64]int{}
	for i, p := range body.Data.Periods {
		periodIndex[p.ID] = i
	}
	newerIndex, okNewer := periodIndex[newer]
	olderIndex, okOlder := periodIndex[older]
	if !okNewer || !okOlder {
		t.Fatalf("periods %d/%d missing from %+v", older, newer, body.Data.Periods)
	}
	if newerIndex > olderIndex {
		t.Errorf("periods not ordered newest first: newer at %d, older at %d", newerIndex, olderIndex)
	}

	first := body.Data.Periods[0]
	if first.PeriodCode == "" || first.StartDate == "" || first.EndDate == "" {
		t.Errorf("period %+v has empty fields", first)
	}
	if first.PeriodCode[:8] != "PAY-2099" {
		t.Errorf("period_code = %q, want prefix PAY-2099", first.PeriodCode)
	}
}

// seedPeriodCheckOptions inserts two work bases and two 2099 pay periods. The
// pay periods are upserted because (period_year, period_month) is unique and a
// previous failed run may have left them behind.
func seedPeriodCheckOptions(t *testing.T, gdb *gorm.DB) (activeWB, inactiveWB, older, newer int64) {
	t.Helper()
	suffix := fmt.Sprintf("%06d", time.Now().UnixNano()%1000000)

	insertWB := func(code string, active int) int64 {
		t.Helper()
		if err := gdb.Exec(`INSERT INTO work_bases (uuid, code, name, type, is_active, created_at, updated_at)
			VALUES (UUID(), ?, ?, 'plant', ?, NOW(), NOW())`, code, "IT Period Check "+code, active).Error; err != nil {
			t.Fatalf("work base %s: %v", code, err)
		}
		var id int64
		gdb.Raw(`SELECT id FROM work_bases WHERE code = ?`, code).Scan(&id)
		return id
	}
	activeWB = insertWB("ITPCA"+suffix, 1)
	inactiveWB = insertWB("ITPCI"+suffix, 0)

	upsertPeriod := func(year, month int, start, end string) int64 {
		t.Helper()
		name := fmt.Sprintf("IT Period Check %d-%02d %s", year, month, suffix)
		if err := gdb.Exec(`INSERT INTO pay_periods
			(uuid, name, period_year, period_month, status, start_date, end_date, is_split, created_at, updated_at)
			VALUES (UUID(), ?, ?, ?, 'active', ?, ?, 0, NOW(), NOW())
			ON DUPLICATE KEY UPDATE name=VALUES(name), start_date=VALUES(start_date), end_date=VALUES(end_date)`,
			name, year, month, start, end).Error; err != nil {
			t.Fatalf("period %d-%02d: %v", year, month, err)
		}
		var id int64
		gdb.Raw(`SELECT id FROM pay_periods WHERE period_year = ? AND period_month = ?`, year, month).Scan(&id)
		return id
	}
	older = upsertPeriod(2099, 1, "2099-01-01", "2099-01-31")
	newer = upsertPeriod(2099, 2, "2099-02-01", "2099-02-28")

	t.Cleanup(func() {
		gdb.Exec(`DELETE FROM work_bases WHERE id IN ?`, []int64{activeWB, inactiveWB})
		gdb.Exec(`DELETE FROM pay_periods WHERE id IN ?`, []int64{older, newer})
	})
	return activeWB, inactiveWB, older, newer
}

// TestPeriodCheckData covers the canonical "active in period" formula and the
// Karyawan Periode membership list. Run with:
// HRIS_EMP_IT=1 go test ./internal/modules/employees -run TestPeriodCheckData -v
func TestPeriodCheckData(t *testing.T) {
	if os.Getenv("HRIS_EMP_IT") != "1" {
		t.Skip("set HRIS_EMP_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	h := &handler{deps: &core.Deps{DB: gdb, Cfg: cfg}}
	f := seedPeriodCheckData(t, gdb)

	type activeRow struct {
		EmployeeID        int64  `json:"employee_id"`
		EmployeeCode      string `json:"employee_code"`
		NIP               string `json:"nip"`
		Name              string `json:"name"`
		ContractType      string `json:"contract_type"`
		ContractTypeLabel string `json:"contract_type_label"`
		StartDate         string `json:"start_date"`
		EndDate           string `json:"end_date"`
		TenureStartDate   string `json:"tenure_start_date"`
		WorkBaseID        int64  `json:"work_base_id"`
	}
	type memberRow struct {
		EmployeeID   int64  `json:"employee_id"`
		EmployeeCode string `json:"employee_code"`
		NIP          string `json:"nip"`
		Name         string `json:"name"`
	}
	type result struct {
		active      []activeRow
		members     []memberRow
		activeByID  map[int64]activeRow
		membersByID map[int64]memberRow
	}

	fetch := func(wbID, periodID int64) result {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, fmt.Sprintf(
			"/api/v1/employees/period-check?work_base_id=%d&pay_period_id=%d", wbID, periodID), nil)
		rec := httptest.NewRecorder()
		h.periodCheck(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET work_base=%d period=%d -> %d %s", wbID, periodID, rec.Code, rec.Body.String())
		}
		var body struct {
			Data struct {
				Active  []activeRow `json:"active"`
				Members []memberRow `json:"members"`
			} `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode: %v (%s)", err, rec.Body.String())
		}
		out := result{
			active:      body.Data.Active,
			members:     body.Data.Members,
			activeByID:  map[int64]activeRow{},
			membersByID: map[int64]memberRow{},
		}
		for _, row := range body.Data.Active {
			out.activeByID[row.EmployeeID] = row
		}
		for _, row := range body.Data.Members {
			out.membersByID[row.EmployeeID] = row
		}
		return out
	}

	p := fetch(f.wbA, f.periodP)

	// Exactly one row per employee: a broken NOT EXISTS would return both
	// overlapping rows and the map below would silently collapse them.
	if len(p.active) != 8 {
		t.Errorf("active rows = %d, want 8 (hl, pkwt, activeonly, overlap, actualend, nullmember, moved, endsAfterStart); got %+v", len(p.active), p.active)
	}
	if len(p.activeByID) != len(p.active) {
		t.Errorf("duplicate employee rows in active: %d rows, %d unique", len(p.active), len(p.activeByID))
	}
	if len(p.members) != 2 {
		t.Errorf("members = %d, want 2 (pkwt, memberonly); got %+v", len(p.members), p.members)
	}

	hl, ok := p.activeByID[f.hl]
	if !ok {
		t.Fatalf("hl missing from active: %+v", p.active)
	}
	if hl.TenureStartDate != "" {
		t.Errorf("hl tenure = %q, want empty", hl.TenureStartDate)
	}
	if hl.ContractType != "harian_lepas" {
		t.Errorf("hl contract = %q, want harian_lepas", hl.ContractType)
	}

	pkwt, ok := p.activeByID[f.pkwt]
	if !ok {
		t.Fatalf("pkwt missing from active: %+v", p.active)
	}
	if pkwt.StartDate != "2099-05-11" || pkwt.TenureStartDate != "2099-05-11" || pkwt.ContractType != "pkwt" {
		t.Errorf("pkwt row = %+v, want PKWT 2099-05-11/2099-05-11", pkwt)
	}

	if _, ok := p.activeByID[f.activeonly]; !ok {
		t.Errorf("activeonly missing from active")
	}
	if ae, ok := p.activeByID[f.actualend]; !ok {
		t.Errorf("actualend must be active in period P")
	} else if ae.EndDate != "2099-05-10" {
		t.Errorf("actualend displayed end = %q, want actual_end 2099-05-10", ae.EndDate)
	}
	if moved, ok := p.activeByID[f.moved]; !ok {
		t.Errorf("moved missing from work base A active rows")
	} else if moved.StartDate != "2099-05-01" {
		t.Errorf("moved A start = %q, want 2099-05-01", moved.StartDate)
	}
	if _, ok := p.activeByID[f.endsOnStart]; ok {
		t.Errorf("endsOnStart (end_date == period start) must not be active")
	}
	if _, ok := p.activeByID[f.endsAfterStart]; !ok {
		t.Errorf("endsAfterStart (end_date == period start + 1 day) must be active")
	}
	if _, ok := p.activeByID[f.memberonly]; ok {
		t.Errorf("memberonly must not be active in period P")
	}
	if _, ok := p.activeByID[f.otherwb]; ok {
		t.Errorf("otherwb must not appear under work base A")
	}
	overlapRows := 0
	for _, row := range p.active {
		if row.EmployeeID == f.overlap {
			overlapRows++
		}
	}
	if overlapRows != 1 {
		t.Errorf("overlap rows = %d, want exactly 1", overlapRows)
	}
	overlap, ok := p.activeByID[f.overlap]
	if !ok {
		t.Fatalf("overlap missing from active")
	}
	if overlap.StartDate != "2099-05-15" {
		t.Errorf("overlap selected start = %q, want 2099-05-15", overlap.StartDate)
	}

	if _, ok := p.membersByID[f.pkwt]; !ok {
		t.Errorf("pkwt missing from members")
	}
	if _, ok := p.membersByID[f.memberonly]; !ok {
		t.Errorf("memberonly missing from members")
	}
	if _, ok := p.membersByID[f.activeonly]; ok {
		t.Errorf("activeonly must not be a member")
	}
	if _, ok := p.membersByID[f.nullmember]; ok {
		t.Errorf("nullmember (work_base_id NULL) must not appear in work-base members")
	}

	q := fetch(f.wbA, f.periodQ)
	if _, ok := q.activeByID[f.actualend]; ok {
		t.Errorf("actualend must not be active after actual_end")
	}

	b := fetch(f.wbB, f.periodP)
	if _, ok := b.activeByID[f.otherwb]; !ok {
		t.Errorf("otherwb missing from work base B active rows")
	}
	if moved, ok := b.activeByID[f.moved]; !ok {
		t.Errorf("moved missing from work base B active rows")
	} else if moved.StartDate != "2099-05-16" {
		t.Errorf("moved B start = %q, want 2099-05-16", moved.StartDate)
	}

	for _, raw := range []string{
		"/api/v1/employees/period-check",
		fmt.Sprintf("/api/v1/employees/period-check?work_base_id=%d", f.wbA),
		fmt.Sprintf("/api/v1/employees/period-check?pay_period_id=%d", f.periodP),
		fmt.Sprintf("/api/v1/employees/period-check?work_base_id=999999999&pay_period_id=%d", f.periodP),
		fmt.Sprintf("/api/v1/employees/period-check?work_base_id=%d&pay_period_id=999999999", f.wbA),
	} {
		rec := httptest.NewRecorder()
		h.periodCheck(rec, httptest.NewRequest(http.MethodGet, raw, nil))
		if rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s -> %d, want 422", raw, rec.Code)
		}
	}
}

type periodCheckFixtures struct {
	wbA, wbB, periodP, periodQ                           int64
	hl, pkwt, memberonly, activeonly, overlap, actualend int64
	otherwb, nullmember, moved                           int64
	endsOnStart, endsAfterStart                          int64
}

func seedPeriodCheckData(t *testing.T, gdb *gorm.DB) periodCheckFixtures {
	t.Helper()
	var f periodCheckFixtures
	suffix := fmt.Sprintf("%06d", time.Now().UnixNano()%1000000)

	insertWB := func(code string) int64 {
		t.Helper()
		if err := gdb.Exec(`INSERT INTO work_bases (uuid, code, name, type, is_active, created_at, updated_at)
			VALUES (UUID(), ?, ?, 'plant', 1, NOW(), NOW())`, code, "IT Period Check "+code).Error; err != nil {
			t.Fatalf("work base %s: %v", code, err)
		}
		var id int64
		gdb.Raw(`SELECT id FROM work_bases WHERE code = ?`, code).Scan(&id)
		return id
	}
	f.wbA = insertWB("ITPDA" + suffix)
	f.wbB = insertWB("ITPDB" + suffix)

	upsertPeriod := func(year, month int, start, end string) int64 {
		t.Helper()
		name := fmt.Sprintf("IT Period Check Data %d-%02d %s", year, month, suffix)
		if err := gdb.Exec(`INSERT INTO pay_periods
			(uuid, name, period_year, period_month, status, start_date, end_date, is_split, created_at, updated_at)
			VALUES (UUID(), ?, ?, ?, 'active', ?, ?, 0, NOW(), NOW())
			ON DUPLICATE KEY UPDATE name=VALUES(name), start_date=VALUES(start_date), end_date=VALUES(end_date)`,
			name, year, month, start, end).Error; err != nil {
			t.Fatalf("period %d-%02d: %v", year, month, err)
		}
		var id int64
		gdb.Raw(`SELECT id FROM pay_periods WHERE period_year = ? AND period_month = ?`, year, month).Scan(&id)
		return id
	}
	f.periodP = upsertPeriod(2099, 5, "2099-05-01", "2099-05-31")
	f.periodQ = upsertPeriod(2099, 6, "2099-06-01", "2099-06-30")

	insertEmployee := func(code string) int64 {
		t.Helper()
		if err := gdb.Exec(`INSERT INTO employees (uuid, employee_code, nip, name, is_active, created_at, updated_at)
			VALUES (UUID(), ?, ?, ?, 1, NOW(), NOW())`, code, "NIP-"+code, "IT Period Check "+code).Error; err != nil {
			t.Fatalf("employee %s: %v", code, err)
		}
		var id int64
		gdb.Raw(`SELECT id FROM employees WHERE employee_code = ?`, code).Scan(&id)
		return id
	}
	insertHistory := func(empID, wbID int64, contract, start, end, actualEnd, tenure string) {
		t.Helper()
		nullable := func(v string) any {
			if v == "" {
				return nil
			}
			return v
		}
		if err := gdb.Exec(`INSERT INTO employee_work_histories
			(uuid, employee_id, work_base_id, contract_type, start_date, end_date, actual_end, tenure_start_date, periode_aktif, created_at, updated_at)
			VALUES (UUID(), ?, ?, ?, ?, ?, ?, ?, 0, NOW(), NOW())`,
			empID, wbID, contract, start, nullable(end), nullable(actualEnd), nullable(tenure)).Error; err != nil {
			t.Fatalf("work history employee=%d: %v", empID, err)
		}
	}
	addMember := func(empID, periodID int64, wbID any) {
		t.Helper()
		if err := gdb.Exec(`INSERT INTO employee_period_members
			(uuid, employee_id, pay_period_id, work_base_id, created_at, updated_at)
			VALUES (UUID(), ?, ?, ?, NOW(), NOW())`, empID, periodID, wbID).Error; err != nil {
			t.Fatalf("membership employee=%d: %v", empID, err)
		}
	}

	f.hl = insertEmployee("ITPDHL" + suffix)
	insertHistory(f.hl, f.wbA, "harian_lepas", "2099-05-01", "2099-05-31", "", "2099-05-01")

	f.pkwt = insertEmployee("ITPDPK" + suffix)
	insertHistory(f.pkwt, f.wbA, "harian_lepas", "2099-05-01", "2099-05-10", "", "2099-05-01")
	insertHistory(f.pkwt, f.wbA, "pkwt", "2099-05-11", "", "", "2099-05-11")
	addMember(f.pkwt, f.periodP, f.wbA)

	f.memberonly = insertEmployee("ITPDMO" + suffix)
	insertHistory(f.memberonly, f.wbA, "pkwt", "2099-06-01", "", "", "2099-06-01")
	addMember(f.memberonly, f.periodP, f.wbA)

	f.activeonly = insertEmployee("ITPDAO" + suffix)
	insertHistory(f.activeonly, f.wbA, "pkwt", "2099-05-05", "2099-05-06", "", "2099-05-05")

	f.overlap = insertEmployee("ITPDOV" + suffix)
	insertHistory(f.overlap, f.wbA, "pkwt", "2099-05-01", "2099-05-31", "", "2099-05-01")
	insertHistory(f.overlap, f.wbA, "pkwt", "2099-05-15", "2099-05-20", "", "2099-05-15")

	f.actualend = insertEmployee("ITPDAE" + suffix)
	insertHistory(f.actualend, f.wbA, "pkwt", "2099-05-01", "2099-06-30", "2099-05-10", "2099-05-01")

	f.moved = insertEmployee("ITPDMV" + suffix)
	insertHistory(f.moved, f.wbA, "pkwt", "2099-05-01", "2099-05-15", "", "2099-05-01")
	insertHistory(f.moved, f.wbB, "pkwt", "2099-05-16", "2099-05-31", "", "2099-05-16")

	// Period P starts 2099-05-01. Ending exactly on the start date is not
	// active; ending the next day is active.
	f.endsOnStart = insertEmployee("ITPDES" + suffix)
	insertHistory(f.endsOnStart, f.wbA, "pkwt", "2099-04-01", "2099-05-01", "", "2099-04-01")

	f.endsAfterStart = insertEmployee("ITPDEA" + suffix)
	insertHistory(f.endsAfterStart, f.wbA, "pkwt", "2099-04-01", "2099-05-02", "", "2099-04-01")

	f.otherwb = insertEmployee("ITPDOW" + suffix)
	insertHistory(f.otherwb, f.wbB, "pkwt", "2099-05-01", "", "", "2099-05-01")

	f.nullmember = insertEmployee("ITPDNM" + suffix)
	insertHistory(f.nullmember, f.wbA, "pkwt", "2099-05-01", "", "", "2099-05-01")
	addMember(f.nullmember, f.periodP, nil)

	empIDs := []int64{f.hl, f.pkwt, f.memberonly, f.activeonly, f.overlap, f.actualend, f.otherwb, f.nullmember, f.moved, f.endsOnStart, f.endsAfterStart}
	t.Cleanup(func() {
		gdb.Exec(`DELETE FROM employee_period_members WHERE employee_id IN ?`, empIDs)
		gdb.Exec(`DELETE FROM employee_work_histories WHERE employee_id IN ?`, empIDs)
		gdb.Exec(`DELETE FROM employees WHERE id IN ?`, empIDs)
		gdb.Exec(`DELETE FROM pay_periods WHERE id IN ?`, []int64{f.periodP, f.periodQ})
		gdb.Exec(`DELETE FROM work_bases WHERE id IN ?`, []int64{f.wbA, f.wbB})
	})
	return f
}
