package attendance

import (
	"database/sql"
	"testing"
	"time"
)

func detectTime(t *testing.T, s string) time.Time {
	t.Helper()
	v, err := time.ParseInLocation("2006-01-02 15:04:05", s, time.Local)
	if err != nil {
		t.Fatalf("parse %s: %v", s, err)
	}
	return v
}

func detectNS(s string) sql.NullString { return sql.NullString{String: s, Valid: true} }

func detectShiftID() sql.NullInt64 { return sql.NullInt64{Int64: 1, Valid: true} }

func TestNearestWithinWindow(t *testing.T) {
	day := &rosterRow{ShiftWorkStart: detectNS("08:00:00"), ShiftWorkEnd: detectNS("17:00:00")}
	logs := []rawLog{
		{ID: 1, ScanDatetime: detectTime(t, "2099-03-01 04:00:00")},
		{ID: 2, ScanDatetime: detectTime(t, "2099-03-01 07:52:00")},
		{ID: 3, ScanDatetime: detectTime(t, "2099-03-01 12:00:00")},
		{ID: 4, ScanDatetime: detectTime(t, "2099-03-01 17:05:00")},
	}
	in, out := nearestWithinWindow(logs, day, "2099-03-01", detectWindow{Start: "05:00:00", End: "23:00:00"})
	if in == nil || in.Format("15:04") != "07:52" {
		t.Fatalf("day shift IN = %v, want 07:52", in)
	}
	if out == nil || out.Format("15:04") != "17:05" {
		t.Fatalf("day shift OUT = %v, want 17:05", out)
	}

	night := &rosterRow{
		ShiftWorkStart: detectNS("22:00:00"), ShiftWorkEnd: detectNS("06:00:00"), IsOvernight: true,
	}
	nightLogs := []rawLog{
		{ID: 5, ScanDatetime: detectTime(t, "2099-03-01 22:05:00")},
		{ID: 6, ScanDatetime: detectTime(t, "2099-03-02 02:00:00")},
	}
	in, out = nearestWithinWindow(nightLogs, night, "2099-03-01", detectWindow{Start: "21:30:00", End: "06:30:00"})
	if in == nil || in.Format("2006-01-02 15:04") != "2099-03-01 22:05" {
		t.Fatalf("night shift IN = %v, want 2099-03-01 22:05", in)
	}
	if out == nil || out.Format("2006-01-02 15:04") != "2099-03-02 02:00" {
		t.Fatalf("night shift OUT = %v, want 2099-03-02 02:00", out)
	}

	in, out = nearestWithinWindow(logs, nil, "2099-03-01", detectWindow{Start: "05:00:00", End: "23:00:00"})
	if in != nil || out != nil {
		t.Fatalf("no shift = %v / %v, want nil / nil", in, out)
	}
}

func TestDetectManualDayShiftUsesShiftRanges(t *testing.T) {
	shift := &rosterRow{
		ShiftID:        detectShiftID(),
		ShiftWorkStart: detectNS("08:00:00"), ShiftWorkEnd: detectNS("17:00:00"),
		CheckInStart: detectNS("06:00:00"), CheckInEnd: detectNS("09:00:00"),
		CheckOutStart: detectNS("16:00:00"), CheckOutEnd: detectNS("20:00:00"),
	}
	logs := []rawLog{
		{ID: 1, ScanDatetime: detectTime(t, "2099-03-01 05:10:00")},
		{ID: 2, ScanDatetime: detectTime(t, "2099-03-01 07:55:00")},
		{ID: 3, ScanDatetime: detectTime(t, "2099-03-01 12:00:00")},
		{ID: 4, ScanDatetime: detectTime(t, "2099-03-01 17:10:00")},
	}
	got := detectManual(detectInput{
		Date: "2099-03-01", Pattern: "FIXED", WindowLogs: logs,
		Window: detectWindow{Start: "05:00:00", End: "23:00:00"}, Shift: shift,
	})
	if got.In == nil || got.In.Format("15:04") != "07:55" {
		t.Fatalf("IN = %v, want 07:55", got.In)
	}
	if got.Out == nil || got.Out.Format("15:04") != "17:10" {
		t.Fatalf("OUT = %v, want 17:10", got.Out)
	}
}

func TestDetectManualOvernightUsesOvernightRange(t *testing.T) {
	shift := &rosterRow{
		ShiftID: detectShiftID(), IsOvernight: true,
		ShiftWorkStart: detectNS("22:00:00"), ShiftWorkEnd: detectNS("06:00:00"),
		CheckInStart: detectNS("20:00:00"), CheckInEnd: detectNS("23:59:00"),
		CheckOutStart: detectNS("22:00:00"), CheckOutEnd: detectNS("23:59:00"),
		CheckOutOvStart: detectNS("00:00:00"), CheckOutOvEnd: detectNS("08:00:00"),
	}
	logs := []rawLog{
		{ID: 1, ScanDatetime: detectTime(t, "2099-03-01 22:05:00")},
		{ID: 2, ScanDatetime: detectTime(t, "2099-03-02 02:00:00")},
	}
	got := detectManual(detectInput{
		Date: "2099-03-01", Pattern: "FLEX-SHIFT", WindowLogs: logs,
		Window: detectWindow{Start: "21:30:00", End: "06:30:00"}, Shift: shift,
	})
	if got.In == nil || got.In.Format("2006-01-02 15:04") != "2099-03-01 22:05" {
		t.Fatalf("IN = %v, want 2099-03-01 22:05", got.In)
	}
	if got.Out == nil || got.Out.Format("2006-01-02 15:04") != "2099-03-02 02:00" {
		t.Fatalf("OUT = %v, want 2099-03-02 02:00", got.Out)
	}
}

func TestDetectManualFallsBackWhenRangeMissing(t *testing.T) {
	shift := &rosterRow{
		ShiftID:        detectShiftID(),
		ShiftWorkStart: detectNS("08:00:00"), ShiftWorkEnd: detectNS("17:00:00"),
	}
	logs := []rawLog{
		{ID: 1, ScanDatetime: detectTime(t, "2099-03-01 07:52:00")},
		{ID: 2, ScanDatetime: detectTime(t, "2099-03-01 17:05:00")},
	}
	got := detectManual(detectInput{
		Date: "2099-03-01", Pattern: "FIXED", WindowLogs: logs,
		Window: detectWindow{Start: "05:00:00", End: "23:00:00"}, Shift: shift,
	})
	if got.In == nil || got.In.Format("15:04") != "07:52" {
		t.Fatalf("IN = %v, want 07:52", got.In)
	}
	if got.Out == nil || got.Out.Format("15:04") != "17:05" {
		t.Fatalf("OUT = %v, want 17:05", got.Out)
	}
}

func TestDetectManualEmptyWhenRangeHasNoScan(t *testing.T) {
	shift := &rosterRow{
		ShiftID:        detectShiftID(),
		ShiftWorkStart: detectNS("08:00:00"), ShiftWorkEnd: detectNS("17:00:00"),
		CheckInStart: detectNS("06:00:00"), CheckInEnd: detectNS("07:00:00"),
		CheckOutStart: detectNS("18:00:00"), CheckOutEnd: detectNS("19:00:00"),
	}
	logs := []rawLog{
		{ID: 1, ScanDatetime: detectTime(t, "2099-03-01 07:52:00")},
		{ID: 2, ScanDatetime: detectTime(t, "2099-03-01 17:05:00")},
	}
	got := detectManual(detectInput{
		Date: "2099-03-01", Pattern: "FIXED", WindowLogs: logs,
		Window: detectWindow{Start: "05:00:00", End: "23:00:00"}, Shift: shift,
	})
	if got.In != nil || got.Out != nil {
		t.Fatalf("got %v / %v, want nil / nil", got.In, got.Out)
	}
}

func TestDetectManualNoShift(t *testing.T) {
	logs := []rawLog{{ID: 1, ScanDatetime: detectTime(t, "2099-03-01 07:52:00")}}
	if got := detectManual(detectInput{Date: "2099-03-01", Pattern: "FIXED", WindowLogs: logs}); got.In != nil || got.Out != nil {
		t.Fatalf("nil shift = %v / %v, want nil / nil", got.In, got.Out)
	}
	noID := &rosterRow{
		ShiftWorkStart: detectNS("08:00:00"), ShiftWorkEnd: detectNS("17:00:00"),
		CheckInStart: detectNS("06:00:00"), CheckInEnd: detectNS("10:00:00"),
	}
	if got := detectManual(detectInput{Date: "2099-03-01", Pattern: "FIXED", WindowLogs: logs, Shift: noID}); got.In != nil || got.Out != nil {
		t.Fatalf("invalid shift id = %v / %v, want nil / nil", got.In, got.Out)
	}
}

func TestDetectManualSameScanNotBoth(t *testing.T) {
	shift := &rosterRow{
		ShiftID:        detectShiftID(),
		ShiftWorkStart: detectNS("08:00:00"), ShiftWorkEnd: detectNS("17:00:00"),
		CheckInStart: detectNS("06:00:00"), CheckInEnd: detectNS("10:00:00"),
		CheckOutStart: detectNS("07:00:00"), CheckOutEnd: detectNS("09:00:00"),
	}
	logs := []rawLog{{ID: 7, ScanDatetime: detectTime(t, "2099-03-01 07:55:00")}}
	got := detectManual(detectInput{
		Date: "2099-03-01", Pattern: "SHIFT", WindowLogs: logs,
		Window: detectWindow{Start: "05:00:00", End: "23:00:00"}, Shift: shift,
	})
	if got.In == nil || got.In.Format("15:04") != "07:55" {
		t.Fatalf("IN = %v, want 07:55", got.In)
	}
	if got.Out != nil {
		t.Fatalf("OUT = %v, want nil (same scan as IN)", got.Out)
	}
}

func TestDetectManualUnknownPatternUsesDefault(t *testing.T) {
	shift := &rosterRow{
		ShiftID:        detectShiftID(),
		ShiftWorkStart: detectNS("08:00:00"), ShiftWorkEnd: detectNS("17:00:00"),
		CheckInStart: detectNS("06:00:00"), CheckInEnd: detectNS("07:00:00"),
		CheckOutStart: detectNS("18:00:00"), CheckOutEnd: detectNS("19:00:00"),
	}
	logs := []rawLog{
		{ID: 1, ScanDatetime: detectTime(t, "2099-03-01 07:52:00")},
		{ID: 2, ScanDatetime: detectTime(t, "2099-03-01 17:05:00")},
	}
	got := detectManual(detectInput{
		Date: "2099-03-01", Pattern: "UNKNOWN", WindowLogs: logs,
		Window: detectWindow{Start: "05:00:00", End: "23:00:00"}, Shift: shift,
	})
	if got.In == nil || got.In.Format("15:04") != "07:52" {
		t.Fatalf("IN = %v, want 07:52 from default", got.In)
	}
	if got.Out == nil || got.Out.Format("15:04") != "17:05" {
		t.Fatalf("OUT = %v, want 17:05 from default", got.Out)
	}
}

func TestDetectManualOvernightOutAbsentWhenWindowLacksNextDay(t *testing.T) {
	shift := &rosterRow{
		ShiftID: detectShiftID(), IsOvernight: true,
		ShiftWorkStart: detectNS("22:00:00"), ShiftWorkEnd: detectNS("06:00:00"),
		CheckInStart: detectNS("20:00:00"), CheckInEnd: detectNS("23:59:00"),
		CheckOutOvStart: detectNS("00:00:00"), CheckOutOvEnd: detectNS("08:00:00"),
	}
	logs := []rawLog{{ID: 1, ScanDatetime: detectTime(t, "2099-03-01 22:05:00")}}
	got := detectManual(detectInput{
		Date: "2099-03-01", Pattern: "FLEX-SHIFT", WindowLogs: logs,
		Window: detectWindow{Start: "05:00:00", End: "23:00:00"}, Shift: shift,
	})
	if got.In == nil || got.In.Format("15:04") != "22:05" {
		t.Fatalf("IN = %v, want 22:05", got.In)
	}
	if got.Out != nil {
		t.Fatalf("OUT = %v, want nil without next-day window log", got.Out)
	}
}
