package supervisor

import "testing"

func TestAllowedRosterUpdate(t *testing.T) {
	got := allowedRosterUpdate(map[string]any{
		"shift_code":      "S",
		"work_hour_start": "14:50",
		"work_hour_end":   "22:50",
		"is_holiday":      true,
		"id":              float64(1),
		"employee_id":     float64(2),
		"bogus":           "x",
	})
	if len(got) != 4 {
		t.Fatalf("allowed = %v", got)
	}
	if got["shift_code"] != "S" || got["is_holiday"] != true {
		t.Fatalf("allowed = %v", got)
	}
	if _, ok := got["id"]; ok {
		t.Fatal("id tidak boleh ikut update")
	}
}

func TestNormalizeTimeHHMM(t *testing.T) {
	if got := normalizeTimeHHMM("14:50:00"); got != "14:50" {
		t.Fatalf("got = %q", got)
	}
	if got := normalizeTimeHHMM(""); got != "" {
		t.Fatalf("got = %q", got)
	}
}
