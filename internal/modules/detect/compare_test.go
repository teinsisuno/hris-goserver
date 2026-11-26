package detect

import (
	"database/sql"
	"testing"
	"time"

	"hris/internal/modules/detect/engine"
)

func TestBuildComparisonBestMatchAndExtra(t *testing.T) {
	day := time.Date(2026, 10, 1, 0, 0, 0, 0, time.Local)
	at := func(h int) *time.Time { v := day.Add(time.Duration(h) * time.Hour); return &v }
	sessions := []engine.Session{
		{EmpID: 7, WorkDate: day, Seq: 1, InTime: at(8), OutTime: at(17), Status: engine.StatusNormalPair},
		{EmpID: 7, WorkDate: day, Seq: 2, InTime: at(20), OutTime: at(23), Status: engine.StatusNormalPair},
	}
	prepares := map[string]PrepareTimes{"7|2026-10-01": {EmployeeID: 7, Date: "2026-10-01", CheckIn: sql.NullTime{Time: *at(8), Valid: true}, CheckOut: sql.NullTime{Time: *at(17), Valid: true}}}
	got := BuildComparison(sessions, prepares, 5)
	if len(got) != 2 {
		t.Fatalf("diffs = %+v", got)
	}
	if got[0].Kind != "MATCH" || got[1].Kind != "EXTRA_SESSION" {
		t.Fatalf("kinds = %s, %s", got[0].Kind, got[1].Kind)
	}
}

func TestBuildComparisonOvernightLookback(t *testing.T) {
	day := time.Date(2026, 10, 2, 0, 0, 0, 0, time.Local)
	out := day.Add(6 * time.Hour)
	sessions := []engine.Session{{EmpID: 7, WorkDate: day, Seq: 1, Status: engine.StatusSingleOut, OutTime: &out}}
	prev := time.Date(2026, 10, 1, 0, 0, 0, 0, time.Local)
	prepares := map[string]PrepareTimes{"7|2026-10-01": {EmployeeID: 7, Date: "2026-10-01", CheckIn: sql.NullTime{Time: prev.Add(22 * time.Hour), Valid: true}}}
	got := BuildComparison(sessions, prepares, 5)
	if len(got) != 1 || !got[0].HRLookback {
		t.Fatalf("diff = %+v", got)
	}
}
