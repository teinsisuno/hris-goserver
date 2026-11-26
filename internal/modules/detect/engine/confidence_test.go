package engine

import (
	"testing"
	"time"
)

func TestConfidenceCapsWithoutProfile(t *testing.T) {
	cfg := DefaultConfig()
	ev := Evidence{InMatch: 1, OutMatch: 1, Duration: 1, Sequence: 1, DataQuality: 1, Coverage: 1, Margin: 1}
	conf, _ := Confidence(ev, false, cfg)
	if conf != 0.84 {
		t.Fatalf("no-profile conf = %v, want cap 0.84", conf)
	}
}

func TestConfidenceDropsWhenMarginLow(t *testing.T) {
	cfg := DefaultConfig()
	high := Evidence{InMatch: 1, OutMatch: 1, Duration: 1, Behavior: 1, Sequence: 1, DataQuality: 1, Coverage: 0.89, Margin: 0.9}
	low := high
	low.Margin = 0.02
	a, _ := Confidence(high, true, cfg)
	b, _ := Confidence(low, true, cfg)
	if b >= a {
		t.Fatalf("low margin %v >= high %v", b, a)
	}
}

func TestAnomaliesMissingAndDuration(t *testing.T) {
	cfg := DefaultConfig()
	in := time.Date(2026, 10, 1, 8, 0, 0, 0, time.Local)
	s := Session{InTime: &in, Duration: 20 * time.Hour}
	codes := Anomalies(s, Profile{Samples: 10}, cfg)
	if !contains(codes, "MISSING_OUT") || !contains(codes, "UNUSUAL_DURATION") {
		t.Fatalf("codes = %v", codes)
	}
}
