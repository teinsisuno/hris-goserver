package employeedata

import "testing"

func TestContractAlertKind(t *testing.T) {
	today := "2026-12-05"
	cases := []struct {
		end  string
		kind string
		days int
	}{
		{"2026-12-20", "expiring", 15},
		{"2026-12-05", "expiring", 0},
		{"2026-12-04", "expired", -1},
		{"2026-11-29", "expired", -6},
		{"2026-11-28", "", -7},
		{"2026-12-21", "", 16},
	}
	for _, c := range cases {
		kind, days := contractAlertKind(c.end, today)
		if kind != c.kind || days != c.days {
			t.Errorf("%s: kind=%q days=%d, want %q/%d", c.end, kind, days, c.kind, c.days)
		}
	}
}

func TestContractAlertKindInvalidDate(t *testing.T) {
	if kind, _ := contractAlertKind("bukan-tanggal", "2026-12-05"); kind != "" {
		t.Fatalf("kind = %q, want empty", kind)
	}
}
