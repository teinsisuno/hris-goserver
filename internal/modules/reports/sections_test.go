package reports

import "testing"

func TestNormalizeReportSectionsArray(t *testing.T) {
	raw := []any{
		map[string]any{"key": "A", "label": "A. ALL IN", "groups": []any{"ALL IN", "AUTO SPV"}},
		map[string]any{"key": "B", "label": "B. BULANAN", "groups": []any{"JAKARTA"}},
	}
	got := normalizeReportSections(raw, nil)
	if len(got) != 2 {
		t.Fatalf("sections = %d, want 2", len(got))
	}
	if got[0].Key != "A" || got[0].Label != "A. ALL IN" || len(got[0].Groups) != 2 {
		t.Fatalf("section A = %+v", got[0])
	}
}

func TestValidateReportSectionsAllowsEmptySection(t *testing.T) {
	sections := []ReportSection{
		{Key: "A", Label: "A. ALL IN", Groups: []string{"ALL IN"}},
		{Key: "B", Label: "B. KOSONG", Groups: nil},
	}
	if err := validateReportSections(sections); err != nil {
		t.Fatalf("section kosong seharusnya boleh: %v", err)
	}
}

func TestValidateReportSectionsRejectsDuplicateGroup(t *testing.T) {
	sections := []ReportSection{
		{Key: "A", Label: "A", Groups: []string{"ALL IN"}},
		{Key: "B", Label: "B", Groups: []string{"ALL IN"}},
	}
	if err := validateReportSections(sections); err == nil {
		t.Fatal("grup duplikat harus ditolak")
	}
}

func TestSectionPlansFallbackPerGroup(t *testing.T) {
	buckets := []groupBucket{
		{Code: "ALL IN", Label: "GROUP ALL IN", Order: 1},
		{Code: "JAKARTA", Label: "GROUP JAKARTA", Order: 2},
	}
	plans := buildSectionPlans(nil, buckets)
	if len(plans) != 2 {
		t.Fatalf("plans = %d, want 2", len(plans))
	}
	if plans[0].Key != "ALL IN" || plans[0].Label != "A. GROUP ALL IN" {
		t.Fatalf("plan 0 = %+v", plans[0])
	}
}

func TestSectionIsJakarta(t *testing.T) {
	cases := []struct {
		name string
		plan sectionPlan
		want bool
	}{
		{"label jakarta", sectionPlan{Label: "A. GROUP JAKARTA"}, true},
		{"bucket jakarta", sectionPlan{Label: "A", Buckets: []groupBucket{{Code: "JAKARTA"}}}, true},
		{"section campuran", sectionPlan{Label: "A. SEMUA", Buckets: []groupBucket{{Code: "JAKARTA"}, {Code: "ALL IN"}}}, false},
		{"bukan jakarta", sectionPlan{Label: "B. PRODUKSI", Buckets: []groupBucket{{Code: "PRODUKSI"}}}, false},
	}
	for _, tc := range cases {
		if got := sectionIsJakarta(tc.plan); got != tc.want {
			t.Errorf("%s: sectionIsJakarta = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestSectionHidesJam(t *testing.T) {
	cases := []struct {
		name string
		plan sectionPlan
		want bool
	}{
		{"label jakarta", sectionPlan{Label: "Group Jakarta", Buckets: []groupBucket{{Code: "JAKARTA"}}}, true},
		{"bucket jakarta", sectionPlan{Label: "A", Buckets: []groupBucket{{Code: "JAKARTA"}}}, true},
		{"section campuran", sectionPlan{Label: "A. SEMUA", Buckets: []groupBucket{{Code: "JAKARTA"}, {Code: "ALL IN"}}}, false},
		{"bukan jakarta", sectionPlan{Label: "A. PRODUKSI", Buckets: []groupBucket{{Code: "PRODUKSI"}}}, false},
	}
	for _, tc := range cases {
		if got := sectionHidesJam(tc.plan); got != tc.want {
			t.Errorf("%s: sectionHidesJam = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestSectionPlansCustomAndUnplaced(t *testing.T) {
	buckets := []groupBucket{
		{Code: "ALL IN", Label: "ALL IN", Order: 1},
		{Code: "AUTO SPV", Label: "AUTO SPV", Order: 2},
		{Code: "JAKARTA", Label: "JAKARTA", Order: 3},
	}
	sections := []ReportSection{
		{Key: "A", Label: "A. TETAP", Groups: []string{"ALL IN", "AUTO SPV"}},
	}
	plans := buildSectionPlans(sections, buckets)
	if len(plans) != 2 {
		t.Fatalf("plans = %d, want 2", len(plans))
	}
	if plans[0].Key != "A" || len(plans[0].Buckets) != 2 {
		t.Fatalf("plan 0 = %+v", plans[0])
	}
	if plans[1].Key != unplacedSectionKey || len(plans[1].Buckets) != 1 {
		t.Fatalf("plan unplaced = %+v", plans[1])
	}
}
