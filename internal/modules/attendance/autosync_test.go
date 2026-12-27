package attendance

import "testing"

func TestAllowedHariKerja(t *testing.T) {
	for _, v := range []float64{-1, 0, 0.5, 0.75, 1} {
		if !allowedHariKerja(v) {
			t.Errorf("allowedHariKerja(%v) = false, want true", v)
		}
	}
	for _, v := range []float64{-2, -0.5, 0.25, 0.4, 1.5, 2} {
		if allowedHariKerja(v) {
			t.Errorf("allowedHariKerja(%v) = true, want false", v)
		}
	}
}

func TestAutoSyncConfigDefaults(t *testing.T) {
	if !allowedConfigPages["auto-sync"] {
		t.Fatal("allowedConfigPages tidak memuat auto-sync")
	}
	cfg := defaultsFor("auto-sync")
	if cfg == nil {
		t.Fatal("defaultsFor(auto-sync) nil")
	}

	window, ok := cfg["detection_default"].(map[string]any)
	if !ok {
		t.Fatalf("detection_default = %#v, want map", cfg["detection_default"])
	}
	if window["start"] != "05:00:00" || window["end"] != "23:00:00" {
		t.Errorf("detection_default = %v, want 05:00:00-23:00:00", window)
	}
	if got := cfg["display_group_label"]; got != "MANAJEMEN GAJI" {
		t.Errorf("display_group_label = %v, want MANAJEMEN GAJI", got)
	}
	tabs, ok := cfg["display_tabs"].([]any)
	if !ok || len(tabs) != 0 {
		t.Errorf("display_tabs = %#v, want empty slice", cfg["display_tabs"])
	}
	if _, ok := cfg["detection_windows"].(map[string]any); !ok {
		t.Errorf("detection_windows = %#v, want map", cfg["detection_windows"])
	}
	if _, ok := cfg["worktime_templates"].(map[string]any); !ok {
		t.Errorf("worktime_templates = %#v, want map", cfg["worktime_templates"])
	}
	if got := cfg["rounding_tolerance_minutes"]; got != 6 {
		t.Errorf("rounding_tolerance_minutes = %v, want 6", got)
	}
	if got := cfg["worktime_half_day"]; got != false {
		t.Errorf("worktime_half_day = %v, want false", got)
	}
	if got := cfg["worktime_tolerance_minutes"]; got != 0 {
		t.Errorf("worktime_tolerance_minutes = %v, want 0", got)
	}
	if got := cfg["late_tolerance_minutes"]; got != 0 {
		t.Errorf("late_tolerance_minutes = %v, want 0", got)
	}
}
