package payroll

import "testing"

func TestSnapshotValuesNormalAndManualInsentif(t *testing.T) {
	raw := `{"components":[
		{"code":"GAJI_POKOK","nominal":5000000},
		{"code":"PREMI","nominal":300000},
		{"code":"TUNJANGAN_MASA_KERJA","nominal":50000},
		{"code":"TUNJANGAN","nominal":200000},
		{"code":"INSENTIF","nominal":100000}
	]}`
	values, ok := snapshotValues(raw, "", 0)
	if !ok {
		t.Fatal("snapshot harus terbaca")
	}
	if values["GAJI_POKOK"] != 5000000 || values["PREMI"] != 300000 ||
		values["TUNJANGAN_MASA_KERJA"] != 50000 || values["TUNJANGAN"] != 200000 ||
		values["INSENTIF"] != 100000 {
		t.Fatalf("values tidak sesuai: %#v", values)
	}
	values, ok = snapshotValues(raw, "", 400000)
	if !ok || values["INSENTIF"] != 400000 {
		t.Fatalf("manual insentif harus menang, got ok=%v insentif=%v", ok, values["INSENTIF"])
	}
}

func TestSnapshotValuesSplitPicksSegment(t *testing.T) {
	raw := `{
		"components":[{"code":"GAJI_POKOK","nominal":1000000}],
		"segments":[
			{"key":"A","components":[{"code":"GAJI_POKOK","nominal":2000000},{"code":"PREMI","nominal":100000}]},
			{"key":"B","components":[{"code":"GAJI_POKOK","nominal":3000000},{"code":"PREMI","nominal":200000}]}
		]
	}`
	a, ok := snapshotValues(raw, "A", 0)
	if !ok || a["GAJI_POKOK"] != 2000000 || a["PREMI"] != 100000 {
		t.Fatalf("segmen A = %#v ok=%v", a, ok)
	}
	b, ok := snapshotValues(raw, "B", 0)
	if !ok || b["GAJI_POKOK"] != 3000000 || b["PREMI"] != 200000 {
		t.Fatalf("segmen B = %#v ok=%v", b, ok)
	}
	if _, ok := snapshotValues(raw, "C", 0); ok {
		t.Fatal("segmen tidak dikenal harus fallback (ok=false)")
	}
	if _, ok := snapshotValues("", "", 0); ok {
		t.Fatal("snapshot kosong harus ok=false")
	}
}

func TestLmDisplayRuleLegacyAndConfigured(t *testing.T) {
	legacy := lmDisplayRule{}
	if lm, lmc, lb := legacy.apply([]string{"ALL IN"}, 10, 20, 30); lm != 0 || lmc != 0 || lb != 0 {
		t.Fatalf("legacy ALL IN = (%d,%d,%d), want 0,0,0", lm, lmc, lb)
	}
	if lm, lmc, lb := legacy.apply([]string{"DRIVER"}, 10, 20, 30); lm != 10 || lmc != 20 || lb != 0 {
		t.Fatalf("legacy DRIVER = (%d,%d,%d), want 10,20,0", lm, lmc, lb)
	}
	if lm, lmc, lb := legacy.apply([]string{"JAKARTA"}, 10, 20, 30); lm != 10 || lmc != 20 || lb != 30 {
		t.Fatalf("legacy JAKARTA = (%d,%d,%d), want 10,20,30", lm, lmc, lb)
	}

	rule := lmDisplayRule{
		configured:  true,
		lm:          map[string]bool{"JAKARTA": true},
		lmCount:     map[string]bool{"DRIVER": true},
		lemburCount: map[string]bool{"JAKARTA": true},
	}
	if lm, lmc, lb := rule.apply([]string{"JAKARTA"}, 10, 20, 30); lm != 10 || lmc != 0 || lb != 30 {
		t.Fatalf("configured JAKARTA = (%d,%d,%d), want 10,0,30", lm, lmc, lb)
	}
	if lm, lmc, lb := rule.apply([]string{"DRIVER"}, 10, 20, 30); lm != 0 || lmc != 20 || lb != 0 {
		t.Fatalf("configured DRIVER = (%d,%d,%d), want 0,20,0", lm, lmc, lb)
	}
}
