package attendance

import (
	"database/sql"
	"testing"
	"time"
)

func msTime(t *testing.T, s string) *time.Time {
	t.Helper()
	v, err := time.ParseInLocation("2006-01-02 15:04:05", s, time.Local)
	if err != nil {
		t.Fatalf("parse %s: %v", s, err)
	}
	return &v
}

func msNS(s string) sql.NullString { return sql.NullString{String: s, Valid: true} }

func TestEvaluateManualLengkapiStatus(t *testing.T) {
	const date = "2026-11-01"
	day := &rosterRow{ShiftWorkStart: msNS("08:00:00"), ShiftWorkEnd: msNS("17:00:00")}
	tests := []struct {
		name, pattern, external string
		in, out                 *time.Time
		raw, fill               bool
		want                    string
	}{
		{"both times", "FIXED", "P", msTime(t, date+" 08:00:00"), msTime(t, date+" 17:00:00"), false, false, "lengkap"},
		{"non-shift M", "FIXED", "M", nil, nil, false, false, "lengkap"},
		{"non-shift L", "FLEX-SHIFT", "L", nil, nil, false, false, "lengkap"},
		{"child code is not M/L", "FIXED", "ML", nil, nil, false, false, ""},
		{"non-shift workday", "FIXED", "P", nil, nil, false, false, ""},
		{"shift L", "SHIFT", "L", nil, nil, false, false, "lengkap"},
		{"shift M", "SHIFT", "M", nil, nil, false, false, ""},
		{"longshift is non-shift", "LONGSHIFT", "M", nil, nil, false, false, "lengkap"},
		{"raw scan blocks off day", "FIXED", "L", nil, nil, true, false, ""},
		{"one side no fill", "FIXED", "P", msTime(t, date+" 08:00:00"), nil, false, false, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := evaluateManualLengkapi(date, tc.pattern, tc.external, tc.in, tc.out, tc.raw, day, tc.fill)
			if got.ReviewStatus != tc.want {
				t.Fatalf("status = %q, want %q", got.ReviewStatus, tc.want)
			}
		})
	}
}

func TestEvaluateManualLengkapiFill(t *testing.T) {
	const date = "2026-11-01"
	day := &rosterRow{ShiftWorkStart: msNS("08:00:00"), ShiftWorkEnd: msNS("17:00:00")}

	got := evaluateManualLengkapi(date, "FIXED", "P", msTime(t, date+" 07:55:00"), nil, false, day, true)
	if !got.FilledOut || got.ReviewStatus != "lengkap" || got.CheckOut == nil ||
		got.CheckOut.Format("2006-01-02 15:04") != date+" 17:00" {
		t.Fatalf("fill out = %+v, want check_out %s 17:00", got, date)
	}

	got = evaluateManualLengkapi(date, "FIXED", "P", nil, msTime(t, date+" 17:05:00"), false, day, true)
	if !got.FilledIn || got.ReviewStatus != "lengkap" || got.CheckIn == nil ||
		got.CheckIn.Format("2006-01-02 15:04") != date+" 08:00" {
		t.Fatalf("fill in = %+v, want check_in %s 08:00", got, date)
	}

	night := &rosterRow{ShiftWorkStart: msNS("22:00:00"), ShiftWorkEnd: msNS("06:00:00"), IsOvernight: true}
	got = evaluateManualLengkapi(date, "SHIFT", "P", msTime(t, date+" 22:05:00"), nil, false, night, true)
	if got.CheckOut == nil || got.CheckOut.Format("2006-01-02 15:04") != "2026-11-02 06:00" {
		t.Fatalf("overnight fill = %+v, want check_out 2026-11-02 06:00", got)
	}

	zero := &rosterRow{ShiftWorkStart: msNS("08:00:00"), ShiftWorkEnd: msNS("00:00:00")}
	got = evaluateManualLengkapi(date, "FIXED", "P", msTime(t, date+" 08:00:00"), nil, false, zero, true)
	if got.FilledOut || got.ReviewStatus != "" {
		t.Fatalf("00:00:00 fill = %+v, want no fill", got)
	}

	got = evaluateManualLengkapi(date, "FIXED", "P", msTime(t, date+" 20:00:00"), nil, false, day, true)
	if got.FilledOut || got.ReviewStatus != "" {
		t.Fatalf("incoherent fill = %+v, want no fill", got)
	}
}

func TestManualRawScans(t *testing.T) {
	if !manualRawScans(map[string]any{"all_logs": []any{map[string]any{"raw_log_id": float64(1)}}}) {
		t.Fatal("all_logs must count as raw scans")
	}
	if !manualRawScans(map[string]any{"raw_logs": []any{map[string]any{}}}) {
		t.Fatal("raw_logs must count as raw scans")
	}
	if manualRawScans(map[string]any{"raw_logs": []any{}, "window_logs": []any{}, "all_logs": []any{}}) {
		t.Fatal("empty arrays must not count as raw scans")
	}
}
