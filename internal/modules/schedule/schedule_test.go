package schedule

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestValidDayType(t *testing.T) {
	for _, typ := range []string{"work_day", "half_day", "day_off", "is_sun"} {
		if !isValidDayType(typ) {
			t.Errorf("%s harus valid", typ)
		}
	}
	for _, typ := range []string{"", "WORK_DAY", "holiday", "off"} {
		if isValidDayType(typ) {
			t.Errorf("%s tidak boleh valid", typ)
		}
	}
}

func TestValidHolidayType(t *testing.T) {
	for _, typ := range []string{"Nasional", "Perusahaan", "Cuti Bersama"} {
		if !isValidHolidayType(typ) {
			t.Errorf("%s harus valid", typ)
		}
	}
	for _, typ := range []string{"", "nasional", "Libur"} {
		if isValidHolidayType(typ) {
			t.Errorf("%s tidak boleh valid", typ)
		}
	}
}

func TestLeaveFlags(t *testing.T) {
	cases := []struct {
		category      string
		leave, permit bool
	}{
		{"leave", true, false},
		{"sick", true, false},
		{"special", true, false},
		{"permit", false, true},
		{"", false, false},
		{"other", false, false},
	}
	for _, c := range cases {
		leave, permit := leaveFlags(c.category)
		if leave != c.leave || permit != c.permit {
			t.Errorf("%q -> leave=%v permit=%v, want leave=%v permit=%v",
				c.category, leave, permit, c.leave, c.permit)
		}
	}
}

func TestDateRange(t *testing.T) {
	got := dateRange("2026-01-30", "2026-02-02")
	want := []string{"2026-01-30", "2026-01-31", "2026-02-01", "2026-02-02"}
	if len(got) != len(want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %#v, want %#v", got, want)
		}
	}
	if got := dateRange("2026-02-02", "2026-02-01"); got != nil {
		t.Fatalf("rentang terbalik harus nil, got %#v", got)
	}
}

func TestPickRosterPrefersShiftThenLowestID(t *testing.T) {
	shiftID := int64(9)
	rows := []rosterRow{
		{ID: 3, Date: "2026-01-01"},
		{ID: 5, Date: "2026-01-01", ShiftID: &shiftID},
		{ID: 4, Date: "2026-01-01", ShiftID: &shiftID},
	}
	got := pickRoster(rows)
	if got == nil || got.ID != 4 {
		t.Fatalf("pickRoster = %#v, want id 4", got)
	}

	rows = []rosterRow{
		{ID: 7, Date: "2026-01-01"},
		{ID: 2, Date: "2026-01-01"},
	}
	got = pickRoster(rows)
	if got == nil || got.ID != 2 {
		t.Fatalf("pickRoster tanpa shift = %#v, want id 2", got)
	}
}

func TestLatestPatternFromPicks(t *testing.T) {
	p1, p2 := int64(1), int64(2)
	picks := map[string]*rosterRow{
		"2026-01-01": {Date: "2026-01-01", ID: 1, WorkPatternID: &p1},
		"2026-01-02": {Date: "2026-01-02", ID: 2, WorkPatternID: &p2},
		"2026-01-03": {Date: "2026-01-03", ID: 3, WorkPatternID: &p1, IsLeave: true},
	}
	got := latestPatternFromPicks(picks)
	if got == nil || *got != p2 {
		t.Fatalf("latestPatternFromPicks = %#v, want %d", got, p2)
	}
}

func TestRosterImportTemplate(t *testing.T) {
	h := &handler{}
	req := httptest.NewRequest(http.MethodGet, "/api/schedule/roster/import/template?year=2026&month=2", nil)
	rec := httptest.NewRecorder()
	h.rosterImportTemplate(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "text/csv") {
		t.Fatalf("content-type = %q", ct)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "NIP,WP,1,2,3") {
		t.Fatalf("header template tidak sesuai:\n%s", body)
	}
	if strings.Contains(body, ",29,") {
		t.Fatalf("Februari tidak boleh punya kolom 29:\n%s", body)
	}
}
