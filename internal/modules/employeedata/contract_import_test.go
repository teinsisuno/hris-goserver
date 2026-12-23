package employeedata

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"
)

func TestContractImportColumns(t *testing.T) {
	cases := []struct {
		name  string
		head  []string
		want  contractImportCols
		wantE bool
	}{
		{
			name: "template",
			head: []string{"NIP", "Nama", "Tipe Kontrak", "Start Data", "End Date", "Durasi"},
			want: contractImportCols{nip: 0, nama: 1, tipe: 2, start: 3, end: 4},
		},
		{
			name: "daftar kontrak export",
			head: []string{"NIP", "NAMA", "START DATE", "END DATE", "DURASI", "TIPE KONTRAK"},
			want: contractImportCols{nip: 0, nama: 1, tipe: 5, start: 2, end: 3},
		},
		{
			name:  "missing column",
			head:  []string{"NIP", "NAMA", "START DATE", "DURASI"},
			wantE: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, errMsg := contractImportColumns([][]string{tc.head})
			if tc.wantE {
				if errMsg == "" {
					t.Fatalf("expected header error, got columns %+v", got)
				}
				return
			}
			if errMsg != "" {
				t.Fatalf("unexpected header error: %s", errMsg)
			}
			if got != tc.want {
				t.Fatalf("columns = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestContractImportColumnsReadsDatesFromHeaderOrder(t *testing.T) {
	f := excelize.NewFile()
	defer f.Close()
	header := []any{"NIP", "NAMA", "START DATE", "END DATE", "DURASI", "TIPE KONTRAK"}
	if err := f.SetSheetRow("Sheet1", "A1", &header); err != nil {
		t.Fatal(err)
	}
	row := []any{"22", "PUTRI FAHMA RISMAWATI", dateAt(2025, time.October, 23), dateAt(2026, time.June, 7), 227, "harian_lepas"}
	if err := f.SetSheetRow("Sheet1", "A2", &row); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "daftar-kontrak.xlsx")
	if err := f.SaveAs(path); err != nil {
		t.Fatal(err)
	}

	raw, err := readSpreadsheet(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	cols, headerErr := contractImportColumns(raw)
	if headerErr != "" {
		t.Fatalf("header: %s", headerErr)
	}
	data := raw[1]
	if got := normalizeCell(sheetCell(data, cols.nip)); got != "22" {
		t.Fatalf("nip = %q", got)
	}
	start := parseDateValue(sheetCell(data, cols.start))
	end := parseDateValue(sheetCell(data, cols.end))
	if derefDate(start) != "2025-10-23" || derefDate(end) != "2026-06-07" {
		t.Fatalf("dates = %q..%q", derefDate(start), derefDate(end))
	}
	if got := contractTypeCode(sheetCell(data, cols.tipe)); got != "harian_lepas" {
		t.Fatalf("tipe = %q", got)
	}
}
