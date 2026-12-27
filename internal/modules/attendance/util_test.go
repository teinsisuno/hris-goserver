package attendance

import "testing"

func TestDefaultsForHitungLemburPages(t *testing.T) {
	cases := map[string][]string{
		"hitung-lembur-general":      {"late_tolerance_minutes", "rounding_tolerance_minutes", "max_overtime_minutes", "incentive_group_label", "incentive_by_label"},
		"hitung-lembur-group":        {"source_group_label", "by_label"},
		"hitung-lembur-um-ov":        {"source_group_label", "by_label"},
		"hitung-lembur-kalkulasi-ov": {"rules"},
		"hitung-lembur-rate-um":      {"rates", "technician_rates", "bucket_members"},
	}

	for page, keys := range cases {
		cfg := defaultsFor(page)
		for _, key := range keys {
			if _, ok := cfg[key]; !ok {
				t.Errorf("%s: missing key %q", page, key)
			}
		}
	}
}

func TestDefaultsForRateUmLegacyRates(t *testing.T) {
	cfg := defaultsFor("hitung-lembur-rate-um")

	rates, ok := cfg["rates"].(map[string]any)
	if !ok {
		t.Fatalf("rates is %T, want map[string]any", cfg["rates"])
	}
	allin, ok := rates["ALLIN"].(map[string]any)
	if !ok {
		t.Fatalf("rates.ALLIN is %T, want map[string]any", rates["ALLIN"])
	}
	if got := allin["weekday"]; got != 15000 {
		t.Errorf("ALLIN.weekday = %v, want 15000", got)
	}
	if got := allin["minggu_full"]; got != 200000 {
		t.Errorf("ALLIN.minggu_full = %v, want 200000", got)
	}

	tech, ok := cfg["technician_rates"].(map[string]any)
	if !ok {
		t.Fatalf("technician_rates is %T, want map[string]any", cfg["technician_rates"])
	}
	if got := tech["work_day"]; got != 0 {
		t.Errorf("technician_rates.work_day = %v, want 0", got)
	}
	if got := tech["sabtu"]; got != 100000 {
		t.Errorf("technician_rates.sabtu = %v, want 100000", got)
	}
	if got := tech["minggu"]; got != 200000 {
		t.Errorf("technician_rates.minggu = %v, want 200000", got)
	}

	bucket, ok := cfg["bucket_members"].(map[string]any)
	if !ok {
		t.Fatalf("bucket_members is %T, want map[string]any", cfg["bucket_members"])
	}
	if _, ok := bucket["KASHIFT"]; !ok {
		t.Error("bucket_members.KASHIFT missing")
	}
}

func TestDefaultsForUnknownPage(t *testing.T) {
	if got := len(defaultsFor("nope")); got != 0 {
		t.Errorf("len(defaultsFor(nope)) = %d, want 0", got)
	}
}

func TestDefaultsForRecapDisplayTabs(t *testing.T) {
	cfg := defaultsFor("recap")

	if got := cfg["display_group_label"]; got != "MANAJEMEN GAJI" {
		t.Errorf("display_group_label = %v, want MANAJEMEN GAJI", got)
	}
	if tabs, ok := cfg["display_tabs"].([]any); !ok || len(tabs) != 0 {
		t.Errorf("display_tabs = %#v, want empty []any", cfg["display_tabs"])
	}
	if _, ok := cfg["auto_generate_on_approve"]; !ok {
		t.Error("missing auto_generate_on_approve")
	}
}

func TestDefaultsForAutoSyncAuditMaxWorkHours(t *testing.T) {
	cfg := defaultsFor("auto-sync")

	value, ok := cfg["audit_max_work_hours"]
	if !ok {
		t.Fatal("auto-sync defaults: missing audit_max_work_hours")
	}
	if got := toInt(value); got != 0 {
		t.Fatalf("audit_max_work_hours default = %d, want 0", got)
	}
}
