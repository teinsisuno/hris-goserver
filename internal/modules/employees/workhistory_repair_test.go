package employees

import "testing"

func TestHistoryResourceIncludesRepairFields(t *testing.T) {
	row := workRow{ID: 7, ActualEnd: "2026-12-20", PayrollCycle: "monthly", EmploymentStatus: "contract"}
	k := allKonstanta{
		employment: konstantaSet{label: map[string]string{"contract": "Kontrak"}, warna: map[string]string{"contract": "warning"}},
		payroll:    konstantaSet{label: map[string]string{"monthly": "Bulanan"}},
	}
	res := historyResource(row, k, map[int64]string{}, map[int64]string{}, map[int64]workBaseRow{})

	if res["actual_end"] != "2026-12-20" {
		t.Fatalf("actual_end = %v, want 2026-12-20", res["actual_end"])
	}
	if res["payroll_cycle_label"] != "Bulanan" {
		t.Fatalf("payroll_cycle_label = %v, want Bulanan", res["payroll_cycle_label"])
	}
}

func TestHistoryResourceLabelsTerminationStatus(t *testing.T) {
	row := workRow{ID: 8, EmploymentStatus: "resign"}
	k := allKonstanta{
		employment:  konstantaSet{label: map[string]string{}, warna: map[string]string{}},
		termination: konstantaSet{label: map[string]string{"resign": "Resign"}, warna: map[string]string{"resign": "neutral"}},
	}
	res := historyResource(row, k, map[int64]string{}, map[int64]string{}, map[int64]workBaseRow{})

	if res["employment_status_label"] != "Resign" {
		t.Fatalf("employment_status_label = %v, want Resign", res["employment_status_label"])
	}
	if res["employment_status_warna"] != "neutral" {
		t.Fatalf("employment_status_warna = %v, want neutral", res["employment_status_warna"])
	}
}
