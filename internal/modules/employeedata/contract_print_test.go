package employeedata

import (
	"bytes"
	"database/sql"
	"strings"
	"testing"
)

func TestContractPrintTemplateUsesCompanyAndBranchData(t *testing.T) {
	view := contractPrintView{
		ContractNumber:    "CTR-202612-ABCD",
		CompanyName:       "PT CONTOH SEJAHTERA",
		CompanyAddress:    []string{"Jl. Contoh No. 1", "Bandung"},
		CompanyPhone:      "(022) 123456",
		LogoURL:           "/storage/logos/logo.jpeg",
		BranchName:        "Majalengka",
		BranchAddress:     []string{"Jl. Cabang No. 2", "Majalengka"},
		BranchAddressText: "Jl. Cabang No. 2, Majalengka",
		PicName:           "SARYI ANI RAHAYU",
		PicPosition:       "Pimpinan Cabang",
		PicTtdURL:         "/storage/ttd/ttd.jpeg",
		EmployeeName:      "AKHMAD HADIAN",
		BirthInfo:         "Garut, 9 Februari 1992",
		Nik:               "3205104902920007",
		EmployeeAddress:   "Jl. Karyawan No. 3",
		BankName:          "BRI",
		Position:          "OPERATOR HANDPRINT",
		StartDate:         "25 Februari 2025",
		EndDate:           "25 Agustus 2025",
		Duration:          "6",
		BasicSalary:       "Rp. 2.940.088,-",
		SignDate:          "25 Februari 2025",
	}

	var buf bytes.Buffer
	if err := contractPrintTemplateUngaran.Execute(&buf, view); err != nil {
		t.Fatalf("render template: %v", err)
	}
	page := buf.String()

	for _, want := range []string{
		"PT CONTOH SEJAHTERA",
		"/storage/logos/logo.jpeg",
		"/storage/ttd/ttd.jpeg",
		"SARYI ANI RAHAYU",
		"Pimpinan Cabang",
		"AKHMAD HADIAN",
		"OPERATOR HANDPRINT",
		"Ditandatangani di Majalengka",
		"Rp. 2.940.088,-",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("rendered page is missing %q", want)
		}
	}
	if strings.Contains(page, "[Jl. Cabang") {
		t.Error("branch address rendered as a Go slice instead of plain text")
	}
}

func TestPrintPlaceName(t *testing.T) {
	cases := map[string]string{
		"MAJALENGKA":      "Majalengka",
		"MAJALENGKA KOTA": "Majalengka Kota",
		"Majalengka":      "Majalengka",
		"":                "",
	}
	for in, want := range cases {
		if got := printPlaceName(in); got != want {
			t.Errorf("printPlaceName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestMonthsBetween(t *testing.T) {
	cases := []struct {
		start, end string
		want       int
	}{
		{"2026-11-19", "2027-05-19", 6},
		{"2026-11-19", "2027-05-18", 5},
		{"2026-11-19", "2026-11-19", 0},
		{"2026-11-19", "2026-10-19", 0},
		{"", "2026-10-19", 0},
	}
	for _, c := range cases {
		if got := monthsBetween(c.start, c.end); got != c.want {
			t.Errorf("monthsBetween(%q, %q) = %d, want %d", c.start, c.end, got, c.want)
		}
	}
}

func TestIndoDate(t *testing.T) {
	if got := indoDate("2026-11-19"); got != "19 November 2026" {
		t.Errorf("indoDate = %q, want %q", got, "19 November 2026")
	}
	if got := indoDate(""); got != "" {
		t.Errorf("indoDate(empty) = %q, want empty", got)
	}
}

func TestIndoDateShort(t *testing.T) {
	if got := indoDateShort("2026-12-05"); got != "5-Dec-26" {
		t.Errorf("indoDateShort = %q, want %q", got, "5-Dec-26")
	}
	if got := indoDateShort(""); got != "" {
		t.Errorf("indoDateShort(empty) = %q, want empty", got)
	}
}

func TestFormatDecimalMoney(t *testing.T) {
	cases := map[float64]string{
		2595368:   "2.595.368,00",
		2595368.5: "2.595.368,50",
		1500:      "1.500,00",
		0:         "0,00",
	}
	for in, want := range cases {
		if got := formatDecimalMoney(in); got != want {
			t.Errorf("formatDecimalMoney(%v) = %q, want %q", in, got, want)
		}
	}
}

// Setiap template harus bisa dirender dengan view yang sama — dua dokumen
// digabung dalam satu pekerjaan cetak, jadi keduanya wajib mandiri.
func TestContractPrintTemplatesRender(t *testing.T) {
	view := contractPrintView{
		ContractNumber:     "1202 / JK / KSM / XII / 2026",
		CompanyName:        "PT CONTOH SEJAHTERA",
		CompanyAddress:     []string{"Jl. Contoh No. 1"},
		CompanyPhone:       "(022) 123456",
		LogoURL:            "/storage/logos/logo.jpeg",
		BranchName:         "Majalengka",
		BranchAddress:      []string{"Jl. Cabang No. 2"},
		BranchAddressText:  "Jl. Cabang No. 2",
		PicName:            "Saryi Ani Rahayu",
		PicPosition:        "Factory Manager",
		PicTtdURL:          "/storage/ttd/ttd.jpeg",
		EmployeeName:       "IAN SEPTIAN",
		BirthInfo:          "MAJALENGKA, 21 September 2006",
		Nik:                "3210192109060001",
		EmployeeAddress:    "Blok Depok RT 002 RW 006",
		BankName:           "UOB Bank",
		Position:           "OPERATOR AUTOPRINT",
		StartDate:          "5 Desember 2026",
		StartDateShort:     "5-Dec-26",
		EndDate:            "5 Februari 2027",
		Duration:           "2",
		BasicSalary:        "Rp. 2.595.368,-",
		BasicSalaryDecimal: "Rp 2.595.368,00",
		SignDate:           "5 Desember 2026",
	}

	if len(contractPrintTemplates) < 2 {
		t.Fatalf("template catalog has %d entries, want at least 2", len(contractPrintTemplates))
	}

	for _, tpl := range contractPrintTemplates {
		var buf bytes.Buffer
		if err := tpl.Doc.Execute(&buf, view); err != nil {
			t.Fatalf("render %s: %v", tpl.Key, err)
		}
		for _, want := range []string{"PERJANJIAN KERJA", "PT CONTOH SEJAHTERA", "IAN SEPTIAN"} {
			if !strings.Contains(buf.String(), want) {
				t.Errorf("%s is missing %q", tpl.Key, want)
			}
		}
	}
}

func TestContractPrintSelectedTemplates(t *testing.T) {
	keys := func(list []contractPrintTemplate) []string {
		out := make([]string, 0, len(list))
		for _, tpl := range list {
			out = append(out, tpl.Key)
		}
		return out
	}

	cases := []struct {
		name     string
		settings map[string]any
		want     string
	}{
		{"nothing saved", map[string]any{}, "ungaran"},
		{"explicit ungaran", map[string]any{"print_templates": []any{"ungaran"}}, "ungaran"},
		{"explicit majalengka", map[string]any{"print_templates": []any{"majalengka"}}, "majalengka"},
		{"both kept in catalog order", map[string]any{"print_templates": []any{"majalengka", "ungaran"}}, "ungaran,majalengka"},
		{"unknown key falls back", map[string]any{"print_templates": []any{"bandung"}}, "ungaran"},
		{"unchecked falls back", map[string]any{"print_templates": []any{}}, "ungaran"},
		{"typed strings", map[string]any{"print_templates": []string{"majalengka"}}, "majalengka"},
	}
	for _, c := range cases {
		if got := strings.Join(keys(contractPrintSelectedTemplates(c.settings)), ","); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestPrintLines(t *testing.T) {
	got := printLines(sql.NullString{Valid: true, String: "Jl. Satu\nJl. Dua\r\n\r\n"})
	want := []string{"Jl. Satu", "Jl. Dua"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("printLines = %v, want %v", got, want)
	}
}
