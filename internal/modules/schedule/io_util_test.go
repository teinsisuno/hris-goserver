package schedule

import (
	"archive/zip"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"
)

func TestParseImportBool(t *testing.T) {
	cases := []struct {
		in   string
		def  bool
		want bool
		ok   bool
	}{
		{"Ya", false, true, true},
		{"ya", false, true, true},
		{"Tidak", true, false, true},
		{"nonaktif", true, false, true},
		{"Aktif", false, true, true},
		{"1", false, true, true},
		{"0", true, false, true},
		{"", true, true, true},
		{"", false, false, true},
		{"mungkin", false, false, false},
	}
	for _, c := range cases {
		got, ok := parseImportBool(c.in, c.def)
		if ok != c.ok || (ok && got != c.want) {
			t.Errorf("parseImportBool(%q, %v) = (%v, %v), want (%v, %v)", c.in, c.def, got, ok, c.want, c.ok)
		}
	}
}

func TestParseImportTime(t *testing.T) {
	cases := []struct {
		in   string
		want string
		ok   bool
	}{
		{"08:00", "08:00:00", true},
		{"8:05:09", "08:05:09", true},
		{"08:00:00", "08:00:00", true},
		{"0.3333333333", "08:00:00", true},
		{"", "", true},
		{"25:00", "", false},
		{"08:60", "", false},
		{"abc", "", false},
	}
	for _, c := range cases {
		got, ok := parseImportTime(c.in)
		if ok != c.ok {
			t.Errorf("parseImportTime(%q) ok = %v, want %v", c.in, ok, c.ok)
			continue
		}
		if !ok {
			if got != nil {
				t.Errorf("parseImportTime(%q) = %v, want nil", c.in, *got)
			}
			continue
		}
		if c.want == "" {
			if got != nil {
				t.Errorf("parseImportTime(%q) = %q, want nil", c.in, *got)
			}
			continue
		}
		if got == nil || *got != c.want {
			t.Errorf("parseImportTime(%q) = %v, want %q", c.in, got, c.want)
		}
	}
}

func TestParseImportLabels(t *testing.T) {
	sat := []struct {
		in, want string
		ok       bool
	}{
		{"Libur", "off", true},
		{"setengah hari", "half", true},
		{"full", "full", true},
		{"", "", true},
		{"x", "", false},
	}
	for _, c := range sat {
		got, ok := parseImportSatType(c.in)
		if ok != c.ok || got != c.want {
			t.Errorf("parseImportSatType(%q) = (%q, %v), want (%q, %v)", c.in, got, ok, c.want, c.ok)
		}
	}
	day := []struct {
		in, want string
		ok       bool
	}{
		{"½ Hari", "half_day", true},
		{"1/2 hari", "half_day", true},
		{"Minggu", "is_sun", true},
		{"Kerja", "work_day", true},
		{"day_off", "day_off", true},
		{"", "", true},
		{"x", "", false},
	}
	for _, c := range day {
		got, ok := parseImportDayType(c.in)
		if ok != c.ok || got != c.want {
			t.Errorf("parseImportDayType(%q) = (%q, %v), want (%q, %v)", c.in, got, ok, c.want, c.ok)
		}
	}
}

func TestFindHeaderRowScansPastTitleRows(t *testing.T) {
	rows := [][]string{
		{"LAPORAN POLA KERJA"},
		{"Diekspor: 17 Desember 2026 18:30"},
		{},
		{"KODE POLA", "NAMA POLA", "KODE POLA"},
		{"A", "Pola A", "duplikat"},
	}
	idx, cols, missing := findHeaderRow(rows, []string{"KODE POLA", "NAMA POLA"})
	if idx != 3 {
		t.Fatalf("idx = %d, want 3", idx)
	}
	if len(missing) != 0 {
		t.Fatalf("missing = %v, want empty", missing)
	}
	if cols[normHeading("KODE POLA")] != 0 || cols[normHeading("NAMA POLA")] != 1 {
		t.Fatalf("cols = %v, want first occurrence indexes", cols)
	}

	idx, _, missing = findHeaderRow(rows, []string{"KODE POLA", "KOLOM HILANG"})
	if idx != -1 {
		t.Fatalf("idx = %d, want -1", idx)
	}
	if len(missing) != 1 || missing[0] != "KOLOM HILANG" {
		t.Fatalf("missing = %v, want [KOLOM HILANG]", missing)
	}
}

func readZipEntry(t *testing.T, path, name string) string {
	t.Helper()
	zr, err := zip.OpenReader(path)
	if err != nil {
		t.Fatalf("open zip: %v", err)
	}
	defer zr.Close()
	for _, f := range zr.File {
		if f.Name == name {
			rc, err := f.Open()
			if err != nil {
				t.Fatalf("open entry: %v", err)
			}
			defer rc.Close()
			b, _ := io.ReadAll(rc)
			return string(b)
		}
	}
	return ""
}

func TestBuildReportFileLayout(t *testing.T) {
	f, err := buildReportFile([]reportSheet{{
		Name:     "Laporan Uji",
		Title:    "LAPORAN UJI",
		Subtitle: "Diekspor: 17 Desember 2026 18:30",
		Columns:  []string{"KODE", "NAMA"},
		Rows:     [][]any{{"A", "Satu"}},
	}})
	if err != nil {
		t.Fatalf("buildReportFile: %v", err)
	}
	path := filepath.Join(t.TempDir(), "laporan.xlsx")
	if err := f.SaveAs(path); err != nil {
		t.Fatalf("SaveAs: %v", err)
	}
	_ = f.Close()

	got, err := excelize.OpenFile(path)
	if err != nil {
		t.Fatalf("OpenFile: %v", err)
	}
	defer got.Close()

	sheet := "Laporan Uji"
	check := func(cell, want string) {
		v, err := got.GetCellValue(sheet, cell)
		if err != nil || v != want {
			t.Errorf("cell %s = %q (err %v), want %q", cell, v, err, want)
		}
	}
	check("A1", "LAPORAN UJI")
	check("A2", "Diekspor: 17 Desember 2026 18:30")
	check("A4", "KODE")
	check("B4", "NAMA")
	check("A5", "A")
	check("B5", "Satu")

	merges, err := got.GetMergeCells(sheet)
	if err != nil {
		t.Fatalf("GetMergeCells: %v", err)
	}
	merged := map[string]bool{}
	for _, m := range merges {
		merged[m.GetStartAxis()+":"+m.GetEndAxis()] = true
	}
	if !merged["A1:B1"] || !merged["A2:B2"] {
		t.Errorf("merges = %v, want A1:B1 and A2:B2", merged)
	}

	panes, err := got.GetPanes(sheet)
	if err != nil {
		t.Fatalf("GetPanes: %v", err)
	}
	if !panes.Freeze || panes.YSplit != 4 || panes.TopLeftCell != "A5" {
		t.Errorf("panes = %+v, want freeze YSplit=4 TopLeftCell=A5", panes)
	}

	styleID, err := got.GetCellStyle(sheet, "A4")
	if err != nil || styleID == 0 {
		t.Errorf("header style = %v (err %v), want non-zero", styleID, err)
	}
	style, err := got.GetStyle(styleID)
	if err != nil || style.Fill.Pattern == 0 || len(style.Fill.Color) == 0 || style.Font == nil || !style.Font.Bold {
		t.Errorf("header style detail = %+v (err %v), want bold with fill", style, err)
	}

	xml := readZipEntry(t, path, "xl/worksheets/sheet1.xml")
	if !strings.Contains(xml, `ref="$A$4:$B$5"`) {
		t.Errorf("worksheet XML tidak memuat autoFilter A4:B5: %s", xml)
	}
}

func TestPreviewFileTokenAndSHA1(t *testing.T) {
	data := []byte("isi berkas uji")
	token, path, err := savePreviewFile(77, "t", "uji.xlsx", data)
	if err != nil {
		t.Fatalf("savePreviewFile: %v", err)
	}
	defer dropPreviewRecord(token)

	if token == "" || path == "" {
		t.Fatal("token/path kosong")
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("file sementara tidak ada: %v", err)
	}
	rec, ok := loadPreviewRecord(token, 77)
	if !ok {
		t.Fatal("loadPreviewRecord untuk pemilik gagal")
	}
	if _, ok := loadPreviewRecord(token, 88); ok {
		t.Fatal("loadPreviewRecord untuk user lain harus false")
	}
	got, ok := readPreviewFile(rec)
	if !ok || string(got) != string(data) {
		t.Fatalf("readPreviewFile = (%q, %v), want isi asli", string(got), ok)
	}
	if err := os.WriteFile(path, []byte("berubah"), 0o600); err != nil {
		t.Fatalf("ubah file: %v", err)
	}
	if _, ok := readPreviewFile(rec); ok {
		t.Fatal("readPreviewFile harus false setelah isi berubah")
	}

	dropPreviewRecord(token)
	if _, ok := loadPreviewRecord(token, 77); ok {
		t.Fatal("record harus terhapus")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("file sementara harus terhapus, err = %v", err)
	}
}

func TestFormatReportTimestamp(t *testing.T) {
	got := formatReportTimestamp(time.Date(2026, 12, 17, 18, 30, 0, 0, time.Local))
	if got != "17 Desember 2026 18:30" {
		t.Fatalf("got %q, want 17 Desember 2026 18:30", got)
	}
}
