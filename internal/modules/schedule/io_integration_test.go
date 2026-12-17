package schedule

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"hris/internal/config"
	"hris/internal/db"
)

// HRIS_REPORT_IT=1 go test ./internal/modules/schedule -run 'RoundTripDB' -v
func openReportIT(t *testing.T) *gorm.DB {
	t.Helper()
	if os.Getenv("HRIS_REPORT_IT") != "1" {
		t.Skip("set HRIS_REPORT_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	return gdb
}

func roundTripWorkbook(t *testing.T, sheets []reportSheet) []ioSheet {
	t.Helper()
	f, err := buildReportFile(sheets)
	if err != nil {
		t.Fatalf("buildReportFile: %v", err)
	}
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		t.Fatalf("Write: %v", err)
	}
	_ = f.Close()
	out, err := readXLSXSheets(buf.Bytes())
	if err != nil {
		t.Fatalf("readXLSXSheets: %v", err)
	}
	return out
}

func TestWorkPatternExportImportRoundTripDB(t *testing.T) {
	gdb := openReportIT(t)
	nano := time.Now().UnixNano()
	shiftCode := "IT-RT-SH-" + itoa(nano)
	patCode := "IT-RT-WP-" + itoa(nano)

	if err := gdb.Exec(`INSERT INTO sch_shifts
		(uuid, code, name, external_code, is_active, created_at, updated_at)
		VALUES (UUID(), ?, 'IT Shift Roundtrip', 'P1', 1, NOW(), NOW())`, shiftCode).Error; err != nil {
		t.Fatalf("insert shift: %v", err)
	}
	var shiftID int64
	gdb.Raw(`SELECT id FROM sch_shifts WHERE code = ? AND deleted_at IS NULL`, shiftCode).Scan(&shiftID)
	if shiftID == 0 {
		t.Fatal("shift id tidak ditemukan")
	}
	t.Cleanup(func() {
		gdb.Exec(`DELETE FROM sch_work_pattern_details WHERE work_pattern_id IN (SELECT id FROM sch_work_patterns WHERE code = ?)`, patCode)
		gdb.Exec(`DELETE FROM sch_work_patterns WHERE code = ?`, patCode)
		gdb.Exec(`DELETE FROM sch_shifts WHERE id = ?`, shiftID)
	})

	if err := gdb.Exec(`INSERT INTO sch_work_patterns
		(uuid, code, name, description, employee_type, cut_off_date, sun_overtime, work_day,
		 sat_type, is_half_day_all, work_day_hours, half_day_hours, wd_rest_hours, hd_rest_hours,
		 is_active, created_at, updated_at)
		VALUES (UUID(), ?, 'IT Pola Roundtrip', NULL, NULL, NULL, 0, 6,
		 'full', 1, 7, 3, 2, 1, 1, NOW(), NOW())`, patCode).Error; err != nil {
		t.Fatalf("insert pattern: %v", err)
	}
	var patternID int64
	var patternUUID string
	gdb.Raw(`SELECT id, uuid FROM sch_work_patterns WHERE code = ? AND deleted_at IS NULL`, patCode).
		Row().Scan(&patternID, &patternUUID)
	if patternID == 0 {
		t.Fatal("pattern id tidak ditemukan")
	}
	if err := gdb.Exec(`INSERT INTO sch_work_pattern_details
		(uuid, work_pattern_id, shift_id, name, cycle_day, day_number, day_type,
		 is_workday, is_half_day, date_label, created_at, updated_at)
		VALUES (UUID(), ?, ?, 'Siklus IT', 2, 1, 'work_day', 1, 0, 'Senin', NOW(), NOW()),
		       (UUID(), ?, NULL, 'Siklus IT', 2, 2, 'day_off', 0, 0, NULL, NOW(), NOW()),
		       (UUID(), ?, ?, NULL, 1, 1, 'day_off', 0, 0, NULL, NOW(), NOW())`,
		patternID, shiftID, patternID, patternID, shiftID).Error; err != nil {
		t.Fatalf("insert details: %v", err)
	}

	allPatterns, allDetails, err := loadWorkPatternExportData(gdb)
	if err != nil {
		t.Fatalf("loadWorkPatternExportData: %v", err)
	}
	var patterns []workPatternExportRow
	for _, p := range allPatterns {
		if p.ID == patternID {
			patterns = append(patterns, p)
		}
	}
	var details []workPatternDetailExportRow
	for _, d := range allDetails {
		if d.PatternID == patternID {
			details = append(details, d)
		}
	}
	if len(patterns) != 1 || len(details) != 3 {
		t.Fatalf("export data = %d pola / %d detail, want 1 / 3", len(patterns), len(details))
	}
	// Referensi kode berbeda kasus harus tetap menemukan data lama (kolasi DB),
	// dan update tidak boleh mengubah kode tersimpan.
	patterns[0].Code = strings.ToLower(patterns[0].Code)
	for i := range details {
		details[i].PatternCode = strings.ToLower(details[i].PatternCode)
		if details[i].ShiftCode != nil {
			lower := strings.ToLower(*details[i].ShiftCode)
			details[i].ShiftCode = &lower
		}
	}

	sheets := roundTripWorkbook(t, buildWorkPatternReportSheets(patterns, details, false))
	analysis := analyseWorkPatternImport(sheets, newDBWPLookup(gdb))
	if analysis.HeaderError != "" {
		t.Fatalf("HeaderError = %q", analysis.HeaderError)
	}
	if len(analysis.Rows) != 1 || analysis.Rows[0].Status != "siap" || analysis.Rows[0].Action != "perbarui" {
		t.Fatalf("rows = %+v", analysis.Rows)
	}
	if len(analysis.Plans) != 1 || !analysis.Plans[0].ReplaceDetails || len(analysis.Plans[0].Details) != 3 {
		t.Fatalf("plans = %+v", analysis.Plans)
	}
	if analysis.Summary["detail_total"] != 3 || analysis.Summary["detail_siap"] != 3 || analysis.Summary["detail_gagal"] != 0 {
		t.Errorf("summary = %v", analysis.Summary)
	}

	var created, updated, detailRows int
	err = gdb.Transaction(func(tx *gorm.DB) error {
		var txErr error
		created, updated, detailRows, txErr = applyWorkPatternPlans(tx, analysis.Plans, 0)
		return txErr
	})
	if err != nil {
		t.Fatalf("applyWorkPatternPlans: %v", err)
	}
	if created != 0 || updated != 1 || detailRows != 3 {
		t.Errorf("apply = created %d updated %d details %d, want 0/1/3", created, updated, detailRows)
	}

	var pat struct {
		UUID         string         `gorm:"column:uuid"`
		Code         string         `gorm:"column:code"`
		Name         string         `gorm:"column:name"`
		Description  sql.NullString `gorm:"column:description"`
		EmployeeType sql.NullString `gorm:"column:employee_type"`
		CutOffDate   sql.NullInt64  `gorm:"column:cut_off_date"`
		SunOvertime  bool           `gorm:"column:sun_overtime"`
		WorkDay      int64          `gorm:"column:work_day"`
		SatType      string         `gorm:"column:sat_type"`
		IsHalfDayAll bool           `gorm:"column:is_half_day_all"`
		WorkDayHours int64          `gorm:"column:work_day_hours"`
		HalfDayHours int64          `gorm:"column:half_day_hours"`
		WdRestHours  int64          `gorm:"column:wd_rest_hours"`
		HdRestHours  int64          `gorm:"column:hd_rest_hours"`
		IsActive     bool           `gorm:"column:is_active"`
	}
	gdb.Raw(`SELECT uuid, code, name, description, employee_type, cut_off_date,
		sun_overtime, work_day, sat_type, is_half_day_all, work_day_hours, half_day_hours,
		wd_rest_hours, hd_rest_hours, is_active
		FROM sch_work_patterns WHERE id = ?`, patternID).Scan(&pat)
	if pat.UUID != patternUUID || pat.Code != patCode || pat.Name != "IT Pola Roundtrip" ||
		pat.Description.Valid || pat.EmployeeType.Valid || pat.CutOffDate.Valid ||
		pat.SunOvertime || pat.WorkDay != 6 || pat.SatType != "full" ||
		!pat.IsHalfDayAll || pat.WorkDayHours != 7 || pat.HalfDayHours != 3 ||
		pat.WdRestHours != 2 || pat.HdRestHours != 1 || !pat.IsActive {
		t.Errorf("pattern setelah round-trip = %+v (uuid asli %s)", pat, patternUUID)
	}

	type detailRow struct {
		Name       sql.NullString `gorm:"column:name"`
		CycleDay   int64          `gorm:"column:cycle_day"`
		DayNumber  int64          `gorm:"column:day_number"`
		DayType    string         `gorm:"column:day_type"`
		ShiftID    sql.NullInt64  `gorm:"column:shift_id"`
		IsWorkday  bool           `gorm:"column:is_workday"`
		IsHalfDay  bool           `gorm:"column:is_half_day"`
		DateLabel  sql.NullString `gorm:"column:date_label"`
	}
	var gotDetails []detailRow
	gdb.Raw(`SELECT name, cycle_day, day_number, day_type, shift_id, is_workday,
		is_half_day, date_label FROM sch_work_pattern_details
		WHERE work_pattern_id = ? ORDER BY id`, patternID).Scan(&gotDetails)
	if len(gotDetails) != 3 {
		t.Fatalf("detail rows = %d, want 3", len(gotDetails))
	}
	checkDetail := func(idx int, nameValid bool, name string, cycleDay, dayNumber int64, dayType string, shiftValid bool, isWorkday bool, dateValid bool, date string) {
		t.Helper()
		d := gotDetails[idx]
		if d.Name.Valid != nameValid || (nameValid && d.Name.String != name) ||
			d.CycleDay != cycleDay || d.DayNumber != dayNumber || d.DayType != dayType ||
			d.ShiftID.Valid != shiftValid || (shiftValid && d.ShiftID.Int64 != shiftID) ||
			d.IsWorkday != isWorkday || d.IsHalfDay ||
			d.DateLabel.Valid != dateValid || (dateValid && d.DateLabel.String != date) {
			t.Errorf("detail[%d] = %+v", idx, d)
		}
	}
	checkDetail(0, true, "Siklus IT", 2, 1, "work_day", true, true, true, "Senin")
	checkDetail(1, true, "Siklus IT", 2, 2, "day_off", false, false, false, "")
	checkDetail(2, false, "", 1, 1, "day_off", true, false, false, "")
}

func TestShiftExportImportRoundTripDB(t *testing.T) {
	gdb := openReportIT(t)
	nano := time.Now().UnixNano()
	patCode := "IT-RT-SHP-" + itoa(nano)
	shiftCode := "IT-RT-SHIFT-" + itoa(nano)

	if err := gdb.Exec(`INSERT INTO sch_work_patterns
		(uuid, code, name, work_day, sat_type, is_active, created_at, updated_at)
		VALUES (UUID(), ?, 'IT Pola Shift', 5, 'off', 1, NOW(), NOW())`, patCode).Error; err != nil {
		t.Fatalf("insert pattern: %v", err)
	}
	t.Cleanup(func() {
		gdb.Exec(`DELETE FROM sch_shifts WHERE code = ?`, shiftCode)
		gdb.Exec(`DELETE FROM sch_work_patterns WHERE code = ?`, patCode)
	})
	var patternID int64
	gdb.Raw(`SELECT id FROM sch_work_patterns WHERE code = ? AND deleted_at IS NULL`, patCode).Scan(&patternID)
	if patternID == 0 {
		t.Fatal("pattern id tidak ditemukan")
	}
	if err := gdb.Exec(`INSERT INTO sch_shifts
		(uuid, work_pattern_id, code, name, external_code, work_hour_start, work_hour_end,
		 check_in_start, check_in_end, check_out_start, check_out_end, is_overnight,
		 tolerance_minutes, min_work_hours, has_overtime, has_modifier, is_weekend, is_dayoff,
		 is_active, metadata, created_at, updated_at)
		VALUES (UUID(), ?, ?, 'IT Shift Roundtrip', 'X1', '08:00:00', '17:00:00',
		 '07:30:00', '08:30:00', '17:00:00', '18:00:00', 0,
		 15, 8, 1, 0, 1, 0, 1,
		 '{"color":"#123456","legacy":"keep","is_special":true,"special_hour_start":"09:00:00","special_hour_end":"12:00:00"}',
		 NOW(), NOW())`, patternID, shiftCode).Error; err != nil {
		t.Fatalf("insert shift: %v", err)
	}
	var shiftID int64
	var shiftUUID string
	gdb.Raw(`SELECT id, uuid FROM sch_shifts WHERE code = ? AND deleted_at IS NULL`, shiftCode).
		Row().Scan(&shiftID, &shiftUUID)
	if shiftID == 0 {
		t.Fatal("shift id tidak ditemukan")
	}

	all, err := loadShiftExportData(gdb)
	if err != nil {
		t.Fatalf("loadShiftExportData: %v", err)
	}
	var rows []shiftExportRow
	for _, r := range all {
		if r.ID == shiftID {
			rows = append(rows, r)
		}
	}
	if len(rows) != 1 {
		t.Fatalf("export rows = %d, want 1", len(rows))
	}
	// Kode shift & kode pola berbeda kasus: lookup DB harus tetap menemukan
	// baris lama dan update tidak mengubah `code` tersimpan.
	rows[0].Code = strings.ToLower(rows[0].Code)
	rows[0].PatternCode = sql.NullString{Valid: true, String: strings.ToLower(patCode)}

	sheets := roundTripWorkbook(t, buildShiftReportSheets(rows, false))
	analysis := analyseShiftImport(sheets, newDBShiftLookup(gdb))
	if analysis.HeaderError != "" {
		t.Fatalf("HeaderError = %q", analysis.HeaderError)
	}
	if len(analysis.Rows) != 1 || analysis.Rows[0].Status != "siap" || analysis.Rows[0].Action != "perbarui" {
		t.Fatalf("rows = %+v", analysis.Rows)
	}
	if len(analysis.Plans) != 1 || analysis.Plans[0].ExistingID != shiftID {
		t.Fatalf("plans = %+v", analysis.Plans)
	}
	in := analysis.Plans[0].Input
	if in.PatternID == nil || *in.PatternID != patternID {
		t.Errorf("PatternID = %v, want %d", in.PatternID, patternID)
	}
	var metaBefore map[string]any
	if in.Metadata == nil {
		t.Fatal("metadata plan nil")
	}
	if err := json.Unmarshal([]byte(*in.Metadata), &metaBefore); err != nil {
		t.Fatalf("metadata plan JSON: %v", err)
	}
	wantMeta := map[string]any{
		"color": "#123456", "legacy": "keep", "is_special": true,
		"special_hour_start": "09:00:00", "special_hour_end": "12:00:00",
	}
	if !reflect.DeepEqual(metaBefore, wantMeta) {
		t.Errorf("metadata plan = %#v\nwant %#v", metaBefore, wantMeta)
	}

	var created, updated int
	err = gdb.Transaction(func(tx *gorm.DB) error {
		var txErr error
		created, updated, txErr = applyShiftPlans(tx, analysis.Plans, 0)
		return txErr
	})
	if err != nil {
		t.Fatalf("applyShiftPlans: %v", err)
	}
	if created != 0 || updated != 1 {
		t.Errorf("apply = created %d updated %d, want 0/1", created, updated)
	}

	var sh struct {
		UUID                string         `gorm:"column:uuid"`
		Code                string         `gorm:"column:code"`
		Name                string         `gorm:"column:name"`
		PatternCode         sql.NullString `gorm:"column:pattern_code"`
		ExternalCode        sql.NullString `gorm:"column:external_code"`
		WorkHourStart       sql.NullString `gorm:"column:work_hour_start"`
		WorkHourEnd         sql.NullString `gorm:"column:work_hour_end"`
		CheckInStart        sql.NullString `gorm:"column:check_in_start"`
		CheckInEnd          sql.NullString `gorm:"column:check_in_end"`
		CheckOutStart       sql.NullString `gorm:"column:check_out_start"`
		CheckOutEnd         sql.NullString `gorm:"column:check_out_end"`
		IsOvernight         bool           `gorm:"column:is_overnight"`
		ToleranceMinutes    int64          `gorm:"column:tolerance_minutes"`
		MinWorkHours        sql.NullInt64  `gorm:"column:min_work_hours"`
		HasOvertime         bool           `gorm:"column:has_overtime"`
		HasModifier         bool           `gorm:"column:has_modifier"`
		IsWeekend           bool           `gorm:"column:is_weekend"`
		IsDayoff            bool           `gorm:"column:is_dayoff"`
		IsActive            bool           `gorm:"column:is_active"`
		Metadata            sql.NullString `gorm:"column:metadata"`
	}
	gdb.Raw(`SELECT s.uuid, s.code, s.name, p.code AS pattern_code, s.external_code,
		s.work_hour_start, s.work_hour_end, s.check_in_start, s.check_in_end,
		s.check_out_start, s.check_out_end, s.is_overnight, s.tolerance_minutes,
		s.min_work_hours, s.has_overtime, s.has_modifier, s.is_weekend, s.is_dayoff,
		s.is_active, s.metadata
		FROM sch_shifts s LEFT JOIN sch_work_patterns p ON p.id = s.work_pattern_id
		WHERE s.id = ?`, shiftID).Scan(&sh)
	if sh.UUID != shiftUUID || sh.Code != shiftCode || sh.Name != "IT Shift Roundtrip" ||
		sh.PatternCode.String != patCode || sh.ExternalCode.String != "X1" ||
		sh.WorkHourStart.String != "08:00:00" || sh.WorkHourEnd.String != "17:00:00" ||
		sh.CheckInStart.String != "07:30:00" || sh.CheckInEnd.String != "08:30:00" ||
		sh.CheckOutStart.String != "17:00:00" || sh.CheckOutEnd.String != "18:00:00" ||
		sh.IsOvernight || sh.ToleranceMinutes != 15 || !sh.MinWorkHours.Valid ||
		sh.MinWorkHours.Int64 != 8 || !sh.HasOvertime || sh.HasModifier ||
		!sh.IsWeekend || sh.IsDayoff || !sh.IsActive {
		t.Errorf("shift setelah round-trip = %+v (uuid asli %s)", sh, shiftUUID)
	}
	var metaAfter map[string]any
	if err := json.Unmarshal([]byte(sh.Metadata.String), &metaAfter); err != nil {
		t.Fatalf("metadata DB JSON: %v", err)
	}
	if !reflect.DeepEqual(metaAfter, wantMeta) {
		t.Errorf("metadata DB = %#v\nwant %#v", metaAfter, wantMeta)
	}
}

func TestWorkPatternImportCreateDB(t *testing.T) {
	gdb := openReportIT(t)
	nano := time.Now().UnixNano()
	shiftCode := "IT-NEW-SH-" + itoa(nano)
	patCode := "IT-NEW-WP-" + itoa(nano)
	t.Cleanup(func() {
		gdb.Exec(`DELETE FROM sch_work_pattern_details WHERE work_pattern_id IN (SELECT id FROM sch_work_patterns WHERE code = ?)`, patCode)
		gdb.Exec(`DELETE FROM sch_work_patterns WHERE code = ?`, patCode)
		gdb.Exec(`DELETE FROM sch_shifts WHERE code = ?`, shiftCode)
	})

	if err := gdb.Exec(`INSERT INTO sch_shifts
		(uuid, code, name, external_code, is_active, created_at, updated_at)
		VALUES (UUID(), ?, 'IT Shift Create', 'P1', 1, NOW(), NOW())`, shiftCode).Error; err != nil {
		t.Fatalf("insert shift: %v", err)
	}
	var shiftID int64
	gdb.Raw(`SELECT id FROM sch_shifts WHERE code = ? AND deleted_at IS NULL`, shiftCode).Scan(&shiftID)
	if shiftID == 0 {
		t.Fatal("shift id tidak ditemukan")
	}

	patterns := []workPatternExportRow{{
		Code: patCode, Name: "IT Pola Baru", Description: strPtrT("Baru"),
		EmployeeType: strPtrT("SHIFT"), CutOffDate: i64PtrT(25), SunOvertime: true,
		WorkDay: 5, SatType: "off", IsHalfDayAll: false, WorkDayHours: 8,
		HalfDayHours: 4, WdRestHours: 1, HdRestHours: 0, IsActive: true,
	}}
	details := []workPatternDetailExportRow{
		{PatternID: 99, PatternCode: patCode, PatternName: "IT Pola Baru", CycleName: strPtrT("Siklus Baru"), DayNumber: 1, DayType: "work_day", DateLabel: strPtrT("Senin"), ShiftCode: strPtrT(strings.ToLower(shiftCode)), ShiftName: strPtrT("Shift")},
		{PatternID: 99, PatternCode: patCode, PatternName: "IT Pola Baru", CycleName: strPtrT("Siklus Baru"), DayNumber: 2, DayType: "day_off", DateLabel: strPtrT("Selasa")},
	}

	sheets := roundTripWorkbook(t, buildWorkPatternReportSheets(patterns, details, false))
	analysis := analyseWorkPatternImport(sheets, newDBWPLookup(gdb))
	if analysis.HeaderError != "" {
		t.Fatalf("HeaderError = %q", analysis.HeaderError)
	}
	if len(analysis.Rows) != 1 || analysis.Rows[0].Status != "siap" || analysis.Rows[0].Action != "buat" {
		t.Fatalf("rows = %+v", analysis.Rows)
	}
	if len(analysis.Plans) != 1 || analysis.Plans[0].ExistingID != 0 ||
		!analysis.Plans[0].ReplaceDetails || len(analysis.Plans[0].Details) != 2 {
		t.Fatalf("plans = %+v", analysis.Plans)
	}

	var created, updated, detailRows int
	err := gdb.Transaction(func(tx *gorm.DB) error {
		var txErr error
		created, updated, detailRows, txErr = applyWorkPatternPlans(tx, analysis.Plans, 0)
		return txErr
	})
	if err != nil {
		t.Fatalf("applyWorkPatternPlans: %v", err)
	}
	if created != 1 || updated != 0 || detailRows != 2 {
		t.Errorf("apply = created %d updated %d details %d, want 1/0/2", created, updated, detailRows)
	}

	var pat struct {
		ID           int64          `gorm:"column:id"`
		UUID         string         `gorm:"column:uuid"`
		Name         string         `gorm:"column:name"`
		EmployeeType sql.NullString `gorm:"column:employee_type"`
		CutOffDate   sql.NullInt64  `gorm:"column:cut_off_date"`
		SunOvertime  bool           `gorm:"column:sun_overtime"`
		WorkDay      int64          `gorm:"column:work_day"`
		SatType      string         `gorm:"column:sat_type"`
		WorkDayHours int64          `gorm:"column:work_day_hours"`
		HalfDayHours int64          `gorm:"column:half_day_hours"`
		WdRestHours  int64          `gorm:"column:wd_rest_hours"`
		HdRestHours  int64          `gorm:"column:hd_rest_hours"`
		IsActive     bool           `gorm:"column:is_active"`
	}
	gdb.Raw(`SELECT id, uuid, name, employee_type, cut_off_date, sun_overtime, work_day,
		sat_type, work_day_hours, half_day_hours, wd_rest_hours, hd_rest_hours, is_active
		FROM sch_work_patterns WHERE code = ? AND deleted_at IS NULL`, patCode).Scan(&pat)
	if pat.ID == 0 || pat.UUID == "" || pat.Name != "IT Pola Baru" ||
		!pat.EmployeeType.Valid || pat.EmployeeType.String != "SHIFT" ||
		!pat.CutOffDate.Valid || pat.CutOffDate.Int64 != 25 ||
		!pat.SunOvertime || pat.WorkDay != 5 || pat.SatType != "off" ||
		pat.WorkDayHours != 8 || pat.HalfDayHours != 4 || pat.WdRestHours != 1 ||
		pat.HdRestHours != 0 || !pat.IsActive {
		t.Errorf("pattern baru = %+v", pat)
	}

	var gotDetails []struct {
		CycleDay  int64          `gorm:"column:cycle_day"`
		DayNumber int64          `gorm:"column:day_number"`
		DayType   string         `gorm:"column:day_type"`
		ShiftID   sql.NullInt64  `gorm:"column:shift_id"`
		IsWorkday bool           `gorm:"column:is_workday"`
		DateLabel sql.NullString `gorm:"column:date_label"`
	}
	gdb.Raw(`SELECT cycle_day, day_number, day_type, shift_id, is_workday, date_label
		FROM sch_work_pattern_details WHERE work_pattern_id = ? ORDER BY id`, pat.ID).Scan(&gotDetails)
	if len(gotDetails) != 2 {
		t.Fatalf("detail rows = %d, want 2", len(gotDetails))
	}
	if gotDetails[0].CycleDay != 2 || gotDetails[0].DayNumber != 1 || gotDetails[0].DayType != "work_day" ||
		!gotDetails[0].ShiftID.Valid || gotDetails[0].ShiftID.Int64 != shiftID ||
		!gotDetails[0].IsWorkday || !gotDetails[0].DateLabel.Valid || gotDetails[0].DateLabel.String != "Senin" {
		t.Errorf("detail[0] = %+v", gotDetails[0])
	}
	if gotDetails[1].CycleDay != 2 || gotDetails[1].DayNumber != 2 || gotDetails[1].DayType != "day_off" ||
		gotDetails[1].ShiftID.Valid || gotDetails[1].IsWorkday ||
		!gotDetails[1].DateLabel.Valid || gotDetails[1].DateLabel.String != "Selasa" {
		t.Errorf("detail[1] = %+v", gotDetails[1])
	}
}

func TestShiftImportCreateDB(t *testing.T) {
	gdb := openReportIT(t)
	nano := time.Now().UnixNano()
	patCode := "IT-NEW-SHP-" + itoa(nano)
	shiftCode := "IT-NEW-SHIFT-" + itoa(nano)
	t.Cleanup(func() {
		gdb.Exec(`DELETE FROM sch_shifts WHERE code = ?`, shiftCode)
		gdb.Exec(`DELETE FROM sch_work_patterns WHERE code = ?`, patCode)
	})

	if err := gdb.Exec(`INSERT INTO sch_work_patterns
		(uuid, code, name, work_day, sat_type, is_active, created_at, updated_at)
		VALUES (UUID(), ?, 'IT Pola Shift Baru', 5, 'off', 1, NOW(), NOW())`, patCode).Error; err != nil {
		t.Fatalf("insert pattern: %v", err)
	}
	var patternID int64
	gdb.Raw(`SELECT id FROM sch_work_patterns WHERE code = ? AND deleted_at IS NULL`, patCode).Scan(&patternID)
	if patternID == 0 {
		t.Fatal("pattern id tidak ditemukan")
	}

	rows := []shiftExportRow{{
		Code: shiftCode, Name: "IT Shift Baru",
		PatternCode:      sql.NullString{Valid: true, String: strings.ToLower(patCode)},
		ExternalCode:     sql.NullString{Valid: true, String: "X9"},
		WorkHourStart:    sql.NullString{Valid: true, String: "08:00:00"},
		WorkHourEnd:      sql.NullString{Valid: true, String: "17:00:00"},
		ToleranceMinutes: 15,
		MinWorkHours:     sql.NullInt64{Valid: true, Int64: 8},
		HasOvertime:      true,
		IsActive:         true,
		Metadata:         sql.NullString{Valid: true, String: `{"color":"#abcdef"}`},
	}}

	sheets := roundTripWorkbook(t, buildShiftReportSheets(rows, false))
	analysis := analyseShiftImport(sheets, newDBShiftLookup(gdb))
	if analysis.HeaderError != "" {
		t.Fatalf("HeaderError = %q", analysis.HeaderError)
	}
	if len(analysis.Rows) != 1 || analysis.Rows[0].Status != "siap" || analysis.Rows[0].Action != "buat" {
		t.Fatalf("rows = %+v", analysis.Rows)
	}
	if len(analysis.Plans) != 1 || analysis.Plans[0].ExistingID != 0 {
		t.Fatalf("plans = %+v", analysis.Plans)
	}
	in := analysis.Plans[0].Input
	if in.PatternID == nil || *in.PatternID != patternID {
		t.Errorf("PatternID = %v, want %d", in.PatternID, patternID)
	}
	var wantMeta map[string]any
	if in.Metadata == nil {
		t.Fatal("metadata plan nil")
	}
	if err := json.Unmarshal([]byte(*in.Metadata), &wantMeta); err != nil {
		t.Fatalf("metadata plan JSON: %v", err)
	}
	if !reflect.DeepEqual(wantMeta, map[string]any{"color": "#abcdef"}) {
		t.Errorf("metadata plan = %#v", wantMeta)
	}

	var created, updated int
	err := gdb.Transaction(func(tx *gorm.DB) error {
		var txErr error
		created, updated, txErr = applyShiftPlans(tx, analysis.Plans, 0)
		return txErr
	})
	if err != nil {
		t.Fatalf("applyShiftPlans: %v", err)
	}
	if created != 1 || updated != 0 {
		t.Errorf("apply = created %d updated %d, want 1/0", created, updated)
	}

	var sh struct {
		ID               int64          `gorm:"column:id"`
		UUID             string         `gorm:"column:uuid"`
		PatternID        sql.NullInt64  `gorm:"column:work_pattern_id"`
		Name             string         `gorm:"column:name"`
		ExternalCode     sql.NullString `gorm:"column:external_code"`
		WorkHourStart    sql.NullString `gorm:"column:work_hour_start"`
		WorkHourEnd      sql.NullString `gorm:"column:work_hour_end"`
		ToleranceMinutes int64          `gorm:"column:tolerance_minutes"`
		MinWorkHours     sql.NullInt64  `gorm:"column:min_work_hours"`
		HasOvertime      bool           `gorm:"column:has_overtime"`
		IsActive         bool           `gorm:"column:is_active"`
		Metadata         sql.NullString `gorm:"column:metadata"`
	}
	gdb.Raw(`SELECT id, uuid, work_pattern_id, name, external_code, work_hour_start,
		work_hour_end, tolerance_minutes, min_work_hours, has_overtime, is_active, metadata
		FROM sch_shifts WHERE code = ? AND deleted_at IS NULL`, shiftCode).Scan(&sh)
	if sh.ID == 0 || sh.UUID == "" || !sh.PatternID.Valid || sh.PatternID.Int64 != patternID ||
		sh.Name != "IT Shift Baru" || !sh.ExternalCode.Valid || sh.ExternalCode.String != "X9" ||
		!sh.WorkHourStart.Valid || sh.WorkHourStart.String != "08:00:00" ||
		!sh.WorkHourEnd.Valid || sh.WorkHourEnd.String != "17:00:00" ||
		sh.ToleranceMinutes != 15 || !sh.MinWorkHours.Valid || sh.MinWorkHours.Int64 != 8 ||
		!sh.HasOvertime || !sh.IsActive || !sh.Metadata.Valid {
		t.Errorf("shift baru = %+v", sh)
	}
	var gotMeta map[string]any
	if err := json.Unmarshal([]byte(sh.Metadata.String), &gotMeta); err != nil {
		t.Fatalf("metadata DB JSON: %v", err)
	}
	if !reflect.DeepEqual(gotMeta, map[string]any{"color": "#abcdef"}) {
		t.Errorf("metadata DB = %#v", gotMeta)
	}
}

func itoa(n int64) string {
	const digits = "0123456789"
	if n == 0 {
		return "0"
	}
	buf := [20]byte{}
	i := len(buf)
	neg := n < 0
	if neg {
		n = -n
	}
	for n > 0 {
		i--
		buf[i] = digits[n%10]
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
