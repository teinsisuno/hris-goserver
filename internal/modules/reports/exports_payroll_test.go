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
			"premi_hadir": 100.0, "insentif": 40.0, "pblt": 3.5, "total": 365.0,
			"bpjs_tk": 1.0, "bpjs_ks": 2.0, "bpjs_pen": 3.0,
			"pot_bank": 4.0, "gaji_bersih": 355.0,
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
		"U2":  "INSENTIF",
		"AC2": "POT BANK",
		"AD2": "TRIMA",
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
		"U4":  "40",
		"A5":  "2",
		"B5":  "-",
		"C5":  "BUDI",
		"E5":  "0",
		"I5":  "K/1",
		"K5":  "500",
		"W5":  "500",
		"AA5": "2",
		"AC4": "4",
		"AD5": "498",
		"G6":  "TOTAL A. KARYAWAN ALL IN",
		"K6":  "700",
		"U6":  "40",
		"W6":  "865",
		"A7":  "B. KARYAWAN BULANAN PRINT (1 Karyawan)",
		"G9":  "TOTAL B. KARYAWAN BULANAN PRINT",
		"G11": "TOTAL KESELURUHAN",
		"K11": "1400",
		"W11": "1565",
	}
	for cell, want := range checks {
		if got := raw(cell); got != want {
			t.Errorf("%s = %q, want %q", cell, got, want)
		}
	}
}

func TestWritePayrollResumeWorkbook(t *testing.T) {
	sections := []httpx.H{
		{
			"key": "A", "label": "A. KARYAWAN ALL IN (TETAP)",
			"data": []httpx.H{
				{
					"bagian": "OPERATOR", "jml_karyawan_l": 1, "jml_karyawan_p": 1, "jml_karyawan_total": 2,
					"gaji": 200.0, "lembur": 10.0, "revisi": 5.0, "tj_masa_kerja": 20.0,
					"tunjangan": 30.0, "premi_hadir": 40.0, "pblt": 50.0,
					"total": 500.0, "total_plus_lembur": 510.0,
					"bpjs_tk": 1.0, "bpjs_ks": 2.0, "bpjs_pen": 3.0,
					"cashbon": 4.0, "revisi_pph": 6.0, "total_terima": 1000.0,
				},
			},
		},
		{
			"key": "C", "label": "C. KARYAWAN (KONTRAK)",
			"data": []httpx.H{
				{"bagian": "UMUM 2", "jml_karyawan_l": 1, "jml_karyawan_p": 0, "jml_karyawan_total": 1, "total": 500.0, "total_plus_lembur": 500.0, "total_terima": 498.0},
			},
		},
		{"key": "B", "label": "B. KOSONG", "data": []httpx.H{}},
	}

	h := &handler{}
	rec := httptest.NewRecorder()
	h.writePayrollResumeWorkbook(rec, sections, "Desember 2026", "Laporan_Resume.xlsx")
	if rec.Code != 200 {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}

	f, err := excelize.OpenReader(bytes.NewReader(rec.Body.Bytes()))
	if err != nil {
		t.Fatalf("open workbook: %v", err)
	}
	defer f.Close()

	if sheets := f.GetSheetList(); len(sheets) != 2 || sheets[0] != "Resume A" || sheets[1] != "Resume C" {
		t.Fatalf("sheets = %v, want [Resume A Resume C]", sheets)
	}
	const sheet = "Resume A"
	raw := func(cell string) string {
		v, _ := f.GetCellValue(sheet, cell, excelize.Options{RawCellValue: true})
		return v
	}
	checks := map[string]string{
		"A2": "A. KARYAWAN ALL IN (TETAP)",
		"A3": "Desember 2026",
		"A4": "No", "B4": "Bagian", "F4": "Gaji", "M4": "Total",
		"N4": "Lembur", "O4": "Total + Lembur", "U4": "Total Terima",
		"A5": "1", "B5": "OPERATOR", "C5": "1", "D5": "1", "E5": "2",
		"F5": "200", "G5": "10", "M5": "500", "N5": "10", "O5": "510",
		"U5": "1000",
		"A6": "TOTAL",
	}
	for cell, want := range checks {
		if got := raw(cell); got != want {
			t.Errorf("%s = %q, want %q", cell, got, want)
		}
	}
	for cell, want := range map[string]string{"O6": "SUM(O5:O5)", "U6": "SUM(U5:U5)"} {
		if got, _ := f.GetCellFormula(sheet, cell); got != want {
			t.Errorf("%s formula = %q, want %q", cell, got, want)
		}
	}
}
