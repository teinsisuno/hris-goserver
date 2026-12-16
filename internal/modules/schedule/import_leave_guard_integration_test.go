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

// HRIS_REPORT_IT=1 go test ./internal/modules/schedule -run TestImportRosterSkipsLeavePermit -v
func TestImportRosterSkipsLeavePermit(t *testing.T) {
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
	periodName := fmt.Sprintf("IT-LV-PER-%d", nano)
	if err := gdb.Exec(`INSERT INTO pay_periods
		(uuid, name, period_year, period_month, status, start_date, end_date, is_split, created_at, updated_at)
		VALUES (UUID(), ?, 2099, 5, 'active', '2099-05-01', '2099-05-31', 0, NOW(), NOW())`, periodName).Error; err != nil {
		t.Fatalf("insert period: %v", err)
	}
	var periodID int64
	gdb.Raw(`SELECT id FROM pay_periods WHERE name = ?`, periodName).Scan(&periodID)
	t.Cleanup(func() { gdb.Exec(`DELETE FROM pay_periods WHERE id = ?`, periodID) })

	patCode := fmt.Sprintf("IT-LV-WP-%d", nano)
	if err := gdb.Exec(`INSERT INTO sch_work_patterns
		(uuid, code, name, employee_type, sat_type, created_at, updated_at)
		VALUES (UUID(), ?, 'IT Leave Pattern', 'FIXED', 'off', NOW(), NOW())`, patCode).Error; err != nil {
		t.Fatalf("insert pattern: %v", err)
	}
	var patID int64
	gdb.Raw(`SELECT id FROM sch_work_patterns WHERE code = ?`, patCode).Scan(&patID)
	t.Cleanup(func() { gdb.Exec(`DELETE FROM sch_work_patterns WHERE id = ?`, patID) })

	shiftCode := fmt.Sprintf("IT-LV-SH-%d", nano)
	if err := gdb.Exec(`INSERT INTO sch_shifts
		(uuid, work_pattern_id, code, name, external_code, is_weekend, is_active, created_at, updated_at)
		VALUES (UUID(), ?, ?, 'IT Leave Shift', 'P', 0, 1, NOW(), NOW())`, patID, shiftCode).Error; err != nil {
		t.Fatalf("insert shift: %v", err)
	}
	var shiftID int64
	gdb.Raw(`SELECT id FROM sch_shifts WHERE code = ?`, shiftCode).Scan(&shiftID)
	t.Cleanup(func() { gdb.Exec(`DELETE FROM sch_shifts WHERE id = ?`, shiftID) })

	nip := fmt.Sprintf("IT-LV-%d", nano)
	if err := gdb.Exec(`INSERT INTO employees
		(uuid, nip, employee_code, name, is_active, created_at, updated_at)
		VALUES (UUID(), ?, ?, 'IT Leave', 1, NOW(), NOW())`, nip, nip).Error; err != nil {
		t.Fatalf("insert employee: %v", err)
	}
	var empID int64
	gdb.Raw(`SELECT id FROM employees WHERE nip = ?`, nip).Scan(&empID)
	t.Cleanup(func() { gdb.Exec(`DELETE FROM employees WHERE id = ?`, empID) })

	if err := gdb.Exec(`INSERT INTO employee_period_members
		(uuid, employee_id, pay_period_id, work_base_id, created_at, updated_at)
		VALUES (UUID(), ?, ?, ?, NOW(), NOW())`, empID, periodID, wbID).Error; err != nil {
		t.Fatalf("insert membership: %v", err)
	}
	t.Cleanup(func() { gdb.Exec(`DELETE FROM employee_period_members WHERE employee_id = ?`, empID) })

	if err := gdb.Exec(`INSERT INTO sch_employee_shift_rosters
		(uuid, employee_id, shift_id, work_pattern_id, date, shift_code, work_pattern_type, external_code,
		 is_holiday, is_leave, is_permit, status, source, created_at, updated_at)
		VALUES (UUID(), ?, ?, ?, '2099-05-02', ?, 'FIXED', 'CT', 0, 1, 0, 'scheduled', 'leave', NOW(), NOW())`,
		empID, shiftID, patID, shiftCode).Error; err != nil {
		t.Fatalf("insert leave row: %v", err)
	}
	t.Cleanup(func() { gdb.Exec(`DELETE FROM sch_employee_shift_rosters WHERE employee_id = ?`, empID) })

	p, ok := h.periodForDate("2099-05-02")
	if !ok {
		t.Fatal("periodForDate 2099-05-02 tidak ditemukan")
	}

	rows := [][]string{
		{"JUDUL"},
		{"NIP", "NAMA LENGKAP", "WP", "1", "2", "3"},
		{nip, "IT Leave", patCode, "P", "ML", "P"},
	}
	_, _, errs := h.importRosterRows(httptest.NewRecorder(), p, &wbID, rows, 0)
	if len(errs) > 0 {
		// Sel cuti/izin harus dilewati sehingga kode ML tidak menghasilkan error.
		for _, e := range errs {
			if strings.Contains(e, "ML") || strings.Contains(e, "Kode") {
				t.Fatalf("unexpected import error: %v", e)
			}
		}
	}

	type leaveProbe struct {
		ShiftID      sql.NullInt64  `gorm:"column:shift_id"`
		ExternalCode sql.NullString `gorm:"column:external_code"`
		IsLeave      bool           `gorm:"column:is_leave"`
		LeaveID      sql.NullInt64  `gorm:"column:leave_id"`
	}
	var leaveRow leaveProbe
	gdb.Raw(`SELECT shift_id, external_code, is_leave, leave_id
		FROM sch_employee_shift_rosters WHERE employee_id = ? AND date = '2099-05-02'`, empID).Scan(&leaveRow)
	if !leaveRow.IsLeave || leaveRow.ExternalCode.String != "CT" || leaveRow.ShiftID.Int64 != shiftID {
		t.Fatalf("baris cuti berubah: %+v", leaveRow)
	}

	for _, date := range []string{"2099-05-01", "2099-05-03"} {
		var n int
		gdb.Raw(`SELECT COUNT(*) FROM sch_employee_shift_rosters
			WHERE employee_id = ? AND date = ? AND deleted_at IS NULL`, empID, date).Scan(&n)
		if n != 1 {
			t.Fatalf("baris %s = %d, want 1", date, n)
		}
		var probe struct {
			ExternalCode sql.NullString `gorm:"column:external_code"`
			ShiftID      sql.NullInt64  `gorm:"column:shift_id"`
		}
		gdb.Raw(`SELECT external_code, shift_id FROM sch_employee_shift_rosters
			WHERE employee_id = ? AND date = ? AND deleted_at IS NULL`, empID, date).Scan(&probe)
		if probe.ExternalCode.String != "P" || probe.ShiftID.Int64 != shiftID {
			t.Fatalf("baris %s = ext %q shift %d, want P/%d", date, probe.ExternalCode.String, probe.ShiftID.Int64, shiftID)
		}
	}
}
