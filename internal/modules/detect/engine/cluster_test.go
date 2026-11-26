package engine

import (
	"testing"
	"time"
)

func TestClusterTapsMergesWithinWindow(t *testing.T) {
	base := time.Date(2026, 10, 1, 8, 0, 0, 0, time.Local)
	taps := []Tap{
		{LogID: 1, EmpID: 1, ScanAt: base},
		{LogID: 2, EmpID: 1, ScanAt: base.Add(4 * time.Minute)},
		{LogID: 3, EmpID: 1, ScanAt: base.Add(9 * time.Minute)},
	}
	cs := ClusterTaps(taps, 10*time.Minute)
	if len(cs) != 1 {
		t.Fatalf("clusters = %d", len(cs))
	}
	if cs[0].Count != 3 || len(cs[0].LogIDs) != 3 {
		t.Fatalf("cluster = %+v", cs[0])
	}
	if !cs[0].FirstTS.Equal(base) || !cs[0].LastTS.Equal(base.Add(9*time.Minute)) {
		t.Fatalf("range = %+v", cs[0])
	}
}

func TestClusterTapsSplitsAfterGap(t *testing.T) {
	base := time.Date(2026, 10, 1, 8, 0, 0, 0, time.Local)
	taps := []Tap{{LogID: 1, EmpID: 1, ScanAt: base}, {LogID: 2, EmpID: 1, ScanAt: base.Add(11 * time.Minute)}}
	if got := len(ClusterTaps(taps, 10*time.Minute)); got != 2 {
		t.Fatalf("clusters = %d, want 2", got)
	}
}
