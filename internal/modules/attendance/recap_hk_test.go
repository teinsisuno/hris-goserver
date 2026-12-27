package attendance

import "testing"

func TestComputeRecapHariKerjaActiveSumsHariKerja(t *testing.T) {
	pb := &periodBound{Start: "2099-04-01", End: "2099-04-30"}
	var sums overtimeHadirSums
	sums.add(1)
	sums.add(0.75)
	sums.add(-1)

	hk, base, mode := computeRecapHariKerja(pb, "2099-04-10", 25, nil,
		"2099-04-01", "2099-04-30", nil, sums)
	if hk != 0.75 || mode != "sum" || base != 25 {
		t.Fatalf("active = (%v, %d, %q), want (0.75, 25, sum)", hk, base, mode)
	}

	// On end_date the period is still treated as active.
	hk, _, mode = computeRecapHariKerja(pb, "2099-04-30", 25, nil,
		"2099-04-01", "2099-04-30", nil, sums)
	if hk != 0.75 || mode != "sum" {
		t.Fatalf("end_date = (%v, %q), want (0.75, sum)", hk, mode)
	}
}

func TestComputeRecapHariKerjaInvalidSumsClampedToZero(t *testing.T) {
	pb := &periodBound{Start: "2099-04-01", End: "2099-04-30"}
	var sums overtimeHadirSums
	sums.add(-1)
	sums.add(-1)

	hk, _, _ := computeRecapHariKerja(pb, "2099-04-10", 25, nil,
		"2099-04-01", "2099-04-30", nil, sums)
	if hk != 0 {
		t.Fatalf("negative sum hk = %v, want 0", hk)
	}
}

func TestComputeRecapHariKerjaEndedNonSplit(t *testing.T) {
	pb := &periodBound{Start: "2020-04-01", End: "2020-04-20"}
	sums := overtimeHadirSums{hariKerjaSum: 20, halfDaySum: 1.5, absentSum: -2}

	hk, base, mode := computeRecapHariKerja(pb, "2020-04-21", 25, nil,
		"2020-04-01", "2020-04-20", nil, sums)
	if hk != 21.5 || base != 25 || mode != "base" {
		t.Fatalf("ended = (%v, %d, %q), want (21.5, 25, base)", hk, base, mode)
	}
}

func TestComputeRecapHariKerjaEndedSplitAndOverride(t *testing.T) {
	pb := &periodBound{Start: "2025-12-25", End: "2026-01-24", IsSplit: true}
	split := map[string]int{"A": 5, "B": 20}
	sums := overtimeHadirSums{halfDaySum: 0.5, absentSum: -1}

	hk, base, mode := computeRecapHariKerja(pb, "2026-01-25", 25, split,
		"2025-12-25", "2025-12-31", nil, sums)
	if hk != 3.5 || base != 5 || mode != "base" {
		t.Fatalf("split A = (%v, %d, %q), want (3.5, 5, base)", hk, base, mode)
	}

	override := 10
	hk, base, mode = computeRecapHariKerja(pb, "2026-01-25", 25, split,
		"2025-12-25", "2025-12-31", &override, sums)
	if hk != 8.5 || base != 10 || mode != "base" {
		t.Fatalf("override = (%v, %d, %q), want (8.5, 10, base)", hk, base, mode)
	}
}
