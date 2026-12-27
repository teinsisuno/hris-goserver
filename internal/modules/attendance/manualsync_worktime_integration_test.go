package attendance

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type worktimeFixture struct {
	periodID, workBaseID      int64
	selected, other, outsider int64
	groupMember               int64
	groupCode, date           string
	patternID, shiftID        int64
}

func seedWorktimeFixture(t *testing.T, gdb *gorm.DB) worktimeFixture {
	t.Helper()
	// The development database holds real manual-sync settings (templates,
	// tolerances). Back them up, run the test with defaults, then restore.
	page := "manual-sync"
	backup := backupAttendanceConfigs(t, gdb, page)
	if err := gdb.Exec(`DELETE FROM attendance_configs WHERE page = ?`, page).Error; err != nil {
		t.Fatalf("reset manual-sync config: %v", err)
	}
	t.Cleanup(func() { restoreAttendanceConfigs(t, gdb, []string{page}, backup) })

	suffix := fmt.Sprintf("%06d", time.Now().UnixNano()%1000000)

	wbCode := "ITWT" + suffix
	if err := gdb.Exec(`INSERT INTO work_bases (uuid, code, name, type, is_active, created_at, updated_at)
		VALUES (UUID(), ?, 'IT WT WB', 'plant', 1, NOW(), NOW())`, wbCode).Error; err != nil {
		t.Fatalf("work base: %v", err)
	}
	var wbID int64
	gdb.Raw(`SELECT id FROM work_bases WHERE code = ?`, wbCode).Scan(&wbID)
	t.Cleanup(func() { gdb.Exec(`DELETE FROM work_bases WHERE id = ?`, wbID) })

	periodName := "IT WT Period " + suffix
	if err := gdb.Exec(`INSERT INTO pay_periods
		(uuid, name, period_year, period_month, status, start_date, end_date, is_split, created_at, updated_at)
		VALUES (UUID(), ?, 2099, 4, 'active', '2099-04-01', '2099-04-30', 0, NOW(), NOW())`, periodName).Error; err != nil {
		t.Fatalf("period: %v", err)
	}
	var periodID int64
	gdb.Raw(`SELECT id FROM pay_periods WHERE name = ?`, periodName).Scan(&periodID)
	t.Cleanup(func() { gdb.Exec(`DELETE FROM pay_periods WHERE id = ?`, periodID) })

	selected := seedManualSyncEmployee(t, gdb, "ITWT-SEL-"+suffix)
	other := seedManualSyncEmployee(t, gdb, "ITWT-OTH-"+suffix)
	outsider := seedManualSyncEmployee(t, gdb, "ITWT-OUT-"+suffix)
	groupMember := seedManualSyncEmployee(t, gdb, "ITWT-GRP-"+suffix)

	addMember := func(id int64) {
		gdb.Exec(`INSERT INTO employee_period_members
			(uuid, employee_id, pay_period_id, work_base_id, created_at, updated_at)
			VALUES (UUID(), ?, ?, ?, NOW(), NOW())`, id, periodID, wbID)
		t.Cleanup(func() { gdb.Exec(`DELETE FROM employee_period_members WHERE employee_id = ?`, id) })
	}
	for _, id := range []int64{selected, other, groupMember} {
		addMember(id)
	}

	groupCode := "ITWTG" + suffix
	gdb.Exec(`INSERT INTO employee_group_masters
		(uuid, work_base_id, group_label, name, code, is_active, created_at, updated_at)
		VALUES (UUID(), ?, 'IT', 'IT WT Group', ?, 1, NOW(), NOW())`, wbID, groupCode)
	var masterID int64
	gdb.Raw(`SELECT id FROM employee_group_masters WHERE code = ?`, groupCode).Scan(&masterID)
	t.Cleanup(func() { gdb.Exec(`DELETE FROM employee_group_masters WHERE id = ?`, masterID) })
	gdb.Exec(`INSERT INTO employee_group_members
		(uuid, employee_id, employee_group_master_id, work_base_id, created_at, updated_at)
		VALUES (UUID(), ?, ?, ?, NOW(), NOW())`, groupMember, masterID, wbID)
	t.Cleanup(func() {
		gdb.Exec(`DELETE FROM employee_group_members WHERE employee_group_master_id = ?`, masterID)
	})
	groupsJSON := fmt.Sprintf(`[{"label":"IT","master_id":%d,"code":%q,"name":"IT WT Group"}]`, masterID, groupCode)
	gdb.Exec("UPDATE employee_period_members SET `groups` = ? WHERE employee_id = ? AND pay_period_id = ?",
		groupsJSON, groupMember, periodID)

	patternID := seedManualSyncPattern(t, gdb, "ITWT-P-"+suffix, "FIXED")
	gdb.Exec(`UPDATE sch_work_patterns SET work_day_hours = 8 WHERE id = ?`, patternID)
	shiftID := seedManualSyncShift(t, gdb, "ITWT-S-"+suffix, false, "08:00:00", "17:00:00")

	date := "2099-04-10"
	for _, id := range []int64{selected, other, outsider, groupMember} {
		seedManualSyncRoster(t, gdb, id, &shiftID, &patternID, date, "ITWT-S-"+suffix, "FIXED", "P", "scheduled")
	}

	insertDetect := func(id int64, out string) {
		if err := gdb.Exec(`INSERT INTO att_manual_detect
			(uuid, employee_id, date, roster_id, work_pattern_id, work_pattern_type, shift_id,
			 check_in, check_out, time_scan_result, review_status, created_at, updated_at)
			VALUES (UUID(), ?, ?, NULL, ?, 'FIXED', ?, ?, ?, '{}', 'perhatian', NOW(), NOW())`,
			id, date, patternID, shiftID, date+" 08:00:00", out).Error; err != nil {
			t.Fatalf("insert manual detect: %v", err)
		}
	}
	insertDetect(selected, date+" 17:30:00")
	insertDetect(other, date+" 17:00:00")
	insertDetect(outsider, date+" 17:30:00")
	insertDetect(groupMember, date+" 17:30:00")
	t.Cleanup(func() {
		gdb.Exec(`DELETE FROM att_manual_detect WHERE employee_id IN ?`,
			[]int64{selected, other, outsider, groupMember})
	})

	return worktimeFixture{
		periodID: periodID, workBaseID: wbID,
		selected: selected, other: other, outsider: outsider,
		groupMember: groupMember, groupCode: groupCode, date: date,
		patternID: patternID, shiftID: shiftID,
	}
}

func postWorktime(t *testing.T, h *handler, body map[string]any) (int, map[string]any) {
	t.Helper()
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/attendance/manual-sync/worktime", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.manualSyncWorktime(w, req)
	var parsed map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &parsed)
	return w.Code, parsed
}

func worktimeBody(f worktimeFixture) map[string]any {
	return map[string]any{
		"period_id": f.periodID, "work_base_id": f.workBaseID,
		"start_date": "2099-04-01", "end_date": "2099-04-30",
	}
}

func worktimeRow(t *testing.T, gdb *gorm.DB, empID int64, date string) (status, review sql.NullString, hari sql.NullFloat64, waktu, overtime sql.NullInt64) {
	t.Helper()
	_ = gdb.Raw(`SELECT status, review_status, hari_kerja, waktu_kerja, overtime
		FROM att_manual_detect WHERE employee_id = ? AND date = ? ORDER BY id DESC LIMIT 1`, empID, date).
		Row().Scan(&status, &review, &hari, &waktu, &overtime)
	return
}

func TestManualSyncWorktimeComputesColumns(t *testing.T) {
	gdb, h := manualSyncTestHandler(t)
	f := seedWorktimeFixture(t, gdb)

	body := worktimeBody(f)
	body["employee_ids"] = []int64{f.selected}
	code, res := postWorktime(t, h, body)
	if code != http.StatusOK || res["success"] != true {
		t.Fatalf("worktime -> %d %v", code, res)
	}

	status, review, hari, waktu, overtime := worktimeRow(t, gdb, f.selected, f.date)
	if !status.Valid || !review.Valid || status.String != "hadir" || review.String != "lengkap" {
		t.Fatalf("status/review = %v/%v, want hadir/lengkap", status, review)
	}
	if !hari.Valid || hari.Float64 != 1 {
		t.Fatalf("hari_kerja = %v, want 1", hari)
	}
	if !waktu.Valid || waktu.Int64 != 570 {
		t.Fatalf("waktu_kerja = %v, want 570", waktu)
	}
	if !overtime.Valid || overtime.Int64 != 90 {
		t.Fatalf("overtime = %v, want 90", overtime)
	}

	// Employees outside the selected scope are untouched.
	otherStatus, _, _, _, _ := worktimeRow(t, gdb, f.other, f.date)
	if otherStatus.Valid {
		t.Fatalf("other status = %q, want NULL", otherStatus.String)
	}
}

func TestManualSyncWorktimeOverwritesEditedHariKerja(t *testing.T) {
	gdb, h := manualSyncTestHandler(t)
	f := seedWorktimeFixture(t, gdb)

	gdb.Exec(`UPDATE att_manual_detect SET hari_kerja = 0.5 WHERE employee_id = ? AND date = ?`,
		f.selected, f.date)

	body := worktimeBody(f)
	body["employee_ids"] = []int64{f.selected}
	if code, res := postWorktime(t, h, body); code != http.StatusOK || res["success"] != true {
		t.Fatalf("worktime -> %d %v", code, res)
	}

	_, _, hari, _, _ := worktimeRow(t, gdb, f.selected, f.date)
	if !hari.Valid || hari.Float64 != 1 {
		t.Fatalf("hari_kerja = %v, want overwritten to 1", hari)
	}
}

// seedWorktimeLeave reuses an existing leave type with the given code when the
// development database already has one; leave_types.code is unique.
func seedWorktimeLeave(t *testing.T, gdb *gorm.DB, empID int64, date, code string) int64 {
	t.Helper()
	var typeID int64
	gdb.Raw(`SELECT id FROM leave_types WHERE code = ? ORDER BY id LIMIT 1`, code).Scan(&typeID)
	createdType := int64(0)
	if typeID == 0 {
		if err := gdb.Exec(`INSERT INTO leave_types
			(uuid, code, name, category, balance_type, day_count_basis, is_active, sort_order, created_at, updated_at)
			VALUES (UUID(), ?, 'IT Waktu Kerja', 'leave', 'none', 'calendar', 1, 0, NOW(), NOW())`, code).Error; err != nil {
			t.Fatalf("leave type: %v", err)
		}
		gdb.Raw(`SELECT id FROM leave_types WHERE code = ? ORDER BY id DESC LIMIT 1`, code).Scan(&typeID)
		createdType = typeID
	}
	reqUUID := randomUUID()
	if err := gdb.Exec(`INSERT INTO leave_requests
		(uuid, employee_id, leave_type_id, start_date, end_date, tanggal_transaksi,
		 days_requested, days_calendar, days_working, day_count_basis, reason, status, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, 1, 1, 1, 'calendar', 'IT', 'approved', NOW(), NOW())`,
		reqUUID, empID, typeID, date, date, date).Error; err != nil {
		t.Fatalf("leave request: %v", err)
	}
	var reqID int64
	gdb.Raw(`SELECT id FROM leave_requests WHERE uuid = ?`, reqUUID).Scan(&reqID)
	t.Cleanup(func() {
		gdb.Exec(`DELETE FROM leave_requests WHERE id = ?`, reqID)
		if createdType > 0 {
			gdb.Exec(`DELETE FROM leave_types WHERE id = ?`, createdType)
		}
	})
	return reqID
}

func TestManualSyncWorktimeLeaveRow(t *testing.T) {
	gdb, h := manualSyncTestHandler(t)
	f := seedWorktimeFixture(t, gdb)

	reqID := seedWorktimeLeave(t, gdb, f.other, f.date, "ITM")
	gdb.Exec(`UPDATE att_manual_detect SET leave_id = ? WHERE employee_id = ? AND date = ?`,
		reqID, f.other, f.date)

	body := worktimeBody(f)
	body["employee_ids"] = []int64{f.other}
	if code, res := postWorktime(t, h, body); code != http.StatusOK || res["success"] != true {
		t.Fatalf("worktime -> %d %v", code, res)
	}

	status, review, hari, waktu, overtime := worktimeRow(t, gdb, f.other, f.date)
	if !status.Valid || !review.Valid || status.String != "izin" || review.String != "lengkap" {
		t.Fatalf("status/review = %v/%v, want izin/lengkap", status, review)
	}
	if !hari.Valid || hari.Float64 != -1 {
		t.Fatalf("hari_kerja = %v, want -1", hari)
	}
	if !waktu.Valid || waktu.Int64 != 0 {
		t.Fatalf("waktu_kerja = %v, want 0", waktu)
	}
	if !overtime.Valid || overtime.Int64 != 0 {
		t.Fatalf("overtime = %v, want 0", overtime)
	}
}

func TestManualSyncWorktimeScopeValidation(t *testing.T) {
	gdb, h := manualSyncTestHandler(t)
	f := seedWorktimeFixture(t, gdb)

	// Non-member selected explicitly -> 422.
	body := worktimeBody(f)
	body["employee_ids"] = []int64{f.outsider}
	if code, _ := postWorktime(t, h, body); code != http.StatusUnprocessableEntity {
		t.Errorf("non-member worktime -> %d, want 422", code)
	}

	// No scope at all -> 422.
	if code, _ := postWorktime(t, h, worktimeBody(f)); code != http.StatusUnprocessableEntity {
		t.Errorf("empty scope worktime -> %d, want 422", code)
	}

	// Group with no members -> 422.
	body = worktimeBody(f)
	body["group_codes"] = []string{"NO-SUCH-GROUP"}
	if code, _ := postWorktime(t, h, body); code != http.StatusUnprocessableEntity {
		t.Errorf("empty group worktime -> %d, want 422", code)
	}

	// Dates outside the period -> 422.
	body = worktimeBody(f)
	body["employee_ids"] = []int64{f.selected}
	body["start_date"] = "2099-03-01"
	if code, _ := postWorktime(t, h, body); code != http.StatusUnprocessableEntity {
		t.Errorf("out-of-period worktime -> %d, want 422", code)
	}

	// Group scope processes only the group member.
	body = worktimeBody(f)
	body["group_codes"] = []string{f.groupCode}
	if code, res := postWorktime(t, h, body); code != http.StatusOK || res["success"] != true {
		t.Fatalf("group worktime -> %d %v", code, res)
	}
	status, _, _, _, _ := worktimeRow(t, gdb, f.groupMember, f.date)
	if !status.Valid || status.String != "hadir" {
		t.Fatalf("group member status = %v, want hadir", status)
	}
}

// konstantaQueryCounter counts how many SQL statements touch the konstanta
// table. shiftFamily reads it per call, so a per-row call is visible here.
type konstantaQueryCounter struct {
	logger.Interface
	mu    sync.Mutex
	count int
}

func (c *konstantaQueryCounter) Trace(ctx context.Context, begin time.Time, fc func() (string, int64), err error) {
	sql, rows := fc()
	if strings.Contains(sql, "konstanta") {
		c.mu.Lock()
		c.count++
		c.mu.Unlock()
	}
	c.Interface.Trace(ctx, begin, func() (string, int64) { return sql, rows }, err)
}

func TestManualSyncWorktimeCachesShiftFamilyQueries(t *testing.T) {
	gdb, h := manualSyncTestHandler(t)
	f := seedWorktimeFixture(t, gdb)

	counter := &konstantaQueryCounter{Interface: gdb.Logger}
	h.deps.DB = gdb.Session(&gorm.Session{Logger: counter})

	body := worktimeBody(f)
	body["employee_ids"] = []int64{f.selected, f.other}
	if code, res := postWorktime(t, h, body); code != http.StatusOK || res["success"] != true {
		t.Fatalf("worktime -> %d %v", code, res)
	}
	if counter.count != 1 {
		t.Fatalf("konstanta queries = %d, want 1 (cached per external code)", counter.count)
	}
}

func TestManualSyncWorktimeDayoffWithoutRoster(t *testing.T) {
	gdb, h := manualSyncTestHandler(t)
	f := seedWorktimeFixture(t, gdb)

	// Roster gone, but the row still says OFF: it must be off/lengkap.
	if err := gdb.Exec(`DELETE FROM sch_employee_shift_rosters WHERE employee_id = ? AND date = ?`,
		f.other, f.date).Error; err != nil {
		t.Fatalf("delete roster: %v", err)
	}
	gdb.Exec(`UPDATE att_manual_detect SET work_pattern_type = 'OFF', check_in = NULL, check_out = NULL
		WHERE employee_id = ? AND date = ?`, f.other, f.date)
	body := worktimeBody(f)
	body["employee_ids"] = []int64{f.other}
	if code, res := postWorktime(t, h, body); code != http.StatusOK || res["success"] != true {
		t.Fatalf("off worktime -> %d %v", code, res)
	}
	status, review, hari, waktu, overtime := worktimeRow(t, gdb, f.other, f.date)
	if !status.Valid || status.String != "off" || !review.Valid || review.String != "lengkap" {
		t.Fatalf("off row status/review = %v/%v, want off/lengkap", status, review)
	}
	if !hari.Valid || hari.Float64 != 0 || !waktu.Valid || waktu.Int64 != 0 || !overtime.Valid || overtime.Int64 != 0 {
		t.Fatalf("off row analysis = hari %v waktu %v overtime %v, want 0/0/0", hari, waktu, overtime)
	}

	// Roster gone, but the shift itself is a day-off: same outcome.
	if err := gdb.Exec(`DELETE FROM sch_employee_shift_rosters WHERE employee_id = ? AND date = ?`,
		f.groupMember, f.date).Error; err != nil {
		t.Fatalf("delete roster: %v", err)
	}
	gdb.Exec(`UPDATE sch_shifts SET is_dayoff = 1 WHERE id = ?`, f.shiftID)
	gdb.Exec(`UPDATE att_manual_detect SET work_pattern_type = 'FIXED', check_in = NULL, check_out = NULL
		WHERE employee_id = ? AND date = ?`, f.groupMember, f.date)
	body = worktimeBody(f)
	body["employee_ids"] = []int64{f.groupMember}
	if code, res := postWorktime(t, h, body); code != http.StatusOK || res["success"] != true {
		t.Fatalf("shift dayoff worktime -> %d %v", code, res)
	}
	status, review, hari, _, _ = worktimeRow(t, gdb, f.groupMember, f.date)
	if !status.Valid || status.String != "off" || !review.Valid || review.String != "lengkap" {
		t.Fatalf("shift dayoff status/review = %v/%v, want off/lengkap", status, review)
	}
	if !hari.Valid || hari.Float64 != 0 {
		t.Fatalf("shift dayoff hari_kerja = %v, want 0", hari)
	}
}

func TestManualSyncWorktimeSaturdayHalfDay(t *testing.T) {
	gdb, h := manualSyncTestHandler(t)
	f := seedWorktimeFixture(t, gdb)
	saturday := "2099-04-11"

	// Saturday is a half day for this pattern: 6 hours, not the 8-hour
	// work_day_hours. The analysis must use half_day_hours.
	gdb.Exec(`UPDATE sch_work_patterns SET sat_type = 'half', half_day_hours = 6 WHERE id = ?`, f.patternID)
	seedManualSyncRoster(t, gdb, f.selected, &f.shiftID, &f.patternID, saturday, "ITWT-S-HALF", "FIXED", "P", "scheduled")
	recID := seedManualDetect(t, gdb, f.selected, saturday, &f.shiftID)
	gdb.Exec(`UPDATE att_manual_detect SET check_in = ?, check_out = ? WHERE id = ?`,
		saturday+" 08:00:00", saturday+" 14:00:00", recID)

	body := worktimeBody(f)
	body["employee_ids"] = []int64{f.selected}
	if code, res := postWorktime(t, h, body); code != http.StatusOK || res["success"] != true {
		t.Fatalf("worktime -> %d %v", code, res)
	}

	status, review, hari, waktu, overtime := worktimeRow(t, gdb, f.selected, saturday)
	if !status.Valid || status.String != "hadir" || !review.Valid || review.String != "lengkap" {
		t.Fatalf("saturday status/review = %v/%v, want hadir/lengkap", status, review)
	}
	if !hari.Valid || hari.Float64 != 1 {
		t.Fatalf("saturday hari_kerja = %v, want 1", hari)
	}
	if !waktu.Valid || waktu.Int64 != 360 {
		t.Fatalf("saturday waktu_kerja = %v, want 360", waktu)
	}
	if !overtime.Valid || overtime.Int64 != 0 {
		t.Fatalf("saturday overtime = %v, want 0", overtime)
	}
}

func TestManualSyncWorktimeHadirShortStaysHK1(t *testing.T) {
	gdb, h := manualSyncTestHandler(t)
	f := seedWorktimeFixture(t, gdb)

	// Pola 8 jam (480) → ambang atas 480-120 = 360. Scan 08:00–15:50 = 470
	// menit: kurang 10 menit dari work_day_hours, tetap HK 1.
	gdb.Exec(`UPDATE att_manual_detect SET check_in = ?, check_out = ?
		WHERE employee_id = ? AND date = ?`,
		f.date+" 08:00:00", f.date+" 15:50:00", f.selected, f.date)

	body := worktimeBody(f)
	body["employee_ids"] = []int64{f.selected}
	if code, res := postWorktime(t, h, body); code != http.StatusOK || res["success"] != true {
		t.Fatalf("worktime -> %d %v", code, res)
	}

	status, review, hari, waktu, overtime := worktimeRow(t, gdb, f.selected, f.date)
	if !status.Valid || status.String != "hadir" || !review.Valid || review.String != "under_hour" {
		t.Fatalf("status/review = %v/%v, want hadir/under_hour", status, review)
	}
	if !hari.Valid || hari.Float64 != 1 {
		t.Fatalf("hari_kerja = %v, want 1", hari)
	}
	if !waktu.Valid || waktu.Int64 != 470 {
		t.Fatalf("waktu_kerja = %v, want 470", waktu)
	}
	if !overtime.Valid || overtime.Int64 != 0 {
		t.Fatalf("overtime = %v, want 0", overtime)
	}
}
