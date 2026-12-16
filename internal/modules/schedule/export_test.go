package schedule

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func testStrPtr(s string) *string  { return &s }
func testInt64Ptr(v int64) *int64  { return &v }

func testRosterRow(id int64, date, ext string, leave, permit bool) *rosterRow {
	return &rosterRow{
		ID:            id,
		Date:          date,
		ExternalCode:  testStrPtr(ext),
		IsLeave:       leave,
		IsPermit:      permit,
		WorkPatternID: testInt64Ptr(20),
	}
}

func TestRosterExportNeighborCode(t *testing.T) {
	dates := []string{
		"2026-12-25", "2026-12-26", "2026-12-27", "2026-12-28",
	}
	picksOf := func(rows ...*rosterRow) map[string]*rosterRow {
		out := map[string]*rosterRow{}
		for _, row := range rows {
			if row != nil {
				out[row.Date] = row
			}
		}
		return out
	}

	t.Run("seri memilih hari sebelum", func(t *testing.T) {
		picks := picksOf(
			testRosterRow(1, dates[0], "P1", false, false),
			testRosterRow(2, dates[1], "CT", true, false),
			testRosterRow(3, dates[2], "S", false, false),
		)
		if got := rosterExportNeighborCode(picks, dates[:3], 1); got != "P1" {
			t.Fatalf("got %q, want P1", got)
		}
	})

	t.Run("sebelum M memakai sesudah", func(t *testing.T) {
		picks := picksOf(
			testRosterRow(1, dates[0], "M", false, false),
			testRosterRow(2, dates[1], "CT", true, false),
			testRosterRow(3, dates[2], "P1", false, false),
		)
		if got := rosterExportNeighborCode(picks, dates[:3], 1); got != "P1" {
			t.Fatalf("got %q, want P1", got)
		}
	})

	t.Run("L tidak dipakai sebagai sumber", func(t *testing.T) {
		picks := picksOf(
			testRosterRow(1, dates[0], "L", false, false),
			testRosterRow(2, dates[1], "SKT", true, false),
			testRosterRow(3, dates[2], "ML", false, false),
		)
		if got := rosterExportNeighborCode(picks, dates[:3], 1); got != "ML" {
			t.Fatalf("got %q, want ML", got)
		}
	})

	t.Run("cuti berurutan melewati hari cuti", func(t *testing.T) {
		picks := picksOf(
			testRosterRow(1, dates[0], "P1", false, false),
			testRosterRow(2, dates[1], "CT", true, false),
			testRosterRow(3, dates[2], "ITM", false, true),
			testRosterRow(4, dates[3], "S", false, false),
		)
		if got := rosterExportNeighborCode(picks, dates, 1); got != "P1" {
			t.Fatalf("idx 1 got %q, want P1", got)
		}
		if got := rosterExportNeighborCode(picks, dates, 2); got != "S" {
			t.Fatalf("idx 2 got %q, want S", got)
		}
	})

	t.Run("tanpa kandidat kosong", func(t *testing.T) {
		picks := picksOf(
			testRosterRow(1, dates[0], "M", false, false),
			testRosterRow(2, dates[1], "CT", true, false),
			testRosterRow(3, dates[2], "L", false, false),
		)
		if got := rosterExportNeighborCode(picks, dates[:3], 1); got != "" {
			t.Fatalf("got %q, want empty", got)
		}
	})
}

func TestRosterExportMatrix(t *testing.T) {
	dates := []string{"2026-11-25", "2026-11-26", "2026-11-27"}
	employees := []employeeLite{
		{ID: 16, Name: "RENGGA HERMAWAN", EmployeeCode: "EMP260016", Nip: testStrPtr("3045")},
		{ID: 17, Name: "TANPA NIP", EmployeeCode: "EMP260017", Nip: nil},
	}
	picksByEmp := map[int64]map[string]*rosterRow{
		16: {
			dates[0]: testRosterRow(1, dates[0], "P1", false, false),
			dates[1]: testRosterRow(2, dates[1], "CT", true, false),
			dates[2]: testRosterRow(3, dates[2], "S", false, false),
		},
	}
	patternCodes := map[int64]string{20: "KP2"}

	got := rosterExportMatrix("Desember 2026", dates, employees, picksByEmp, patternCodes)
	want := [][]string{
		{"DESEMBER 2026"},
		{"NIP", "NAMA LENGKAP", "WP", "25", "26", "27"},
		{"3045", "RENGGA HERMAWAN", "KP2", "P1", "P1", "S"},
		{"EMP260017", "TANPA NIP", "", "", "", ""},
	}
	assertMatrixEqual(t, got, want)

	// Minggu M dan L tetap apa adanya.
	picksM := map[int64]map[string]*rosterRow{
		16: {
			dates[0]: testRosterRow(1, dates[0], "M", false, false),
			dates[1]: testRosterRow(2, dates[1], "L", false, false),
			dates[2]: testRosterRow(3, dates[2], "P", false, false),
		},
	}
	gotM := rosterExportMatrix("Desember 2026", dates, employees[:1], picksM, patternCodes)
	if gotM[2][3] != "M" || gotM[2][4] != "L" || gotM[2][5] != "P" {
		t.Fatalf("cells = %v, want M L P", gotM[2][3:6])
	}
}

func TestWriteRosterExportXLSXRoundTrip(t *testing.T) {
	matrix := [][]string{
		{"DESEMBER 2026"},
		{"NIP", "NAMA LENGKAP", "WP", "25", "26"},
		{"3045", "RENGGA HERMAWAN", "KP2", "P1", "S"},
	}
	rec := httptest.NewRecorder()
	writeRosterExportXLSX(rec, "Jadwal Desember 2026.xlsx", matrix)

	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "spreadsheetml") {
		t.Fatalf("Content-Type = %q", ct)
	}
	if cd := rec.Header().Get("Content-Disposition"); !strings.Contains(cd, "Jadwal Desember 2026.xlsx") {
		t.Fatalf("Content-Disposition = %q", cd)
	}
	parsed, err := parseXLSX(rec.Body.Bytes())
	if err != nil {
		t.Fatalf("parseXLSX: %v", err)
	}
	assertMatrixEqual(t, parsed, matrix)
}

func assertMatrixEqual(t *testing.T, got, want [][]string) {
	t.Helper()
	maxRows := len(got)
	if len(want) > maxRows {
		maxRows = len(want)
	}
	cell := func(m [][]string, r, c int) string {
		if r >= len(m) || c >= len(m[r]) {
			return ""
		}
		return m[r][c]
	}
	for r := 0; r < maxRows; r++ {
		maxCols := 0
		if r < len(want) {
			maxCols = len(want[r])
		}
		if r < len(got) && len(got[r]) > maxCols {
			maxCols = len(got[r])
		}
		for c := 0; c < maxCols; c++ {
			if cell(got, r, c) != cell(want, r, c) {
				t.Fatalf("cell[%d][%d] = %q, want %q\n got=%v\nwant=%v", r, c, cell(got, r, c), cell(want, r, c), got, want)
			}
		}
	}
}
