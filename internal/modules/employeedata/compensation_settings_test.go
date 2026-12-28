package employeedata

import "testing"

func TestValidateCompSalarySettings(t *testing.T) {
	got, msg := validateCompSalarySettings([]compSalaryByYear{
		{Year: 2030, Nominal: 5000000},
		{Year: 2027, Nominal: 3000000},
	})
	if msg != "" {
		t.Fatalf("msg = %q, want empty", msg)
	}
	if len(got) != 2 || got[0].Year != 2027 || got[1].Year != 2030 {
		t.Fatalf("sorted entries = %+v, want 2027 then 2030", got)
	}

	if _, msg := validateCompSalarySettings([]compSalaryByYear{{Year: 2027, Nominal: 1}, {Year: 2027, Nominal: 2}}); msg == "" {
		t.Fatal("duplicate year must be rejected")
	}
	if _, msg := validateCompSalarySettings([]compSalaryByYear{{Year: 1999, Nominal: 1}}); msg == "" {
		t.Fatal("year < 2000 must be rejected")
	}
	if _, msg := validateCompSalarySettings([]compSalaryByYear{{Year: 2101, Nominal: 1}}); msg == "" {
		t.Fatal("year > 2100 must be rejected")
	}
	if _, msg := validateCompSalarySettings([]compSalaryByYear{{Year: 2027, Nominal: -1}}); msg == "" {
		t.Fatal("negative nominal must be rejected")
	}
	if got, msg := validateCompSalarySettings(nil); msg != "" || len(got) != 0 {
		t.Fatalf("empty entries = (%+v, %q), want empty and no error", got, msg)
	}
}

func TestCompSalarySettingsNominalFor(t *testing.T) {
	s := compSalarySettings{SalaryByYear: []compSalaryByYear{{Year: 2027, Nominal: 3500000}}}
	if v, ok := s.nominalFor(2027); !ok || v != 3500000 {
		t.Fatalf("nominalFor(2027) = (%v, %v), want (3500000, true)", v, ok)
	}
	if _, ok := s.nominalFor(2028); ok {
		t.Fatal("nominalFor(2028) must be absent")
	}
}
