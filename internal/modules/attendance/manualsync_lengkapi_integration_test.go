package attendance

import (
	"database/sql"
	"fmt"
	"testing"
	"time"
)

func TestLengkapiManualSyncFillsAndSurvivesOverwrite(t *testing.T) {
	gdb, h := manualSyncTestHandler(t)
	nano := time.Now().UnixNano()
	code := fmt.Sprintf("IT-MS-LK-%d", nano)
	date := "2099-03-02"

	empID := seedManualSyncEmployee(t, gdb, code)
	patID := seedManualSyncPattern(t, gdb, fmt.Sprintf("IT-MS-LKP-%d", nano), "FIXED")
	shiftID := seedManualSyncShift(t, gdb, fmt.Sprintf("IT-MS-LKS-%d", nano), false, "08:00:00", "17:00:00")
	seedManualSyncRoster(t, gdb, empID, &shiftID, &patID, date, "P", "FIXED", "P", "scheduled")

	if err := gdb.Exec(`INSERT INTO att_raw_logs
		(employee_code, scan_datetime, machine_name, created_at, updated_at)
		VALUES (?, ?, 'IT', NOW(), NOW())`, code, date+" 07:55:00").Error; err != nil {
		t.Fatalf("insert raw log: %v", err)
	}
	t.Cleanup(func() { gdb.Exec(`DELETE FROM att_raw_logs WHERE employee_code = ?`, code) })

	recID := seedManualDetect(t, gdb, empID, date, &shiftID)
	t.Cleanup(func() { gdb.Exec(`DELETE FROM att_manual_detect WHERE employee_id = ?`, empID) })
	if err := gdb.Exec(`UPDATE att_manual_detect SET check_in = ?, status = 'draft' WHERE id = ?`,
		date+" 07:55:00", recID).Error; err != nil {
		t.Fatalf("update detect: %v", err)
	}

	stats := h.lengkapiManualSync(date, date, []int64{empID}, true, 0)
	if stats["lengkap"] != 1 || stats["diisi"] != 1 || stats["gagal"] != 0 {
		t.Fatalf("stats = %+v, want lengkap=1 diisi=1 gagal=0", stats)
	}

	var got struct {
		CheckOut sql.NullTime `gorm:"column:check_out"`
		Status   string       `gorm:"column:status"`
		TSR      string       `gorm:"column:time_scan_result"`
	}
	gdb.Raw(`SELECT check_out, status, time_scan_result FROM att_manual_detect WHERE id = ?`, recID).Scan(&got)
	if !got.CheckOut.Valid || got.CheckOut.Time.Format("15:04") != "17:00" || got.Status != "lengkap" {
		t.Fatalf("after lengkapi = %+v, want 17:00/lengkap", got)
	}
	if !containsManualMarker(got.TSR, "manual_out", "17:00") {
		t.Fatalf("time_scan_result missing manual_out: %s", got.TSR)
	}

	h.fetchManualSync(date, date, []int64{empID}, true, 0)
	gdb.Raw(`SELECT check_out, status FROM att_manual_detect WHERE id = ?`, recID).Scan(&got)
	if !got.CheckOut.Valid || got.CheckOut.Time.Format("15:04") != "17:00" || got.Status != "lengkap" {
		t.Fatalf("after overwrite = %+v, want 17:00/lengkap preserved", got)
	}
}

func TestLengkapiManualSyncSkipsLengkapRows(t *testing.T) {
	gdb, h := manualSyncTestHandler(t)
	nano := time.Now().UnixNano()
	code := fmt.Sprintf("IT-MS-LSKIP-%d", nano)
	date := "2099-03-03"

	empID := seedManualSyncEmployee(t, gdb, code)
	recID := seedManualDetect(t, gdb, empID, date, nil)
	t.Cleanup(func() { gdb.Exec(`DELETE FROM att_manual_detect WHERE employee_id = ?`, empID) })
	gdb.Exec(`UPDATE att_manual_detect SET check_in = ?, check_out = ?, status = 'lengkap' WHERE id = ?`,
		date+" 08:00:00", date+" 17:00:00", recID)

	stats := h.lengkapiManualSync(date, date, []int64{empID}, false, 0)
	if stats["lengkap"] != 0 || stats["diisi"] != 0 {
		t.Fatalf("stats = %+v, want no changes", stats)
	}
	var row struct {
		Status   string       `gorm:"column:status"`
		CheckOut sql.NullTime `gorm:"column:check_out"`
	}
	gdb.Raw(`SELECT status, check_out FROM att_manual_detect WHERE id = ?`, recID).Scan(&row)
	if row.Status != "lengkap" || !row.CheckOut.Valid || row.CheckOut.Time.Format("15:04") != "17:00" {
		t.Fatalf("row changed: status=%s out=%v", row.Status, row.CheckOut)
	}
}

func TestLengkapiManualSyncUsesShiftExternalWhenRosterMissing(t *testing.T) {
	gdb, h := manualSyncTestHandler(t)
	nano := time.Now().UnixNano()
	code := fmt.Sprintf("IT-MS-LFB-%d", nano)
	date := "2099-03-04"

	empID := seedManualSyncEmployee(t, gdb, code)
	shiftID := seedManualSyncShift(t, gdb, fmt.Sprintf("IT-MS-LFBS-%d", nano), false, "08:00:00", "17:00:00")
	gdb.Exec(`UPDATE sch_shifts SET external_code = 'L' WHERE id = ?`, shiftID)
	seedManualSyncRoster(t, gdb, empID, &shiftID, nil, date, "L", "FIXED", "L", "holiday")
	gdb.Exec(`DELETE FROM sch_employee_shift_rosters WHERE employee_id = ? AND date = ?`, empID, date)

	seedManualDetect(t, gdb, empID, date, &shiftID)
	t.Cleanup(func() { gdb.Exec(`DELETE FROM att_manual_detect WHERE employee_id = ?`, empID) })
	gdb.Exec(`UPDATE att_manual_detect SET work_pattern_type = 'FIXED' WHERE employee_id = ? AND date = ?`, empID, date)

	stats := h.lengkapiManualSync(date, date, []int64{empID}, false, 0)
	if stats["lengkap"] != 1 {
		t.Fatalf("stats = %+v, want lengkap=1 from shift external L", stats)
	}
}

func containsManualMarker(tsr, key, value string) bool {
	m := jsonBytesToMap([]byte(tsr))
	v, _ := m[key].(string)
	return v == value
}
