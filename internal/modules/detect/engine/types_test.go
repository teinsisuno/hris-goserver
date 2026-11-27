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

// Kunci tanggal memakai jam dinding waktu setempat, bukan konversi zona:
// tanggal yang sama di zona berbeda harus menemukan hint yang sama.
func TestShiftHintForDateUsesWallClock(t *testing.T) {
	wib := time.FixedZone("WIB", 7*3600)
	h := ShiftHint{ByDate: map[string]ShiftHint{
		"2026-09-29": {NightOnly: true},
	}}
	if got := h.HintForDate(time.Date(2026, 9, 29, 23, 59, 0, 0, wib)); !got.NightOnly {
		t.Fatalf("WIB = %+v", got)
	}
	if got := h.HintForDate(time.Date(2026, 9, 29, 17, 0, 0, 0, time.UTC)); !got.NightOnly {
		t.Fatalf("UTC = %+v", got)
	}
}
