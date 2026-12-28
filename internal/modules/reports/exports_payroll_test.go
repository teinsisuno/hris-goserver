package reports

import (
	"bytes"
	"net/http/httptest"
	"testing"

	"github.com/xuri/excelize/v2"

	"hris/internal/httpx"
)

func TestWritePayrollDetailWorkbookReferenceLayout(t *testing.T) {
	rows := []httpx.H{
		{
			"employee_code": "50795", "name": "MOHAMMAD NUR", "gender": "L",
			"masa_kerja": 26, "join_year": "21-Oct-2024", "status_ptkp": "K/2",
			"department": "Production", "position": "MANDOR SHIFT",
			"groups": []string{"ALL IN"}, "is_extra": false,
			"premi": 100.0, "gaji_pokok": 200.0, "tj_masa_kerja": 5.0,
			"hari_kerja": 25, "lm": 480, "lembur_count": 120,
			"gaji": 200.0, "upah_lembur": 10.0, "tunjangan": 50.0,
			"premi_hadir": 100.0, "pblt": 3.5, "total": 365.0,
			"bpjs_tk": 1.0, "bpjs_ks": 2.0, "bpjs_pen": 3.0,
			"gaji_bersih": 359.0,
		},
		{
			"employee_code": "-", "name": "BUDI", "gender": "L",
			"masa_kerja": 0, "join_year": "-", "status_ptkp": "K/1",
			"department": "-", "position": "-",
			"groups": []string{"ALL IN"}, "is_extra": true,
			"gaji_pokok": 500.0, "total": 500.0, "cashbon": 2.0, "gaji_bersih": 498.0,
		},
		{
			"employee_code": "50598", "name": "BAEDOWI", "gender": "L",
			"masa_kerja": 36, "join_year": "01-Dec-2023", "status_ptkp": "K/1",
			"department": "Production", "position": "OPERATOR CETAK",
			"groups": []string{"JAKARTA"}, "is_extra": false,
			"gaji_pokok": 700.0, "total": 700.0, "gaji_bersih": 700.0,
		},
	}
	sections := []payrollSection{
		{Key: "A", Label: "A. KARYAWAN ALL IN", Codes: []string{"ALL IN"}},
		{Key: "B", Label: "B. KARYAWAN BULANAN PRINT", Codes: []string{"JAKARTA"}},
	}

	h := &handler{}
	rec := httptest.NewRecorder()
	h.writePayrollDetailWorkbook(rec, rows, sections, "Laporan_Gaji_Karyawan.xlsx")
	if rec.Code != 200 {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}

	f, err := excelize.OpenReader(bytes.NewReader(rec.Body.Bytes()))
	if err != nil {
		t.Fatalf("open workbook: %v", err)
	}
	defer f.Close()

	if sheets := f.GetSheetList(); len(sheets) != 1 || sheets[0] != "Gaji Karyawan" {
		t.Fatalf("sheets = %v, want [Gaji Karyawan]", sheets)
	}
	const sheet = "Gaji Karyawan"
	raw := func(cell string) string {
		v, _ := f.GetCellValue(sheet, cell, excelize.Options{RawCellValue: true})
		return v
	}
	checks := map[string]string{
		"A1":  "LAPORAN GAJI KARYAWAN",
		"A2":  "No",
		"AB2": "TRIMA",
		"E2":  "MASA KERJA",
		"A3":  "A. KARYAWAN ALL IN (2 Karyawan)",
		"A4":  "1",
		"B4":  "50795",
		"C4":  "MOHAMMAD NUR",
		"E4":  "26 bln",
		"I4":  "K/2",
		"N4":  "1",
		"O4":  "2",
		"K4":  "200",
		"A5":  "2",
		"B5":  "-",
		"C5":  "BUDI",
		"E5":  "0",
		"I5":  "K/1",
		"K5":  "500",
		"V5":  "500",
		"Z5":  "2",
		"AB5": "498",
		"G6":  "TOTAL A. KARYAWAN ALL IN",
		"K6":  "700",
		"V6":  "865",
		"A7":  "B. KARYAWAN BULANAN PRINT (1 Karyawan)",
		"G9":  "TOTAL B. KARYAWAN BULANAN PRINT",
		"G11": "TOTAL KESELURUHAN",
		"K11": "1400",
		"V11": "1565",
	}
	for cell, want := range checks {
		if got := raw(cell); got != want {
			t.Errorf("%s = %q, want %q", cell, got, want)
		}
	}
}
