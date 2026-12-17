package schedule

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

type fakeWPLookup struct {
	patterns      map[string]int64
	shifts        map[string]int64
	types         map[string]bool
	typeTableEmpty bool
}

func (f *fakeWPLookup) PatternIDByCode(code string) (int64, bool) {
	id, ok := f.patterns[normCodeKey(code)]
	return id, ok
}

func (f *fakeWPLookup) ShiftIDByCode(code string) (int64, bool) {
	id, ok := f.shifts[normCodeKey(code)]
	return id, ok
}

func (f *fakeWPLookup) WorkPatternTypeKnown(code string) bool {
	if f.typeTableEmpty {
		return true
	}
	return f.types[strings.ToUpper(strings.TrimSpace(code))]
}

func reportSheetsToIO(t *testing.T, sheets []reportSheet) []ioSheet {
	t.Helper()
	out := make([]ioSheet, 0, len(sheets))
	for _, s := range sheets {
		rows := [][]string{
			{s.Title},
			{s.Subtitle},
			{},
			append([]string{}, s.Columns...),
		}
		for _, r := range s.Rows {
			line := make([]string, 0, len(r))
			for _, v := range r {
				if v == nil {
					line = append(line, "")
					continue
				}
				line = append(line, fmt.Sprint(v))
			}
			rows = append(rows, line)
		}
		out = append(out, ioSheet{Name: s.Name, Rows: rows})
	}
	return out
}

func wpConvertExport(t *testing.T, patterns []workPatternExportRow, details []workPatternDetailExportRow) []ioSheet {
	t.Helper()
	return reportSheetsToIO(t, buildWorkPatternReportSheets(patterns, details, false))
}

func wpHeaderOnlyRows(headers []string) [][]string {
	return [][]string{{"JUDUL"}, {"sub"}, {}, append([]string{}, headers...)}
}

func wpSparseRow(headers []string, values map[string]string) []string {
	row := make([]string, len(headers))
	for k, v := range values {
		for i, h := range headers {
			if normHeading(h) == normHeading(k) {
				row[i] = v
				break
			}
		}
	}
	return row
}

func TestAnalyseWorkPatternImportRoundTripFromExport(t *testing.T) {
	patterns := []workPatternExportRow{
		{
			ID: 2, Code: "PL-5D", Name: "Pola 5 Hari",
			Description: strPtrT("Deskripsi"), EmployeeType: strPtrT("SHIFT"),
			CutOffDate: i64PtrT(25), SunOvertime: true, WorkDay: 5, SatType: "half",
			IsHalfDayAll: false, WorkDayHours: 8, HalfDayHours: 4, WdRestHours: 1, HdRestHours: 0,
			IsActive: true,
		},
		{
			ID: 3, Code: "PL-LEGACY", Name: "Pola Lama",
			WorkDay: 6, SatType: "full", IsHalfDayAll: true, WorkDayHours: 7, HalfDayHours: 3,
			WdRestHours: 2, HdRestHours: 1, IsActive: false,
		},
	}
	details := []workPatternDetailExportRow{
		{PatternID: 2, PatternCode: "PL-5D", PatternName: "Pola 5 Hari", CycleName: strPtrT("Siklus A"), DayNumber: 1, DayType: "work_day", DateLabel: strPtrT("Senin"), ShiftCode: strPtrT("P-R"), ShiftName: strPtrT("Pagi")},
		{PatternID: 2, PatternCode: "PL-5D", PatternName: "Pola 5 Hari", CycleName: strPtrT("Siklus A"), DayNumber: 2, DayType: "half_day", DateLabel: strPtrT("Selasa"), ShiftCode: strPtrT("S-R"), ShiftName: strPtrT("Siang")},
		{PatternID: 2, PatternCode: "PL-5D", PatternName: "Pola 5 Hari", CycleName: strPtrT("Siklus A"), DayNumber: 3, DayType: "day_off", DateLabel: strPtrT("Rabu")},
		{PatternID: 2, PatternCode: "PL-5D", PatternName: "Pola 5 Hari", CycleName: strPtrT("Siklus A"), DayNumber: 4, DayType: "day_off", DateLabel: strPtrT("Kamis")},
		{PatternID: 2, PatternCode: "PL-5D", PatternName: "Pola 5 Hari", CycleName: strPtrT("Siklus B"), DayNumber: 1, DayType: "work_day", DateLabel: strPtrT("Senin"), ShiftCode: strPtrT("P-R"), ShiftName: strPtrT("Pagi")},
		{PatternID: 3, PatternCode: "PL-LEGACY", PatternName: "Pola Lama", DayNumber: 1, DayType: "is_sun", DateLabel: strPtrT("Minggu")},
		{PatternID: 3, PatternCode: "PL-LEGACY", PatternName: "Pola Lama", DayNumber: 2, DayType: "day_off", ShiftCode: strPtrT("M"), ShiftName: strPtrT("Libur")},
	}
	lookup := &fakeWPLookup{
		patterns: map[string]int64{"pl-5d": 2},
		shifts:   map[string]int64{"p-r": 5, "s-r": 6, "m": 9},
		types:    map[string]bool{"SHIFT": true},
	}

	a := analyseWorkPatternImport(wpConvertExport(t, patterns, details), lookup)
	if a.HeaderError != "" {
		t.Fatalf("HeaderError = %q", a.HeaderError)
	}
	if len(a.Rows) != 2 || len(a.DetailRows) != 7 {
		t.Fatalf("rows = %d, detail_rows = %d, want 2 / 7", len(a.Rows), len(a.DetailRows))
	}
	if a.Rows[0].Status != "siap" || a.Rows[0].Action != "perbarui" {
		t.Errorf("row0 = %+v, want siap/perbarui", a.Rows[0])
	}
	if a.Rows[1].Status != "siap" || a.Rows[1].Action != "buat" {
		t.Errorf("row1 = %+v, want siap/buat", a.Rows[1])
	}
	if len(a.Rows[0].Messages) != 0 || len(a.Rows[1].Messages) != 0 {
		t.Errorf("messages tak terduga: %v / %v", a.Rows[0].Messages, a.Rows[1].Messages)
	}
	wantSummary := map[string]int{
		"total": 2, "siap": 2, "gagal": 0, "baru": 1, "diperbarui": 1,
		"detail_total": 7, "detail_siap": 7, "detail_gagal": 0,
	}
	for k, want := range wantSummary {
		if got := a.Summary[k]; got != want {
			t.Errorf("summary[%s] = %v, want %d", k, got, want)
		}
	}
	if len(a.Plans) != 2 {
		t.Fatalf("plans = %d, want 2", len(a.Plans))
	}

	p1 := a.Plans[0]
	if p1.ExistingID != 2 || !p1.ReplaceDetails || len(p1.Details) != 5 {
		t.Fatalf("plan0 = %+v", p1)
	}
	if p1.Input.Code != "PL-5D" || p1.Input.Name != "Pola 5 Hari" ||
		stringOrEmpty(p1.Input.Description) != "Deskripsi" ||
		stringOrEmpty(p1.Input.EmployeeType) != "SHIFT" ||
		p1.Input.CutOffDate == nil || *p1.Input.CutOffDate != 25 ||
		!p1.Input.SunOvertime || p1.Input.WorkDay != 5 || p1.Input.SatType != "half" ||
		p1.Input.IsHalfDayAll || p1.Input.WorkDayHours != 8 || p1.Input.HalfDayHours != 4 ||
		p1.Input.WdRestHours != 1 || p1.Input.HdRestHours != 0 || !p1.Input.IsActive {
		t.Errorf("plan0 input = %+v", p1.Input)
	}
	wantDetails := []wpDetailInput{
		{Name: strPtrT("Siklus A"), CycleDay: 4, DayNumber: 1, DayType: "work_day", ShiftID: i64PtrT(5), DateLabel: strPtrT("Senin")},
		{Name: strPtrT("Siklus A"), CycleDay: 4, DayNumber: 2, DayType: "half_day", ShiftID: i64PtrT(6), DateLabel: strPtrT("Selasa")},
		{Name: strPtrT("Siklus A"), CycleDay: 4, DayNumber: 3, DayType: "day_off", DateLabel: strPtrT("Rabu")},
		{Name: strPtrT("Siklus A"), CycleDay: 4, DayNumber: 4, DayType: "day_off", DateLabel: strPtrT("Kamis")},
		{Name: strPtrT("Siklus B"), CycleDay: 1, DayNumber: 1, DayType: "work_day", ShiftID: i64PtrT(5), DateLabel: strPtrT("Senin")},
		{Name: nil, CycleDay: 2, DayNumber: 1, DayType: "is_sun", DateLabel: strPtrT("Minggu")},
		{Name: nil, CycleDay: 2, DayNumber: 2, DayType: "day_off", ShiftID: i64PtrT(9)},
	}
	// plan[1] details belong to the second pattern; compare earlier block after.
	if !reflect.DeepEqual(p1.Details, wantDetails[:5]) {
		t.Errorf("plan0 details = %#v\nwant %#v", p1.Details, wantDetails[:5])
	}

	p2 := a.Plans[1]
	if p2.ExistingID != 0 || !p2.ReplaceDetails || len(p2.Details) != 2 {
		t.Fatalf("plan1 = %+v", p2)
	}
	if p2.Input.Description != nil || p2.Input.EmployeeType != nil || p2.Input.CutOffDate != nil ||
		p2.Input.SunOvertime || p2.Input.WorkDay != 6 || p2.Input.SatType != "full" ||
		!p2.Input.IsHalfDayAll || p2.Input.WorkDayHours != 7 || p2.Input.HalfDayHours != 3 ||
		p2.Input.WdRestHours != 2 || p2.Input.HdRestHours != 1 || p2.Input.IsActive {
		t.Errorf("plan1 input = %+v", p2.Input)
	}
	if !reflect.DeepEqual(p2.Details, wantDetails[5:]) {
		t.Errorf("plan1 details = %#v\nwant %#v", p2.Details, wantDetails[5:])
	}
}

func TestAnalyseWorkPatternImportDuplicateCodes(t *testing.T) {
	patterns := []workPatternExportRow{
		{ID: 1, Code: "PL-DUP", Name: "Satu", WorkDay: 5, SatType: "off", WorkDayHours: 8, HalfDayHours: 4, WdRestHours: 1, IsActive: true},
		{ID: 2, Code: " pl-dup ", Name: "Dua", WorkDay: 5, SatType: "off", WorkDayHours: 8, HalfDayHours: 4, WdRestHours: 1, IsActive: true},
	}
	lookup := &fakeWPLookup{patterns: map[string]int64{}, shifts: map[string]int64{}, types: map[string]bool{}, typeTableEmpty: true}
	a := analyseWorkPatternImport(wpConvertExport(t, patterns, nil), lookup)
	if a.HeaderError != "" {
		t.Fatalf("HeaderError = %q", a.HeaderError)
	}
	if len(a.Rows) != 2 || a.Rows[0].Status != "gagal" || a.Rows[1].Status != "gagal" {
		t.Fatalf("rows = %+v, want keduanya gagal", a.Rows)
	}
	for _, r := range a.Rows {
		joined := strings.Join(r.Messages, " ")
		if !strings.Contains(joined, "duplikat") {
			t.Errorf("row %d messages = %v, want menyebut duplikat", r.Row, r.Messages)
		}
	}
	if len(a.Plans) != 0 {
		t.Fatalf("plans = %d, want 0", len(a.Plans))
	}
	if a.Summary["gagal"] != 2 || a.Summary["siap"] != 0 {
		t.Errorf("summary = %v", a.Summary)
	}
}

func TestAnalyseWorkPatternImportMissingShiftAndParentPropagation(t *testing.T) {
	patterns := []workPatternExportRow{{ID: 1, Code: "PL-X", Name: "Pola X", EmployeeType: strPtrT("SHIFT"), WorkDay: 5, SatType: "off", WorkDayHours: 8, HalfDayHours: 4, WdRestHours: 1, IsActive: true}}
	details := []workPatternDetailExportRow{
		{PatternID: 1, PatternCode: "PL-X", PatternName: "Pola X", CycleName: strPtrT("A"), DayNumber: 1, DayType: "work_day", ShiftCode: strPtrT("P-R")},
		{PatternID: 1, PatternCode: "PL-X", PatternName: "Pola X", CycleName: strPtrT("A"), DayNumber: 2, DayType: "work_day", ShiftCode: strPtrT("TIDAK-ADA")},
	}
	lookup := &fakeWPLookup{patterns: map[string]int64{}, shifts: map[string]int64{"p-r": 5}, types: map[string]bool{"SHIFT": true}}
	a := analyseWorkPatternImport(wpConvertExport(t, patterns, details), lookup)
	if a.HeaderError != "" {
		t.Fatalf("HeaderError = %q", a.HeaderError)
	}
	if len(a.Rows) != 1 || a.Rows[0].Status != "gagal" {
		t.Fatalf("rows = %+v, want master gagal", a.Rows)
	}
	if msg := strings.Join(a.Rows[0].Messages, " "); !strings.Contains(msg, "1 detail siklus gagal") {
		t.Errorf("master messages = %v", a.Rows[0].Messages)
	}
	for i, d := range a.DetailRows {
		if d.Status != "gagal" {
			t.Errorf("detail %d status = %q, want gagal", i, d.Status)
		}
	}
	if msg := strings.Join(a.DetailRows[1].Messages, " "); !strings.Contains(msg, "tidak ditemukan") || !strings.Contains(msg, "TIDAK-ADA") {
		t.Errorf("detail1 messages = %v", a.DetailRows[1].Messages)
	}
	if msg := strings.Join(a.DetailRows[0].Messages, " "); !strings.Contains(msg, "Pola kerja induk gagal") {
		t.Errorf("detail0 messages = %v", a.DetailRows[0].Messages)
	}
	if len(a.Plans) != 0 {
		t.Fatalf("plans = %d, want 0", len(a.Plans))
	}
	if a.Summary["gagal"] != 1 || a.Summary["detail_gagal"] != 2 || a.Summary["detail_siap"] != 0 {
		t.Errorf("summary = %v", a.Summary)
	}
}

func TestAnalyseWorkPatternImportDefaultsAndNullable(t *testing.T) {
	master := [][]string{
		wpSparseRow(wpMasterHeaders, map[string]string{"KODE POLA": "PL-DEF", "NAMA POLA": "Default"}),
		wpSparseRow(wpMasterHeaders, map[string]string{
			"KODE POLA": "PL-UNK", "NAMA POLA": "Unknown Type", "TIPE KARYAWAN": "UNKNOWN",
		}),
	}
	detail := [][]string{
		wpSparseRow(wpDetailHeaders, map[string]string{
			"KODE POLA": "PL-DEF", "NAMA SIKLUS": "", "HARI KE": "1", "NAMA HARI": "",
			"TIPE HARI": "", "KODE SHIFT": "P-R",
		}),
	}
	sheets := []ioSheet{
		{Name: "Pola Kerja", Rows: append(wpHeaderOnlyRows(wpMasterHeaders), master...)},
		{Name: "Detail Siklus", Rows: append(wpHeaderOnlyRows(wpDetailHeaders), detail...)},
	}
	lookup := &fakeWPLookup{
		patterns: map[string]int64{},
		shifts:   map[string]int64{"p-r": 5},
		types:    map[string]bool{"SHIFT": true},
	}
	a := analyseWorkPatternImport(sheets, lookup)
	if a.HeaderError != "" {
		t.Fatalf("HeaderError = %q", a.HeaderError)
	}
	if len(a.Rows) != 2 || a.Rows[0].Status != "siap" || a.Rows[1].Status != "siap" {
		t.Fatalf("rows = %+v", a.Rows)
	}
	if len(a.Rows[0].Messages) != 0 {
		t.Errorf("row0 messages = %v, want kosong", a.Rows[0].Messages)
	}
	if len(a.Rows[1].Messages) != 1 || !strings.Contains(a.Rows[1].Messages[0], "Tipe karyawan UNKNOWN belum terdaftar.") {
		t.Errorf("row1 messages = %v", a.Rows[1].Messages)
	}
	in := a.Plans[0].Input
	if in.WorkDay != 5 || in.SatType != "off" || in.CutOffDate != nil || in.Description != nil ||
		in.EmployeeType != nil || in.SunOvertime || in.IsHalfDayAll || in.WorkDayHours != 8 ||
		in.HalfDayHours != 4 || in.WdRestHours != 1 || in.HdRestHours != 0 || !in.IsActive {
		t.Errorf("defaults = %+v", in)
	}
	un := a.Plans[1].Input
	if un.EmployeeType == nil || *un.EmployeeType != "UNKNOWN" {
		t.Errorf("employee_type unknown = %v, want UNKNOWN", un.EmployeeType)
	}
	if len(a.Plans[0].Details) != 1 {
		t.Fatalf("details = %+v", a.Plans[0].Details)
	}
	d := a.Plans[0].Details[0]
	if d.Name != nil || d.DayType != "work_day" || d.ShiftID == nil || *d.ShiftID != 5 ||
		d.DateLabel != nil || d.CycleDay != 1 || d.DayNumber != 1 {
		t.Errorf("detail = %+v", d)
	}
}

func TestAnalyseWorkPatternImportHeaderRules(t *testing.T) {
	lookup := &fakeWPLookup{patterns: map[string]int64{}, shifts: map[string]int64{"p-r": 5}, types: map[string]bool{"SHIFT": true}}
	pattern := workPatternExportRow{ID: 1, Code: "PL-H", Name: "Header", EmployeeType: strPtrT("SHIFT"), WorkDay: 5, SatType: "off", WorkDayHours: 8, HalfDayHours: 4, WdRestHours: 1, IsActive: true}

	a := analyseWorkPatternImport([]ioSheet{{Name: "Pola Kerja", Rows: wpHeaderOnlyRows(wpMasterHeaders)}}, lookup)
	if a.HeaderError == "" || !strings.Contains(a.HeaderError, "Detail Siklus") {
		t.Errorf("HeaderError sheet hilang = %q", a.HeaderError)
	}

	shortHeaders := wpMasterHeaders[:len(wpMasterHeaders)-1]
	a = analyseWorkPatternImport([]ioSheet{
		{Name: "Pola Kerja", Rows: [][]string{{"J"}, {"s"}, {}, shortHeaders}},
		{Name: "Detail Siklus", Rows: wpHeaderOnlyRows(wpDetailHeaders)},
	}, lookup)
	if a.HeaderError == "" || !strings.Contains(a.HeaderError, "Kolom wajib") || !strings.Contains(a.HeaderError, "DESKRIPSI") {
		t.Errorf("HeaderError header kurang = %q", a.HeaderError)
	}

	// Detail sheet header-only: plan siap dengan ReplaceDetails=false.
	sheets := wpConvertExport(t, []workPatternExportRow{pattern}, nil)
	a = analyseWorkPatternImport(sheets, lookup)
	if a.HeaderError != "" {
		t.Fatalf("header-only detail HeaderError = %q", a.HeaderError)
	}
	if len(a.Plans) != 1 || a.Plans[0].ReplaceDetails || len(a.Plans[0].Details) != 0 {
		t.Fatalf("plan header-only = %+v, want ReplaceDetails=false", a.Plans)
	}
	if a.Summary["detail_total"] != 0 {
		t.Errorf("summary = %v", a.Summary)
	}

	// Baris kosong di bawah data diabaikan.
	sheetsWithBlank := wpConvertExport(t, []workPatternExportRow{pattern}, []workPatternDetailExportRow{
		{PatternID: 1, PatternCode: "PL-H", PatternName: "Header", CycleName: strPtrT("A"), DayNumber: 1, DayType: "work_day", ShiftCode: strPtrT("P-R")},
	})
	for i := range sheetsWithBlank {
		sheetsWithBlank[i].Rows = append(sheetsWithBlank[i].Rows, []string{"", "  "}, []string{})
	}
	a = analyseWorkPatternImport(sheetsWithBlank, lookup)
	if a.HeaderError != "" || len(a.Rows) != 1 || len(a.DetailRows) != 1 || len(a.Plans) != 1 {
		t.Fatalf("blank rows: header=%q rows=%d details=%d plans=%d", a.HeaderError, len(a.Rows), len(a.DetailRows), len(a.Plans))
	}

	// Detail merujuk pola yang tidak ada di sheet Pola Kerja → detail gagal.
	orphan := wpConvertExport(t, []workPatternExportRow{pattern}, []workPatternDetailExportRow{
		{PatternID: 99, PatternCode: "GHOST", PatternName: "Hantu", CycleName: strPtrT("A"), DayNumber: 1, DayType: "day_off"},
	})
	a = analyseWorkPatternImport(orphan, lookup)
	if a.HeaderError != "" {
		t.Fatalf("orphan HeaderError = %q", a.HeaderError)
	}
	if len(a.DetailRows) != 1 || a.DetailRows[0].Status != "gagal" ||
		!strings.Contains(strings.Join(a.DetailRows[0].Messages, " "), "tidak ada di sheet Pola Kerja") {
		t.Errorf("orphan detail = %+v", a.DetailRows)
	}
	if len(a.Plans) != 1 || a.Rows[0].Status != "siap" {
		t.Errorf("pola valid lain harus tetap siap: %+v", a.Rows)
	}
}

func TestAnalyseWorkPatternImportRequiresShiftForWorkdayAndBlankDayTypeDefault(t *testing.T) {
	pattern := workPatternExportRow{ID: 1, Code: "PL-W", Name: "Wajib Shift", EmployeeType: strPtrT("SHIFT"), WorkDay: 5, SatType: "off", WorkDayHours: 8, HalfDayHours: 4, WdRestHours: 1, IsActive: true}
	sheets := []ioSheet{
		{Name: "Pola Kerja", Rows: append(wpHeaderOnlyRows(wpMasterHeaders), wpSparseRow(wpMasterHeaders, map[string]string{
			"KODE POLA": pattern.Code, "NAMA POLA": pattern.Name, "TIPE KARYAWAN": "SHIFT",
		}))},
		{Name: "Detail Siklus", Rows: append(wpHeaderOnlyRows(wpDetailHeaders),
			wpSparseRow(wpDetailHeaders, map[string]string{"KODE POLA": "PL-W", "NAMA SIKLUS": "A", "HARI KE": "1", "TIPE HARI": "", "KODE SHIFT": ""}),
			wpSparseRow(wpDetailHeaders, map[string]string{"KODE POLA": "PL-W", "NAMA SIKLUS": "A", "HARI KE": "2", "TIPE HARI": "Kerja", "KODE SHIFT": "NOPE"}),
		)},
	}
	lookup := &fakeWPLookup{patterns: map[string]int64{}, shifts: map[string]int64{"p-r": 5}, types: map[string]bool{"SHIFT": true}}
	a := analyseWorkPatternImport(sheets, lookup)
	if a.HeaderError != "" {
		t.Fatalf("HeaderError = %q", a.HeaderError)
	}
	if len(a.Plans) != 0 {
		t.Fatalf("plans = %d, want 0", len(a.Plans))
	}
	if a.Rows[0].Status != "gagal" {
		t.Fatalf("row = %+v, want gagal", a.Rows[0])
	}
	if len(a.DetailRows) != 2 || a.DetailRows[0].Status != "gagal" || a.DetailRows[1].Status != "gagal" {
		t.Fatalf("details = %+v, want keduanya gagal", a.DetailRows)
	}
	if msg := strings.Join(a.DetailRows[0].Messages, " "); !strings.Contains(msg, "Kode shift wajib") {
		t.Errorf("detail0 messages = %v", a.DetailRows[0].Messages)
	}
	if msg := strings.Join(a.DetailRows[1].Messages, " "); !strings.Contains(msg, "tidak ditemukan") {
		t.Errorf("detail1 messages = %v", a.DetailRows[1].Messages)
	}
}
