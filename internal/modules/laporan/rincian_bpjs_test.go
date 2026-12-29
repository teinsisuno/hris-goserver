package laporan

import (
	"math"
	"net/http/httptest"
	"strings"
	"testing"

	bpjsmodule "hris/internal/modules/bpjs"
)

func TestBuildRincianBpjsRowMatchesTemplate(t *testing.T) {
	emp := employeeInfo{
		ID: 1, EmployeeCode: "3014", Name: "DENI SUHENDI", Gender: "L",
		TenureStart: "2022-10-04", NIK: "3203120505830009",
		KPJtk: "23030656419", KPJks: "0001603285042",
	}
	bp := bpjsmodule.Contribution{
		Found: true, BaseSalary: 3913678, TJMasaKerja: 4000, Tunjangan: 1314310,
		EmployerJHT: 144806.086, EmployerJKK: 9392.8272, EmployerJKM: 11741.034,
		EmployerJP: 78273.56, EmployerKesehatan: 156547.12,
		EmployeeJHT: 78273.56, EmployeeJP: 39136.78, EmployeeKesehatan: 39136.78,
	}

	row := buildRincianBpjsRow(&emp, bp, "2026-12-31")

	if row.JoinDate != "2022-10-04" {
		t.Errorf("join_date = %q", row.JoinDate)
	}
	if row.MasaKerja != 50 {
		t.Errorf("masa_kerja = %d, want 50", row.MasaKerja)
	}
	if row.GajiPokok != 2595368 {
		t.Errorf("gaji_pokok = %v, want 2595368", row.GajiPokok)
	}
	if row.TJMasaKerja != 4000 || row.Tunjangan != 1314310 {
		t.Errorf("tj/tunjangan = %v/%v", row.TJMasaKerja, row.Tunjangan)
	}
	if row.TotalGaji != 3913678 {
		t.Errorf("total_gaji = %v, want 3913678", row.TotalGaji)
	}
	assertFloat(t, "employer_jkk_jkm", row.EmployerJKKJKM, 21133.86)
	assertFloat(t, "total_bpjs_tk_employer", row.TotalBPJSTKEmployer, 244213.51)
	assertFloat(t, "total_bpjs_tk_employee", row.TotalBPJSTKEmployee, 117410.34)
	assertFloat(t, "total_bpjs_tk", row.TotalBPJSTK, 361623.85)
	assertFloat(t, "total_bpjs_kesehatan", row.TotalBPJSKesehatan, 195683.9)
	if !row.Computed {
		t.Error("baris seharusnya computed")
	}
}

func TestBuildRincianBpjsRowFallsBackToWHStart(t *testing.T) {
	emp := employeeInfo{ID: 2, Name: "X", WHStart: "2024-05-13"}
	row := buildRincianBpjsRow(&emp, bpjsmodule.Contribution{}, "2026-12-31")
	if row.JoinDate != "2024-05-13" {
		t.Errorf("join_date = %q, want WHStart", row.JoinDate)
	}
	if row.MasaKerja != 31 {
		t.Errorf("masa_kerja = %d, want 31", row.MasaKerja)
	}
	if row.Computed {
		t.Error("tanpa iuran seharusnya belum computed")
	}
	if row.Gender != "-" {
		t.Errorf("gender fallback = %q, want -", row.Gender)
	}
}

func TestRincianBpjsTotalsAndPlan(t *testing.T) {
	rows := []rincianBpjsRow{
		{GajiPokok: 100, TotalGaji: 200, EmployerJHT: 10, EmployerJKKJKM: 5, TotalBPJSTK: 30, TotalBPJSKesehatan: 20},
		{GajiPokok: 50, TotalGaji: 100, EmployerJHT: 4, TotalBPJSTK: 8, TotalBPJSKesehatan: 7},
	}
	totals := rincianBpjsTotalsOf(rows)
	if totals.Count != 2 || totals.GajiPokok != 150 || totals.TotalGaji != 300 {
		t.Errorf("totals = %+v", totals)
	}
	if totals.EmployerJHT != 14 || totals.TotalBPJSTK != 38 || totals.TotalBPJSKesehatan != 27 || totals.GrandTotal != 65 {
		t.Errorf("totals uang = %+v", totals)
	}

	sections := []section{
		{Key: "A", Label: "A. KARYAWAN TETAP", Groups: []string{"ALL IN"}},
		{Key: "B", Label: "B. KARYAWAN BULANAN", Groups: []string{"JAKARTA"}},
	}
	buckets := []rincianBpjsGroup{
		{Code: "ALL IN", Label: "ALL IN"},
		{Code: "JAKARTA", Label: "JAKARTA"},
		{Code: "LAIN", Label: "LAIN"},
	}
	plans := planRincianBpjsSections(sections, buckets)
	if len(plans) != 3 {
		t.Fatalf("plans = %d, want 3", len(plans))
	}
	if plans[0].Key != "A" || len(plans[0].Groups) != 1 || plans[0].Groups[0].Code != "ALL IN" {
		t.Errorf("plan A = %+v", plans[0])
	}
	if plans[1].Key != "B" || plans[1].Groups[0].Code != "JAKARTA" {
		t.Errorf("plan B = %+v", plans[1])
	}
	if plans[2].Key != "__unplaced" || plans[2].Label != "BELUM DITEMPATKAN" || plans[2].Groups[0].Code != "LAIN" {
		t.Errorf("plan unplaced = %+v", plans[2])
	}
}

func TestRincianBpjsGroupCodesQuery(t *testing.T) {
	r := httptest.NewRequest("GET", "/api/v1/laporan/rincian-bpjs?group_codes[]=A&group_codes[]=B&group_codes=A&group_codes=C", nil)
	got := rincianBpjsGroupCodes(r)
	if len(got) != 3 || got[0] != "A" || got[1] != "B" || got[2] != "C" {
		t.Errorf("group codes = %v, want [A B C]", got)
	}
}

func TestParseLegacyReportSections(t *testing.T) {
	raw := `{"sections":[{"key":"A","label":"A. KARYAWAN TETAP","groups":["ALL IN"]}],"section_labels":{"B":"B. KARYAWAN BULANAN"}}`
	got := parseLegacyReportSections(raw)
	if len(got) != 1 || got[0].Key != "A" || got[0].Label != "A. KARYAWAN TETAP" || len(got[0].Groups) != 1 {
		t.Fatalf("array config = %+v", got)
	}

	mapRaw := `{"sections":{"A":["ALL IN"],"B":["JAKARTA"]},"section_labels":{"A":"A. TETAP","B":"B. BULANAN"}}`
	got = parseLegacyReportSections(mapRaw)
	if len(got) != 2 || got[0].Label != "A. TETAP" || got[1].Groups[0] != "JAKARTA" {
		t.Fatalf("map config = %+v", got)
	}
	if parseLegacyReportSections("") != nil || parseLegacyReportSections("bukan json") != nil {
		t.Error("config kosong/invalid seharusnya nil")
	}
}

func TestWriteRincianBpjsWorkbook(t *testing.T) {
	h := &handler{}
	f := &filters{Period: &period{Name: "Januari 2027", EndDate: "2027-01-31"}}
	row := buildRincianBpjsRow(&employeeInfo{
		ID: 1, EmployeeCode: "3014", Name: "DENI SUHENDI", Gender: "L",
		TenureStart: "2022-10-04", NIK: "3203120505830009",
		KPJtk: "23030656419", KPJks: "0001603285042",
	}, bpjsmodule.Contribution{
		Found: true, BaseSalary: 3913678, TJMasaKerja: 4000, Tunjangan: 1314310,
		EmployerJHT: 144806.086, EmployerJKK: 9392.8272, EmployerJKM: 11741.034,
		EmployerJP: 78273.56, EmployerKesehatan: 156547.12,
		EmployeeJHT: 78273.56, EmployeeJP: 39136.78, EmployeeKesehatan: 39136.78,
	}, f.Period.EndDate)
	res := rincianBpjsResult{
		Sections: []rincianBpjsSection{{
			Key: "A", Label: "A. KARYAWAN TETAP",
			Data:   []rincianBpjsRow{row},
			Totals: rincianBpjsTotalsOf([]rincianBpjsRow{row}),
		}},
	}

	rec := httptest.NewRecorder()
	h.writeRincianBpjsWorkbook(rec, f, res, "Rincian_BPJS.xlsx")
	if rec.Code != 200 {
		t.Fatalf("status = %d", rec.Code)
	}
	if got := rec.Header().Get("Content-Disposition"); !strings.Contains(got, "Rincian_BPJS.xlsx") {
		t.Errorf("Content-Disposition = %q", got)
	}
	if rec.Body.Len() == 0 {
		t.Fatal("body workbook kosong")
	}
}

func assertFloat(t *testing.T, name string, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 0.011 {
		t.Errorf("%s = %v, want %v", name, got, want)
	}
}
