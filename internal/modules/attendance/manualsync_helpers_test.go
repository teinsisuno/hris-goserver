package attendance

import (
	"database/sql"
	"testing"
	"time"
)

func TestCollapseRostersByEmployeeDate(t *testing.T) {
	on := sql.NullInt64{Int64: 5, Valid: true}
	off := sql.NullInt64{}
	rows := []rosterRow{
		{ID: 9, EmployeeID: 1, Date: "2026-11-03", ShiftID: off},
		{ID: 7, EmployeeID: 1, Date: "2026-11-03", ShiftID: on},
		{ID: 4, EmployeeID: 1, Date: "2026-11-04", ShiftID: off},
		{ID: 8, EmployeeID: 2, Date: "2026-11-03", ShiftID: off},
	}

	got := collapseRostersByEmployeeDate(rows)
	if len(got) != 3 {
		t.Fatalf("got %d rows, want 3: %+v", len(got), got)
	}
	if got[0].EmployeeID != 1 || got[0].Date != "2026-11-03" || got[0].ID != 7 {
		t.Fatalf("first pick = %+v, want employee 1 / 2026-11-03 / roster 7", got[0])
	}
	if got[1].EmployeeID != 1 || got[1].Date != "2026-11-04" || got[1].ID != 4 {
		t.Fatalf("second pick = %+v, want employee 1 / 2026-11-04 / roster 4", got[1])
	}
	if got[2].EmployeeID != 2 || got[2].Date != "2026-11-03" || got[2].ID != 8 {
		t.Fatalf("third pick = %+v, want employee 2 / 2026-11-03 / roster 8", got[2])
	}
}

func TestDetectWithinWindow(t *testing.T) {
	at := func(s string) time.Time {
		v, err := time.ParseInLocation("2006-01-02 15:04:05", s, time.Local)
		if err != nil {
			t.Fatalf("parse %s: %v", s, err)
		}
		return v
	}
	ns := func(s string) sql.NullString { return sql.NullString{String: s, Valid: true} }

	day := &rosterRow{ShiftWorkStart: ns("08:00:00"), ShiftWorkEnd: ns("17:00:00")}
	logs := []rawLog{
		{ID: 1, ScanDatetime: at("2099-03-01 04:00:00")}, // outside the window
		{ID: 2, ScanDatetime: at("2099-03-01 07:52:00")},
		{ID: 3, ScanDatetime: at("2099-03-01 12:00:00")},
		{ID: 4, ScanDatetime: at("2099-03-01 17:05:00")},
	}
	in, out := detectWithinWindow(logs, day, "2099-03-01", detectWindow{Start: "05:00:00", End: "23:00:00"})
	if in == nil || in.Format("15:04") != "07:52" {
		t.Fatalf("day shift IN = %v, want 07:52", in)
	}
	if out == nil || out.Format("15:04") != "17:05" {
		t.Fatalf("day shift OUT = %v, want 17:05", out)
	}

	night := &rosterRow{
		ShiftWorkStart: ns("22:00:00"), ShiftWorkEnd: ns("06:00:00"), IsOvernight: true,
	}
	nightLogs := []rawLog{
		{ID: 5, ScanDatetime: at("2099-03-01 22:05:00")},
		{ID: 6, ScanDatetime: at("2099-03-02 02:00:00")},
	}
	in, out = detectWithinWindow(nightLogs, night, "2099-03-01", detectWindow{Start: "21:30:00", End: "06:30:00"})
	if in == nil || in.Format("2006-01-02 15:04") != "2099-03-01 22:05" {
		t.Fatalf("night shift IN = %v, want 2099-03-01 22:05", in)
	}
	if out == nil || out.Format("2006-01-02 15:04") != "2099-03-02 02:00" {
		t.Fatalf("night shift OUT = %v, want 2099-03-02 02:00", out)
	}

	in, out = detectWithinWindow(logs, nil, "2099-03-01", detectWindow{Start: "05:00:00", End: "23:00:00"})
	if in != nil || out != nil {
		t.Fatalf("no shift = %v / %v, want nil / nil", in, out)
	}
}

func TestAdjustOvernightManualCheckOut(t *testing.T) {
	at := func(s string) *time.Time {
		v, err := time.ParseInLocation("2006-01-02 15:04:05", s, time.Local)
		if err != nil {
			t.Fatalf("parse %s: %v", s, err)
		}
		return &v
	}
	day := func(tm *time.Time) string {
		if tm == nil {
			return "<nil>"
		}
		return tm.Format("2006-01-02 15:04:05")
	}

	// Overnight shift: 02:00 belongs to the next day because it is before 22:00.
	got := adjustOvernightManualCheckOut(
		at("2026-11-03 02:00:00"),
		at("2026-11-03 22:05:00"),
		at("2026-11-03 22:00:00"),
		true,
	)
	if day(got) != "2026-11-04 02:00:00" {
		t.Fatalf("overnight out = %s, want 2026-11-04 02:00:00", day(got))
	}

	// Day shift: keep the same date.
	got = adjustOvernightManualCheckOut(
		at("2026-11-03 07:00:00"),
		at("2026-11-03 08:05:00"),
		at("2026-11-03 08:00:00"),
		false,
	)
	if day(got) != "2026-11-03 07:00:00" {
		t.Fatalf("day-shift out = %s, want unchanged", day(got))
	}

	// No reference time: keep the same date.
	got = adjustOvernightManualCheckOut(at("2026-11-03 02:00:00"), nil, nil, true)
	if day(got) != "2026-11-03 02:00:00" {
		t.Fatalf("no-reference out = %s, want unchanged", day(got))
	}
}
