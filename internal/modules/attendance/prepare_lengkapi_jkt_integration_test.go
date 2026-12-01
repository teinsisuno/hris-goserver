package attendance

import (
	"bytes"
	"database/sql"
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

func TestPrepareLengkapiJKTScopesAndSkips(t *testing.T) {
	gdb, h := manualSyncTestHandler(t)
	nano := time.Now().UnixNano()
	periodID, wbID, memberID := seedManualSyncScope(t, gdb, nano)

	kodeA := fmt.Sprintf("IT-JKT-A-%d", nano)
	kodeB := fmt.Sprintf("IT-JKT-B-%d", nano)
	masterA := seedJKTGroupMaster(t, gdb, wbID, kodeA)
	masterB := seedJKTGroupMaster(t, gdb, wbID, kodeB)
	seedJKTGroupMember(t, gdb, memberID, masterA, wbID)
	seedJKTGroupMember(t, gdb, memberID, masterB, wbID)

	secondID := seedManualSyncEmployee(t, gdb, fmt.Sprintf("IT-JKT-M2-%d", nano))
	addJKTPeriodMember(t, gdb, secondID, periodID, wbID)
	seedJKTGroupMember(t, gdb, secondID, masterA, wbID)
	seedJKTGroupMember(t, gdb, secondID, masterB, wbID)

	outsiderID := seedManualSyncEmployee(t, gdb, fmt.Sprintf("IT-JKT-OUT-%d", nano))
	addJKTPeriodMember(t, gdb, outsiderID, periodID, wbID)

	patID := seedManualSyncPattern(t, gdb, fmt.Sprintf("IT-JKT-P-%d", nano), "FIXED")
	shiftID := seedManualSyncShift(t, gdb, fmt.Sprintf("IT-JKT-S-%d", nano), false, "08:00:00", "17:00:00")

	for _, d := range []string{"2099-03-01", "2099-03-02", "2099-03-03", "2099-03-04", "2099-03-05", "2099-03-06"} {
		seedManualSyncRoster(t, gdb, memberID, &shiftID, &patID, d, "", "FIXED", "P", "scheduled")
	}
	seedManualSyncRoster(t, gdb, outsiderID, &shiftID, &patID, "2099-03-02", "", "FIXED", "P", "scheduled")
	seedManualSyncRoster(t, gdb, secondID, &shiftID, &patID, "2099-03-02", "", "FIXED", "P", "scheduled")
	if err := gdb.Exec(`UPDATE sch_employee_shift_rosters SET deleted_at = NOW()
		WHERE employee_id = ? AND date = ?`, secondID, "2099-03-02").Error; err != nil {
		t.Fatalf("soft-delete roster: %v", err)
	}

	holidayUUID := randomUUID()
	if err := gdb.Exec(`INSERT INTO sch_holidays
		(uuid, date, name, type, is_national_holiday, is_company_holiday, created_at, updated_at)
		VALUES (?, '2099-03-03', 'IT Holiday', 'national', 1, 0, NOW(), NOW())`, holidayUUID).Error; err != nil {
		t.Fatalf("insert holiday: %v", err)
	}
	t.Cleanup(func() { gdb.Exec(`DELETE FROM sch_holidays WHERE uuid = ?`, holidayUUID) })

	seedJKTLeave(t, gdb, memberID, "2099-03-04", fmt.Sprintf("IT-JKT-LV-%d", nano))

	for _, d := range []string{"2099-03-01", "2099-03-02", "2099-03-03", "2099-03-04"} {
		seedJKTPrepare(t, gdb, memberID, d, false)
	}
	seedJKTPrepare(t, gdb, memberID, "2099-03-05", true)
	seedJKTPrepare(t, gdb, outsiderID, "2099-03-02", false)
	seedJKTPrepare(t, gdb, secondID, "2099-03-02", false)
	if err := gdb.Exec(`INSERT INTO att_prepares
		(uuid, employee_id, date, periode_start, periode_end, status, review_status, deleted_at, created_at, updated_at)
		VALUES (?, ?, '2099-03-06', '2099-03-01', '2099-03-31', 'absent', 'cek', NOW(), NOW(), NOW())`,
		randomUUID(), memberID).Error; err != nil {
		t.Fatalf("insert soft-deleted prepare: %v", err)
	}
	t.Cleanup(func() { gdb.Exec(`DELETE FROM att_prepares WHERE employee_id = ?`, memberID) })

	stats, err := h.lengkapiJKTPrepare(periodID, wbID, "PERHITUNGAN", []string{kodeA, kodeB}, "2099-03-01", "2099-03-06")
	if err != nil {
		t.Fatalf("lengkapiJKTPrepare: %v", err)
	}
	if stats["dilengkapi"] != 1 || stats["diisi_in"] != 1 || stats["diisi_out"] != 1 ||
		stats["terkunci"] != 1 || stats["gagal"] != 0 {
		t.Fatalf("stats = %+v, want dilengkapi=1 diisi_in=1 diisi_out=1 terkunci=1 gagal=0", stats)
	}

	var filled struct {
		CheckIn  sql.NullTime `gorm:"column:check_in"`
		CheckOut sql.NullTime `gorm:"column:check_out"`
		Status   string       `gorm:"column:status"`
		Review   string       `gorm:"column:review_status"`
	}
	gdb.Raw(`SELECT check_in, check_out, status, review_status FROM att_prepares
		WHERE employee_id = ? AND date = '2099-03-02' AND deleted_at IS NULL`, memberID).Scan(&filled)
	if !filled.CheckIn.Valid || filled.CheckIn.Time.Format("15:04") != "08:00" ||
		!filled.CheckOut.Valid || filled.CheckOut.Time.Format("15:04") != "17:00" {
		t.Fatalf("filled times = %+v, want 08:00/17:00", filled)
	}
	if filled.Status != "hadir" || filled.Review != "cek" {
		t.Fatalf("filled status/review = %q/%q, want hadir/cek", filled.Status, filled.Review)
	}

	for _, d := range []string{"2099-03-01", "2099-03-03", "2099-03-04", "2099-03-05"} {
		var row struct {
			CheckIn  sql.NullTime `gorm:"column:check_in"`
			CheckOut sql.NullTime `gorm:"column:check_out"`
		}
		gdb.Raw(`SELECT check_in, check_out FROM att_prepares
			WHERE employee_id = ? AND date = ? AND deleted_at IS NULL`, memberID, d).Scan(&row)
		if row.CheckIn.Valid || row.CheckOut.Valid {
			t.Fatalf("%s changed: in=%v out=%v, want NULL", d, row.CheckIn, row.CheckOut)
		}
	}

	for _, empID := range []int64{outsiderID, secondID} {
		var row struct {
			CheckIn sql.NullTime `gorm:"column:check_in"`
		}
		gdb.Raw(`SELECT check_in FROM att_prepares
			WHERE employee_id = ? AND date = '2099-03-02' AND deleted_at IS NULL`, empID).Scan(&row)
		if row.CheckIn.Valid {
			t.Fatalf("employee %d should not be processed: check_in=%v", empID, row.CheckIn)
		}
	}

	var activeOnNoRow int64
	gdb.Raw(`SELECT COUNT(*) FROM att_prepares
		WHERE employee_id = ? AND date = '2099-03-06' AND deleted_at IS NULL`, memberID).Scan(&activeOnNoRow)
	if activeOnNoRow != 0 {
		t.Fatalf("new prepare row created for 2099-03-06: %d", activeOnNoRow)
	}
	var allOnNoRow int64
	gdb.Raw(`SELECT COUNT(*) FROM att_prepares WHERE employee_id = ? AND date = '2099-03-06'`, memberID).Scan(&allOnNoRow)
	if allOnNoRow != 1 {
		t.Fatalf("soft-deleted row count = %d, want 1", allOnNoRow)
	}
}

func TestLengkapiJKTNoMatchingCodes(t *testing.T) {
	gdb, h := manualSyncTestHandler(t)
	nano := time.Now().UnixNano()
	periodID, wbID, memberID := seedManualSyncScope(t, gdb, nano)

	patID := seedManualSyncPattern(t, gdb, fmt.Sprintf("IT-JKT-NM-P-%d", nano), "FIXED")
	shiftID := seedManualSyncShift(t, gdb, fmt.Sprintf("IT-JKT-NM-S-%d", nano), false, "08:00:00", "17:00:00")
	seedManualSyncRoster(t, gdb, memberID, &shiftID, &patID, "2099-03-02", "", "FIXED", "P", "scheduled")
	seedJKTPrepare(t, gdb, memberID, "2099-03-02", false)

	stats, err := h.lengkapiJKTPrepare(periodID, wbID, "PERHITUNGAN", []string{"TIDAK-ADA"}, "2099-03-02", "2099-03-02")
	if err != nil {
		t.Fatalf("lengkapiJKTPrepare: %v", err)
	}
	for key, value := range stats {
		if value != 0 {
			t.Fatalf("stats[%s] = %d, want 0 (stats=%+v)", key, value, stats)
		}
	}

	var checkIn sql.NullTime
	gdb.Raw(`SELECT check_in FROM att_prepares WHERE employee_id = ? AND date = '2099-03-02' AND deleted_at IS NULL`, memberID).Scan(&checkIn)
	if checkIn.Valid {
		t.Fatalf("row changed despite no matching code: check_in=%v", checkIn)
	}
}

func TestPrepareLengkapiJKTRejectsUnconfigured(t *testing.T) {
	gdb, h := manualSyncTestHandler(t)

	code, _ := postPrepareLengkapiJKT(t, h, map[string]any{})
	if code != http.StatusUnprocessableEntity {
		t.Fatalf("empty body http = %d, want 422", code)
	}

	periodID, wbID := seedJKTCurrentScope(t, gdb)
	setJKTConfig(t, gdb, `{"lengkapi_jkt_group_label":"","lengkapi_jkt_group_codes":[]}`)

	code, body := postPrepareLengkapiJKT(t, h, map[string]any{
		"period_id":    periodID,
		"work_base_id": wbID,
		"start_date":   today(),
		"end_date":     today(),
	})
	if code != http.StatusUnprocessableEntity {
		t.Fatalf("unconfigured http = %d (%s), want 422", code, body)
	}
}

func TestPrepareLengkapiJKTDateRules(t *testing.T) {
	gdb, h := manualSyncTestHandler(t)
	nano := time.Now().UnixNano()
	periodID, wbID, _ := seedManualSyncScope(t, gdb, nano)

	code, body := postPrepareLengkapiJKT(t, h, map[string]any{
		"period_id":    periodID,
		"work_base_id": wbID,
		"start_date":   "2099-03-05",
		"end_date":     "2099-03-10",
	})
	if code != http.StatusUnprocessableEntity {
		t.Fatalf("future range http = %d (%s), want 422", code, body)
	}

	code, body = postPrepareLengkapiJKT(t, h, map[string]any{
		"period_id":    periodID,
		"work_base_id": wbID,
		"start_date":   "2099-02-01",
		"end_date":     "2099-02-10",
	})
	if code != http.StatusUnprocessableEntity {
		t.Fatalf("out-of-period range http = %d (%s), want 422", code, body)
	}
}

func TestPrepareLengkapiJKTClampsFuture(t *testing.T) {
	gdb, h := manualSyncTestHandler(t)
	nano := time.Now().UnixNano()
	periodID, wbID := seedJKTCurrentScope(t, gdb)

	var periodEnd string
	gdb.Raw(`SELECT DATE_FORMAT(end_date,'%Y-%m-%d') FROM pay_periods WHERE id = ?`, periodID).Scan(&periodEnd)
	todayStr := today()
	if periodEnd <= todayStr {
		t.Skip("period has no day after today")
	}
	tomorrow := time.Now().AddDate(0, 0, 1).Format("2006-01-02")

	kode := fmt.Sprintf("IT-JKT-CL-%d", nano)
	masterID := seedJKTGroupMaster(t, gdb, wbID, kode)
	empID := seedManualSyncEmployee(t, gdb, fmt.Sprintf("IT-JKT-CL-E-%d", nano))
	addJKTPeriodMember(t, gdb, empID, periodID, wbID)
	seedJKTGroupMember(t, gdb, empID, masterID, wbID)

	patID := seedManualSyncPattern(t, gdb, fmt.Sprintf("IT-JKT-CL-P-%d", nano), "FIXED")
	shiftID := seedManualSyncShift(t, gdb, fmt.Sprintf("IT-JKT-CL-S-%d", nano), false, "08:00:00", "17:00:00")
	seedManualSyncRoster(t, gdb, empID, &shiftID, &patID, tomorrow, "", "FIXED", "P", "scheduled")
	seedJKTPrepare(t, gdb, empID, tomorrow, false)

	setJKTConfig(t, gdb, fmt.Sprintf(`{"lengkapi_jkt_group_label":"PERHITUNGAN","lengkapi_jkt_group_codes":[%q]}`, kode))

	code, body := postPrepareLengkapiJKT(t, h, map[string]any{
		"period_id":    periodID,
		"work_base_id": wbID,
		"start_date":   todayStr,
		"end_date":     periodEnd,
	})
	if code != http.StatusOK {
		t.Fatalf("http = %d (%s), want 200", code, body)
	}

	var checkIn sql.NullTime
	gdb.Raw(`SELECT check_in FROM att_prepares WHERE employee_id = ? AND date = ? AND deleted_at IS NULL`, empID, tomorrow).Scan(&checkIn)
	if checkIn.Valid {
		t.Fatalf("future row filled: check_in=%v, want NULL", checkIn)
	}
}

func TestLengkapiJKTPrepareReturnsErrorOnDBFailure(t *testing.T) {
	if os.Getenv("HRIS_ATT_IT") != "1" {
		t.Skip("set HRIS_ATT_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	sqlDB, err := gdb.DB()
	if err != nil {
		t.Fatalf("sql db: %v", err)
	}
	if err := sqlDB.Close(); err != nil {
		t.Fatalf("close db: %v", err)
	}
	h := &handler{deps: &core.Deps{DB: gdb, Cfg: cfg}}

	if _, err := h.lengkapiJKTPrepare(1, 1, "PERHITUNGAN", []string{"X"}, "2099-03-01", "2099-03-02"); err == nil {
		t.Fatal("lengkapiJKTPrepare returned nil error with a closed database")
	}
}

func postPrepareLengkapiJKT(t *testing.T, h *handler, body map[string]any) (int, string) {
	t.Helper()
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/attendance/prepare/lengkapi-jkt", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.prepareLengkapiJKT(w, req)
	return w.Code, w.Body.String()
}

func seedJKTGroupMaster(t *testing.T, gdb *gorm.DB, wbID int64, code string) int64 {
	t.Helper()
	if err := gdb.Exec(`INSERT INTO employee_group_masters
		(uuid, work_base_id, group_label, name, code, is_active, created_at, updated_at)
		VALUES (?, ?, 'PERHITUNGAN', 'IT JKT Group', ?, 1, NOW(), NOW())`,
		randomUUID(), wbID, code).Error; err != nil {
		t.Fatalf("insert group master: %v", err)
	}
	var id int64
	gdb.Raw(`SELECT id FROM employee_group_masters WHERE code = ? ORDER BY id DESC LIMIT 1`, code).Scan(&id)
	if id == 0 {
		t.Fatal("group master id not found")
	}
	t.Cleanup(func() { gdb.Exec(`DELETE FROM employee_group_masters WHERE id = ?`, id) })
	return id
}

func seedJKTGroupMember(t *testing.T, gdb *gorm.DB, empID, masterID, wbID int64) {
	t.Helper()
	if err := gdb.Exec(`INSERT INTO employee_group_members
		(uuid, employee_id, employee_group_master_id, work_base_id, created_at, updated_at)
		VALUES (?, ?, ?, ?, NOW(), NOW())`, randomUUID(), empID, masterID, wbID).Error; err != nil {
		t.Fatalf("insert group member: %v", err)
	}
	t.Cleanup(func() {
		gdb.Exec(`DELETE FROM employee_group_members WHERE employee_id = ? AND employee_group_master_id = ?`, empID, masterID)
	})
}

func addJKTPeriodMember(t *testing.T, gdb *gorm.DB, empID, periodID, wbID int64) {
	t.Helper()
	if err := gdb.Exec(`INSERT INTO employee_period_members
		(uuid, employee_id, pay_period_id, work_base_id, created_at, updated_at)
		VALUES (?, ?, ?, ?, NOW(), NOW())`, randomUUID(), empID, periodID, wbID).Error; err != nil {
		t.Fatalf("insert period member: %v", err)
	}
	t.Cleanup(func() {
		gdb.Exec(`DELETE FROM employee_period_members WHERE employee_id = ? AND pay_period_id = ?`, empID, periodID)
	})
}

func seedJKTPrepare(t *testing.T, gdb *gorm.DB, empID int64, date string, locked bool) int64 {
	t.Helper()
	if err := gdb.Exec(`INSERT INTO att_prepares
		(uuid, employee_id, date, periode_start, periode_end, status, review_status, is_locked, created_at, updated_at)
		VALUES (?, ?, ?, '2099-03-01', '2099-03-31', 'absent', 'cek', ?, NOW(), NOW())`,
		randomUUID(), empID, date, locked).Error; err != nil {
		t.Fatalf("insert prepare: %v", err)
	}
	var id int64
	gdb.Raw(`SELECT id FROM att_prepares WHERE employee_id = ? AND date = ? ORDER BY id DESC LIMIT 1`, empID, date).Scan(&id)
	t.Cleanup(func() { gdb.Exec(`DELETE FROM att_prepares WHERE employee_id = ?`, empID) })
	return id
}

func seedJKTLeave(t *testing.T, gdb *gorm.DB, empID int64, date, code string) {
	t.Helper()
	if err := gdb.Exec(`INSERT INTO leave_types
		(uuid, code, name, category, balance_type, day_count_basis, is_active, sort_order, created_at, updated_at)
		VALUES (?, ?, 'IT Cuti', 'leave', 'none', 'calendar', 1, 0, NOW(), NOW())`,
		randomUUID(), code).Error; err != nil {
		t.Fatalf("insert leave type: %v", err)
	}
	var typeID int64
	gdb.Raw(`SELECT id FROM leave_types WHERE code = ? ORDER BY id DESC LIMIT 1`, code).Scan(&typeID)
	reqUUID := randomUUID()
	if err := gdb.Exec(`INSERT INTO leave_requests
		(uuid, employee_id, leave_type_id, start_date, end_date, tanggal_transaksi,
		 days_requested, days_calendar, days_working, day_count_basis, reason, status, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, 1, 1, 1, 'calendar', 'IT', 'approved', NOW(), NOW())`,
		reqUUID, empID, typeID, date, date, date).Error; err != nil {
		t.Fatalf("insert leave request: %v", err)
	}
	var reqID int64
	gdb.Raw(`SELECT id FROM leave_requests WHERE uuid = ?`, reqUUID).Scan(&reqID)
	if err := gdb.Exec(`INSERT INTO leave_request_days
		(uuid, leave_request_id, employee_id, date, portion, is_working_day, day_source, created_at, updated_at)
		VALUES (?, ?, ?, ?, 1, 1, 'manual', NOW(), NOW())`,
		randomUUID(), reqID, empID, date).Error; err != nil {
		t.Fatalf("insert leave day: %v", err)
	}
	t.Cleanup(func() {
		gdb.Exec(`DELETE FROM leave_request_days WHERE leave_request_id = ?`, reqID)
		gdb.Exec(`DELETE FROM leave_requests WHERE id = ?`, reqID)
		gdb.Exec(`DELETE FROM leave_types WHERE id = ?`, typeID)
	})
}

func seedJKTCurrentScope(t *testing.T, gdb *gorm.DB) (periodID, wbID int64) {
	t.Helper()
	todayStr := today()
	gdb.Raw(`SELECT id FROM pay_periods
		WHERE start_date <= ? AND end_date >= ? AND deleted_at IS NULL
		ORDER BY start_date LIMIT 1`, todayStr, todayStr).Scan(&periodID)
	if periodID == 0 {
		u := randomUUID()
		now := time.Now()
		start := now.AddDate(0, 0, -15).Format("2006-01-02")
		end := now.AddDate(0, 0, 15).Format("2006-01-02")
		if err := gdb.Exec(`INSERT INTO pay_periods
			(uuid, name, period_year, period_month, status, start_date, end_date, is_split, created_at, updated_at)
			VALUES (?, 'IT JKT Current', ?, ?, 'active', ?, ?, 0, NOW(), NOW())`,
			u, now.Year(), int(now.Month()), start, end).Error; err != nil {
			t.Fatalf("insert current period: %v", err)
		}
		gdb.Raw(`SELECT id FROM pay_periods WHERE uuid = ?`, u).Scan(&periodID)
		t.Cleanup(func() { gdb.Exec(`DELETE FROM pay_periods WHERE id = ?`, periodID) })
	}

	wbCode := fmt.Sprintf("ITJKT%08d", time.Now().UnixNano()%100_000_000)
	if err := gdb.Exec(`INSERT INTO work_bases
		(uuid, code, name, type, is_active, created_at, updated_at)
		VALUES (?, ?, 'IT JKT WB', 'plant', 1, NOW(), NOW())`,
		randomUUID(), wbCode).Error; err != nil {
		t.Fatalf("insert work base: %v", err)
	}
	gdb.Raw(`SELECT id FROM work_bases WHERE code = ?`, wbCode).Scan(&wbID)
	t.Cleanup(func() { gdb.Exec(`DELETE FROM work_bases WHERE id = ?`, wbID) })
	return periodID, wbID
}

func setJKTConfig(t *testing.T, gdb *gorm.DB, payload string) {
	t.Helper()
	var row struct {
		ID     int64  `gorm:"column:id"`
		Config []byte `gorm:"column:config"`
	}
	gdb.Raw(`SELECT id, config FROM attendance_configs
		WHERE page = 'sync-kehadiran' ORDER BY id LIMIT 1`).Scan(&row)
	if row.ID > 0 {
		t.Cleanup(func() {
			gdb.Exec(`UPDATE attendance_configs SET config = ? WHERE id = ?`, row.Config, row.ID)
		})
		if err := gdb.Exec(`UPDATE attendance_configs SET config = ? WHERE id = ?`, payload, row.ID).Error; err != nil {
			t.Fatalf("update config: %v", err)
		}
		return
	}
	u := randomUUID()
	if err := gdb.Exec(`INSERT INTO attendance_configs
		(uuid, scope_type, version, page, config, created_at, updated_at)
		VALUES (?, 'instance', 1, 'sync-kehadiran', ?, NOW(), NOW())`, u, payload).Error; err != nil {
		t.Fatalf("insert config: %v", err)
	}
	var id int64
	gdb.Raw(`SELECT id FROM attendance_configs WHERE uuid = ?`, u).Scan(&id)
	t.Cleanup(func() { gdb.Exec(`DELETE FROM attendance_configs WHERE id = ?`, id) })
}
