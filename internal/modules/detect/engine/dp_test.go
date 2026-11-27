package engine

import (
	"testing"
	"time"
)

func TestOptimizeDoubleShiftBecomesTwoPairs(t *testing.T) {
	cfg := DefaultConfig()
	base := time.Date(2026, 10, 1, 7, 0, 0, 0, time.Local)
	clusters := []Cluster{
		{FirstTS: base, LastTS: base},
		{FirstTS: base.Add(8 * time.Hour), LastTS: base.Add(8 * time.Hour)},
		{FirstTS: base.Add(16 * time.Hour), LastTS: base.Add(16 * time.Hour)},
		{FirstTS: base.Add(24 * time.Hour), LastTS: base.Add(24 * time.Hour)},
	}
	cands := GenerateCandidates(clusters, Profile{}, ShiftHint{}, cfg)
	plan := Optimize(clusters, cands, cfg)
	if len(plan.Steps) != 2 {
		t.Fatalf("steps = %d, want 2: %+v", len(plan.Steps), plan.Steps)
	}
	for _, s := range plan.Steps {
		if s.Kind != StepPair {
			t.Fatalf("step = %+v", s)
		}
	}
}

func TestOptimizeLeavesOddClusterSingle(t *testing.T) {
	cfg := DefaultConfig()
	base := time.Date(2026, 10, 1, 23, 0, 0, 0, time.Local)
	clusters := []Cluster{
		{FirstTS: base, LastTS: base},
		{FirstTS: base.Add(8 * time.Hour), LastTS: base.Add(8 * time.Hour)},
		{FirstTS: base.Add(16 * time.Hour), LastTS: base.Add(16 * time.Hour)},
	}
	plan := Optimize(clusters, GenerateCandidates(clusters, Profile{}, ShiftHint{}, cfg), cfg)
	pairs, singles := 0, 0
	for _, s := range plan.Steps {
		if s.Kind == StepPair {
			pairs++
		} else if s.Kind == StepSingle {
			singles++
		}
	}
	if pairs != 1 || singles != 1 {
		t.Fatalf("pairs=%d singles=%d steps=%+v", pairs, singles, plan.Steps)
	}
}

func TestOptimizeReportsMargin(t *testing.T) {
	cfg := DefaultConfig()
	base := time.Date(2026, 10, 1, 8, 0, 0, 0, time.Local)
	clusters := []Cluster{{FirstTS: base, LastTS: base}, {FirstTS: base.Add(8 * time.Hour), LastTS: base.Add(8 * time.Hour)}}
	plan := Optimize(clusters, GenerateCandidates(clusters, Profile{}, ShiftHint{}, cfg), cfg)
	if plan.Margin <= 0 {
		t.Fatalf("margin = %v", plan.Margin)
	}
}
