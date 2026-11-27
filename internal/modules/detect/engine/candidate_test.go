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
	got := GenerateCandidates(clusters, Profile{}, ShiftHint{}, cfg)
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
	empty := GenerateCandidates(clusters, Profile{}, ShiftHint{}, cfg)[0][0]
	// Tanpa sampel durasi, durasi tidak dinilai terhadap asumsi 8 jam — jadi
	// pembanding yang tepat adalah profil dengan mode yang meleset.
	drift := Profile{Samples: 30, DurationSamples: 30, DurationMedian: 540,
		InModes: []Mode{{CenterMinutes: 1200}}, OutModes: []Mode{{CenterMinutes: 300}}}
	mismatch := GenerateCandidates(clusters, drift, ShiftHint{}, cfg)[0][0]
	prof := Profile{Samples: 30, DurationSamples: 30, DurationMedian: 540,
		InModes: []Mode{{CenterMinutes: 480}}, OutModes: []Mode{{CenterMinutes: 1020}}}
	matched := GenerateCandidates(clusters, prof, ShiftHint{}, cfg)[0][0]
	if matched.Cost >= mismatch.Cost {
		t.Fatalf("matched %v >= mismatch %v", matched.Cost, mismatch.Cost)
	}
	if empty.Cost >= mismatch.Cost {
		t.Fatalf("profil kosong %v tidak boleh lebih buruk dari profil meleset %v", empty.Cost, mismatch.Cost)
	}
	if math.Abs(empty.Evidence.Coverage-0.45) > 1e-9 {
		t.Fatalf("empty coverage = %v", empty.Evidence.Coverage)
	}
}

func TestCandidateUsesDateSpecificHint(t *testing.T) {
	cfg := DefaultConfig()
	at := func(day, hour int) time.Time {
		return time.Date(2026, 9, day, hour, 0, 0, 0, time.Local)
	}
	clusters := []Cluster{
		{FirstTS: at(29, 20), LastTS: at(29, 20)},
		{FirstTS: at(30, 8), LastTS: at(30, 8)},
	}
	plain := GenerateCandidates(clusters, Profile{}, ShiftHint{}, cfg)[0][0].Cost
	day := GenerateCandidates(clusters, Profile{}, ShiftHint{ByDate: map[string]ShiftHint{
		"2026-09-29": {DayOnly: true},
	}}, cfg)[0][0].Cost
	night := GenerateCandidates(clusters, Profile{}, ShiftHint{ByDate: map[string]ShiftHint{
		"2026-09-29": {NightOnly: true},
	}}, cfg)[0][0].Cost
	if math.Abs(day-plain-cfg.MisalignedShiftPenalty) > 1e-9 {
		t.Fatalf("day hint cost = %v, ingin plain %v + penalti %v", day, plain, cfg.MisalignedShiftPenalty)
	}
	if math.Abs(night-plain) > 1e-9 {
		t.Fatalf("night hint untuk pasangan overnight = %v, ingin %v", night, plain)
	}
}

func TestCandidateGeometryScore(t *testing.T) {
	cfg := DefaultConfig()
	base := time.Date(2026, 10, 1, 8, 0, 0, 0, time.Local)
	clusters := []Cluster{{FirstTS: base, LastTS: base}, {FirstTS: base.Add(8 * time.Hour), LastTS: base.Add(8 * time.Hour)}}
	c := GenerateCandidates(clusters, Profile{}, ShiftHint{}, cfg)[0][0]
	if c.Evidence.Geometry < 0.85 {
		t.Fatalf("geometry = %v", c.Evidence.Geometry)
	}
}
