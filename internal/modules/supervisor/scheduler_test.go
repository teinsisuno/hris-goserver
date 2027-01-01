package supervisor

import (
	"database/sql"
	"testing"
	"time"
)

func testPeriod(id int64, start, end string) payPeriod {
	return payPeriod{
		ID:        id,
		StartDate: sql.NullString{String: start, Valid: true},
		EndDate:   sql.NullString{String: end, Valid: true},
	}
}

func TestDueTriggersMidAndEnd(t *testing.T) {
	periods := []payPeriod{testPeriod(7, "2026-12-25", "2027-01-24")}
	bases := []int64{2}

	mid := dueTriggers(time.Date(2027, 1, 9, 10, 0, 0, 0, time.UTC), periods, bases)
	if len(mid) != 1 || mid[0].Kind != "mid" || mid[0].Key != "7:2:mid:2027-01-09" {
		t.Fatalf("mid = %+v", mid)
	}
	end := dueTriggers(time.Date(2027, 1, 24, 10, 0, 0, 0, time.UTC), periods, bases)
	if len(end) != 1 || end[0].Kind != "end" || end[0].Key != "7:2:end:2027-01-24" {
		t.Fatalf("end = %+v", end)
	}
	if got := dueTriggers(time.Date(2027, 1, 10, 10, 0, 0, 0, time.UTC), periods, bases); len(got) != 0 {
		t.Fatalf("tanggal lain = %+v, want kosong", got)
	}
	if mid[0].Key == end[0].Key {
		t.Fatal("key mid dan end harus berbeda")
	}
}

func TestDueTriggersAllWorkBases(t *testing.T) {
	periods := []payPeriod{testPeriod(1, "2027-01-01", "2027-01-11")}
	got := dueTriggers(time.Date(2027, 1, 6, 0, 0, 0, 0, time.UTC), periods, []int64{1, 2})
	if len(got) != 2 {
		t.Fatalf("triggers = %d, want 2", len(got))
	}
	if got[0].WorkBaseID != 1 || got[1].WorkBaseID != 2 {
		t.Fatalf("work base = %+v", got)
	}
}

func TestFilterPendingTriggersSkipsRecordedKeys(t *testing.T) {
	triggers := []syncTrigger{
		{PeriodID: 1, WorkBaseID: 2, Kind: "mid", Key: "1:2:mid:2027-01-09"},
		{PeriodID: 1, WorkBaseID: 2, Kind: "end", Key: "1:2:end:2027-01-24"},
	}
	pending := filterPendingTriggers(triggers, map[string]bool{"1:2:mid:2027-01-09": true})
	if len(pending) != 1 || pending[0].Kind != "end" {
		t.Fatalf("pending = %+v", pending)
	}
}
