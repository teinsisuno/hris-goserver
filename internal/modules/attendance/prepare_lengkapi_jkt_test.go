package attendance

import (
	"database/sql"
	"testing"
	"time"
)

func jktRoster(start, end string, overnight bool) *rosterRow {
	return &rosterRow{
		ShiftWorkStart: sql.NullString{String: start, Valid: true},
		ShiftWorkEnd:   sql.NullString{String: end, Valid: true},
		IsOvernight:    overnight,
	}
}

func jktRow(status string, in, out *time.Time) prepareRow {
	row := prepareRow{Status: status}
	if in != nil {
		row.CheckIn = sql.NullTime{Time: *in, Valid: true}
	}
	if out != nil {
		row.CheckOut = sql.NullTime{Time: *out, Valid: true}
	}
	return row
}

func jktTime(date, hour string) *time.Time { return parseShiftTime(date, hour) }

func TestEvaluateLengkapiJKT(t *testing.T) {
	const date = "2099-03-02" // Monday
	base := jktFillInput{Date: date, Row: jktRow("absent", nil, nil), Roster: jktRoster("08:00:00", "17:00:00", false)}
	with := func(fn func(*jktFillInput)) jktFillInput {
		in := base
		// Salin roster per kasus: beberapa kasus memutasi field roster.
		if base.Roster != nil {
			r := *base.Roster
			in.Roster = &r
		}
		fn(&in)
		return in
	}

	cases := []struct {
		name       string
		in         jktFillInput
		wantSkip   string
		fillIn     bool
		fillOut    bool
		wantStatus string
	}{
		{"sunday", with(func(i *jktFillInput) { i.IsSunday = true }), "sunday", false, false, ""},
		{"holiday", with(func(i *jktFillInput) { i.IsHoliday = true }), "holiday", false, false, ""},
		{"leave", with(func(i *jktFillInput) { i.IsLeave = true }), "leave", false, false, ""},
		{"locked", with(func(i *jktFillInput) { i.IsLocked = true }), "locked", false, false, ""},
		{"no roster", with(func(i *jktFillInput) { i.Roster = nil }), "no_roster", false, false, ""},
		{"no shift hours", with(func(i *jktFillInput) { i.Roster = jktRoster("00:00:00", "17:00:00", false) }), "no_shift_hours", false, false, ""},
		{"off external L", with(func(i *jktFillInput) { i.Roster.ExternalCode = sql.NullString{String: "L", Valid: true} }), "off", false, false, ""},
		{"dayoff flag", with(func(i *jktFillInput) { i.Roster.IsDayoff = true }), "off", false, false, ""},
		{"status libur", with(func(i *jktFillInput) { i.Row.Status = "libur" }), "off", false, false, ""},
		{"status leave code", with(func(i *jktFillInput) { i.Row.Status = "ct"; i.LeaveCodes = map[string]bool{"ct": true} }), "off", false, false, ""},
		{"both complete", with(func(i *jktFillInput) {
			i.Row = jktRow("hadir", jktTime(date, "08:00:00"), jktTime(date, "17:00:00"))
		}), "complete", false, false, ""},
		{"both missing fills both", base, "", true, true, "hadir"},
		{"only check_in missing", with(func(i *jktFillInput) {
			i.Row = jktRow("hadir", nil, jktTime(date, "17:00:00"))
		}), "", true, false, ""},
		{"only check_out missing", with(func(i *jktFillInput) {
			i.Row = jktRow("hadir", jktTime(date, "08:00:00"), nil)
		}), "", false, true, ""},
		{"lembur status kept", with(func(i *jktFillInput) { i.Row.Status = "lembur" }), "", true, true, ""},
		{"overnight check_out next day", with(func(i *jktFillInput) {
			i.Roster = jktRoster("22:00:00", "06:00:00", true)
		}), "", true, true, "hadir"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := evaluateLengkapiJKT(tc.in)
			if got.SkipReason != tc.wantSkip {
				t.Fatalf("SkipReason = %q, want %q", got.SkipReason, tc.wantSkip)
			}
			if got.FilledIn != tc.fillIn || got.FilledOut != tc.fillOut {
				t.Fatalf("filled = in:%v out:%v, want in:%v out:%v", got.FilledIn, got.FilledOut, tc.fillIn, tc.fillOut)
			}
			if got.Status != tc.wantStatus {
				t.Fatalf("Status = %q, want %q", got.Status, tc.wantStatus)
			}
		})
	}
}

func TestJKTGroupPointing(t *testing.T) {
	label, codes := jktGroupPointing(map[string]any{})
	if label != "" || len(codes) != 0 {
		t.Fatalf("empty config = %q/%v, want empty", label, codes)
	}

	label, codes = jktGroupPointing(map[string]any{
		"lengkapi_jkt_group_label": "  PERHITUNGAN  ",
		"lengkapi_jkt_group_codes": []any{nil, " JAKARTA ", "JAKARTA", "", "PRODUKSI"},
	})
	if label != "PERHITUNGAN" {
		t.Fatalf("label = %q, want PERHITUNGAN", label)
	}
	if len(codes) != 2 || codes[0] != "JAKARTA" || codes[1] != "PRODUKSI" {
		t.Fatalf("codes = %v, want [JAKARTA PRODUKSI]", codes)
	}
}

func TestEvaluateLengkapiJKTValues(t *testing.T) {
	const date = "2099-03-02"

	got := evaluateLengkapiJKT(jktFillInput{
		Date:   date,
		Row:    jktRow("absent", nil, nil),
		Roster: jktRoster("08:00:00", "17:00:00", false),
	})
	if got.CheckIn == nil || got.CheckIn.Format("2006-01-02 15:04:05") != date+" 08:00:00" {
		t.Fatalf("CheckIn = %v", got.CheckIn)
	}
	if got.CheckOut == nil || got.CheckOut.Format("2006-01-02 15:04:05") != date+" 17:00:00" {
		t.Fatalf("CheckOut = %v", got.CheckOut)
	}

	got = evaluateLengkapiJKT(jktFillInput{
		Date:   date,
		Row:    jktRow("absent", nil, nil),
		Roster: jktRoster("22:00:00", "06:00:00", true),
	})
	if got.CheckOut == nil || got.CheckOut.Format("2006-01-02 15:04:05") != "2099-03-03 06:00:00" {
		t.Fatalf("overnight CheckOut = %v", got.CheckOut)
	}
}
