package db

import "testing"

func TestKonstantaSeedsValid(t *testing.T) {
	want := map[string]int{
		"employment_status": 4, "termination_type": 6, "payroll_cycle": 3,
		"contract_type": 5, "contract_status": 5, "change_reason": 19,
		"salary_change_type": 4,
	}
	got := map[string]int{}
	seen := map[string]bool{}
	colors := map[string]bool{"primary": true, "success": true, "warning": true, "danger": true, "neutral": true, "info": true}
	for _, s := range konstantaSeeds {
		got[s.Grup]++
		key := s.Grup + "\x00" + s.Kode
		if seen[key] {
			t.Errorf("duplikat %s/%s", s.Grup, s.Kode)
		}
		seen[key] = true
		if s.Kode == "" || s.Label == "" || s.Urutan <= 0 || !colors[s.Warna] {
			t.Errorf("baris tidak valid: %+v", s)
		}
		if s.Grup == "shift_external_code" {
			t.Error("shift_external_code tidak boleh ikut seed")
		}
	}
	if !seen["change_reason\x00historical"] {
		t.Error("change_reason/historical tidak ada di seed")
	}
	if len(konstantaSeeds) != 46 {
		t.Errorf("total = %d, want 46", len(konstantaSeeds))
	}
	for grup, n := range want {
		if got[grup] != n {
			t.Errorf("%s = %d, want %d", grup, got[grup], n)
		}
	}
}
