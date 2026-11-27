package engine

import (
	"testing"
	"time"
)

func TestShiftHintForDate(t *testing.T) {
	day := func(month, day int) time.Time {
		return time.Date(2026, time.Month(month), day, 8, 0, 0, 0, time.Local)
	}
	h := ShiftHint{DayOnly: true, ByDate: map[string]ShiftHint{
		"2026-09-29": {NightOnly: true},
	}}
	if got := h.HintForDate(day(9, 26)); !got.DayOnly || got.NightOnly {
		t.Fatalf("fallback = %+v, want DayOnly", got)
	}
	if got := h.HintForDate(day(9, 29)); !got.NightOnly || got.DayOnly {
		t.Fatalf("tanggal 29 = %+v, want NightOnly", got)
	}
}
