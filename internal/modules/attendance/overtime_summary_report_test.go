package attendance

import (
	"bytes"
	"reflect"
	"testing"

	"github.com/xuri/excelize/v2"
)

func TestParseOvertimeGroupTabs(t *testing.T) {
	cfg := map[string]any{
		"source_group_label": " MANAJEMEN GAJI ",
		"by_label": map[string]any{
			"MANAJEMEN GAJI": []any{
				map[string]any{"id": "view-1", "name": " Karyawan Jakarta ", "codes": []any{"A", " B ", "A", ""}},
				map[string]any{"id": "", "name": "Tanpa ID", "codes": []any{"C"}},
				map[string]any{"id": "view-2", "name": "", "codes": []any{"D"}},
				"bukan map",
				map[string]any{"id": "view-3", "name": "Karyawan Bandung", "codes": []any{}},
			},
			"LAIN": []any{map[string]any{"id": "x", "name": "Y", "codes": []any{"Z"}}},
		},
	}

	label, tabs := parseOvertimeGroupTabs(cfg)
	if label != "MANAJEMEN GAJI" {
		t.Fatalf("label = %q; want MANAJEMEN GAJI", label)
	}
	want := []overtimeGroupTab{
		{ID: "view-1", Name: "Karyawan Jakarta", Codes: []string{"A", "B"}},
		{ID: "view-3", Name: "Karyawan Bandung", Codes: []string{}},
	}
	if !reflect.DeepEqual(tabs, want) {
		t.Errorf("tabs = %+v; want %+v", tabs, want)
	}

	// Config kosong / label tanpa tab → tidak ada tab.
	if label, tabs := parseOvertimeGroupTabs(map[string]any{}); label != "" || len(tabs) != 0 {
		t.Errorf("config kosong = %q, %+v; want kosong", label, tabs)
	}
	if _, tabs := parseOvertimeGroupTabs(map[string]any{
		"source_group_label": "X",
		"by_label":           map[string]any{"X": "bukan-list"},
	}); len(tabs) != 0 {
		t.Errorf("by_label bukan list → tabs %+v; want kosong", tabs)
	}
}

func TestGroupCodesForLabel(t *testing.T) {
	entries := map[int64][]periodGroupSnapshotEntry{
		1: {{Label: "IT", Code: "A"}, {Label: "IT", Code: "B"}, {Label: "IT", Code: "A"}, {Label: "GAJI", Code: "C"}},
		2: {{Label: "GAJI", Code: "D"}},
		3: {{Label: "IT", Code: "  "}},
	}
	got := groupCodesForLabel(entries, " IT ")
	want := map[int64][]string{1: {"A", "B"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("groupCodesForLabel = %v; want %v", got, want)
	}
	if got := groupCodesForLabel(entries, ""); len(got) != 0 {
		t.Errorf("label kosong = %v; want kosong", got)
	}
}

func TestOvertimeMinutesToHours(t *testing.T) {
	cases := []struct {
		minutes int
		want    float64
	}{
		{0, 0},
		{45, 0.75},
		{20, 0.33},
		{50, 0.83},
		{60, 1},
		{90, 1.5},
	}
	for _, tc := range cases {
		if got := overtimeMinutesToHours(tc.minutes); got != tc.want {
			t.Errorf("overtimeMinutesToHours(%d) = %v; want %v", tc.minutes, got, tc.want)
		}
	}
}

func TestBuildOvertimeSummarySections(t *testing.T) {
	employees := []employeeRow{
		{ID: 1, Name: "Ani"},
		{ID: 2, Name: "Budi"},
		{ID: 3, Name: "Cici"},
		{ID: 4, Name: "Dedi"},
	}
	rows := map[int64]overtimeSummaryExportRow{
		1: {NIP: "001", Name: "Ani", TotalLembur: 1, UM: 15000, OV: 20000},
		2: {NIP: "002", Name: "Budi", TotalLembur: 2, UM: 30000, OV: 40000},
		3: {NIP: "003", Name: "Cici"},
		4: {NIP: "004", Name: "Dedi", TotalLembur: 3, UM: 45000, OV: 60000},
	}
	codes := map[int64][]string{
		1: {"A"},
		2: {"B", "Z"},
		4: {"A", "B"},
	}
	tabs := []overtimeGroupTab{
		{ID: "t1", Name: "Jakarta", Codes: []string{"A"}},
		{ID: "t2", Name: "Bandung", Codes: []string{"B"}},
		{ID: "t3", Name: "Kosong", Codes: []string{"Q"}},
	}

	names := func(sections []overtimeSummarySection) []string {
		out := make([]string, 0, len(sections))
		for _, section := range sections {
			out = append(out, section.Name)
		}
		return out
	}
	nips := func(section overtimeSummarySection) []string {
		out := make([]string, 0, len(section.Rows))
		for _, row := range section.Rows {
			out = append(out, row.NIP)
		}
		return out
	}

	// Semua tab: karyawan di dua tab tampil di dua section; yang tidak masuk
	// tab mana pun masuk "Lainnya" di akhir; section kosong dilewati.
	all := buildOvertimeSummarySections(employees, rows, codes, tabs, "")
	if want := []string{"Jakarta", "Bandung", overtimeSummaryUngroupedName}; !reflect.DeepEqual(names(all), want) {
		t.Fatalf("section names = %v; want %v", names(all), want)
	}
	if got := nips(all[0]); !reflect.DeepEqual(got, []string{"001", "004"}) {
		t.Errorf("Jakarta rows = %v; want [001 004]", got)
	}
	if got := nips(all[1]); !reflect.DeepEqual(got, []string{"002", "004"}) {
		t.Errorf("Bandung rows = %v; want [002 004]", got)
	}
	if got := nips(all[2]); !reflect.DeepEqual(got, []string{"003"}) {
		t.Errorf("Lainnya rows = %v; want [003]", got)
	}

	// Tab aktif: hanya section tab itu, tanpa "Lainnya".
	only := buildOvertimeSummarySections(employees, rows, codes, tabs, "t2")
	if want := []string{"Bandung"}; !reflect.DeepEqual(names(only), want) {
		t.Fatalf("tab aktif names = %v; want %v", names(only), want)
	}
	if got := nips(only[0]); !reflect.DeepEqual(got, []string{"002", "004"}) {
		t.Errorf("tab aktif rows = %v; want [002 004]", got)
	}

	// Tanpa tab terdefinisi: satu section berisi semua karyawan.
	none := buildOvertimeSummarySections(employees, rows, codes, nil, "")
	if want := []string{overtimeSummaryAllName}; !reflect.DeepEqual(names(none), want) {
		t.Fatalf("tanpa tab names = %v; want %v", names(none), want)
	}
	if got := nips(none[0]); !reflect.DeepEqual(got, []string{"001", "002", "003", "004"}) {
		t.Errorf("tanpa tab rows = %v; want semua karyawan", got)
	}
	if got := buildOvertimeSummarySections(nil, rows, codes, nil, ""); len(got) != 0 {
		t.Errorf("tanpa karyawan = %+v; want kosong", got)
	}
}

func TestBuildOvertimeSummaryWorkbook(t *testing.T) {
	sections := []overtimeSummarySection{
		{
			Name: "Karyawan Jakarta",
			Rows: []overtimeSummaryExportRow{
				{NIP: "001.234", Name: "Budi", TotalLembur: 12.5, UM: 150000, OV: 425000},
				{NIP: "002", Name: "Ani", TotalLembur: 0.75, UM: 30000, OV: 50000},
			},
		},
		{
			Name: "Karyawan Bandung",
			Rows: []overtimeSummaryExportRow{
				{NIP: "003", Name: "Cici", TotalLembur: 1.5, UM: 15000, OV: 20000},
			},
		},
	}
	f := buildOvertimeSummaryWorkbook("HITUNG LEMBUR & UANG MAKAN", "PERIODE: 01 DES 2026 - 31 DES 2026", sections)
	defer f.Close()

	buf, err := f.WriteToBuffer()
	if err != nil {
		t.Fatalf("WriteToBuffer: %v", err)
	}
	fx, err := excelize.OpenReader(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatalf("OpenReader: %v", err)
	}
	defer fx.Close()
	rows, err := fx.GetRows(fx.GetSheetName(0), excelize.Options{RawCellValue: true})
	if err != nil {
		t.Fatalf("GetRows: %v", err)
	}

	want := [][]string{
		{"HITUNG LEMBUR & UANG MAKAN"},
		{"PERIODE: 01 DES 2026 - 31 DES 2026"},
		nil,
		{"Karyawan Jakarta"},
		{"NIP", "NAMA", "TOTAL LEMBUR", "UM", "OV"},
		{"001.234", "Budi", "12.5", "150000", "425000"},
		{"002", "Ani", "0.75", "30000", "50000"},
		{"TOTAL", "", "13.25", "180000", "475000"},
		nil,
		{"Karyawan Bandung"},
		{"NIP", "NAMA", "TOTAL LEMBUR", "UM", "OV"},
		{"003", "Cici", "1.5", "15000", "20000"},
		{"TOTAL", "", "1.5", "15000", "20000"},
	}
	if len(rows) != len(want) {
		t.Fatalf("rows = %d; want %d: %v", len(rows), len(want), rows)
	}
	for i, wantRow := range want {
		if !reflect.DeepEqual(rows[i], wantRow) {
			t.Errorf("row %d = %v; want %v", i+1, rows[i], wantRow)
		}
	}
}
