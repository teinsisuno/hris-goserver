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

// TestPayPeriodActiveList checks the overlap rule used by the Daftar Karyawan
// page. Run with: HRIS_EMP_IT=1 go test ./internal/modules/employees -run TestPayPeriodActiveList -v
func TestPayPeriodActiveList(t *testing.T) {
	if os.Getenv("HRIS_EMP_IT") != "1" {
		t.Skip("set HRIS_EMP_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	h := &handler{deps: &core.Deps{DB: gdb, Cfg: cfg}}

	wbID, periodID, inside, after, inactive := seedPayPeriodScope(t, gdb)

	ids := func(query string) map[int64]bool {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/api/v1/employees?"+query, nil)
		rec := httptest.NewRecorder()
		h.index(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s -> %d %s", query, rec.Code, rec.Body.String())
		}
		var body struct {
			Data []struct {
				ID int64 `json:"id"`
			} `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode %s: %v", query, err)
		}
		out := map[int64]bool{}
		for _, row := range body.Data {
			out[row.ID] = true
		}
		return out
	}

	base := fmt.Sprintf("work_base_id=%d&pay_period_id=%d", wbID, periodID)

	active := ids(base + "&is_active=1")
	if !active[inside] || active[after] || active[inactive] {
		t.Errorf("active set = %v; want only %d", active, inside)
	}

	notActive := ids(base + "&is_active=0")
	if notActive[inside] || !notActive[after] || !notActive[inactive] {
		t.Errorf("inactive set = %v; want %d and %d", notActive, after, inactive)
	}

	everyone := ids(base)
	for _, id := range []int64{inside, after, inactive} {
		if !everyone[id] {
			t.Errorf("without is_active, employee %d missing from %v", id, everyone)
		}
	}

	// Across all work bases the predicate must not include a work_base term.
	// `search` keeps the fixture inside the first page of a shared database.
	allBases := ids(fmt.Sprintf("all_work_bases=1&pay_period_id=%d&is_active=1&search=IT+Pay+Period", periodID))
	if !allBases[inside] || allBases[after] {
		t.Errorf("all-work-bases active set = %v; want %d present and %d absent", allBases, inside, after)
	}

	// Without pay_period_id the old membership rule applies; these test
	// employees have no employee_period_members row, so none is active.
	legacy := ids(fmt.Sprintf("work_base_id=%d&is_active=1", wbID))
	if len(legacy) != 0 {
		t.Errorf("legacy active set = %v; want empty", legacy)
	}

	// The stat cards share applyFilters, so "Aktif" must follow the period too.
	statReq := httptest.NewRequest(http.MethodGet, "/api/v1/employees/stats?"+base+"&is_active=1", nil)
	statRec := httptest.NewRecorder()
	h.stats(statRec, statReq)
	if statRec.Code != http.StatusOK {
		t.Fatalf("stats -> %d %s", statRec.Code, statRec.Body.String())
	}
	var statBody struct {
		Data map[string]float64 `json:"data"`
	}
	if err := json.Unmarshal(statRec.Body.Bytes(), &statBody); err != nil {
		t.Fatalf("decode stats: %v", err)
	}
	if statBody.Data["total"] != 1 || statBody.Data["active"] != 1 {
		t.Errorf("stats total=%v active=%v; want 1 and 1", statBody.Data["total"], statBody.Data["active"])
	}

	req := httptest.NewRequest(http.MethodGet,
		fmt.Sprintf("/api/v1/employees?work_base_id=%d&pay_period_id=999999999&is_active=1", wbID), nil)
	rec := httptest.NewRecorder()
	h.index(rec, req)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("invalid pay_period_id -> %d; want 422", rec.Code)
	}

	for _, raw := range []string{"abc", "0", "-1"} {
		req := httptest.NewRequest(http.MethodGet,
			fmt.Sprintf("/api/v1/employees?work_base_id=%d&pay_period_id=%s&is_active=1", wbID, raw), nil)
		rec := httptest.NewRecorder()
		h.index(rec, req)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("pay_period_id=%s -> %d; want 422", raw, rec.Code)
		}
	}
}

func seedPayPeriodScope(t *testing.T, gdb *gorm.DB) (wbID, periodID, inside, after, inactive int64) {
	t.Helper()
	suffix := fmt.Sprintf("%06d", time.Now().UnixNano()%1000000)
	wbCode := "ITPP" + suffix
	periodName := "IT Pay Period " + suffix

	if err := gdb.Exec(`INSERT INTO work_bases (uuid, code, name, type, is_active, created_at, updated_at)
		VALUES (UUID(), ?, 'IT Pay Period WB', 'plant', 1, NOW(), NOW())`, wbCode).Error; err != nil {
		t.Fatalf("work base: %v", err)
	}
	gdb.Raw(`SELECT id FROM work_bases WHERE code = ?`, wbCode).Scan(&wbID)

	if err := gdb.Exec(`INSERT INTO pay_periods
		(uuid, name, period_year, period_month, status, start_date, end_date, is_split, created_at, updated_at)
		VALUES (UUID(), ?, 2099, 3, 'active', '2099-03-01', '2099-03-31', 0, NOW(), NOW())`, periodName).Error; err != nil {
		t.Fatalf("period: %v", err)
	}
	var periodUUID string
	gdb.Raw(`SELECT uuid FROM pay_periods WHERE name = ?`, periodName).Scan(&periodUUID)
	gdb.Raw(`SELECT id FROM pay_periods WHERE uuid = ?`, periodUUID).Scan(&periodID)

	insert := func(code, start, end string, flag int) int64 {
		if err := gdb.Exec(`INSERT INTO employees (uuid, employee_code, name, is_active, created_at, updated_at)
			VALUES (UUID(), ?, 'IT Pay Period Employee', 1, NOW(), NOW())`, code).Error; err != nil {
			t.Fatalf("employee %s: %v", code, err)
		}
		var empID int64
		gdb.Raw(`SELECT id FROM employees WHERE employee_code = ?`, code).Scan(&empID)
		endSQL := "NULL"
		if end != "" {
			endSQL = "'" + end + "'"
		}
		if err := gdb.Exec(fmt.Sprintf(`INSERT INTO employee_work_histories
			(uuid, employee_id, work_base_id, start_date, end_date, periode_aktif, created_at, updated_at)
			VALUES (UUID(), ?, ?, ?, %s, ?, NOW(), NOW())`, endSQL),
			empID, wbID, start, flag).Error; err != nil {
			t.Fatalf("work history %s: %v", code, err)
		}
		return empID
	}

	inside = insert("ITPI"+suffix, "2098-01-01", "2099-03-10", 1)
	after = insert("ITPA"+suffix, "2099-04-01", "", 1)
	// The canonical formula ignores periode_aktif; this fixture is inactive
	// because its end_date is before the period start + 1 day.
	inactive = insert("ITPN"+suffix, "2098-01-01", "2099-02-28", 0)

	t.Cleanup(func() {
		ids := []int64{inside, after, inactive}
		gdb.Exec(`DELETE FROM employee_work_histories WHERE employee_id IN ?`, ids)
		gdb.Exec(`DELETE FROM employees WHERE id IN ?`, ids)
		gdb.Exec(`DELETE FROM pay_periods WHERE id = ?`, periodID)
		gdb.Exec(`DELETE FROM work_bases WHERE id = ?`, wbID)
	})
	return wbID, periodID, inside, after, inactive
}

// TestPayPeriodDisplayRow checks that the Daftar Karyawan card data comes from
// the work history row active in the selected period, not the current row.
func TestPayPeriodDisplayRow(t *testing.T) {
	if os.Getenv("HRIS_EMP_IT") != "1" {
		t.Skip("set HRIS_EMP_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	h := &handler{deps: &core.Deps{DB: gdb, Cfg: cfg}}

	suffix := fmt.Sprintf("%06d", time.Now().UnixNano()%1000000)
	wbCode := "ITDR" + suffix
	empCode := "ITDRE" + suffix
	periodName := "IT Display Row " + suffix

	if err := gdb.Exec(`INSERT INTO work_bases (uuid, code, name, type, is_active, created_at, updated_at)
		VALUES (UUID(), ?, ?, 'plant', 1, NOW(), NOW())`, wbCode, "IT Display Row WB").Error; err != nil {
		t.Fatalf("work base: %v", err)
	}
	var wbID int64
	gdb.Raw(`SELECT id FROM work_bases WHERE code = ?`, wbCode).Scan(&wbID)

	if err := gdb.Exec(`INSERT INTO pay_periods
		(uuid, name, period_year, period_month, status, start_date, end_date, is_split, created_at, updated_at)
		VALUES (UUID(), ?, 2099, 7, 'active', '2099-07-01', '2099-07-31', 0, NOW(), NOW())
		ON DUPLICATE KEY UPDATE name=VALUES(name), start_date=VALUES(start_date), end_date=VALUES(end_date)`,
		periodName).Error; err != nil {
		t.Fatalf("period: %v", err)
	}
	var periodID int64
	gdb.Raw(`SELECT id FROM pay_periods WHERE period_year = 2099 AND period_month = 7`).Scan(&periodID)

	if err := gdb.Exec(`INSERT INTO employees (uuid, employee_code, nip, name, is_active, created_at, updated_at)
		VALUES (UUID(), ?, ?, ?, 1, NOW(), NOW())`, empCode, "NIP-"+empCode, "IT Display Row "+empCode).Error; err != nil {
		t.Fatalf("employee: %v", err)
	}
	var empID int64
	gdb.Raw(`SELECT id FROM employees WHERE employee_code = ?`, empCode).Scan(&empID)

	insert := func(contract, status, start, end, tenure string) {
		t.Helper()
		var endVal any
		if end != "" {
			endVal = end
		}
		if err := gdb.Exec(`INSERT INTO employee_work_histories
			(uuid, employee_id, work_base_id, contract_type, employment_status, start_date, end_date, tenure_start_date, periode_aktif, created_at, updated_at)
			VALUES (UUID(), ?, ?, ?, ?, ?, ?, ?, 0, NOW(), NOW())`,
			empID, wbID, contract, status, start, endVal, tenure).Error; err != nil {
			t.Fatalf("work history: %v", err)
		}
	}
	// Period row (June-July) and the current row (August onward). The card must
	// show the former when pay_period_id points at July.
	insert("pkwt", "contract", "2099-06-01", "2099-07-10", "2099-06-01")
	insert("pkwtt", "permanent", "2099-08-01", "", "2099-08-01")

	t.Cleanup(func() {
		gdb.Exec(`DELETE FROM employee_work_histories WHERE employee_id = ?`, empID)
		gdb.Exec(`DELETE FROM employees WHERE id = ?`, empID)
		gdb.Exec(`DELETE FROM pay_periods WHERE id = ?`, periodID)
		gdb.Exec(`DELETE FROM work_bases WHERE id = ?`, wbID)
	})

	req := httptest.NewRequest(http.MethodGet, fmt.Sprintf(
		"/api/v1/employees?work_base_id=%d&pay_period_id=%d&is_active=1", wbID, periodID), nil)
	rec := httptest.NewRecorder()
	h.index(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("index -> %d %s", rec.Code, rec.Body.String())
	}

	type row struct {
		ID               int64  `json:"id"`
		JoinDate         string `json:"join_date"`
		TenureStartDate  string `json:"tenure_start_date"`
		ContractType     string `json:"contract_type"`
		EmploymentStatus string `json:"employment_status"`
	}
	var body struct {
		Data []row `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	var found *row
	for i := range body.Data {
		if body.Data[i].ID == empID {
			found = &body.Data[i]
			break
		}
	}
	if found == nil {
		t.Fatalf("employee %d missing from %+v", empID, body.Data)
	}
	if found.JoinDate != "2099-06-01" || found.TenureStartDate != "2099-06-01" {
		t.Errorf("period row not used: join=%q tenure=%q, want 2099-06-01", found.JoinDate, found.TenureStartDate)
	}
	if found.ContractType != "pkwt" || found.EmploymentStatus != "contract" {
		t.Errorf("period row contract/status not used: contract=%q status=%q", found.ContractType, found.EmploymentStatus)
	}
}
