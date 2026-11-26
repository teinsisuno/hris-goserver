package engine

import (
	"sort"
	"time"
)

// Parse sorts scans chronologically and folds a scan into the previous one for
// the same employee when their gap is below window. Folded scans are counted on
// the surviving tap so data quality still sees them. The returned duplicates
// count is the total number folded.
func Parse(raw []RawTap, window time.Duration) ([]Tap, int) {
	ordered := make([]RawTap, len(raw))
	copy(ordered, raw)
	sort.SliceStable(ordered, func(i, j int) bool {
		if ordered[i].ScanAt.Equal(ordered[j].ScanAt) {
			return ordered[i].LogID < ordered[j].LogID
		}
		return ordered[i].ScanAt.Before(ordered[j].ScanAt)
	})

	taps := make([]Tap, 0, len(ordered))
	last := map[int64]int{}
	duplicates := 0
	for _, r := range ordered {
		if idx, ok := last[r.EmpID]; ok {
			prev := &taps[idx]
			if r.ScanAt.Sub(prev.ScanAt) < window {
				prev.Duplicates++
				duplicates++
				continue
			}
		}
		taps = append(taps, Tap{LogID: r.LogID, EmpID: r.EmpID, ScanAt: r.ScanAt})
		last[r.EmpID] = len(taps) - 1
	}
	return taps, duplicates
}
