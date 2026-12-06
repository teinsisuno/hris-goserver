package leave

import "testing"

func TestCalendarRangeDaysInclusive(t *testing.T) {
	start, _ := parseDate("2026-01-01")
	end, _ := parseDate("2026-01-31")
	if got := calendarRangeDays(start, end); got != 31 {
		t.Fatalf("calendarRangeDays = %d, want 31", got)
	}
	if got := calendarRangeDays(end, start); got != 0 {
		t.Fatalf("reversed range = %d, want 0", got)
	}
}

func TestCalendarRangeLimit(t *testing.T) {
	start, _ := parseDate("2026-01-01")
	end, _ := parseDate("2026-03-10")
	if !calendarRangeTooLong(start, end) {
		t.Fatal("62 hari lebih harus ditolak")
	}
	okEnd, _ := parseDate("2026-03-03")
	if calendarRangeTooLong(start, okEnd) {
		t.Fatal("62 hari harus diterima")
	}
}
