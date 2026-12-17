package schedule

import (
	"database/sql"
	"reflect"
	"strings"
	"testing"
)

func TestParseShiftExportMeta(t *testing.T) {
	raw := sql.NullString{Valid: true, String: `{"color":"#3b82f6","is_special":true,"special_hour_start":"09:00:00","special_hour_end":"12:00:00","extra":"x"}`}
	got := parseShiftExportMeta(raw)
	if got.Color != "#3b82f6" || !got.IsSpecial || got.SpecialStart != "09:00:00" || got.SpecialEnd != "12:00:00" {
		t.Errorf("meta = %+v", got)
	}
	got = parseShiftExportMeta(sql.NullString{Valid: true, String: `{"is_special":"Ya"}`})
	if !got.IsSpecial {
		t.Errorf("is_special string Ya = %+v, want true", got)
	}
	got = parseShiftExportMeta(sql.NullString{Valid: true, String: `{"is_special":1}`})
	if !got.IsSpecial {
		t.Errorf("is_special angka 1 = %+v, want true", got)
	}
	for _, bad := range []sql.NullString{
		{Valid: false},
		{Valid: true, String: ""},
		{Valid: true, String: "bukan json"},
	} {
		if got := parseShiftExportMeta(bad); got != (shiftExportMeta{}) {
			t.Errorf("meta(%+v) = %+v, want zero", bad, got)
		}
	}
}

func TestShiftReportSheetsContent(t *testing.T) {
	rows := []shiftExportRow{
		{
			ID: 1, Code: "P-R", Name: "Pagi Reguler",
			PatternCode:          sql.NullString{Valid: true, String: "SHIFT-H"},
			ExternalCode:         sql.NullString{Valid: true, String: "P1"},
			WorkHourStart:        sql.NullString{Valid: true, String: "08:00:00"},
			WorkHourEnd:          sql.NullString{Valid: true, String: "17:00:00"},
			ShiftCheckinOptions:  sql.NullString{Valid: true, String: "normal"},
			CheckInStart:         sql.NullString{Valid: true, String: "07:30:00"},
			CheckInEnd:           sql.NullString{Valid: true, String: "08:30:00"},
			CheckOutStart:        sql.NullString{Valid: true, String: "17:00:00"},
			CheckOutEnd:          sql.NullString{Valid: true, String: "18:00:00"},
			IsOvernight:          true,
			CheckOutOvernightStart: sql.NullString{Valid: true, String: "17:00:00"},
			CheckOutOvernightEnd:   sql.NullString{Valid: true, String: "18:00:00"},
			ToleranceMinutes:     15,
			MinWorkHours:         sql.NullInt64{Valid: true, Int64: 8},
			HasOvertime:          true,
			HasModifier:          true,
			IsWeekend:            true,
			IsDayoff:             false,
			IsActive:             true,
			Metadata:             sql.NullString{Valid: true, String: `{"color":"#3b82f6","is_special":true,"special_hour_start":"09:00:00","special_hour_end":"12:00:00"}`},
		},
		{
			ID: 2, Code: "ML", Name: "Malam",
			ToleranceMinutes: 0,
			IsActive:         false,
		},
	}

	sheets := buildShiftReportSheets(rows, false)
	if len(sheets) != 1 {
		t.Fatalf("jumlah sheet = %d, want 1", len(sheets))
	}
	sheet := sheets[0]
	if sheet.Name != "Shift" || sheet.Title != "LAPORAN SHIFT KERJA" {
		t.Errorf("sheet/title = %q / %q", sheet.Name, sheet.Title)
	}
	if !reflect.DeepEqual(sheet.Columns, shiftHeaders) {
		t.Errorf("header = %v, want %v", sheet.Columns, shiftHeaders)
	}
	if !strings.HasPrefix(sheet.Subtitle, "Diekspor: ") || !strings.Contains(sheet.Subtitle, "2 shift") {
		t.Errorf("subtitle = %q", sheet.Subtitle)
	}

	want := [][]any{
		{"P-R", "Pagi Reguler", "SHIFT-H", "P1", "08:00:00", "17:00:00", "normal", "07:30:00", "08:30:00", "17:00:00", "18:00:00", "Ya", "17:00:00", "18:00:00", int64(15), int64(8), "Ya", "Ya", "Ya", "Tidak", "Aktif", "#3b82f6", "Ya", "09:00:00", "12:00:00"},
		{"ML", "Malam", "", "", "", "", "", "", "", "", "", "Tidak", "", "", int64(0), "", "Tidak", "Tidak", "Tidak", "Tidak", "Nonaktif", "", "Tidak", "", ""},
	}
	if !reflect.DeepEqual(sheet.Rows, want) {
		t.Errorf("rows = %#v\nwant %#v", sheet.Rows, want)
	}
}

func TestShiftReportSheetsTemplate(t *testing.T) {
	sheets := buildShiftReportSheets(nil, true)
	if len(sheets) != 1 {
		t.Fatalf("jumlah sheet = %d, want 1", len(sheets))
	}
	sheet := sheets[0]
	if sheet.Title != "TEMPLATE IMPORT SHIFT KERJA" || len(sheet.Rows) != 0 {
		t.Errorf("template title/rows = %q / %d", sheet.Title, len(sheet.Rows))
	}
	if !reflect.DeepEqual(sheet.Columns, shiftHeaders) {
		t.Errorf("columns = %v, want %v", sheet.Columns, shiftHeaders)
	}
	if !strings.Contains(sheet.Subtitle, "baris 5") {
		t.Errorf("subtitle = %q", sheet.Subtitle)
	}
}
