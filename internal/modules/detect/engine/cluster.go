package engine

import "time"

// ClusterTaps groups consecutive scans of the same employee into activities.
// Scans separated by at least window start a new cluster, and so does a change
// of employee. Duplicate scans folded by Parse still count toward Count.
func ClusterTaps(taps []Tap, window time.Duration) []Cluster {
	out := make([]Cluster, 0, len(taps))
	var lastEmp int64 = -1
	for _, t := range taps {
		if len(out) == 0 || t.EmpID != lastEmp || t.ScanAt.Sub(out[len(out)-1].LastTS) >= window {
			out = append(out, Cluster{FirstTS: t.ScanAt, LastTS: t.ScanAt, Count: 1 + t.Duplicates, LogIDs: []int64{t.LogID}})
			lastEmp = t.EmpID
			continue
		}
		c := &out[len(out)-1]
		c.LastTS = t.ScanAt
		c.Count += 1 + t.Duplicates
		c.LogIDs = append(c.LogIDs, t.LogID)
	}
	return out
}
