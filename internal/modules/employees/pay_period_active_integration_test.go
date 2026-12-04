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
	inactive = insert("ITPN"+suffix, "2098-01-01", "", 0)

	t.Cleanup(func() {
		ids := []int64{inside, after, inactive}
		gdb.Exec(`DELETE FROM employee_work_histories WHERE employee_id IN ?`, ids)
		gdb.Exec(`DELETE FROM employees WHERE id IN ?`, ids)
		gdb.Exec(`DELETE FROM pay_periods WHERE id = ?`, periodID)
		gdb.Exec(`DELETE FROM work_bases WHERE id = ?`, wbID)
	})
	return wbID, periodID, inside, after, inactive
}
