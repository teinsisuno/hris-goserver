package schedule

import (
	"database/sql"
	"fmt"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"hris/internal/config"
	"hris/internal/core"
	"hris/internal/db"
)

// HRIS_REPORT_IT=1 go test ./internal/modules/schedule -run 'TestUpsertRosterRowUnique|TestRosterUniqueIndexPresent' -v
func TestUpsertRosterRowUniqueKeepsOneRow(t *testing.T) {
	if os.Getenv("HRIS_REPORT_IT") != "1" {
		t.Skip("set HRIS_REPORT_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}

	var shiftIDs []int64
	gdb.Raw(`SELECT id FROM sch_shifts WHERE deleted_at IS NULL ORDER BY id LIMIT 2`).Scan(&shiftIDs)
	if len(shiftIDs) < 2 {
		t.Skip("butuh minimal 2 shift aktif")
	}

	code := fmt.Sprintf("IT-UP-%d", time.Now().UnixNano())
	if err := gdb.Exec(`INSERT INTO employees
		(uuid, employee_code, name, is_active, created_at, updated_at)
		VALUES (UUID(), ?, 'IT Upsert', 1, NOW(), NOW())`, code).Error; err != nil {
		t.Fatalf("insert employee: %v", err)
	}
	var empID int64
	gdb.Raw(`SELECT id FROM employees WHERE employee_code = ?`, code).Scan(&empID)
	if empID == 0 {
		t.Fatal("employee id not found")
	}
	t.Cleanup(func() {
		gdb.Exec(`DELETE FROM sch_employee_shift_rosters WHERE employee_id = ?`, empID)
		gdb.Exec(`DELETE FROM employees WHERE id = ?`, empID)
	})

	type rosterProbe struct {
		ID           int64          `gorm:"column:id"`
		ShiftID      sql.NullInt64  `gorm:"column:shift_id"`
		ExternalCode sql.NullString `gorm:"column:external_code"`
	}

	date := "2099-01-15"
	if err := upsertRosterRow(gdb, empID, date, map[string]any{
		"shift_id": shiftIDs[0], "external_code": "P", "work_pattern_type": "FIXED", "status": "scheduled",
	}); err != nil {
		t.Fatalf("upsert 1: %v", err)
	}
	var firstID int64
	gdb.Raw(`SELECT id FROM sch_employee_shift_rosters
		WHERE employee_id = ? AND date = ?`, empID, date).Scan(&firstID)
	if firstID == 0 {
		t.Fatal("roster id after upsert 1 tidak ditemukan")
	}
	if err := upsertRosterRow(gdb, empID, date, map[string]any{
		"shift_id": shiftIDs[1], "external_code": "S", "work_pattern_type": "FIXED", "status": "scheduled",
	}); err != nil {
		t.Fatalf("upsert 2: %v", err)
	}

	var rows []rosterProbe
	gdb.Raw(`SELECT id, shift_id, external_code FROM sch_employee_shift_rosters
		WHERE employee_id = ? AND date = ?`, empID, date).Scan(&rows)
	if len(rows) != 1 {
		t.Fatalf("roster rows = %d, want 1", len(rows))
	}
	if rows[0].ID != firstID {
		t.Fatalf("roster id berubah: %d -> %d", firstID, rows[0].ID)
	}
	if rows[0].ShiftID.Int64 != shiftIDs[1] || rows[0].ExternalCode.String != "S" {
		t.Fatalf("row = %+v, want shift=%d external=S", rows[0], shiftIDs[1])
	}
}

func TestRosterUniqueIndexPresent(t *testing.T) {
	if os.Getenv("HRIS_REPORT_IT") != "1" {
		t.Skip("set HRIS_REPORT_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	ok, err := db.RosterUniqueIndexPresent(gdb)
	if err != nil {
		t.Fatalf("check index: %v", err)
	}
	if !ok {
		t.Fatal("unique index sch_employee_shift_rosters_unique tidak ada")
	}
}

// HRIS_REPORT_IT=1 go test ./internal/modules/schedule -run TestOverrideRosterTwiceKeepsOneRow -v
func TestOverrideRosterTwiceKeepsOneRow(t *testing.T) {
	if os.Getenv("HRIS_REPORT_IT") != "1" {
		t.Skip("set HRIS_REPORT_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	h := &handler{deps: &core.Deps{DB: gdb}}

	var wbID int64
	gdb.Raw(`SELECT id FROM work_bases WHERE deleted_at IS NULL AND is_active = 1 ORDER BY id LIMIT 1`).Scan(&wbID)
	if wbID == 0 {
		t.Skip("tidak ada work base aktif")
	}

	nano := time.Now().UnixNano()
	periodName := fmt.Sprintf("IT-OV-PER-%d", nano)
	if err := gdb.Exec(`INSERT INTO pay_periods
		(uuid, name, period_year, period_month, status, start_date, end_date, is_split, created_at, updated_at)
		VALUES (UUID(), ?, 2099, 6, 'active', '2099-06-01', '2099-06-30', 0, NOW(), NOW())`, periodName).Error; err != nil {
		t.Fatalf("insert period: %v", err)
	}
	var periodID int64
	gdb.Raw(`SELECT id FROM pay_periods WHERE name = ?`, periodName).Scan(&periodID)
	t.Cleanup(func() { gdb.Exec(`DELETE FROM pay_periods WHERE id = ?`, periodID) })

	patCode := fmt.Sprintf("IT-OV-WP-%d", nano)
	if err := gdb.Exec(`INSERT INTO sch_work_patterns
		(uuid, code, name, employee_type, sat_type, created_at, updated_at)
		VALUES (UUID(), ?, 'IT Override Pattern', 'FIXED', 'off', NOW(), NOW())`, patCode).Error; err != nil {
		t.Fatalf("insert pattern: %v", err)
	}
	var patID int64
	gdb.Raw(`SELECT id FROM sch_work_patterns WHERE code = ?`, patCode).Scan(&patID)
	t.Cleanup(func() { gdb.Exec(`DELETE FROM sch_work_patterns WHERE id = ?`, patID) })

	insertShift := func(suffix, ext string) int64 {
		code := fmt.Sprintf("IT-OV-%s-%d", suffix, nano)
		if err := gdb.Exec(`INSERT INTO sch_shifts
			(uuid, work_pattern_id, code, name, external_code, is_weekend, is_active, created_at, updated_at)
			VALUES (UUID(), ?, ?, 'IT Override Shift', ?, 0, 1, NOW(), NOW())`, patID, code, ext).Error; err != nil {
			t.Fatalf("insert shift %s: %v", suffix, err)
		}
		var id int64
		gdb.Raw(`SELECT id FROM sch_shifts WHERE code = ?`, code).Scan(&id)
		t.Cleanup(func() { gdb.Exec(`DELETE FROM sch_shifts WHERE id = ?`, id) })
		return id
	}
	shiftA := insertShift("A", "P")
	shiftB := insertShift("B", "S")

	empCode := fmt.Sprintf("IT-OV-%d", nano)
	if err := gdb.Exec(`INSERT INTO employees
		(uuid, employee_code, name, is_active, created_at, updated_at)
		VALUES (UUID(), ?, 'IT Override', 1, NOW(), NOW())`, empCode).Error; err != nil {
		t.Fatalf("insert employee: %v", err)
	}
	var empID int64
	gdb.Raw(`SELECT id FROM employees WHERE employee_code = ?`, empCode).Scan(&empID)
	t.Cleanup(func() { gdb.Exec(`DELETE FROM employees WHERE id = ?`, empID) })

	if err := gdb.Exec(`INSERT INTO employee_period_members
		(uuid, employee_id, pay_period_id, work_base_id, created_at, updated_at)
		VALUES (UUID(), ?, ?, ?, NOW(), NOW())`, empID, periodID, wbID).Error; err != nil {
		t.Fatalf("insert membership: %v", err)
	}
	t.Cleanup(func() { gdb.Exec(`DELETE FROM employee_period_members WHERE employee_id = ?`, empID) })
	t.Cleanup(func() { gdb.Exec(`DELETE FROM sch_employee_shift_rosters WHERE employee_id = ?`, empID) })

	post := func(shiftID int64) *httptest.ResponseRecorder {
		body := fmt.Sprintf(`{"employee_id":%d,"date":"2099-06-10","shift_id":%d,"is_off":false,"work_base_id":%d}`,
			empID, shiftID, wbID)
		req := httptest.NewRequest("POST", "/api/schedule/roster/override", strings.NewReader(body))
		rec := httptest.NewRecorder()
		h.overrideRoster(rec, req)
		return rec
	}

	if rec := post(shiftA); rec.Code != 200 {
		t.Fatalf("override 1 status=%d body=%s", rec.Code, rec.Body.String())
	}
	var firstID int64
	gdb.Raw(`SELECT id FROM sch_employee_shift_rosters
		WHERE employee_id = ? AND date = '2099-06-10'`, empID).Scan(&firstID)
	if firstID == 0 {
		t.Fatal("roster row setelah override 1 tidak ditemukan")
	}
	if rec := post(shiftB); rec.Code != 200 {
		t.Fatalf("override 2 status=%d body=%s", rec.Code, rec.Body.String())
	}

	var rows []struct {
		ID      int64         `gorm:"column:id"`
		ShiftID sql.NullInt64 `gorm:"column:shift_id"`
	}
	gdb.Raw(`SELECT id, shift_id FROM sch_employee_shift_rosters
		WHERE employee_id = ? AND date = '2099-06-10'`, empID).Scan(&rows)
	if len(rows) != 1 {
		t.Fatalf("roster rows = %d, want 1", len(rows))
	}
	if rows[0].ID != firstID {
		t.Fatalf("roster id berubah setelah override: %d -> %d", firstID, rows[0].ID)
	}
	if rows[0].ShiftID.Int64 != shiftB {
		t.Fatalf("shift_id = %d, want %d", rows[0].ShiftID.Int64, shiftB)
	}
}
