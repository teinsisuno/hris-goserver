package attendance

import (
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
)

func bulkTime(date, hhmm string) sql.NullTime {
	if hhmm == "" {
		return sql.NullTime{}
	}
	t, err := time.ParseInLocation("2006-01-02 15:04", date+" "+hhmm, time.Local)
	if err != nil {
		panic(err)
	}
	return sql.NullTime{Time: t, Valid: true}
}

func bulkSchedule(v string) sql.NullString {
	return sql.NullString{String: v, Valid: v != ""}
}

func bulkRow(emp int64, date, in, out, status, review string) prepareRow {
	return prepareRow{
		EmployeeID:   emp,
		Date:         date,
		CheckIn:      bulkTime(date, in),
		CheckOut:     bulkTime(date, out),
		Status:       status,
		ReviewStatus: review,
	}
}

func bulkFacts() *auditFacts {
	return &auditFacts{
		holidayDates:      map[string]bool{},
		rosterMap:         map[string]*rosterRow{},
		leaveDayMap:       map[string]leaveDay{},
		consecutiveDates:  map[string]bool{},
		excludedEmployees: map[int64]bool{},
		workPatterns:      map[int64]wpattern{},
		timeline:          map[int64][]timelineEntry{},
	}
}

func TestAuditBulkMatchesTidakLengkap(t *testing.T) {
	cases := []struct {
		name string
		row  prepareRow
		want bool
	}{
		{"hanya check_in dengan jadwal keluar", prepareRow{Date: "2026-11-25", CheckIn: bulkTime("2026-11-25", "08:00"), ScheduleOut: bulkSchedule("17:00:00")}, true},
		{"hanya check_out dengan jadwal masuk", prepareRow{Date: "2026-11-25", CheckOut: bulkTime("2026-11-25", "17:00"), ScheduleIn: bulkSchedule("08:00:00")}, true},
		{"hanya check_in tanpa jadwal keluar", prepareRow{CheckIn: bulkTime("2026-11-25", "08:00")}, false},
		{"kedua jam ada", prepareRow{CheckIn: bulkTime("2026-11-25", "08:00"), CheckOut: bulkTime("2026-11-25", "17:00"), ScheduleIn: bulkSchedule("08:00:00"), ScheduleOut: bulkSchedule("17:00:00")}, false},
		{"kedua jam kosong", prepareRow{ScheduleIn: bulkSchedule("08:00:00"), ScheduleOut: bulkSchedule("17:00:00")}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := auditBulkMatches(auditBulkTidakLengkap, c.row, bulkFacts()); got != c.want {
				t.Fatalf("got %v want %v", got, c.want)
			}
		})
	}
}

func TestAuditBulkMatchesPerhatian(t *testing.T) {
	weekday := "2026-11-25" // Rabu
	sunday := "2026-11-29"
	facts := bulkFacts()
	facts.holidayDates["2026-11-26"] = true
	facts.leaveDayMap["7|2026-11-27"] = leaveDay{EmployeeID: 7, Date: "2026-11-27", Code: "cuti", Portion: 1}
	facts.rosterMap["8_2026-11-25"] = &rosterRow{EmployeeID: 8, Date: weekday, IsSun: true}

	cases := []struct {
		name  string
		row   prepareRow
		facts *auditFacts
		want  bool
	}{
		{"absen hari kerja", bulkRow(9, weekday, "", "", "absent", "perhatian"), facts, true},
		{"hari minggu", bulkRow(9, sunday, "", "", "absent", "perhatian"), facts, false},
		{"hari libur", bulkRow(9, "2026-11-26", "", "", "absent", "perhatian"), facts, false},
		{"hari cuti", bulkRow(7, "2026-11-27", "", "", "absent", "perhatian"), facts, false},
		{"roster is_sun", bulkRow(8, weekday, "", "", "absent", "perhatian"), facts, false},
		{"status bukan absen", bulkRow(9, weekday, "", "", "hadir", "perhatian"), facts, false},
		{"review bukan perhatian", bulkRow(9, weekday, "", "", "absent", "over_hour"), facts, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := auditBulkMatches(auditBulkPerhatian, c.row, c.facts); got != c.want {
				t.Fatalf("got %v want %v", got, c.want)
			}
		})
	}
}

func TestAuditBulkMatchesDurationActions(t *testing.T) {
	over := func(in, out string) prepareRow {
		return bulkRow(1, "2026-11-25", in, out, "hadir", "over_hour")
	}
	under := func(in, out string) prepareRow {
		return bulkRow(1, "2026-11-25", in, out, "hadir", "under_hour")
	}

	cases := []struct {
		name   string
		action string
		row    prepareRow
		want   bool
	}{
		{"over 14:59 cocok", auditBulkOverHour, over("08:00", "22:59"), true},
		{"over tepat 15 jam tidak cocok", auditBulkOverHour, over("08:00", "23:00"), false},
		{"over 15:01 tidak cocok", auditBulkOverHour, over("08:00", "23:01"), false},
		{"over overnight 14 jam cocok", auditBulkOverHour, over("20:00", "10:00"), true},
		{"over tanpa check_out tidak cocok", auditBulkOverHour, bulkRow(1, "2026-11-25", "08:00", "", "hadir", "over_hour"), false},
		{"under 6:01 cocok", auditBulkUnderHour, under("06:00", "12:01"), true},
		{"under tepat 6 jam tidak cocok", auditBulkUnderHour, under("06:00", "12:00"), false},
		{"under 5:59 tidak cocok", auditBulkUnderHour, under("06:00", "11:59"), false},
		{"under overnight 8 jam cocok", auditBulkUnderHour, under("22:00", "06:00"), true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := auditBulkMatches(c.action, c.row, bulkFacts()); got != c.want {
				t.Fatalf("got %v want %v", got, c.want)
			}
		})
	}
}

func TestAuditBulkPlan(t *testing.T) {
	h := &handler{}
	facts := bulkFacts()

	t.Run("isi check_out dari jadwal dan hitung ulang", func(t *testing.T) {
		p := bulkRow(1, "2026-11-25", "08:00", "", "hadir", "tidak_lengkap")
		p.ScheduleOut = bulkSchedule("17:00:00")
		changes := auditBulkPlan(h, auditBulkTidakLengkap, []prepareRow{p}, facts)
		if len(changes) != 1 {
			t.Fatalf("changes = %d, want 1", len(changes))
		}
		if got := toString(changes[0].Sets["check_out"]); got != "2026-11-25 17:00:00" {
			t.Fatalf("check_out = %q", got)
		}
		if got := toString(changes[0].Sets["review_status"]); got != "lengkap" {
			t.Fatalf("review_status = %q, want lengkap", got)
		}
	})

	t.Run("isi check_in dari jadwal", func(t *testing.T) {
		p := bulkRow(1, "2026-11-25", "", "17:00", "hadir", "tidak_lengkap")
		p.ScheduleIn = bulkSchedule("08:00:00")
		changes := auditBulkPlan(h, auditBulkTidakLengkap, []prepareRow{p}, facts)
		if len(changes) != 1 || toString(changes[0].Sets["check_in"]) != "2026-11-25 08:00:00" {
			t.Fatalf("changes = %+v", changes)
		}
	})

	t.Run("baris terkunci dilewati", func(t *testing.T) {
		p := bulkRow(1, "2026-11-25", "08:00", "", "hadir", "tidak_lengkap")
		p.ScheduleOut = bulkSchedule("17:00:00")
		p.IsLocked = true
		if changes := auditBulkPlan(h, auditBulkTidakLengkap, []prepareRow{p}, facts); len(changes) != 0 {
			t.Fatalf("changes = %+v, want none", changes)
		}
	})

	t.Run("perhatian jadi lengkap", func(t *testing.T) {
		p := bulkRow(9, "2026-11-25", "", "", "absent", "perhatian")
		changes := auditBulkPlan(h, auditBulkPerhatian, []prepareRow{p}, facts)
		if len(changes) != 1 || toString(changes[0].Sets["review_status"]) != "lengkap" {
			t.Fatalf("changes = %+v", changes)
		}
	})

	t.Run("over hour 10 jam jadi lengkap, hampir 16 jam tidak", func(t *testing.T) {
		short := bulkRow(1, "2026-11-25", "08:00", "18:00", "hadir", "over_hour")
		long := bulkRow(1, "2026-11-25", "08:00", "23:59", "hadir", "over_hour")
		changes := auditBulkPlan(h, auditBulkOverHour, []prepareRow{short, long}, facts)
		if len(changes) != 1 || changes[0].ID != short.ID {
			t.Fatalf("changes = %+v", changes)
		}
	})

	t.Run("invalid action tidak cocok", func(t *testing.T) {
		if auditBulkValidAction("bogus") {
			t.Fatal("bogus should be invalid")
		}
	})
}

func TestResolveAuditScopeRequiresFallback(t *testing.T) {
	h := &handler{}
	if _, errs := h.resolveAuditScope("missing-audit-id", nil); len(errs) == 0 {
		t.Fatal("expected validation error when session and fallback are missing")
	}
}

func TestAuditBulkFillTimesSkipsZeroSchedule(t *testing.T) {
	cases := []struct {
		name string
		row  prepareRow
	}{
		{"schedule_out 00:00:00", prepareRow{Date: "2026-11-25", CheckIn: bulkTime("2026-11-25", "08:00"), ScheduleOut: bulkSchedule("00:00:00")}},
		{"schedule_in 00:00:00", prepareRow{Date: "2026-11-25", CheckOut: bulkTime("2026-11-25", "17:00"), ScheduleIn: bulkSchedule("00:00:00")}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if in, out := auditBulkFillTimes(c.row, bulkFacts()); in != nil || out != nil {
				t.Fatalf("filled zero schedule: in=%v out=%v", in, out)
			}
			if auditBulkMatches(auditBulkTidakLengkap, c.row, bulkFacts()) {
				t.Fatal("zero schedule should not match")
			}
		})
	}
}

func TestApplyAuditBulkChangesCountsSuccessesAndStopsOnError(t *testing.T) {
	changes := []auditBulkChange{{ID: 1}, {ID: 2}, {ID: 3}}

	t.Run("all succeed", func(t *testing.T) {
		seen := []int64{}
		updated, err := applyAuditBulkChanges(changes, func(c auditBulkChange) error {
			seen = append(seen, c.ID)
			return nil
		})
		if err != nil || updated != 3 || len(seen) != 3 {
			t.Fatalf("updated=%d err=%v seen=%v", updated, err, seen)
		}
	})

	t.Run("stops at first error", func(t *testing.T) {
		seen := []int64{}
		boom := errors.New("boom")
		updated, err := applyAuditBulkChanges(changes, func(c auditBulkChange) error {
			seen = append(seen, c.ID)
			if c.ID == 2 {
				return boom
			}
			return nil
		})
		if !errors.Is(err, boom) || updated != 1 || len(seen) != 2 {
			t.Fatalf("updated=%d err=%v seen=%v", updated, err, seen)
		}
	})
}

func TestAuditBulkPreviewRejectsInvalidOrMissingScope(t *testing.T) {
	h := &handler{}
	router := chi.NewRouter()
	router.Get("/audit/{auditId}/bulk/preview", h.auditBulkPreview)

	cases := []struct {
		name string
		url  string
	}{
		{"invalid action", "/audit/abc/bulk/preview?action=bogus"},
		{"missing session", "/audit/missing/bulk/preview?action=over_hour"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, c.url, nil)
			rr := httptest.NewRecorder()
			router.ServeHTTP(rr, req)
			if rr.Code != http.StatusUnprocessableEntity {
				t.Fatalf("status = %d, want 422", rr.Code)
			}
		})
	}
}

func TestAuditBulkFillTimesUsesRosterSchedule(t *testing.T) {
	facts := bulkFacts()
	facts.rosterMap["1_2026-11-25"] = &rosterRow{
		EmployeeID:     1,
		Date:           "2026-11-25",
		ShiftWorkStart: sql.NullString{String: "06:30:00", Valid: true},
		ShiftWorkEnd:   sql.NullString{String: "17:00:00", Valid: true},
	}

	t.Run("check_out dari roster", func(t *testing.T) {
		p := bulkRow(1, "2026-11-25", "06:35", "", "hadir", "tidak_lengkap")
		if !auditBulkMatches(auditBulkTidakLengkap, p, facts) {
			t.Fatal("row with roster schedule should match")
		}
		_, out := auditBulkFillTimes(p, facts)
		if out == nil || *out != "2026-11-25 17:00:00" {
			t.Fatalf("check_out = %v", out)
		}
	})

	t.Run("check_in dari roster", func(t *testing.T) {
		p := bulkRow(1, "2026-11-25", "", "17:05", "hadir", "tidak_lengkap")
		in, _ := auditBulkFillTimes(p, facts)
		if in == nil || *in != "2026-11-25 06:30:00" {
			t.Fatalf("check_in = %v", in)
		}
	})

	t.Run("jadwal tersimpan menang atas roster", func(t *testing.T) {
		p := bulkRow(1, "2026-11-25", "06:35", "", "hadir", "tidak_lengkap")
		p.ScheduleOut = bulkSchedule("18:00:00")
		_, out := auditBulkFillTimes(p, facts)
		if out == nil || *out != "2026-11-25 18:00:00" {
			t.Fatalf("check_out = %v", out)
		}
	})

	t.Run("roster 00:00:00 dilewati", func(t *testing.T) {
		zero := bulkFacts()
		zero.rosterMap["1_2026-11-25"] = &rosterRow{
			EmployeeID:     1,
			Date:           "2026-11-25",
			ShiftWorkStart: sql.NullString{String: "00:00:00", Valid: true},
			ShiftWorkEnd:   sql.NullString{String: "00:00:00", Valid: true},
		}
		p := bulkRow(1, "2026-11-25", "06:35", "", "hadir", "tidak_lengkap")
		if in, out := auditBulkFillTimes(p, zero); in != nil || out != nil {
			t.Fatalf("filled zero roster: in=%v out=%v", in, out)
		}
	})
}
