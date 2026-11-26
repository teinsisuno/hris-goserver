package engine

import (
	"testing"
	"time"
)

func contains(list []string, want string) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}

func TestWorkDateRules(t *testing.T) {
	d1 := time.Date(2026, 10, 1, 22, 0, 0, 0, time.Local)
	d2 := time.Date(2026, 10, 2, 6, 0, 0, 0, time.Local)
	if got := WorkDate(StatusNormalPair, &d1, &d2); !got.Equal(dateOnly(d1)) {
		t.Fatalf("pair = %v", got)
	}
	if got := WorkDate(StatusSingleOut, nil, &d2); !got.Equal(dateOnly(d2)) {
		t.Fatalf("single out = %v", got)
	}
}

func TestSessionTypeOf(t *testing.T) {
	d1 := time.Date(2026, 10, 1, 8, 0, 0, 0, time.Local)
	d2 := time.Date(2026, 10, 1, 17, 0, 0, 0, time.Local)
	if got := SessionTypeOf(&d1, &d2, dateOnly(d1)); got != TypeMorning {
		t.Fatalf("morning = %s", got)
	}
	n1 := time.Date(2026, 10, 1, 22, 0, 0, 0, time.Local)
	n2 := time.Date(2026, 10, 2, 6, 0, 0, 0, time.Local)
	if got := SessionTypeOf(&n1, &n2, dateOnly(n1)); got != TypeOvernight {
		t.Fatalf("overnight = %s", got)
	}
}

func TestClassifySingle(t *testing.T) {
	cfg := DefaultConfig()
	p := Profile{Samples: 20, InModes: []Mode{{CenterMinutes: 480}}, OutModes: []Mode{{CenterMinutes: 1020}}}
	at := func(h, m int) time.Time { return time.Date(2026, 10, 1, h, m, 0, 0, time.Local) }
	if s, _ := ClassifySingle(at(8, 10), p, cfg); s != StatusSingleIn {
		t.Fatalf("08:10 = %s", s)
	}
	if s, _ := ClassifySingle(at(17, 5), p, cfg); s != StatusSingleOut {
		t.Fatalf("17:05 = %s", s)
	}
	s, codes := ClassifySingle(at(12, 30), p, cfg)
	if s != StatusSingleUnknown || !contains(codes, "AMBIGUOUS_ROLE") {
		t.Fatalf("12:30 = %s %v", s, codes)
	}
	s, codes = ClassifySingle(at(8, 10), Profile{}, cfg)
	if s != StatusSingleUnknown || !contains(codes, "LOW_HISTORY") {
		t.Fatalf("no profile = %s %v", s, codes)
	}
}
