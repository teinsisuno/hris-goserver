package leave

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"
)

// A date cell stores an Excel serial number, but its displayed text follows
// the cell's number format. In a US mm-dd-yy file, 7 Nov 2026 renders as
// "11-07-26"; reading that text with the day-first parser produced 11 Jul.
// The import must read the raw serial instead of the formatted text.
func TestXLSXRowsKeepRawDateSerial(t *testing.T) {
	f := excelize.NewFile()
	defer f.Close()
	const sheet = "Sheet1"

	if err := f.SetCellValue(sheet, "C2", time.Date(2026, 11, 7, 0, 0, 0, 0, time.Local)); err != nil {
		t.Fatalf("set date cell: %v", err)
	}
	style, err := f.NewStyle(&excelize.Style{NumFmt: 14}) // built-in 14 = mm-dd-yy
	if err != nil {
		t.Fatalf("new style: %v", err)
	}
	if err := f.SetCellStyle(sheet, "C2", "C2", style); err != nil {
		t.Fatalf("set style: %v", err)
	}

	path := filepath.Join(t.TempDir(), "tanggal.xlsx")
	if err := f.SaveAs(path); err != nil {
		t.Fatalf("save: %v", err)
	}

	opened, err := excelize.OpenFile(path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer opened.Close()

	rows, err := xlsxRows(opened, sheet)
	if err != nil {
		t.Fatalf("xlsxRows: %v", err)
	}
	if len(rows) < 2 || len(rows[1]) < 3 {
		t.Fatalf("rows = %#v, want at least row 2 with 3 columns", rows)
	}
	if got := rows[1][2]; got != "46333" {
		t.Fatalf("raw C2 = %q, want serial \"46333\" (the displayed value is format-dependent)", got)
	}

	d, ok := parseImportDate(rows[1][2])
	if !ok {
		t.Fatalf("parseImportDate(%q) failed", rows[1][2])
	}
	if got := d.Format("2006-01-02"); got != "2026-11-07" {
		t.Fatalf("parsed date = %s, want 2026-11-07", got)
	}
}
