package schedule

import (
	"database/sql"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

type fakeShiftExisting struct {
	id       int64
	metadata map[string]any
}

type fakeShiftLookup struct {
	shifts   map[string]fakeShiftExisting
	patterns map[string]int64
}

func (f *fakeShiftLookup) ShiftByCode(code string) (int64, map[string]any, bool) {
	h, ok := f.shifts[normCodeKey(code)]
	if !ok {
		return 0, nil, false
	}
	return h.id, h.metadata, true
}

func (f *fakeShiftLookup) PatternIDByCode(code string) (int64, bool) {
	id, ok := f.patterns[normCodeKey(code)]
	return id, ok
}

func shSheets(rows [][]string) []ioSheet {
	all := [][]string{{"LAPORAN SHIFT KERJA"}, {"sub"}, {}, append([]string{}, shiftHeaders...)}
	all = append(all, rows...)
	return []ioSheet{{Name: "Shift", Rows: all}}
}

func decodeMetaT(t *testing.T, s *string) map[string]any {
	t.Helper()
	if s == nil {
		return nil
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(*s), &m); err != nil {
		t.Fatalf("metadata %q bukan JSON valid: %v", *s, err)
	}
	return m
}

func TestAnalyseShiftImportRoundTripFromExport(t *testing.T) {
	rows := []shiftExportRow{
		{
			ID: 1, Code: "P-R", Name: "Pagi Reguler",
			PatternCode:            sql.NullString{Valid: true, String: "PAT-A"},
			ExternalCode:           sql.NullString{Valid: true, String: "P1"},
			WorkHourStart:          sql.NullString{Valid: true, String: "08:00:00"},
			WorkHourEnd:            sql.NullString{Valid: true, String: "17:00:00"},
			ShiftCheckinOptions:    sql.NullString{Valid: true, String: "normal"},
			CheckInStart:           sql.NullString{Valid: true, String: "07:30:00"},
			CheckInEnd:             sql.NullString{Valid: true, String: "08:30:00"},
			CheckOutStart:          sql.NullString{Valid: true, String: "17:00:00"},
			CheckOutEnd:            sql.NullString{Valid: true, String: "18:00:00"},
			IsOvernight:            true,
			CheckOutOvernightStart: sql.NullString{Valid: true, String: "17:00:00"},
			CheckOutOvernightEnd:   sql.NullString{Valid: true, String: "18:00:00"},
			ToleranceMinutes:       15,
			MinWorkHours:           sql.NullInt64{Valid: true, Int64: 8},
			HasOvertime:            true, HasModifier: true, IsWeekend: true, IsDayoff: false, IsActive: true,
			Metadata: sql.NullString{Valid: true, String: `{"color":"#3b82f6","is_special":true,"special_hour_start":"09:00:00","special_hour_end":"12:00:00"}`},
		},
		{
			ID: 2, Code: "ML-LAGACY", Name: "Malam Lama",
			ToleranceMinutes: 0, HasOvertime: false, HasModifier: false,
			IsWeekend: false, IsDayoff: true, IsActive: false,
			Metadata: sql.NullString{Valid: true, String: `{"is_special":true,"special_hour_start":"09:00:00","special_hour_end":"12:00:00","legacy":"x"}`},
		},
	}
	lookup := &fakeShiftLookup{
		shifts: map[string]fakeShiftExisting{
			"ml-lagacy": {id: 40, metadata: map[string]any{"legacy": "x", "color": "#old"}},
		},
		patterns: map[string]int64{"pat-a": 7},
	}
	sheets := reportSheetsToIO(t, buildShiftReportSheets(rows, false))
	a := analyseShiftImport(sheets, lookup)
	if a.HeaderError != "" {
		t.Fatalf("HeaderError = %q", a.HeaderError)
	}
	if len(a.Rows) != 2 || len(a.Plans) != 2 {
		t.Fatalf("rows=%d plans=%d, want 2/2", len(a.Rows), len(a.Plans))
	}
	if a.Rows[0].Status != "siap" || a.Rows[0].Action != "buat" {
		t.Errorf("row0 = %+v", a.Rows[0])
	}
	if a.Rows[0].JamMulai != "08:00:00" || a.Rows[0].JamSelesai != "17:00:00" ||
		a.Rows[0].KodePola != "PAT-A" || a.Rows[0].ExternalCode != "P1" {
		t.Errorf("row0 kolom = %+v", a.Rows[0])
	}
	if a.Rows[1].Status != "siap" || a.Rows[1].Action != "perbarui" || a.Rows[1].JamMulai != "" || a.Rows[1].JamSelesai != "" {
		t.Errorf("row1 = %+v", a.Rows[1])
	}
	if a.Summary["total"] != 2 || a.Summary["siap"] != 2 || a.Summary["gagal"] != 0 ||
		a.Summary["baru"] != 1 || a.Summary["diperbarui"] != 1 {
		t.Errorf("summary = %v", a.Summary)
	}

	p1 := a.Plans[0]
	if p1.ExistingID != 0 {
		t.Fatalf("plan0 ExistingID = %d, want 0", p1.ExistingID)
	}
	in := p1.Input
	checkStr := func(name string, got *string, want string) {
		if got == nil || *got != want {
			t.Errorf("plan0 %s = %v, want %q", name, got, want)
		}
	}
	checkInt := func(name string, got *int64, want int64) {
		if got == nil || *got != want {
			t.Errorf("plan0 %s = %v, want %d", name, got, want)
		}
	}
	if in.Code != "P-R" || in.Name != "Pagi Reguler" {
		t.Errorf("plan0 code/name = %q/%q", in.Code, in.Name)
	}
	if in.PatternID == nil || *in.PatternID != 7 {
		t.Errorf("plan0 PatternID = %v, want 7", in.PatternID)
	}
	checkStr("ExternalCode", in.ExternalCode, "P1")
	checkStr("WorkHourStart", in.WorkHourStart, "08:00:00")
	checkStr("WorkHourEnd", in.WorkHourEnd, "17:00:00")
	checkStr("ShiftCheckinOptions", in.ShiftCheckinOptions, "normal")
	checkStr("CheckInStart", in.CheckInStart, "07:30:00")
	checkStr("CheckInEnd", in.CheckInEnd, "08:30:00")
	checkStr("CheckOutStart", in.CheckOutStart, "17:00:00")
	checkStr("CheckOutEnd", in.CheckOutEnd, "18:00:00")
	checkStr("CheckOutOvernightStart", in.CheckOutOvernightStart, "17:00:00")
	checkStr("CheckOutOvernightEnd", in.CheckOutOvernightEnd, "18:00:00")
	checkInt("MinWorkHours", in.MinWorkHours, 8)
	if !in.IsOvernight || in.ToleranceMinutes != 15 || !in.HasOvertime || !in.HasModifier ||
		!in.IsWeekend || in.IsDayoff || !in.IsActive {
		t.Errorf("plan0 flags/tolerance = %+v", in)
	}
	wantMeta1 := map[string]any{
		"color": "#3b82f6", "work_hour_start": "08:00:00", "work_hour_end": "17:00:00",
		"is_special": true, "special_hour_start": "09:00:00", "special_hour_end": "12:00:00",
	}
	if got := decodeMetaT(t, in.Metadata); !reflect.DeepEqual(got, wantMeta1) {
		t.Errorf("plan0 metadata = %#v\nwant %#v", got, wantMeta1)
	}

	p2 := a.Plans[1]
	if p2.ExistingID != 40 {
		t.Fatalf("plan1 ExistingID = %d, want 40", p2.ExistingID)
	}
	in2 := p2.Input
	if in2.Code != "ML-LAGACY" || in2.Name != "Malam Lama" ||
		in2.PatternID != nil || in2.ExternalCode != nil || in2.WorkHourStart != nil ||
		in2.WorkHourEnd != nil || in2.ShiftCheckinOptions != nil || in2.CheckInStart != nil ||
		in2.CheckInEnd != nil || in2.CheckOutStart != nil || in2.CheckOutEnd != nil ||
		in2.CheckOutOvernightStart != nil || in2.CheckOutOvernightEnd != nil || in2.MinWorkHours != nil {
		t.Errorf("plan1 nullable = %+v", in2)
	}
	if in2.IsOvernight || in2.ToleranceMinutes != 0 || in2.HasOvertime || in2.HasModifier ||
		in2.IsWeekend || !in2.IsDayoff || in2.IsActive {
		t.Errorf("plan1 flags = %+v", in2)
	}
	wantMeta2 := map[string]any{
		"legacy": "x", "is_special": true,
		"special_hour_start": "09:00:00", "special_hour_end": "12:00:00",
	}
	if got := decodeMetaT(t, in2.Metadata); !reflect.DeepEqual(got, wantMeta2) {
		t.Errorf("plan1 metadata = %#v\nwant %#v", got, wantMeta2)
	}
}

func TestBuildShiftMetadataRules(t *testing.T) {
	// (a) tanpa nilai apa pun → nil
	if got := buildShiftMetadata(nil, shiftInput{}, false, "", ""); got != nil {
		t.Fatalf("(a) = %v, want nil", *got)
	}
	// (b) color only
	got := buildShiftMetadata(nil, shiftInput{Color: "#3b82f6"}, false, "", "")
	if m := decodeMetaT(t, got); !reflect.DeepEqual(m, map[string]any{"color": "#3b82f6"}) {
		t.Errorf("(b) = %#v", m)
	}
	// (c) has_modifier true → 6 key + color
	inC := shiftInput{
		Color: "#3b82f6", WorkHourStart: strPtrT("08:00:00"), WorkHourEnd: strPtrT("17:00:00"),
		HasModifier: true,
	}
	got = buildShiftMetadata(nil, inC, true, "09:00:00", "12:00:00")
	wantC := map[string]any{
		"color": "#3b82f6", "work_hour_start": "08:00:00", "work_hour_end": "17:00:00",
		"is_special": true, "special_hour_start": "09:00:00", "special_hour_end": "12:00:00",
	}
	if m := decodeMetaT(t, got); !reflect.DeepEqual(m, wantC) {
		t.Errorf("(c) = %#v\nwant %#v", m, wantC)
	}
	// (d) update: key terkelola dibersihkan, key asing dipertahankan, map lama tak diubah
	existing := map[string]any{
		"color": "#old", "work_hour_start": "x", "legacy": float64(1), "is_special": true,
	}
	got = buildShiftMetadata(existing, shiftInput{}, false, "", "")
	if m := decodeMetaT(t, got); !reflect.DeepEqual(m, map[string]any{"legacy": float64(1)}) {
		t.Errorf("(d) = %#v, want hanya legacy", m)
	}
	if len(existing) != 4 || existing["color"] != "#old" || existing["is_special"] != true {
		t.Errorf("(d) map existing berubah: %#v", existing)
	}
	// (e) modifier false + slot spesial true → key special disimpan tanpa color/work_hour
	got = buildShiftMetadata(nil, shiftInput{}, true, "09:00:00", "12:00:00")
	wantE := map[string]any{
		"is_special": true, "special_hour_start": "09:00:00", "special_hour_end": "12:00:00",
	}
	if m := decodeMetaT(t, got); !reflect.DeepEqual(m, wantE) {
		t.Errorf("(e) = %#v\nwant %#v", m, wantE)
	}
}

func TestAnalyseShiftImportDuplicateAndMissingPattern(t *testing.T) {
	rows := [][]string{
		wpSparseRow(shiftHeaders, map[string]string{"KODE SHIFT": "S-1", "NAMA SHIFT": "Satu", "JAM MULAI": "08:00", "JAM SELESAI": "17:00"}),
		wpSparseRow(shiftHeaders, map[string]string{"KODE SHIFT": " s-1 ", "NAMA SHIFT": "Dua", "JAM MULAI": "08:00", "JAM SELESAI": "17:00"}),
		wpSparseRow(shiftHeaders, map[string]string{"KODE SHIFT": "S-BADPAT", "NAMA SHIFT": "BadPola", "KODE POLA": "GHOST", "JAM MULAI": "08:00", "JAM SELESAI": "17:00"}),
		wpSparseRow(shiftHeaders, map[string]string{"KODE SHIFT": "S-BADTIME", "NAMA SHIFT": "BadTime", "JAM MULAI": "25:99", "JAM SELESAI": "17:00"}),
	}
	lookup := &fakeShiftLookup{shifts: map[string]fakeShiftExisting{}, patterns: map[string]int64{"pat-a": 7}}
	a := analyseShiftImport(shSheets(rows), lookup)
	if a.HeaderError != "" {
		t.Fatalf("HeaderError = %q", a.HeaderError)
	}
	if len(a.Rows) != 4 || len(a.Plans) != 0 {
		t.Fatalf("rows=%d plans=%d, want 4/0", len(a.Rows), len(a.Plans))
	}
	for _, r := range a.Rows {
		if r.Status != "gagal" {
			t.Errorf("row %d status = %q, want gagal", r.Row, r.Status)
		}
	}
	if msg := strings.Join(a.Rows[0].Messages, " "); !strings.Contains(msg, "duplikat") {
		t.Errorf("row0 messages = %v", a.Rows[0].Messages)
	}
	if msg := strings.Join(a.Rows[1].Messages, " "); !strings.Contains(msg, "duplikat") {
		t.Errorf("row1 messages = %v", a.Rows[1].Messages)
	}
	if msg := strings.Join(a.Rows[2].Messages, " "); !strings.Contains(msg, "Import pola kerja terlebih dahulu.") {
		t.Errorf("row2 messages = %v", a.Rows[2].Messages)
	}
	if msg := strings.Join(a.Rows[3].Messages, " "); !strings.Contains(msg, "Format JAM MULAI tidak valid.") {
		t.Errorf("row3 messages = %v", a.Rows[3].Messages)
	}
	if a.Summary["gagal"] != 4 || a.Summary["siap"] != 0 {
		t.Errorf("summary = %v", a.Summary)
	}
}

func TestAnalyseShiftImportDefaultsAndNullable(t *testing.T) {
	lookup := &fakeShiftLookup{shifts: map[string]fakeShiftExisting{}, patterns: map[string]int64{}}
	rows := [][]string{
		wpSparseRow(shiftHeaders, map[string]string{"KODE SHIFT": "S-DEF", "NAMA SHIFT": "Default"}),
		{},
		{"", " "},
	}
	a := analyseShiftImport(shSheets(rows), lookup)
	if a.HeaderError != "" {
		t.Fatalf("HeaderError = %q", a.HeaderError)
	}
	if len(a.Rows) != 1 || len(a.Plans) != 1 || a.Rows[0].Status != "siap" {
		t.Fatalf("rows/plans = %+v / %+v", a.Rows, a.Plans)
	}
	in := a.Plans[0].Input
	if in.PatternID != nil || in.ExternalCode != nil || in.WorkHourStart != nil || in.WorkHourEnd != nil ||
		in.ShiftCheckinOptions != nil || in.CheckInStart != nil || in.CheckInEnd != nil ||
		in.CheckOutStart != nil || in.CheckOutEnd != nil || in.CheckOutOvernightStart != nil ||
		in.CheckOutOvernightEnd != nil || in.MinWorkHours != nil || in.Metadata != nil {
		t.Errorf("nullable harus nil: %+v", in)
	}
	if in.IsOvernight || in.ToleranceMinutes != 0 || in.HasOvertime || in.HasModifier ||
		in.IsWeekend || in.IsDayoff || !in.IsActive || in.Color != "" {
		t.Errorf("defaults = %+v", in)
	}

	shortHeaders := shiftHeaders[:len(shiftHeaders)-1]
	a = analyseShiftImport([]ioSheet{{Name: "Shift", Rows: [][]string{{"J"}, {"s"}, {}, shortHeaders}}}, lookup)
	if a.HeaderError == "" || !strings.Contains(a.HeaderError, "Kolom wajib") || !strings.Contains(a.HeaderError, "JAM SPESIAL SELESAI") {
		t.Errorf("HeaderError header kurang = %q", a.HeaderError)
	}
	a = analyseShiftImport([]ioSheet{{Name: "Lain", Rows: shSheets(nil)[0].Rows}}, lookup)
	if a.HeaderError == "" || !strings.Contains(a.HeaderError, "Shift") {
		t.Errorf("HeaderError sheet hilang = %q", a.HeaderError)
	}
}

func TestAnalyseShiftImportTimeSerial(t *testing.T) {
	lookup := &fakeShiftLookup{shifts: map[string]fakeShiftExisting{}, patterns: map[string]int64{}}
	rows := [][]string{
		wpSparseRow(shiftHeaders, map[string]string{
			"KODE SHIFT": "S-SER", "NAMA SHIFT": "Serial", "JAM MULAI": "0.3333333333", "JAM SELESAI": "17:00",
		}),
	}
	a := analyseShiftImport(shSheets(rows), lookup)
	if a.HeaderError != "" {
		t.Fatalf("HeaderError = %q", a.HeaderError)
	}
	if len(a.Plans) != 1 {
		t.Fatalf("plans = %d, want 1; rows=%+v", len(a.Plans), a.Rows)
	}
	in := a.Plans[0].Input
	if in.WorkHourStart == nil || *in.WorkHourStart != "08:00:00" ||
		in.WorkHourEnd == nil || *in.WorkHourEnd != "17:00:00" {
		t.Errorf("times = %v / %v", in.WorkHourStart, in.WorkHourEnd)
	}
	if a.Rows[0].JamMulai != "08:00:00" || a.Rows[0].JamSelesai != "17:00:00" {
		t.Errorf("row times = %q / %q", a.Rows[0].JamMulai, a.Rows[0].JamSelesai)
	}
}
