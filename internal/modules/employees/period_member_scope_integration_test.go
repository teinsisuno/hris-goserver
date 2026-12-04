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

type periodScopeFixture struct {
	workBaseID, otherWorkBaseID, periodID           int64
	member, memberNoPlacement, nonMember, otherBase int64
}

func TestPeriodMemberScope(t *testing.T) {
	if os.Getenv("HRIS_EMP_IT") != "1" {
		t.Skip("set HRIS_EMP_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	h := &handler{deps: &core.Deps{DB: gdb, Cfg: cfg}}
	f := seedPeriodMemberScope(t, gdb)

	// Anggota periode di buku terpilih, termasuk yang penempatannya tidak
	// beririsan dengan periode (memberNoPlacement).
	got := getEmployeeIDs(t, h, fmt.Sprintf("work_base_id=%d&period_id=%d", f.workBaseID, f.periodID))
	if !sameIDSet(got, []int64{f.member, f.memberNoPlacement}) {
		t.Errorf("work-base scope ids = %v; want %v", got, []int64{f.member, f.memberNoPlacement})
	}

	// all_work_bases: keanggotaan lintas buku, non-anggota tetap hilang.
	got = getEmployeeIDs(t, h, fmt.Sprintf("all_work_bases=1&period_id=%d", f.periodID))
	if !sameIDSet(got, []int64{f.member, f.memberNoPlacement, f.otherBase}) {
		t.Errorf("all-work-bases scope ids = %v; want %v", got, []int64{f.member, f.memberNoPlacement, f.otherBase})
	}

	// Tanpa period_id perilaku lama: non-anggota yang ditempatkan di buku muncul.
	legacy := getEmployeeIDs(t, h, fmt.Sprintf("work_base_id=%d", f.workBaseID))
	if !legacy[f.nonMember] {
		t.Errorf("tanpa period_id, non-anggota hilang: %v", legacy)
	}

	// period_id tidak valid -> 422.
	for _, raw := range []string{"999999999", "abc", "0"} {
		req := httptest.NewRequest(http.MethodGet,
			fmt.Sprintf("/api/v1/employees?work_base_id=%d&period_id=%s", f.workBaseID, raw), nil)
		rec := httptest.NewRecorder()
		h.index(rec, req)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("period_id=%s -> %d; want 422", raw, rec.Code)
		}
	}
}

func getEmployeeIDs(t *testing.T, h *handler, query string) map[int64]bool {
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

func sameIDSet(got map[int64]bool, want []int64) bool {
	if len(got) != len(want) {
		return false
	}
	for _, id := range want {
		if !got[id] {
			return false
		}
	}
	return true
}

func seedPeriodMemberScope(t *testing.T, gdb *gorm.DB) periodScopeFixture {
	t.Helper()
	suffix := fmt.Sprintf("%06d", time.Now().UnixNano()%1000000)

	newWorkBase := func(code string) int64 {
		if err := gdb.Exec(`INSERT INTO work_bases (uuid, code, name, type, is_active, created_at, updated_at)
			VALUES (UUID(), ?, 'IT Scope WB', 'plant', 1, NOW(), NOW())`, code).Error; err != nil {
			t.Fatalf("work base %s: %v", code, err)
		}
		var id int64
		gdb.Raw(`SELECT id FROM work_bases WHERE code = ?`, code).Scan(&id)
		t.Cleanup(func() { gdb.Exec(`DELETE FROM work_bases WHERE id = ?`, id) })
		return id
	}
	wbA := newWorkBase("ITPS-A-" + suffix)
	wbB := newWorkBase("ITPS-B-" + suffix)

	periodName := "IT Period Scope " + suffix
	if err := gdb.Exec(`INSERT INTO pay_periods
		(uuid, name, period_year, period_month, status, start_date, end_date, is_split, created_at, updated_at)
		VALUES (UUID(), ?, 2099, 3, 'active', '2099-03-01', '2099-03-31', 0, NOW(), NOW())`, periodName).Error; err != nil {
		t.Fatalf("period: %v", err)
	}
	var periodID int64
	gdb.Raw(`SELECT id FROM pay_periods WHERE name = ?`, periodName).Scan(&periodID)
	t.Cleanup(func() { gdb.Exec(`DELETE FROM pay_periods WHERE id = ?`, periodID) })

	newEmployee := func(tag string) int64 {
		code := "ITPS-" + tag + "-" + suffix
		if err := gdb.Exec(`INSERT INTO employees (uuid, employee_code, name, is_active, created_at, updated_at)
			VALUES (UUID(), ?, 'IT Scope Employee', 1, NOW(), NOW())`, code).Error; err != nil {
			t.Fatalf("employee %s: %v", code, err)
		}
		var id int64
		gdb.Raw(`SELECT id FROM employees WHERE employee_code = ?`, code).Scan(&id)
		t.Cleanup(func() { gdb.Exec(`DELETE FROM employees WHERE id = ?`, id) })
		return id
	}
	addHistory := func(empID, wbID int64, start, end string) {
		endSQL := "NULL"
		if end != "" {
			endSQL = "'" + end + "'"
		}
		gdb.Exec(fmt.Sprintf(`INSERT INTO employee_work_histories
			(uuid, employee_id, work_base_id, start_date, end_date, periode_aktif, created_at, updated_at)
			VALUES (UUID(), ?, ?, ?, %s, 0, NOW(), NOW())`, endSQL), empID, wbID, start)
		t.Cleanup(func() { gdb.Exec(`DELETE FROM employee_work_histories WHERE employee_id = ?`, empID) })
	}
	addMember := func(empID, wbID int64) {
		gdb.Exec(`INSERT INTO employee_period_members
			(uuid, employee_id, pay_period_id, work_base_id, created_at, updated_at)
			VALUES (UUID(), ?, ?, ?, NOW(), NOW())`, empID, periodID, wbID)
		t.Cleanup(func() { gdb.Exec(`DELETE FROM employee_period_members WHERE employee_id = ?`, empID) })
	}

	f := periodScopeFixture{workBaseID: wbA, otherWorkBaseID: wbB, periodID: periodID}
	f.member = newEmployee("MEM")
	addHistory(f.member, wbA, "2098-01-01", "")
	addMember(f.member, wbA)

	// Penempatan mulai setelah periode berakhir, tetapi tetap anggota periode.
	f.memberNoPlacement = newEmployee("NPL")
	addHistory(f.memberNoPlacement, wbA, "2099-05-01", "")
	addMember(f.memberNoPlacement, wbA)

	// Punya penempatan di wbA, bukan anggota periode.
	f.nonMember = newEmployee("NON")
	addHistory(f.nonMember, wbA, "2098-01-01", "")

	// Anggota periode di buku lain.
	f.otherBase = newEmployee("OTB")
	addHistory(f.otherBase, wbB, "2098-01-01", "")
	addMember(f.otherBase, wbB)
	return f
}
