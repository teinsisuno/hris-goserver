package employeedata

import "testing"

func TestSnapshotNominalInsentif(t *testing.T) {
	insentif := componentDef{Code: "INSENTIF", Template: "konektor", Konfigurasi: []byte(`{"kolom":"insentif"}`)}
	gaji := componentDef{Code: "GAJI_POKOK", Template: "konektor", Konfigurasi: []byte(`{"kolom":"gaji_pokok"}`)}
	manualByColumn := componentDef{Code: "TUNJANGAN", Template: "konektor", Konfigurasi: []byte(`{"kolom":"insentif"}`)}

	if got := snapshotNominal(insentif, 100000, 250000); got != 250000 {
		t.Fatalf("manual non-zero harus menimpa hak komponen, got %v", got)
	}
	if got := snapshotNominal(insentif, 100000, 0); got != 100000 {
		t.Fatalf("manual 0 harus jatuh ke hak komponen, got %v", got)
	}
	if got := snapshotNominal(gaji, 4000000, 250000); got != 4000000 {
		t.Fatalf("komponen non-insentif tidak boleh tertimpa manual, got %v", got)
	}
	if got := snapshotNominal(manualByColumn, 0, 250000); got != 250000 {
		t.Fatalf("komponen konektor kolom insentif harus memakai manual, got %v", got)
	}
}

func TestSalarySegmentRangesSplit(t *testing.T) {
	got := salarySegmentRanges(&payPeriod{StartDate: "2026-12-25", EndDate: "2027-01-24", IsSplit: true})
	if len(got) != 2 {
		t.Fatalf("segments = %d, want 2", len(got))
	}
	if got[0].Key != "A" || got[0].Start != "2026-12-25" || got[0].End != "2026-12-31" {
		t.Errorf("segment A = %+v, want A 2026-12-25..2026-12-31", got[0])
	}
	if got[1].Key != "B" || got[1].Start != "2027-01-01" || got[1].End != "2027-01-24" {
		t.Errorf("segment B = %+v, want B 2027-01-01..2027-01-24", got[1])
	}
	if len(salarySegmentRanges(&payPeriod{StartDate: "2026-11-25", EndDate: "2026-12-24"})) != 0 {
		t.Fatal("periode non-split tidak boleh punya segmen")
	}
}

func TestSalaryCutoffDateUsesPeriodEnd(t *testing.T) {
	cases := []struct {
		name string
		p    *payPeriod
		want string
	}{
		{"normal", &payPeriod{StartDate: "2026-11-25", EndDate: "2026-12-24"}, "2026-12-24"},
		{"split januari", &payPeriod{StartDate: "2026-12-25", EndDate: "2027-01-24"}, "2027-01-24"},
		{"end kosong", &payPeriod{StartDate: "2026-12-25"}, "2026-12-25"},
		{"nil", nil, ""},
	}
	for _, tc := range cases {
		if got := salaryCutoffDate(tc.p); got != tc.want {
			t.Errorf("%s: salaryCutoffDate = %q, want %q", tc.name, got, tc.want)
		}
	}
}
