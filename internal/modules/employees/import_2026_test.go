package employees

import (
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"

	"hris/internal/httpx"
)

func TestParseImportMode(t *testing.T) {
	cases := []struct {
		raw  string
		want importMode
		ok   bool
	}{
		{"", importModeLegacy, true},
		{"legacy", importModeLegacy, true},
		{" karyawan-2026 ", importMode2026, true},
		{"KARYAWAN-2026", importMode2026, true},
		{"2026", "", false},
		{"v2", "", false},
	}
	for _, c := range cases {
		got, ok := parseImportMode(c.raw)
		if ok != c.ok || (ok && got != c.want) {
			t.Errorf("parseImportMode(%q) = (%q,%v), want (%q,%v)", c.raw, got, ok, c.want, c.ok)
		}
	}
}

func TestImportCatalog2026(t *testing.T) {
	cat := importCatalog(importMode2026)
	if cat["mode"] != "karyawan-2026" {
		t.Fatalf("mode = %v", cat["mode"])
	}
	if cat["fixed_mapping"] != true {
		t.Errorf("fixed_mapping = %v", cat["fixed_mapping"])
	}
	cols, _ := cat["template_columns"].([]httpx.H)
	if len(cols) != 31 || cols[0]["letter"] != "A" || cols[30]["letter"] != "AE" {
		t.Errorf("template_columns = %d kolom", len(cols))
	}
	groups, _ := cat["groups"].([]httpx.H)
	var letters []string
	for _, g := range groups {
		fields := g["fields"].([]httpx.H)
		for _, f := range fields {
			letters = append(letters, f["key"].(string)+"="+f["column"].(string))
		}
	}
	want := []string{"department=J", "position=K", "end_date=L", "resign_date=M", "npwp=AA"}
	for _, w := range want {
		found := false
		for _, l := range letters {
			if l == w {
				found = true
			}
		}
		if !found {
			t.Errorf("katalog 2026 tidak memuat %s", w)
		}
	}
}

func statusSets2026() (active, terminal konstantaSet) {
	active = konstantaSet{label: map[string]string{
		"permanent": "Tetap", "contract": "Kontrak",
		"utusan": "Utusan", "magang": "Magang",
	}}
	terminal = konstantaSet{label: map[string]string{
		"resign": "Resign", "fired": "PHK",
		"contract_end": "Habis Kontrak", "retirement": "Pensiun", "death": "Meninggal",
	}}
	return
}

func line2026(values map[string]string) []string {
	cols := defaultColumns2026()
	line := make([]string, 31)
	for field, value := range values {
		line[cols.index(field)] = value
	}
	return line
}

func grid2026(rows ...map[string]string) [][]string {
	header := make([]string, 31)
	for _, field := range importFieldOrder2026 {
		def := importFields2026[field]
		if n, err := excelize.ColumnNameToNumber(def.Column); err == nil {
			header[n-1] = def.Label
		}
	}
	out := [][]string{header}
	for _, row := range rows {
		out = append(out, line2026(row))
	}
	return out
}

func TestRow2026ContractTypeDerivedAndExplicit(t *testing.T) {
	active, terminal := statusSets2026()
	cols := defaultColumns2026()

	derived := analyseImportRow2026(2, line2026(map[string]string{
		"nip": "1002", "name": "SITI", "nik": "3322152304040002", "join_date": "2026-01-05",
		"employment_status": "CONTRACT", "position": "",
	}), cols, map[string]int{}, map[string]int{},
		existingLookup{Nik: map[string]string{}, Nip: map[string]string{}}, active, terminal)
	if derived.Employee2026 == nil || derived.Employee2026.ContractType != "pkwt" {
		t.Fatalf("derived contract type = %+v, want pkwt", derived.Employee2026)
	}

	explicit := analyseImportRow2026(2, line2026(map[string]string{
		"nip": "1003", "name": "ANDI", "nik": "3322152304040003", "join_date": "2026-01-05",
		"employment_status": "CONTRACT", "contract_type": "HARIAN LEPAS", "position": "",
	}), cols, map[string]int{}, map[string]int{},
		existingLookup{Nik: map[string]string{}, Nip: map[string]string{}}, active, terminal)
	if explicit.Employee2026 == nil || explicit.Employee2026.ContractType != "harian_lepas" {
		t.Fatalf("explicit contract type = %+v, want harian_lepas", explicit.Employee2026)
	}
}

func TestRow2026ContractWithResignDateBecomesResign(t *testing.T) {
	active, terminal := statusSets2026()
	cols := defaultColumns2026()
	line := line2026(map[string]string{
		"nip": "1001", "name": "BUDI", "nik": "3322152304040001", "join_date": "2026-01-05",
		"end_date": "2026-06-24", "resign_date": "2026-06-24",
		"employment_status": "CONTRACT", "department": "Production", "position": "AUTOPRINT",
	})
	row := analyseImportRow2026(2, line, cols, map[string]int{}, map[string]int{},
		existingLookup{Nik: map[string]string{}, Nip: map[string]string{}}, active, terminal)
	emp := row.Employee2026
	if emp == nil || emp.EmploymentStatus != "resign" || emp.IsActive {
		t.Fatalf("emp = %+v", emp)
	}
	if emp.EndDate == nil || *emp.EndDate != "2026-06-24" || emp.ActualEnd == nil || *emp.ActualEnd != "2026-06-24" {
		t.Errorf("tanggal akhir = %v / %v", emp.EndDate, emp.ActualEnd)
	}
	if row.Status != "peringatan" {
		t.Errorf("status baris = %s, want peringatan", row.Status)
	}
}

func TestRow2026ResignWithoutDatesStaysInactiveOpen(t *testing.T) {
	active, terminal := statusSets2026()
	cols := defaultColumns2026()
	line := line2026(map[string]string{
		"nip": "1002", "name": "SHERINE", "nik": "3322152304040002", "join_date": "2025-01-05",
		"employment_status": "Resign",
	})
	row := analyseImportRow2026(2, line, cols, map[string]int{}, map[string]int{},
		existingLookup{Nik: map[string]string{}, Nip: map[string]string{}}, active, terminal)
	emp := row.Employee2026
	if emp == nil || emp.EmploymentStatus != "resign" || emp.IsActive {
		t.Fatalf("emp = %+v", emp)
	}
	if emp.EndDate != nil || emp.ActualEnd != nil {
		t.Errorf("riwayat harus terbuka: %v / %v", emp.EndDate, emp.ActualEnd)
	}
	if row.Status != "peringatan" {
		t.Errorf("status baris = %s", row.Status)
	}
}

func TestRow2026RequiresJoinDate(t *testing.T) {
	active, terminal := statusSets2026()
	cols := defaultColumns2026()
	line := line2026(map[string]string{"nip": "1003", "name": "TANPA TANGGAL", "nik": "3322152304040003"})
	row := analyseImportRow2026(2, line, cols, map[string]int{}, map[string]int{},
		existingLookup{Nik: map[string]string{}, Nip: map[string]string{}}, active, terminal)
	if row.Status != "gagal" {
		t.Fatalf("status = %s, want gagal", row.Status)
	}
}

func TestRow2026NormalizesEmptyAndBlood(t *testing.T) {
	if normalizeCell("-") != nil || normalizeCell("  ") != nil {
		t.Error("dash/spasi harus kosong")
	}
	if importBpjsCell("0") != nil {
		t.Error("bpjs 0 harus kosong")
	}
	if got := importBloodType("ab+ "); got == nil || *got != "AB" {
		t.Errorf("blood = %v", got)
	}
}

func TestGrid2026OrgRequirementsAndSkip(t *testing.T) {
	active, terminal := statusSets2026()
	existing := existingLookup{Nik: map[string]string{"3322152304040009": "LAMA"}, Nip: map[string]string{}}
	analysis := analyseImport2026Grid(grid2026(
		map[string]string{"nip": "2001", "name": "A", "nik": "3322152304040001", "gender": "L", "join_date": "2026-01-01", "department": "Production", "position": "AUTOPRINT", "employment_status": "CONTRACT"},
		map[string]string{"nip": "2002", "name": "B", "nik": "3322152304040002", "gender": "P", "join_date": "2026-01-01", "department": "production", "position": "AUTOPRINT", "employment_status": "PERMANENT"},
		map[string]string{"nip": "2003", "name": "C", "nik": "3322152304040009", "gender": "L", "join_date": "2026-01-01", "department": "X", "position": "Y", "employment_status": "CONTRACT"},
	), active, terminal, existing)
	if analysis.Summary["total"] != 3 || analysis.Summary["ok"] != 2 || analysis.Summary["dilewati"] != 1 {
		t.Fatalf("summary = %+v", analysis.Summary)
	}
	req := analysis.Requirements2026
	if len(req.Departments) != 1 || req.Departments[0] != "Production" {
		t.Errorf("departments = %v", req.Departments)
	}
	if len(req.Positions) != 1 || req.Positions[0].Name != "AUTOPRINT" {
		t.Errorf("positions = %v", req.Positions)
	}
}

func TestGrid2026EmptyGenderHeaderStillReadsC(t *testing.T) {
	active, terminal := statusSets2026()
	g := grid2026(map[string]string{
		"nip": "3001", "name": "A", "nik": "3322152304040001", "gender": "P",
		"join_date": "2026-01-01", "employment_status": "CONTRACT",
	})
	g[0][2] = "" // C1 kosong seperti berkas nyata
	analysis := analyseImport2026Grid(g, active, terminal, existingLookup{Nik: map[string]string{}, Nip: map[string]string{}})
	if got := analysis.Rows[0].Employee2026.Profile["gender"]; got != "P" {
		t.Errorf("gender = %v", got)
	}
}

func TestUniqueOrgCodeSuffixOnCollision(t *testing.T) {
	taken := map[string]bool{}
	isTaken := func(s string) bool { return taken[s] }
	if got := uniqueOrgCode("POS-ADM", "ADM#Production", isTaken); got != "POS-ADM" {
		t.Fatalf("got %q", got)
	}
	taken["POS-ADM"] = true
	first := uniqueOrgCode("POS-ADM", "ADM#Production", isTaken)
	second := uniqueOrgCode("POS-ADM", "ADM#Finance", isTaken)
	if !strings.HasPrefix(first, "POS-ADM-") || !strings.HasPrefix(second, "POS-ADM-") {
		t.Errorf("kode bersufiks: %q %q", first, second)
	}
	if first == second {
		t.Error("seed berbeda harus menghasilkan kode berbeda")
	}
	if len(first) > 50 {
		t.Errorf("kode terlalu panjang: %d", len(first))
	}
}

func TestImportDepartmentCode(t *testing.T) {
	if got := importDepartmentCode("Finance & Accounting"); got != "FINANCE-ACCOUNTING" {
		t.Errorf("got %q", got)
	}
	if got := importDepartmentCode("  "); got != "DEPT" {
		t.Errorf("kosong = %q", got)
	}
	long := strings.Repeat("A", 80)
	if got := importDepartmentCode(long); len(got) > 50 {
		t.Errorf("panjang %d", len(got))
	}
}

func TestDefaultColumns2026(t *testing.T) {
	cols := defaultColumns2026()
	if cols.HeaderRow != 1 {
		t.Errorf("HeaderRow = %d", cols.HeaderRow)
	}
	for field, want := range map[string]int{
		"gender": 2, "department": 9, "position": 10, "end_date": 11,
		"resign_date": 12, "join_date": 13, "npwp": 26,
	} {
		if got := cols.index(field); got != want {
			t.Errorf("index(%s) = %d, want %d", field, got, want)
		}
	}
}
