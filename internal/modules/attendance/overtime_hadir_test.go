package attendance

import "testing"

func TestComputeOvertimeTotalHadirActivePeriodSumsHariKerja(t *testing.T) {
	pb := &periodBound{Start: "2099-04-01", End: "2099-04-30"}
	sums := overtimeHadirSums{hariKerjaSum: 12.25, halfDaySum: 1.5, absentSum: -2}
	got := computeOvertimeTotalHadir(pb, "2026-12-27", 25, map[string]int{"A": 5, "B": 20},
		"2099-04-01", "2099-04-30", sums, 99)
	if got != 12.25 {
		t.Fatalf("active period total hadir = %v, want 12.25", got)
	}
	// On end_date itself the period has not passed yet.
	if got := computeOvertimeTotalHadir(pb, "2099-04-30", 25, nil,
		"2099-04-01", "2099-04-30", sums, 0); got != 12.25 {
		t.Fatalf("end_date total hadir = %v, want 12.25", got)
	}
}

func TestComputeOvertimeTotalHadirEndedNonSplit(t *testing.T) {
	pb := &periodBound{Start: "2020-04-01", End: "2020-04-30"}
	sums := overtimeHadirSums{hariKerjaSum: 20, halfDaySum: 1.5, absentSum: -2}
	got := computeOvertimeTotalHadir(pb, "2020-05-01", 25, nil,
		"2020-04-01", "2020-04-30", sums, 99)
	if got != 21.5 {
		t.Fatalf("ended non-split total hadir = %v, want 21.5", got)
	}
	// Partial range still uses fixed_working_day for non-split.
	got = computeOvertimeTotalHadir(pb, "2020-05-01", 21, nil,
		"2020-04-05", "2020-04-10", sums, 0)
	if got != 17.5 {
		t.Fatalf("ended non-split partial = %v, want 17.5", got)
	}
}

func TestComputeOvertimeTotalHadirEndedSplitUsesSegmentDays(t *testing.T) {
	pb := &periodBound{Start: "2025-12-25", End: "2026-01-24", IsSplit: true}
	split := map[string]int{"A": 5, "B": 20}
	sums := overtimeHadirSums{hariKerjaSum: 10, halfDaySum: 0.5, absentSum: -1}

	cases := []struct {
		name  string
		start string
		end   string
		want  float64
	}{
		{"segment A only", "2025-12-25", "2025-12-31", 3.5},
		{"segment B only", "2026-01-01", "2026-01-24", 18.5},
		{"full period sums both segments", "2025-12-25", "2026-01-24", 23.5},
		{"outside period", "2026-02-01", "2026-02-10", 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := computeOvertimeTotalHadir(pb, "2026-01-25", 25, split, tc.start, tc.end, sums, 99)
			if got != tc.want {
				t.Fatalf("total hadir = %v, want %v", got, tc.want)
			}
		})
	}

	// Empty split settings fall back to A=5 and B=fixed-A.
	if got := computeOvertimeTotalHadir(pb, "2026-01-25", 25, nil,
		"2025-12-25", "2025-12-31", overtimeHadirSums{}, 0); got != 5 {
		t.Fatalf("default split A = %v, want 5", got)
	}
}

func TestComputeTotalHariKerjaWithBaseOverride(t *testing.T) {
	pb := &periodBound{Start: "2020-04-01", End: "2020-04-30"}
	sums := overtimeHadirSums{hariKerjaSum: 20, halfDaySum: 1.5, absentSum: -2}
	override := 10

	// After the period ended, a non-nil override replaces the fixed/split base.
	got := computeTotalHariKerja(pb, "2020-05-01", 25, map[string]int{"A": 5, "B": 20},
		"2020-04-01", "2020-04-30", &override, sums, 99)
	if got != 6.5 {
		t.Fatalf("ended override total = %v, want 6.5", got)
	}

	// Before/on end_date the sum of hari_kerja is used even with an override.
	got = computeTotalHariKerja(pb, "2020-04-30", 25, nil,
		"2020-04-01", "2020-04-30", &override, sums, 99)
	if got != 20 {
		t.Fatalf("active override total = %v, want 20", got)
	}
}

func TestComputeOvertimeTotalHadirWithoutPeriodKeepsLegacy(t *testing.T) {
	if got := computeOvertimeTotalHadir(nil, "2026-12-27", 25, nil,
		"2026-12-01", "2026-12-31", overtimeHadirSums{}, 7); got != 7 {
		t.Fatalf("nil period total hadir = %v, want legacy 7", got)
	}
}
