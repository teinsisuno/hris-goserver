package laporan

import (
	"testing"

	"github.com/xuri/excelize/v2"

	"hris/internal/httpx"
)

func TestPayrollExportHKZeroMatchesUI(t *testing.T) {
	rows := []httpx.H{
		{
			"id": 1, "employee_code": "001", "name": "KARYAWAN A", "gender": "L",
			"join_year": "01-Jan-2020", "masa_kerja": 12, "department": "D",
			"position": "P", "status_ptkp": "TK0", "hari_kerja": 25,
			"groups": []string{"ALL IN"},
		},
		{
			"id": 2, "employee_code": "002", "name": "KARYAWAN EXTRA", "gender": "L",
			"join_year": "-", "masa_kerja": 0, "department": "-",
			"position": "-", "status_ptkp": "TK0", "hari_kerja": 0,
			"is_extra": true, "section_key": "A",
		},
	}
	sections := []section{{Key: "A", Label: "A. ALL IN", Groups: []string{"ALL IN"}}}
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()
	(&handler{}).buildPayrollDetailSheet(f, "Gaji Karyawan", rows, sections)

	cases := []struct {
		cell string
		want string
	}{
		{"M4", "25"},
		{"M5", "0"},
	}
	for _, tc := range cases {
		got, err := f.GetCellValue("Gaji Karyawan", tc.cell)
		if err != nil {
			t.Fatalf("baca %s: %v", tc.cell, err)
		}
		if got != tc.want {
			t.Errorf("HK %s = %q, want %q", tc.cell, got, tc.want)
		}
	}
}
