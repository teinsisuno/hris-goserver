package engine

import (
	"testing"
	"time"
)

func TestParseSortsAndFoldsDuplicates(t *testing.T) {
	base := time.Date(2026, 10, 1, 8, 0, 0, 0, time.Local)
	raw := []RawTap{
		{LogID: 3, EmpID: 1, ScanAt: base.Add(5 * time.Minute)},
		{LogID: 1, EmpID: 1, ScanAt: base},
		{LogID: 2, EmpID: 1, ScanAt: base.Add(90 * time.Second)},
	}
	taps, dups := Parse(raw, 2*time.Minute)
	if len(taps) != 2 {
		t.Fatalf("taps = %d, want 2", len(taps))
	}
	if taps[0].LogID != 1 || taps[0].Duplicates != 1 {
		t.Fatalf("first = %+v", taps[0])
	}
	if dups != 1 {
		t.Fatalf("dups = %d", dups)
	}
}

func TestParseKeepsDifferentEmployeesAndGaps(t *testing.T) {
	base := time.Date(2026, 10, 1, 8, 0, 0, 0, time.Local)
	raw := []RawTap{
		{LogID: 1, EmpID: 1, ScanAt: base},
		{LogID: 2, EmpID: 2, ScanAt: base},
		{LogID: 3, EmpID: 1, ScanAt: base.Add(5 * time.Minute)},
	}
	taps, _ := Parse(raw, 2*time.Minute)
	if len(taps) != 3 {
		t.Fatalf("taps = %d, want 3", len(taps))
	}
}
