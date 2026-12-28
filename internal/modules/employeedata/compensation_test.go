package employeedata

import "testing"

func TestCompContractEndRangeExpandsSevenDays(t *testing.T) {
	p := &payPeriod{StartDate: "2026-12-01", EndDate: "2026-12-31"}
	from, to := compContractEndRange(p)
	if from != "2026-11-24" || to != "2027-01-07" {
		t.Fatalf("compContractEndRange = (%s, %s), want (2026-11-24, 2027-01-07)", from, to)
	}

	p = &payPeriod{StartDate: "2026-03-01", EndDate: "2026-03-31"}
	from, to = compContractEndRange(p)
	if from != "2026-02-22" || to != "2026-04-07" {
		t.Fatalf("compContractEndRange = (%s, %s), want (2026-02-22, 2026-04-07)", from, to)
	}
}

func TestCompScopeWhereUsesExpandedEndRange(t *testing.T) {
	h := &handler{}
	p := &payPeriod{StartDate: "2026-12-01", EndDate: "2026-12-31"}
	_, args := h.compScopeWhere(42, p)
	if len(args) != 6 {
		t.Fatalf("args len = %d, want 6", len(args))
	}
	if args[0] != "2026-11-24" || args[1] != "2027-01-07" {
		t.Fatalf("end_date bounds = (%v, %v), want (2026-11-24, 2027-01-07)", args[0], args[1])
	}
	if args[2] != int64(42) || args[3] != "2026-12-01" {
		t.Fatalf("placement args = %v, want work_base 42 and start 2026-12-01", args[2:])
	}
}

func TestCompPeriodForEnd(t *testing.T) {
	nov := payPeriod{Name: "Nov 2026", StartDate: "2026-11-01", EndDate: "2026-11-30"}
	dec := payPeriod{Name: "Des 2026", StartDate: "2026-12-01", EndDate: "2026-12-31"}
	jan := payPeriod{Name: "Jan 2027", StartDate: "2027-01-01", EndDate: "2027-01-31"}

	if got := compPeriodForEnd([]payPeriod{nov, dec}, "2026-12-10"); got == nil || got.Name != "Des 2026" {
		t.Fatalf("strict containment = %+v, want Des 2026", got)
	}
	if got := compPeriodForEnd([]payPeriod{nov, dec}, "2026-11-25"); got == nil || got.Name != "Nov 2026" {
		t.Fatalf("Nov contract with Nov period = %+v, want Nov 2026", got)
	}
	if got := compPeriodForEnd([]payPeriod{nov, dec}, "2027-01-03"); got == nil || got.Name != "Des 2026" {
		t.Fatalf("Jan end without Jan period = %+v, want Des 2026 via expanded window", got)
	}
	if got := compPeriodForEnd([]payPeriod{nov, dec, jan}, "2027-01-03"); got == nil || got.Name != "Jan 2027" {
		t.Fatalf("Jan end with Jan period = %+v, want strict Jan 2027", got)
	}
	if got := compPeriodForEnd([]payPeriod{nov, dec}, "2027-01-09"); got != nil {
		t.Fatalf("outside expanded window = %+v, want nil", got)
	}
	if got := compPeriodForEnd([]payPeriod{nov, dec}, ""); got != nil {
		t.Fatalf("empty end = %+v, want nil", got)
	}
}

func TestSalarySnapshotComponentValue(t *testing.T) {
	snap := salarySnapshot{Components: []salarySnapshotComponent{
		{Code: "TUNJANGAN_MASA_KERJA", Nominal: 100},
		{Code: "GAJI_POKOK", Nominal: 3000000},
	}}
	if v, ok := snap.componentValue("GAJI_POKOK"); !ok || v != 3000000 {
		t.Fatalf("componentValue = (%v, %v), want (3000000, true)", v, ok)
	}
	if v, ok := snap.componentValue("gaji_pokok"); !ok || v != 3000000 {
		t.Fatalf("lowercase lookup = (%v, %v), want (3000000, true)", v, ok)
	}
	if _, ok := snap.componentValue("INSENTIF"); ok {
		t.Fatal("missing component must report absent")
	}
}

func TestResolveCompGajiPokok(t *testing.T) {
	settings := compSalarySettings{SalaryByYear: []compSalaryByYear{{Year: 2027, Nominal: 4000000}}}
	snap := &salarySnapshot{Components: []salarySnapshotComponent{{Code: "GAJI_POKOK", Nominal: 3000000}}}
	empty := compSalarySettings{}

	if got := resolveCompGajiPokok("2027-01-01", settings, snap, 2000000); got != 4000000 {
		t.Fatalf("end_date 1 Jan 2027 with 2027 setting = %v, want 4000000", got)
	}
	if got := resolveCompGajiPokok("2027-01-05", settings, nil, 2000000); got != 4000000 {
		t.Fatalf("end_date in 2027 with 2027 setting = %v, want 4000000", got)
	}
	if got := resolveCompGajiPokok("2026-12-31", settings, snap, 2000000); got != 3000000 {
		t.Fatalf("end_date before 2027 ignores 2027 setting, snapshot fallback = %v, want 3000000", got)
	}
	if got := resolveCompGajiPokok("2026-12-31", settings, nil, 2000000); got != 2000000 {
		t.Fatalf("end_date before 2027 without snapshot = %v, want live 2000000", got)
	}
	if got := resolveCompGajiPokok("2027-02-01", empty, snap, 2000000); got != 3000000 {
		t.Fatalf("2027 without setting snapshot fallback = %v, want 3000000", got)
	}
	if got := resolveCompGajiPokok("2027-02-01", empty, nil, 2000000); got != 2000000 {
		t.Fatalf("2027 without setting/snapshot live fallback = %v, want 2000000", got)
	}
	noGaji := &salarySnapshot{Components: []salarySnapshotComponent{{Code: "INSENTIF", Nominal: 50}}}
	if got := resolveCompGajiPokok("2027-02-01", empty, noGaji, 2000000); got != 2000000 {
		t.Fatalf("snapshot without GAJI_POKOK = %v, want live 2000000", got)
	}
	if got := resolveCompGajiPokok("", settings, snap, 2000000); got != 3000000 {
		t.Fatalf("empty end_date ignores setting, snapshot fallback = %v, want 3000000", got)
	}
	if got := resolveCompGajiPokok("2027-01-01", compSalarySettings{SalaryByYear: []compSalaryByYear{{Year: 2027, Nominal: 0}}}, snap, 2000000); got != 0 {
		t.Fatalf("configured zero nominal = %v, want 0", got)
	}
}
