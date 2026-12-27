package attendance

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"hris/internal/config"
	"hris/internal/core"
	"hris/internal/db"
)

// The tests in this file run against the development database and are skipped
// unless HRIS_ATT_IT=1. Every row is namespaced with a unique code and removed
// again on cleanup.

func manualSyncTestHandler(t *testing.T) (*gorm.DB, *handler) {
	t.Helper()
	if os.Getenv("HRIS_ATT_IT") != "1" {
		t.Skip("set HRIS_ATT_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	return gdb, newHandler(&core.Deps{DB: gdb, Cfg: cfg})
}

func TestFetchManualSyncCollapsesDuplicateRosters(t *testing.T) {
	gdb, h := manualSyncTestHandler(t)

	nano := time.Now().UnixNano()
	code := fmt.Sprintf("IT-MS-%d", nano)
	patCode := fmt.Sprintf("IT-MS-P-%d", nano)
	shiftCode := fmt.Sprintf("IT-MS-S-%d", nano)
	date := "2099-02-03"

	empID := seedManualSyncEmployee(t, gdb, code)
	patID := seedManualSyncPattern(t, gdb, patCode, "FIXED")
	shiftID := seedManualSyncShift(t, gdb, shiftCode, false, "08:00:00", "17:00:00")
	seedManualSyncRoster(t, gdb, empID, &shiftID, &patID, date, shiftCode, "FIXED", "P", "scheduled")
	// A second roster row for the same employee+date: the duplicate this test
	// is about. It has no shift, so pickRoster must drop it.
	seedManualSyncRoster(t, gdb, empID, nil, nil, date, "", "FIXED", "L", "holiday")

	if err := gdb.Exec(`INSERT INTO att_raw_logs
		(employee_code, scan_datetime, machine_name, created_at, updated_at)
		VALUES (?, ?, 'IT', NOW(), NOW())`, code, date+" 07:52:00").Error; err != nil {
		t.Fatalf("insert raw log: %v", err)
	}
	t.Cleanup(func() { gdb.Exec(`DELETE FROM att_raw_logs WHERE employee_code = ?`, code) })
	t.Cleanup(func() { gdb.Exec(`DELETE FROM att_manual_detect WHERE employee_id = ?`, empID) })

	stats := h.fetchManualSync(date, date, []int64{empID}, false, 0)
	if stats["inserted"] != 1 || stats["failed"] != 0 {
		t.Fatalf("stats = %+v, want inserted=1 failed=0", stats)
	}

	var count int
	gdb.Raw(`SELECT COUNT(*) FROM att_manual_detect WHERE employee_id = ? AND date = ?`, empID, date).Scan(&count)
	if count != 1 {
		t.Fatalf("att_manual_detect rows = %d, want 1", count)
	}

	var checkIn sql.NullTime
	gdb.Raw(`SELECT check_in FROM att_manual_detect WHERE employee_id = ? AND date = ?`, empID, date).Scan(&checkIn)
	if !checkIn.Valid || checkIn.Time.Format("15:04") != "07:52" {
		t.Fatalf("check_in = %v, want 07:52", checkIn)
	}

	// The detection window used by fetch must be persisted so the display
	// screen does not have to guess it (and drop next-day overnight logs).
	var tsrRaw string
	gdb.Raw(`SELECT time_scan_result FROM att_manual_detect WHERE employee_id = ? AND date = ?`, empID, date).Scan(&tsrRaw)
	tsr := jsonBytesToMap([]byte(tsrRaw))
	dw, ok := tsr["detection_window"].(map[string]any)
	if !ok {
		t.Fatalf("time_scan_result missing detection_window: %s", tsrRaw)
	}
	if _, ok := dw["overnight"].(bool); !ok {
		t.Fatalf("detection_window.overnight missing: %+v", dw)
	}
	if s, _ := dw["start"].(string); s == "" {
		t.Fatalf("detection_window.start missing: %+v", dw)
	}
	if e, _ := dw["end"].(string); e == "" {
		t.Fatalf("detection_window.end missing: %+v", dw)
	}
}

func TestFetchManualSyncWithoutOverwriteFillsOnlyEmptySide(t *testing.T) {
	gdb, h := manualSyncTestHandler(t)

	nano := time.Now().UnixNano()
	code := fmt.Sprintf("IT-MS-FILL-%d", nano)
	patCode := fmt.Sprintf("IT-MS-FILLP-%d", nano)
	shiftCode := fmt.Sprintf("IT-MS-FILLS-%d", nano)
	date := "2099-02-04"

	empID := seedManualSyncEmployee(t, gdb, code)
	patID := seedManualSyncPattern(t, gdb, patCode, "FIXED")
	shiftID := seedManualSyncShift(t, gdb, shiftCode, false, "08:00:00", "17:00:00")
	seedManualSyncRoster(t, gdb, empID, &shiftID, &patID, date, shiftCode, "FIXED", "P", "scheduled")

	if err := gdb.Exec(`INSERT INTO att_raw_logs
		(employee_code, scan_datetime, machine_name, created_at, updated_at)
		VALUES (?, ?, 'IT', NOW(), NOW()), (?, ?, 'IT', NOW(), NOW())`,
		code, date+" 07:50:00", code, date+" 17:05:00").Error; err != nil {
		t.Fatalf("insert raw logs: %v", err)
	}
	t.Cleanup(func() { gdb.Exec(`DELETE FROM att_raw_logs WHERE employee_code = ?`, code) })

	recID := seedManualDetect(t, gdb, empID, date, &shiftID)
	t.Cleanup(func() { gdb.Exec(`DELETE FROM att_manual_detect WHERE employee_id = ?`, empID) })
	gdb.Exec(`UPDATE att_manual_detect SET check_in = ?, check_out = NULL, review_status = 'perhatian' WHERE id = ?`,
		date+" 07:00:00", recID)

	stats := h.fetchManualSync(date, date, []int64{empID}, false, 0)
	if stats["updated"] != 1 || stats["failed"] != 0 {
		t.Fatalf("stats = %+v, want updated=1 failed=0", stats)
	}

	var got struct {
		CheckIn      sql.NullTime `gorm:"column:check_in"`
		CheckOut     sql.NullTime `gorm:"column:check_out"`
		ReviewStatus string       `gorm:"column:review_status"`
	}
	gdb.Raw(`SELECT check_in, check_out, review_status FROM att_manual_detect WHERE id = ?`, recID).Scan(&got)
	if !got.CheckIn.Valid || got.CheckIn.Time.Format("15:04") != "07:00" {
		t.Fatalf("check_in = %v, want old 07:00 preserved", got.CheckIn)
	}
	if !got.CheckOut.Valid || got.CheckOut.Time.Format("15:04") != "17:05" {
		t.Fatalf("check_out = %v, want filled 17:05", got.CheckOut)
	}
	if got.ReviewStatus != "lengkap" {
		t.Fatalf("review = %q, want lengkap", got.ReviewStatus)
	}
}

func TestFetchManualSyncKeepsNextDayLogForOvernightShift(t *testing.T) {
	gdb, h := manualSyncTestHandler(t)

	nano := time.Now().UnixNano()
	code := fmt.Sprintf("IT-MS-N-%d", nano)
	patCode := fmt.Sprintf("IT-MS-NP-%d", nano)
	shiftCode := fmt.Sprintf("IT-MS-NSH-%d", nano)
	date := "2099-02-07"

	empID := seedManualSyncEmployee(t, gdb, code)
	patID := seedManualSyncPattern(t, gdb, patCode, "FLEX-SHIFT")
	shiftID := seedManualSyncOvernightShift(t, gdb, shiftCode)
	seedManualSyncRoster(t, gdb, empID, &shiftID, &patID, date, shiftCode, "FLEX-SHIFT", "ML", "scheduled")

	if err := gdb.Exec(`INSERT INTO att_raw_logs
		(employee_code, scan_datetime, machine_name, created_at, updated_at)
		VALUES (?, ?, 'IT', NOW(), NOW()), (?, ?, 'IT', NOW(), NOW())`,
		code, date+" 22:05:00", code, "2099-02-08 02:00:00").Error; err != nil {
		t.Fatalf("insert raw logs: %v", err)
	}
	t.Cleanup(func() { gdb.Exec(`DELETE FROM att_raw_logs WHERE employee_code = ?`, code) })
	t.Cleanup(func() { gdb.Exec(`DELETE FROM att_manual_detect WHERE employee_id = ?`, empID) })

	stats := h.fetchManualSync(date, date, []int64{empID}, false, 0)
	if stats["inserted"] != 1 || stats["failed"] != 0 {
		t.Fatalf("stats = %+v, want inserted=1 failed=0", stats)
	}

	var tsrRaw string
	gdb.Raw(`SELECT time_scan_result FROM att_manual_detect WHERE employee_id = ? AND date = ?`, empID, date).Scan(&tsrRaw)
	tsr := jsonBytesToMap([]byte(tsrRaw))

	dw, _ := tsr["detection_window"].(map[string]any)
	if dw == nil || dw["overnight"] != true {
		t.Fatalf("detection_window = %+v, want overnight=true", dw)
	}
	rawLogs, _ := tsr["raw_logs"].([]any)
	if len(rawLogs) != 1 {
		t.Fatalf("raw_logs = %d, want 1 (22:05 only): %s", len(rawLogs), tsrRaw)
	}
	windowLogs, _ := tsr["window_logs"].([]any)
	if len(windowLogs) != 2 {
		t.Fatalf("window_logs = %d, want 2 (22:05 and next-day 02:00): %s", len(windowLogs), tsrRaw)
	}
	if _, ok := tsr["all_logs"]; ok {
		t.Fatalf("new records must not write all_logs: %s", tsrRaw)
	}
	auto, _ := tsr["auto_detect"].(map[string]any)
	if out, _ := auto["check_out_time"].(string); out != "2099-02-08 02:00:00" {
		t.Fatalf("check_out_time = %q, want 2099-02-08 02:00:00", out)
	}

	// The display endpoint must expose window_logs as the radio list and keep
	// raw_logs separately for audit.
	w := httptest.NewRecorder()
	h.returnManualRecords(w, date, date, 1, 10, map[string]any{})
	var payload struct {
		Data []struct {
			Logs    []map[string]any `json:"logs"`
			RawLogs []map[string]any `json:"raw_logs"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode display: %v (%s)", err, w.Body.String())
	}
	if len(payload.Data) != 1 {
		t.Fatalf("display rows = %d, want 1: %s", len(payload.Data), w.Body.String())
	}
	if len(payload.Data[0].Logs) != 2 {
		t.Fatalf("display logs = %d, want 2 window logs", len(payload.Data[0].Logs))
	}
	if len(payload.Data[0].RawLogs) != 1 {
		t.Fatalf("display raw_logs = %d, want 1", len(payload.Data[0].RawLogs))
	}
}

func TestManualSyncSaveManualAndLogID(t *testing.T) {
	gdb, h := manualSyncTestHandler(t)

	nano := time.Now().UnixNano()
	empID := seedManualSyncEmployee(t, gdb, fmt.Sprintf("IT-MS-SAVE-%d", nano))
	date := "2099-02-04"
	recID := seedManualDetect(t, gdb, empID, date, nil)
	t.Cleanup(func() { gdb.Exec(`DELETE FROM att_manual_detect WHERE employee_id = ?`, empID) })

	code, status, body := postManualSyncSave(t, h, map[string]any{
		"mode": "single",
		"items": []map[string]any{{
			"id":               recID,
			"check_in_log_id":  "manual:08:00",
			"check_out_log_id": "manual:17:00",
		}},
	})
	if code != http.StatusOK || status != true {
		t.Fatalf("manual save: http=%d body=%s", code, body)
	}
	var got struct {
		CheckIn      sql.NullTime `gorm:"column:check_in"`
		CheckOut     sql.NullTime `gorm:"column:check_out"`
		ReviewStatus string       `gorm:"column:review_status"`
	}
	gdb.Raw(`SELECT check_in, check_out, review_status FROM att_manual_detect WHERE id = ?`, recID).Scan(&got)
	if !got.CheckIn.Valid || !got.CheckOut.Valid || got.ReviewStatus != "lengkap" {
		t.Fatalf("manual save row = %+v, want both times + lengkap", got)
	}

	// Numeric log id: the scan datetime must be used as-is.
	logCode := fmt.Sprintf("IT-MS-LOG-%d", nano)
	if err := gdb.Exec(`INSERT INTO att_raw_logs
		(employee_code, scan_datetime, machine_name, created_at, updated_at)
		VALUES (?, ?, 'IT', NOW(), NOW())`, logCode, date+" 06:45:00").Error; err != nil {
		t.Fatalf("insert raw log: %v", err)
	}
	t.Cleanup(func() { gdb.Exec(`DELETE FROM att_raw_logs WHERE employee_code = ?`, logCode) })
	var logID int64
	gdb.Raw(`SELECT id FROM att_raw_logs WHERE employee_code = ?`, logCode).Scan(&logID)

	code, status, body = postManualSyncSave(t, h, map[string]any{
		"mode": "single",
		"items": []map[string]any{{
			"id":               recID,
			"check_in_log_id":  logID,
			"check_out_log_id": nil,
		}},
	})
	if code != http.StatusOK || status != true {
		t.Fatalf("log-id save: http=%d body=%s", code, body)
	}
	gdb.Raw(`SELECT check_in, check_out, review_status FROM att_manual_detect WHERE id = ?`, recID).Scan(&got)
	if !got.CheckIn.Valid || got.CheckIn.Time.Format("15:04") != "06:45" {
		t.Fatalf("log-id check_in = %v, want 06:45", got.CheckIn)
	}
	if got.CheckOut.Valid {
		t.Fatalf("log-id check_out = %v, want NULL", got.CheckOut)
	}
}

func TestManualSyncSaveOvernightManualCheckOut(t *testing.T) {
	gdb, h := manualSyncTestHandler(t)

	nano := time.Now().UnixNano()
	empID := seedManualSyncEmployee(t, gdb, fmt.Sprintf("IT-MS-NIGHT-%d", nano))
	shiftID := seedManualSyncShift(t, gdb, fmt.Sprintf("IT-MS-NS-%d", nano), true, "22:00:00", "06:00:00")
	date := "2099-02-05"
	recID := seedManualDetect(t, gdb, empID, date, &shiftID)
	t.Cleanup(func() { gdb.Exec(`DELETE FROM att_manual_detect WHERE employee_id = ?`, empID) })

	code, status, body := postManualSyncSave(t, h, map[string]any{
		"mode": "single",
		"items": []map[string]any{{
			"id":               recID,
			"check_in_log_id":  "manual:22:00",
			"check_out_log_id": "manual:02:00",
		}},
	})
	if code != http.StatusOK || status != true {
		t.Fatalf("overnight save: http=%d body=%s", code, body)
	}
	var got struct {
		CheckIn  sql.NullTime `gorm:"column:check_in"`
		CheckOut sql.NullTime `gorm:"column:check_out"`
	}
	gdb.Raw(`SELECT check_in, check_out FROM att_manual_detect WHERE id = ?`, recID).Scan(&got)
	if !got.CheckOut.Valid || got.CheckOut.Time.Format("2006-01-02 15:04") != "2099-02-06 02:00" {
		t.Fatalf("overnight check_out = %v, want 2099-02-06 02:00", got.CheckOut)
	}
}

func TestManualSyncSaveRecalculatesAnalysisWhenTimesChange(t *testing.T) {
	gdb, h := manualSyncTestHandler(t)
	nano := time.Now().UnixNano()
	empID := seedManualSyncEmployee(t, gdb, fmt.Sprintf("IT-MS-HK-%d", nano))
	date := "2099-02-07"
	recID := seedManualDetect(t, gdb, empID, date, nil)
	t.Cleanup(func() { gdb.Exec(`DELETE FROM att_manual_detect WHERE employee_id = ?`, empID) })
	gdb.Exec(`UPDATE att_manual_detect SET hari_kerja = 1, waktu_kerja = 500, overtime = 20,
		status = 'hadir', review_status = 'lengkap' WHERE id = ?`, recID)

	code, ok, body := postManualSyncSave(t, h, map[string]any{
		"mode": "single",
		"items": []map[string]any{{
			"id":               recID,
			"check_in_log_id":  "manual:08:00",
			"check_out_log_id": "manual:17:00",
			"hari_kerja":       0.5,
		}},
	})
	if code != http.StatusOK || !ok {
		t.Fatalf("save: http=%d body=%s", code, body)
	}
	var got struct {
		HariKerja    sql.NullFloat64 `gorm:"column:hari_kerja"`
		WaktuKerja   sql.NullInt64   `gorm:"column:waktu_kerja"`
		Overtime     sql.NullInt64   `gorm:"column:overtime"`
		Status       sql.NullString  `gorm:"column:status"`
		ReviewStatus string          `gorm:"column:review_status"`
	}
	gdb.Raw(`SELECT hari_kerja, waktu_kerja, overtime, status, review_status
		FROM att_manual_detect WHERE id = ?`, recID).Scan(&got)
	if !got.HariKerja.Valid || got.HariKerja.Float64 != 1 {
		t.Fatalf("hari_kerja = %v, want hasil hitung ulang 1", got.HariKerja)
	}
	if !got.WaktuKerja.Valid || got.WaktuKerja.Int64 != 540 ||
		!got.Overtime.Valid || got.Overtime.Int64 != 60 ||
		!got.Status.Valid || got.Status.String != "hadir" ||
		got.ReviewStatus != "lengkap" {
		t.Fatalf("recalculated analysis = waktu=%v overtime=%v status=%v review=%q, want 540/60/hadir/lengkap",
			got.WaktuKerja, got.Overtime, got.Status, got.ReviewStatus)
	}
	if !strings.Contains(body, `"items"`) || !strings.Contains(body, `"waktu_kerja":540`) {
		t.Fatalf("response body tidak memuat hasil hitung ulang: %s", body)
	}
}

func TestManualSyncSaveKeepsAnalysisWhenTimesUnchanged(t *testing.T) {
	gdb, h := manualSyncTestHandler(t)
	nano := time.Now().UnixNano()
	empID := seedManualSyncEmployee(t, gdb, fmt.Sprintf("IT-MS-KEEP-%d", nano))
	date := "2099-02-09"
	recID := seedManualDetect(t, gdb, empID, date, nil)
	t.Cleanup(func() { gdb.Exec(`DELETE FROM att_manual_detect WHERE employee_id = ?`, empID) })
	gdb.Exec(`UPDATE att_manual_detect SET check_in = ?, check_out = ?, hari_kerja = 1,
		waktu_kerja = 500, overtime = 20, status = 'hadir', review_status = 'under_hour'
		WHERE id = ?`, date+" 08:00:00", date+" 17:00:00", recID)

	// Hanya hari_kerja yang diubah; jam tetap sama.
	code, ok, body := postManualSyncSave(t, h, map[string]any{
		"mode": "single",
		"items": []map[string]any{{
			"id":               recID,
			"check_in_log_id":  "manual:08:00",
			"check_out_log_id": "manual:17:00",
			"hari_kerja":       0.5,
		}},
	})
	if code != http.StatusOK || !ok {
		t.Fatalf("save: http=%d body=%s", code, body)
	}
	var got struct {
		HariKerja    sql.NullFloat64 `gorm:"column:hari_kerja"`
		WaktuKerja   sql.NullInt64   `gorm:"column:waktu_kerja"`
		Overtime     sql.NullInt64   `gorm:"column:overtime"`
		Status       sql.NullString  `gorm:"column:status"`
		ReviewStatus string          `gorm:"column:review_status"`
	}
	gdb.Raw(`SELECT hari_kerja, waktu_kerja, overtime, status, review_status
		FROM att_manual_detect WHERE id = ?`, recID).Scan(&got)
	if !got.HariKerja.Valid || got.HariKerja.Float64 != 0.5 {
		t.Fatalf("hari_kerja = %v, want 0.5", got.HariKerja)
	}
	if !got.WaktuKerja.Valid || got.WaktuKerja.Int64 != 500 ||
		!got.Overtime.Valid || got.Overtime.Int64 != 20 ||
		!got.Status.Valid || got.Status.String != "hadir" ||
		got.ReviewStatus != "under_hour" {
		t.Fatalf("analysis changed despite same times: waktu=%v overtime=%v status=%v review=%q",
			got.WaktuKerja, got.Overtime, got.Status, got.ReviewStatus)
	}
}

// Fetch must keep the analysis when the scans are not overwritten, and clear
// it when Timpa replaces the row.
func TestFetchManualSyncPreservesAnalysisUnlessOverwrite(t *testing.T) {
	gdb, h := manualSyncTestHandler(t)
	nano := time.Now().UnixNano()
	code := fmt.Sprintf("IT-MS-AN-%d", nano)
	patCode := fmt.Sprintf("IT-MS-ANP-%d", nano)
	shiftCode := fmt.Sprintf("IT-MS-ANS-%d", nano)
	date := "2099-02-08"

	empID := seedManualSyncEmployee(t, gdb, code)
	patID := seedManualSyncPattern(t, gdb, patCode, "FIXED")
	shiftID := seedManualSyncShift(t, gdb, shiftCode, false, "08:00:00", "17:00:00")
	seedManualSyncRoster(t, gdb, empID, &shiftID, &patID, date, shiftCode, "FIXED", "P", "scheduled")

	if err := gdb.Exec(`INSERT INTO att_raw_logs
		(employee_code, scan_datetime, machine_name, created_at, updated_at)
		VALUES (?, ?, 'IT', NOW(), NOW()), (?, ?, 'IT', NOW(), NOW())`,
		code, date+" 07:50:00", code, date+" 17:05:00").Error; err != nil {
		t.Fatalf("insert raw logs: %v", err)
	}
	t.Cleanup(func() { gdb.Exec(`DELETE FROM att_raw_logs WHERE employee_code = ?`, code) })

	recID := seedManualDetect(t, gdb, empID, date, &shiftID)
	t.Cleanup(func() { gdb.Exec(`DELETE FROM att_manual_detect WHERE employee_id = ?`, empID) })
	gdb.Exec(`UPDATE att_manual_detect SET check_in = ?, check_out = ?, hari_kerja = 1,
		waktu_kerja = 500, overtime = 20, status = 'hadir', review_status = 'lengkap' WHERE id = ?`,
		date+" 07:50:00", date+" 17:05:00", recID)

	var got struct {
		Hari     sql.NullFloat64 `gorm:"column:hari_kerja"`
		Waktu    sql.NullInt64   `gorm:"column:waktu_kerja"`
		Overtime sql.NullInt64   `gorm:"column:overtime"`
		Status   sql.NullString  `gorm:"column:status"`
		Review   string          `gorm:"column:review_status"`
	}
	read := func() {
		gdb.Raw(`SELECT hari_kerja, waktu_kerja, overtime, status, review_status
			FROM att_manual_detect WHERE id = ?`, recID).Scan(&got)
	}

	// Without Timpa the analysis columns survive.
	h.fetchManualSync(date, date, []int64{empID}, false, 0)
	read()
	if !got.Hari.Valid || got.Hari.Float64 != 1 || !got.Waktu.Valid || got.Waktu.Int64 != 500 ||
		!got.Overtime.Valid || got.Overtime.Int64 != 20 || !got.Status.Valid || got.Status.String != "hadir" {
		t.Fatalf("analysis after non-overwrite = %+v, want preserved 1/500/20/hadir", got)
	}

	// With Timpa the analysis is stale and must be cleared.
	h.fetchManualSync(date, date, []int64{empID}, true, 0)
	read()
	if got.Hari.Valid || got.Waktu.Valid || got.Overtime.Valid || got.Status.Valid {
		t.Fatalf("analysis after overwrite = %+v, want all NULL", got)
	}
	if got.Review != "lengkap" {
		t.Fatalf("review after overwrite = %q, want lengkap", got.Review)
	}
}

// Manual Sync display follows S15: period membership × work base, then the
// active display tab narrows it as an intersection. A non-member with a work
// history row in the work base must not appear, even when they belong to the
// group tab.
func TestManualSyncDataScopesPeriodMembershipAndGroupTab(t *testing.T) {
	gdb, h := manualSyncTestHandler(t)
	nano := time.Now().UnixNano()
	periodID, wbID, memberGroupID := seedManualSyncScope(t, gdb, nano)

	memberOtherID := seedManualSyncEmployee(t, gdb, fmt.Sprintf("IT-MS-MEM2-%d", nano))
	outsiderID := seedManualSyncEmployee(t, gdb, fmt.Sprintf("IT-MS-OUT-%d", nano))

	gdb.Exec(`INSERT INTO employee_period_members
		(uuid, employee_id, pay_period_id, work_base_id, created_at, updated_at)
		VALUES (?, ?, ?, ?, NOW(), NOW())`, randomUUID(), memberOtherID, periodID, wbID)
	t.Cleanup(func() { gdb.Exec(`DELETE FROM employee_period_members WHERE employee_id = ?`, memberOtherID) })

	// Semua punya riwayat penempatan di buku ini; outsider sengaja bukan
	// anggota Karyawan Periode.
	for _, id := range []int64{memberGroupID, memberOtherID, outsiderID} {
		gdb.Exec(`INSERT INTO employee_work_histories
			(uuid, employee_id, work_base_id, start_date, end_date, periode_aktif, created_at, updated_at)
			VALUES (?, ?, ?, '2099-03-01', '2099-03-31', 0, NOW(), NOW())`,
			randomUUID(), id, wbID)
	}
	t.Cleanup(func() {
		gdb.Exec(`DELETE FROM employee_work_histories WHERE employee_id IN ?`,
			[]int64{memberGroupID, memberOtherID, outsiderID})
	})

	groupCode := fmt.Sprintf("IT-MS-GRP-%d", nano)
	gdb.Exec(`INSERT INTO employee_group_masters
		(uuid, work_base_id, group_label, name, code, is_active, created_at, updated_at)
		VALUES (?, ?, 'PERHITUNGAN', 'IT Group', ?, 1, NOW(), NOW())`,
		randomUUID(), wbID, groupCode)
	var masterID int64
	gdb.Raw(`SELECT id FROM employee_group_masters WHERE code = ?`, groupCode).Scan(&masterID)
	t.Cleanup(func() { gdb.Exec(`DELETE FROM employee_group_masters WHERE id = ?`, masterID) })

	// Pure snapshot: memberGroupID cocok lewat groups JSON di Karyawan Periode
	// tanpa keanggotaan live; memberOtherID punya keanggotaan live tetapi
	// snapshot NULL sehingga tidak boleh cocok.
	groupsJSON := fmt.Sprintf(`[{"label":"PERHITUNGAN","master_id":%d,"code":%q,"name":"IT Group"}]`, masterID, groupCode)
	gdb.Exec("UPDATE employee_period_members SET `groups` = ? WHERE employee_id = ? AND pay_period_id = ?",
		groupsJSON, memberGroupID, periodID)
	gdb.Exec(`INSERT INTO employee_group_members
		(uuid, employee_id, employee_group_master_id, work_base_id, created_at, updated_at)
		VALUES (?, ?, ?, ?, NOW(), NOW())`, randomUUID(), memberOtherID, masterID, wbID)
	t.Cleanup(func() {
		gdb.Exec(`DELETE FROM employee_group_members WHERE employee_group_master_id = ?`, masterID)
	})

	date := "2099-03-05"
	for _, id := range []int64{memberGroupID, memberOtherID, outsiderID} {
		seedManualDetect(t, gdb, id, date, nil)
	}
	t.Cleanup(func() {
		gdb.Exec(`DELETE FROM att_manual_detect WHERE employee_id IN ?`,
			[]int64{memberGroupID, memberOtherID, outsiderID})
	})

	fetch := func(group string) ([]int64, map[int64][]string) {
		t.Helper()
		url := fmt.Sprintf("/api/v1/attendance/manual-sync/data?period_id=%d&work_base_id=%d&start_date=%s&end_date=%s",
			periodID, wbID, date, date)
		if group != "" {
			url += "&group_codes[]=" + group
		}
		req := httptest.NewRequest(http.MethodGet, url, nil)
		w := httptest.NewRecorder()
		h.manualSyncData(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("manualSyncData http=%d body=%s", w.Code, w.Body.String())
		}
		var resp struct {
			Data []struct {
				Employee struct {
					ID         int64    `json:"id"`
					GroupCodes []string `json:"group_codes"`
				} `json:"employee"`
			} `json:"data"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decode display: %v (%s)", err, w.Body.String())
		}
		seen := map[int64]bool{}
		ids := []int64{}
		codes := map[int64][]string{}
		for _, row := range resp.Data {
			if !seen[row.Employee.ID] {
				seen[row.Employee.ID] = true
				ids = append(ids, row.Employee.ID)
				codes[row.Employee.ID] = row.Employee.GroupCodes
			}
		}
		return ids, codes
	}

	all, _ := fetch("")
	if len(all) != 2 {
		t.Fatalf("employees = %v, want only the 2 period members %d and %d", all, memberGroupID, memberOtherID)
	}
	for _, id := range all {
		if id == outsiderID {
			t.Fatalf("non-member %d leaked into display: %v", outsiderID, all)
		}
	}

	grouped, groupCodes := fetch(groupCode)
	if len(grouped) != 1 || grouped[0] != memberGroupID {
		t.Fatalf("group tab employees = %v, want only snapshot member %d", grouped, memberGroupID)
	}
	if got := groupCodes[memberGroupID]; len(got) != 1 || got[0] != groupCode {
		t.Fatalf("employee.group_codes = %v, want [%s]", got, groupCode)
	}
}

// ─── scratch helpers ────────────────────────────────────────────────

func seedManualSyncEmployee(t *testing.T, gdb *gorm.DB, code string) int64 {
	t.Helper()
	if err := gdb.Exec(`INSERT INTO employees
		(uuid, employee_code, name, is_active, created_at, updated_at)
		VALUES (?, ?, 'IT Manual Sync', 1, NOW(), NOW())`, randomUUID(), code).Error; err != nil {
		t.Fatalf("insert employee: %v", err)
	}
	var id int64
	gdb.Raw(`SELECT id FROM employees WHERE employee_code = ?`, code).Scan(&id)
	if id == 0 {
		t.Fatal("employee id not found")
	}
	t.Cleanup(func() { gdb.Exec(`DELETE FROM employees WHERE id = ?`, id) })
	return id
}

func seedManualSyncPattern(t *testing.T, gdb *gorm.DB, code, employeeType string) int64 {
	t.Helper()
	if err := gdb.Exec(`INSERT INTO sch_work_patterns
		(uuid, code, name, employee_type, sat_type, created_at, updated_at)
		VALUES (?, ?, 'IT Pattern', ?, 'off', NOW(), NOW())`, randomUUID(), code, employeeType).Error; err != nil {
		t.Fatalf("insert pattern: %v", err)
	}
	var id int64
	gdb.Raw(`SELECT id FROM sch_work_patterns WHERE code = ?`, code).Scan(&id)
	if id == 0 {
		t.Fatal("pattern id not found")
	}
	t.Cleanup(func() { gdb.Exec(`DELETE FROM sch_work_patterns WHERE id = ?`, id) })
	return id
}

func seedManualSyncShift(t *testing.T, gdb *gorm.DB, code string, overnight bool, start, end string) int64 {
	t.Helper()
	if err := gdb.Exec(`INSERT INTO sch_shifts
		(uuid, code, name, external_code, work_hour_start, work_hour_end,
		 check_in_start, check_in_end, check_out_start, check_out_end,
		 is_overnight, tolerance_minutes, has_modifier, is_dayoff, is_active, created_at, updated_at)
		VALUES (?, ?, 'IT Shift', 'P', ?, ?, '06:00:00', '10:00:00', '16:00:00', '20:00:00',
		 ?, 0, 0, 0, 1, NOW(), NOW())`, randomUUID(), code, start, end, overnight).Error; err != nil {
		t.Fatalf("insert shift: %v", err)
	}
	var id int64
	gdb.Raw(`SELECT id FROM sch_shifts WHERE code = ?`, code).Scan(&id)
	if id == 0 {
		t.Fatal("shift id not found")
	}
	t.Cleanup(func() { gdb.Exec(`DELETE FROM sch_shifts WHERE id = ?`, id) })
	return id
}

func seedManualSyncOvernightShift(t *testing.T, gdb *gorm.DB, code string) int64 {
	t.Helper()
	if err := gdb.Exec(`INSERT INTO sch_shifts
		(uuid, code, name, external_code, work_hour_start, work_hour_end,
		 check_in_start, check_in_end, check_out_start, check_out_end,
		 is_overnight, check_out_overnight_start, check_out_overnight_end,
		 tolerance_minutes, has_modifier, is_dayoff, is_active, created_at, updated_at)
		VALUES (?, ?, 'IT Overnight', 'ML', '22:00:00', '06:00:00',
		 '20:00:00', '23:59:00', '22:00:00', '23:59:00',
		 1, '00:00:00', '08:00:00', 0, 0, 0, 1, NOW(), NOW())`, randomUUID(), code).Error; err != nil {
		t.Fatalf("insert overnight shift: %v", err)
	}
	var id int64
	gdb.Raw(`SELECT id FROM sch_shifts WHERE code = ?`, code).Scan(&id)
	if id == 0 {
		t.Fatal("overnight shift id not found")
	}
	t.Cleanup(func() { gdb.Exec(`DELETE FROM sch_shifts WHERE id = ?`, id) })
	return id
}

func seedManualSyncRoster(t *testing.T, gdb *gorm.DB, empID int64, shiftID *int64, patID *int64, date, shiftCode, patternType, external, status string) {
	t.Helper()
	var sc any
	if shiftCode != "" {
		sc = shiftCode
	}
	if err := gdb.Exec(`INSERT INTO sch_employee_shift_rosters
		(uuid, employee_id, shift_id, work_pattern_id, date, shift_code, work_pattern_type,
		 external_code, is_holiday, is_sat, is_sun, status, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 0, 0, ?, NOW(), NOW())`,
		randomUUID(), empID, shiftID, patID, date, sc, patternType,
		external, status == "holiday", status).Error; err != nil {
		t.Fatalf("insert roster: %v", err)
	}
	t.Cleanup(func() {
		gdb.Exec(`DELETE FROM sch_employee_shift_rosters WHERE employee_id = ? AND date = ?`, empID, date)
	})
}

func seedManualDetect(t *testing.T, gdb *gorm.DB, empID int64, date string, shiftID *int64) int64 {
	t.Helper()
	if err := gdb.Exec(`INSERT INTO att_manual_detect
		(uuid, employee_id, date, shift_id, review_status, time_scan_result, created_at, updated_at)
		VALUES (?, ?, ?, ?, 'perhatian', '{"all_logs":[],"auto_detect":null}', NOW(), NOW())`,
		randomUUID(), empID, date, shiftID).Error; err != nil {
		t.Fatalf("insert manual detect: %v", err)
	}
	var id int64
	gdb.Raw(`SELECT id FROM att_manual_detect WHERE employee_id = ? AND date = ?`, empID, date).Scan(&id)
	if id == 0 {
		t.Fatal("manual detect id not found")
	}
	return id
}

func postManualSyncSave(t *testing.T, h *handler, body map[string]any) (int, bool, string) {
	t.Helper()
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/attendance/manual-sync/save", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.manualSyncSave(w, req)
	var resp struct {
		Success bool `json:"success"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &resp)
	return w.Code, resp.Success, w.Body.String()
}
