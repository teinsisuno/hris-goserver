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
	if err := contractPrintTemplate.Execute(&buf, view); err != nil {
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

func TestPrintLines(t *testing.T) {
	got := printLines(sql.NullString{Valid: true, String: "Jl. Satu\nJl. Dua\r\n\r\n"})
	want := []string{"Jl. Satu", "Jl. Dua"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("printLines = %v, want %v", got, want)
	}
}
