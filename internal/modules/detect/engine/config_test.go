package engine

import (
	"math"
	"testing"
	"time"
)

func TestDefaultConfig(t *testing.T) {
	c := DefaultConfig()
	if c.DuplicateWindow != 2*time.Minute {
		t.Fatalf("duplicate %v", c.DuplicateWindow)
	}
	// 30 menit: tap susulan 10–30 menit setelah tap pertama adalah satu
	// aktivitas yang sama (kasus 20:40 lalu 20:56).
	if c.ClusterWindow != 30*time.Minute {
		t.Fatalf("cluster %v", c.ClusterWindow)
	}
	if c.MinSessionDuration != 2*time.Hour || c.MaxSessionDuration != 18*time.Hour {
		t.Fatal("duration bounds")
	}
	if c.BufferDays != 1 || c.HistoryWindowDays != 90 {
		t.Fatal("windows")
	}
	if c.MaxProfileWeight != 0.80 || c.PopulationPriorWeight != 0.25 {
		t.Fatal("profile weights")
	}
	if c.AutoAcceptThreshold != 0.85 || c.AuditThreshold != 0.65 || c.NoProfileConfidenceCap != 0.84 {
		t.Fatal("thresholds")
	}
	if c.UnmatchedPenalty != 1.5 {
		t.Fatalf("unmatched %v", c.UnmatchedPenalty)
	}
	if c.CompareToleranceMinutes != 5 {
		t.Fatalf("compare %d", c.CompareToleranceMinutes)
	}
	sum := c.Weights.In + c.Weights.Out + c.Weights.Duration + c.Weights.Behavior + c.Weights.Sequence + c.Weights.Quality
	if math.Abs(sum-1.0) > 1e-9 {
		t.Fatalf("weights sum %v", sum)
	}
}
