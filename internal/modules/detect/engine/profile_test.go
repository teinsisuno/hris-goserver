package engine

import (
	"math"
	"testing"
	"time"
)

func TestCircularDistanceWrapsMidnight(t *testing.T) {
	if got := CircularDistance(23*60+50, 10); math.Abs(got-20) > 1e-9 {
		t.Fatalf("distance = %v, want 20", got)
	}
}

func TestCircularKDEBuildsTwoModes(t *testing.T) {
	var samples []WeightedMinute
	for i := 0; i < 10; i++ {
		samples = append(samples, WeightedMinute{Minutes: 480, Weight: 1})
	}
	for i := 0; i < 10; i++ {
		samples = append(samples, WeightedMinute{Minutes: 1320, Weight: 1})
	}
	modes := CircularKDE(samples, 60, 120)
	if len(modes) != 2 {
		t.Fatalf("modes = %d, want 2: %+v", len(modes), modes)
	}
}

func TestProfileWeight(t *testing.T) {
	cfg := DefaultConfig()
	if got := ProfileWeight(Profile{}, cfg); got != 0 {
		t.Fatalf("n=0 -> %v", got)
	}
	if got := ProfileWeight(Profile{Samples: 10}, cfg); math.Abs(got-10.0/18.0) > 1e-9 {
		t.Fatalf("n=10 -> %v", got)
	}
	if got := ProfileWeight(Profile{Samples: 1000}, cfg); got != 0.80 {
		t.Fatalf("cap -> %v", got)
	}
	if got := ProfileWeight(Profile{Samples: 50, FromPopulation: true}, cfg); got != 0.25 {
		t.Fatalf("population -> %v", got)
	}
}

func TestBuildProfileFromSessions(t *testing.T) {
	cfg := DefaultConfig()
	in := time.Date(2026, 9, 1, 8, 0, 0, 0, time.Local)
	out := time.Date(2026, 9, 1, 17, 0, 0, 0, time.Local)
	var sessions []Session
	for d := 0; d < 10; d++ {
		sessions = append(sessions, Session{WorkDate: in.AddDate(0, 0, d), InTime: ptr(in.AddDate(0, 0, d)), OutTime: ptr(out.AddDate(0, 0, d)), Status: StatusNormalPair})
	}
	p := BuildProfile(7, sessions, time.Date(2026, 10, 1, 0, 0, 0, 0, time.Local), cfg)
	if p.Samples != 10 || len(p.InModes) != 1 {
		t.Fatalf("profile = %+v", p)
	}
	if math.Abs(p.InModes[0].CenterMinutes-480) > 1 {
		t.Fatalf("in center = %v", p.InModes[0].CenterMinutes)
	}
	if math.Abs(p.DurationMedian-540) > 1 {
		t.Fatalf("duration = %v", p.DurationMedian)
	}
}

func TestBuildPopulationProfileUsesAllEmployees(t *testing.T) {
	cfg := DefaultConfig()
	before := time.Date(2026, 10, 1, 0, 0, 0, 0, time.Local)
	in := time.Date(2026, 9, 10, 8, 0, 0, 0, time.Local)
	out := time.Date(2026, 9, 10, 17, 0, 0, 0, time.Local)
	var samples []Session
	for emp := int64(1); emp <= 3; emp++ {
		samples = append(samples, Session{EmpID: emp, WorkDate: time.Date(2026, 9, 10, 0, 0, 0, 0, time.Local), InTime: &in, OutTime: &out, Status: StatusNormalPair})
	}
	p := BuildPopulationProfile(samples, before, cfg)
	if !p.FromPopulation || p.Samples != 3 {
		t.Fatalf("population = %+v", p)
	}
}

func TestBuildProfileExcludesSamplesAtOrAfterCutoff(t *testing.T) {
	cfg := DefaultConfig()
	before := time.Date(2026, 10, 1, 0, 0, 0, 0, time.Local)
	inPrev := time.Date(2026, 9, 30, 22, 0, 0, 0, time.Local)
	outAfter := time.Date(2026, 10, 1, 6, 0, 0, 0, time.Local)
	inNow := time.Date(2026, 10, 1, 8, 0, 0, 0, time.Local)
	outNow := time.Date(2026, 10, 1, 17, 0, 0, 0, time.Local)
	samples := []Session{
		{WorkDate: time.Date(2026, 9, 30, 0, 0, 0, 0, time.Local), InTime: &inPrev, OutTime: &outAfter, Status: StatusNormalPair},
		{WorkDate: time.Date(2026, 10, 1, 0, 0, 0, 0, time.Local), InTime: &inNow, OutTime: &outNow, Status: StatusNormalPair},
	}
	if p := BuildProfile(7, samples, before, cfg); p.Samples != 0 {
		t.Fatalf("samples = %d, want 0", p.Samples)
	}
}

func ptr(t time.Time) *time.Time { return &t }
