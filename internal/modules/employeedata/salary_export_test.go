package employeedata

import (
	"testing"

	"github.com/xuri/excelize/v2"
)

func TestDetectSalaryHeaderSkipsTitleRow(t *testing.T) {
	raw := [][]string{
		{"Gaji Karyawan"},
		{"NIP", "NAMA", "GAJI POKOK", "TUNJANGAN", "PREMI", "INSENTIF", "TANGGAL EFEKTIF", "END_DATE"},
		{"22", "PUTRI FAHMA RISMAWATI", "2404632", "0", "0", "0", "45925", "46022"},
	}
	row, columns, unknown := detectSalaryHeader(raw)
	if row != 1 {
		t.Fatalf("header row = %d, want 1 (row 2 in Excel)", row)
	}
	if len(unknown) != 0 {
		t.Fatalf("unknown headings = %v, want none", unknown)
	}
	want := map[int]string{
		0: "nip", 1: "name", 2: "gaji_pokok", 3: "tunjangan",
		4: "premi", 5: "insentif", 6: "effective_date", 7: "end_date",
	}
	for idx, target := range want {
		if columns[idx] != target {
			t.Errorf("column %d = %q, want %q", idx, columns[idx], target)
		}
	}
}

func TestDetectSalaryHeaderKeepsLegacyFirstRow(t *testing.T) {
	raw := [][]string{
		{"NIP", "Gaji Pokok", "Tunjangan Skill", "Insentive", "Premi", "Tanggal Efektif", "Tanggal Akhir"},
		{"100", "3000000", "0", "0", "0", "46023", "46387"},
	}
	row, columns, unknown := detectSalaryHeader(raw)
	if row != 0 {
		t.Fatalf("header row = %d, want 0", row)
	}
	if len(unknown) != 0 {
		t.Fatalf("unknown headings = %v, want none", unknown)
	}
	if columns[0] != "nip" || columns[6] != "end_date" {
		t.Fatalf("columns = %v", columns)
	}
}

func TestSalaryTemplateExcelSerialDates(t *testing.T) {
	cases := map[string]string{
		"45925": "2025-09-25",
		"46023": "2026-01-01",
		"46387": "2026-12-31",
	}
	for raw, want := range cases {
		got := parseDateValue(raw)
		if got == nil || *got != want {
			t.Errorf("parseDateValue(%q) = %v, want %s", raw, got, want)
		}
	}
}

func TestSalaryExportWorkbookMatchesTemplateLayout(t *testing.T) {
	rows := []salaryExportRow{
		{RecordID: 3, EmployeeID: 2, Nip: "100", Name: "BUDI", GajiPokok: 3000000,
			Tunjangan: 500000, Premi: 200000, Insentif: 100000,
			EffectiveDate: "2026-01-01", EndDate: "2026-12-31"},
		{RecordID: 1, EmployeeID: 1, Nip: "22", Name: "PUTRI", GajiPokok: 2404632,
			EffectiveDate: "2025-09-25", EndDate: "2025-12-31"},
		{RecordID: 2, EmployeeID: 1, Nip: "22", Name: "PUTRI", GajiPokok: 2595368,
			EffectiveDate: "2026-01-01", EndDate: "2026-12-31"},
		{RecordID: 4, EmployeeID: 3, Nip: "A-01", Name: "SITI", GajiPokok: 2000000,
			EffectiveDate: "2026-02-25", EndDate: "2026-12-31"},
	}
	sortSalaryExportRows(rows)
	gotOrder := []string{"22/2025-09-25", "22/2026-01-01", "100/2026-01-01", "A-01/2026-02-25"}
	for i, want := range gotOrder {
		got := rows[i].Nip + "/" + rows[i].EffectiveDate
		if got != want {
			t.Errorf("row %d = %s, want %s", i, got, want)
		}
	}

	f, err := buildSalaryWorkbook(rows)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	defer f.Close()

	const sheet = "Gaji Karyawan"
	if got := f.GetSheetName(0); got != sheet {
		t.Fatalf("sheet = %q, want %q", got, sheet)
	}
	if got, _ := f.GetCellValue(sheet, "A1"); got != "Gaji Karyawan" {
		t.Errorf("A1 = %q", got)
	}
	if got, _ := f.GetCellValue(sheet, "A2"); got != "NIP" {
		t.Errorf("A2 = %q, want NIP", got)
	}
	if got, _ := f.GetCellValue(sheet, "H2"); got != "END_DATE" {
		t.Errorf("H2 = %q, want END_DATE", got)
	}
	if got, _ := f.GetCellValue(sheet, "A3"); got != "22" {
		t.Errorf("A3 = %q, want 22", got)
	}
	if got, _ := f.GetCellValue(sheet, "G3", excelize.Options{RawCellValue: true}); got != "45925" {
		t.Errorf("G3 raw = %q, want date serial 45925", got)
	}
	if got, _ := f.GetCellValue(sheet, "H3", excelize.Options{RawCellValue: true}); got != "46022" {
		t.Errorf("H3 raw = %q, want date serial 46022", got)
	}
	if got, _ := f.GetCellValue(sheet, "C3", excelize.Options{RawCellValue: true}); got != "2404632" {
		t.Errorf("C3 raw = %q, want 2404632", got)
	}

	merges, _ := f.GetMergeCells(sheet)
	if len(merges) != 1 || merges[0].GetStartAxis() != "A1" || merges[0].GetEndAxis() != "H1" {
		t.Errorf("merges = %+v, want A1:H1", merges)
	}
	panes, _ := f.GetPanes(sheet)
	if !panes.Freeze || panes.YSplit != 2 || panes.TopLeftCell != "A3" {
		t.Errorf("panes = %+v, want freeze at row 2 / A3", panes)
	}

	headerStyleID, _ := f.GetCellStyle(sheet, "A2")
	headerStyle, _ := f.GetStyle(headerStyleID)
	if headerStyle.Font == nil || !headerStyle.Font.Bold {
		t.Errorf("header font = %+v, want bold", headerStyle.Font)
	}
	if len(headerStyle.Fill.Color) == 0 || headerStyle.Fill.Color[0] != "D9E1F2" {
		t.Errorf("header fill = %+v, want D9E1F2", headerStyle.Fill)
	}

	dateStyleID, _ := f.GetCellStyle(sheet, "G3")
	dateStyle, _ := f.GetStyle(dateStyleID)
	if dateStyle.CustomNumFmt == nil || *dateStyle.CustomNumFmt != salaryExportDateFmt {
		t.Errorf("date numFmt = %v, want %s", dateStyle.CustomNumFmt, salaryExportDateFmt)
	}
	moneyStyleID, _ := f.GetCellStyle(sheet, "C3")
	moneyStyle, _ := f.GetStyle(moneyStyleID)
	if moneyStyle.NumFmt != 3 {
		t.Errorf("money numFmt = %d, want 3 (#,##0)", moneyStyle.NumFmt)
	}
	nipStyleID, _ := f.GetCellStyle(sheet, "A3")
	nipStyle, _ := f.GetStyle(nipStyleID)
	if nipStyle.NumFmt != 49 {
		t.Errorf("NIP numFmt = %d, want 49 (@)", nipStyle.NumFmt)
	}

	defined := map[string]string{}
	for _, dn := range f.GetDefinedName() {
		defined[dn.Name] = dn.RefersTo
	}
	if got := defined["_xlnm.Print_Titles"]; got != "'Gaji Karyawan'!$1:$2" {
		t.Errorf("Print_Titles = %q", got)
	}
	if got := defined["_xlnm._FilterDatabase"]; got != "'Gaji Karyawan'!$A$2:$H$6" {
		t.Errorf("_FilterDatabase = %q", got)
	}
	if h, _ := f.GetRowHeight(sheet, 1); h != 24 {
		t.Errorf("row 1 height = %v, want 24", h)
	}
}
