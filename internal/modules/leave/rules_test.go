package leave

import "testing"

func mustDate(t *testing.T, s string) Date {
	t.Helper()
	d, ok := parseDate(s)
	if !ok {
		t.Fatalf("invalid date %q", s)
	}
	return Date{Time: d}
}

func TestPeriodCoversRangeRejectsPartialOverlap(t *testing.T) {
	period := &LeavePeriod{
		StartDate: mustDate(t, "2026-01-01"),
		EndDate:   mustDate(t, "2026-12-31"),
	}
	if periodCoversRange(period, mustDate(t, "2025-12-28"), mustDate(t, "2026-01-02")) {
		t.Fatal("rentang yang mulai di luar periode harus ditolak")
	}
	if periodCoversRange(period, mustDate(t, "2026-12-28"), mustDate(t, "2027-01-02")) {
		t.Fatal("rentang yang berakhir di luar periode harus ditolak")
	}
	if !periodCoversRange(period, mustDate(t, "2026-01-01"), mustDate(t, "2026-12-31")) {
		t.Fatal("rentang yang seluruhnya di dalam periode harus diterima")
	}
}
