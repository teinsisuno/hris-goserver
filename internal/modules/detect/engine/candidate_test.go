package engine

import (
	"math"
	"testing"
	"time"
)

func TestGenerateCandidatesOnlyConsecutiveAndWithinBounds(t *testing.T) {
	cfg := DefaultConfig()
	base := time.Date(2026, 10, 1, 8, 0, 0, 0, time.Local)
	clusters := []Cluster{
		{FirstTS: base, LastTS: base},
		{FirstTS: base.Add(9 * time.Hour), LastTS: base.Add(9 * time.Hour)},
		{FirstTS: base.Add(29 * time.Hour), LastTS: base.Add(29 * time.Hour)},
	}
	got := GenerateCandidates(clusters, Profile{}, cfg)
	if len(got[0]) != 1 || got[0][0].End != 1 {
		t.Fatalf("candidate 0-1 = %+v", got[0])
	}
	if len(got[1]) != 0 {
		t.Fatalf("29h pair must be omitted: %+v", got[1])
	}
}

func TestProfileMatchLowersCost(t *testing.T) {
	cfg := DefaultConfig()
	base := time.Date(2026, 10, 1, 8, 0, 0, 0, time.Local)
	clusters := []Cluster{{FirstTS: base, LastTS: base}, {FirstTS: base.Add(9 * time.Hour), LastTS: base.Add(9 * time.Hour)}}
	empty := GenerateCandidates(clusters, Profile{}, cfg)[0][0]
	prof := Profile{Samples: 30, InModes: []Mode{{CenterMinutes: 480}}, OutModes: []Mode{{CenterMinutes: 1020}}, DurationMedian: 540}
	matched := GenerateCandidates(clusters, prof, cfg)[0][0]
	if matched.Cost >= empty.Cost {
		t.Fatalf("matched %v >= empty %v", matched.Cost, empty.Cost)
	}
	if math.Abs(empty.Evidence.Coverage-0.45) > 1e-9 {
		t.Fatalf("empty coverage = %v", empty.Evidence.Coverage)
	}
}

func TestCandidateGeometryScore(t *testing.T) {
	cfg := DefaultConfig()
	base := time.Date(2026, 10, 1, 8, 0, 0, 0, time.Local)
	clusters := []Cluster{{FirstTS: base, LastTS: base}, {FirstTS: base.Add(8 * time.Hour), LastTS: base.Add(8 * time.Hour)}}
	c := GenerateCandidates(clusters, Profile{}, cfg)[0][0]
	if c.Evidence.Geometry < 0.85 {
		t.Fatalf("geometry = %v", c.Evidence.Geometry)
	}
}
