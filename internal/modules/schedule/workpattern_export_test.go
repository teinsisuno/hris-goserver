package schedule

import (
	"reflect"
	"strings"
	"testing"
)

func strPtrT(s string) *string { return &s }
func i64PtrT(v int64) *int64  { return &v }

func TestWorkPatternReportSheetsContent(t *testing.T) {
	patterns := []workPatternExportRow{
		{
			ID: 2, Code: "PL-5D", Name: "Pola 5 Hari",
			Description: strPtrT("Deskripsi"), EmployeeType: strPtrT("STAFF"),
			CutOffDate: i64PtrT(25), SunOvertime: true, WorkDay: 5, SatType: "half",
			IsHalfDayAll: false, WorkDayHours: 8, HalfDayHours: 4, WdRestHours: 1, HdRestHours: 0,
			IsActive: true,
		},
		{
			ID: 3, Code: "PL-OFF", Name: "Pola Nullable",
			SunOvertime: false, WorkDay: 6, SatType: "full",
			IsHalfDayAll: true, WorkDayHours: 7, HalfDayHours: 3, WdRestHours: 2, HdRestHours: 1,
			IsActive: false,
		},
	}
	details := []workPatternDetailExportRow{
		{PatternID: 2, PatternCode: "PL-5D", PatternName: "Pola 5 Hari", CycleName: strPtrT("Siklus B"), DayNumber: 2, DayType: "day_off", DateLabel: strPtrT("Selasa")},
		{PatternID: 2, PatternCode: "PL-5D", PatternName: "Pola 5 Hari", CycleName: strPtrT("Siklus A"), DayNumber: 1, DayType: "work_day", DateLabel: strPtrT("Senin"), ShiftCode: strPtrT("P-R"), ShiftName: strPtrT("Pagi")},
		{PatternID: 2, PatternCode: "PL-5D", PatternName: "Pola 5 Hari", CycleName: strPtrT("Siklus B"), DayNumber: 1, DayType: "half_day", ShiftCode: strPtrT("S-R"), ShiftName: strPtrT("Siang")},
		{PatternID: 3, PatternCode: "PL-OFF", PatternName: "Pola Nullable", DayNumber: 1, DayType: "is_sun", DateLabel: strPtrT("Minggu")},
	}

	sheets := buildWorkPatternReportSheets(patterns, details, false)
	if len(sheets) != 2 {
		t.Fatalf("jumlah sheet = %d, want 2", len(sheets))
	}
	master, detail := sheets[0], sheets[1]
	if master.Name != "Pola Kerja" || detail.Name != "Detail Siklus" {
		t.Fatalf("nama sheet = %q/%q", master.Name, detail.Name)
	}
	if !reflect.DeepEqual(master.Columns, wpMasterHeaders) {
		t.Errorf("header master = %v, want %v", master.Columns, wpMasterHeaders)
	}
	if !reflect.DeepEqual(detail.Columns, wpDetailHeaders) {
		t.Errorf("header detail = %v, want %v", detail.Columns, wpDetailHeaders)
	}
	if master.Title != "LAPORAN POLA KERJA" || detail.Title != "LAPORAN DETAIL SIKLUS POLA KERJA" {
		t.Errorf("judul = %q / %q", master.Title, detail.Title)
	}
	if !strings.HasPrefix(master.Subtitle, "Diekspor: ") || !strings.Contains(master.Subtitle, "2 pola · 4 hari siklus") {
		t.Errorf("subtitle = %q", master.Subtitle)
	}

	wantMaster := [][]any{
		{"PL-5D", "Pola 5 Hari", "STAFF", int64(5), "Setengah Hari", int64(25), int64(8), int64(4), int64(1), int64(0), "Ya", "Tidak", "Aktif", "Deskripsi"},
		{"PL-OFF", "Pola Nullable", "", int64(6), "Kerja Penuh", "", int64(7), int64(3), int64(2), int64(1), "Tidak", "Ya", "Nonaktif", ""},
	}
	if !reflect.DeepEqual(master.Rows, wantMaster) {
		t.Errorf("baris Pola Kerja = %#v\nwant %#v", master.Rows, wantMaster)
	}

	wantDetail := [][]any{
		{"PL-5D", "Pola 5 Hari", "Siklus B", int64(1), "", "½ Hari", "S-R", "Siang"},
		{"PL-5D", "Pola 5 Hari", "Siklus B", int64(2), "Selasa", "Libur", "", ""},
		{"PL-5D", "Pola 5 Hari", "Siklus A", int64(1), "Senin", "Kerja", "P-R", "Pagi"},
		{"PL-OFF", "Pola Nullable", "", int64(1), "Minggu", "Minggu", "", ""},
	}
	if !reflect.DeepEqual(detail.Rows, wantDetail) {
		t.Errorf("baris Detail Siklus = %#v\nwant %#v", detail.Rows, wantDetail)
	}
}

func TestWorkPatternReportSheetsTemplate(t *testing.T) {
	sheets := buildWorkPatternReportSheets(nil, nil, true)
	if len(sheets) != 2 {
		t.Fatalf("jumlah sheet = %d, want 2", len(sheets))
	}
	if !strings.HasPrefix(sheets[0].Title, "TEMPLATE IMPORT") ||
		!strings.HasPrefix(sheets[1].Title, "TEMPLATE IMPORT") {
		t.Errorf("judul template = %q / %q", sheets[0].Title, sheets[1].Title)
	}
	if !reflect.DeepEqual(sheets[0].Columns, wpMasterHeaders) || len(sheets[0].Rows) != 0 {
		t.Errorf("sheet master template columns/rows salah: %v / %d", sheets[0].Columns, len(sheets[0].Rows))
	}
	if !strings.Contains(sheets[0].Subtitle, "baris 5") {
		t.Errorf("subtitle template = %q", sheets[0].Subtitle)
	}
}
