package payroll

import "testing"

func TestBuildGeneratedPeriodsCalendarYear(t *testing.T) {
	items, field, msg := buildGeneratedPeriods(2026, "2026-01-01", "2026-12-31", false)
	if field != "" || msg != "" {
		t.Fatalf("unexpected validation error: %s %s", field, msg)
	}
	if len(items) != 12 {
		t.Fatalf("len = %d, want 12", len(items))
	}
	first := items[0]
	if first.Year != 2026 || first.Month != 1 || first.StartDate != "2026-01-01" || first.EndDate != "2026-01-31" {
		t.Errorf("first = %+v", first)
	}
	if first.Name != "Januari 2026" || first.PeriodCode != "PAY-2026-01" {
		t.Errorf("first name/code = %q %q", first.Name, first.PeriodCode)
	}
	last := items[11]
	if last.Year != 2026 || last.Month != 12 || last.StartDate != "2026-12-01" || last.EndDate != "2026-12-31" {
		t.Errorf("last = %+v", last)
	}
	if last.Name != "Desember 2026" || last.PeriodCode != "PAY-2026-12" {
		t.Errorf("last name/code = %q %q", last.Name, last.PeriodCode)
	}
}

func TestBuildGeneratedPeriodsPayrollCycle26to25(t *testing.T) {
	items, field, msg := buildGeneratedPeriods(2026, "2025-12-26", "2026-12-25", true)
	if field != "" || msg != "" {
		t.Fatalf("unexpected validation error: %s %s", field, msg)
	}
	if len(items) != 12 {
		t.Fatalf("len = %d, want 12", len(items))
	}
	first := items[0]
	if first.Year != 2026 || first.Month != 1 || first.StartDate != "2025-12-26" || first.EndDate != "2026-01-25" {
		t.Errorf("first = %+v", first)
	}
	last := items[11]
	if last.Year != 2026 || last.Month != 12 || last.StartDate != "2026-11-26" || last.EndDate != "2026-12-25" {
		t.Errorf("last = %+v", last)
	}
	for _, item := range items {
		if !item.IsSplit {
			t.Errorf("is_split not propagated for %+v", item)
		}
	}
}

func TestBuildGeneratedPeriodsMonthEndAnchor(t *testing.T) {
	items, field, msg := buildGeneratedPeriods(2026, "2026-01-31", "2026-04-29", false)
	if field != "" || msg != "" {
		t.Fatalf("unexpected validation error: %s %s", field, msg)
	}
	if len(items) != 3 {
		t.Fatalf("len = %d, want 3", len(items))
	}
	want := []struct{ start, end string }{
		{"2026-01-31", "2026-02-27"},
		{"2026-02-28", "2026-03-30"},
		{"2026-03-31", "2026-04-29"},
	}
	for i, w := range want {
		if items[i].StartDate != w.start || items[i].EndDate != w.end {
			t.Errorf("item %d dates = %s..%s, want %s..%s", i, items[i].StartDate, items[i].EndDate, w.start, w.end)
		}
	}
}

func TestBuildGeneratedPeriodsPartialTail(t *testing.T) {
	// Rentang berakhir di tengah siklus: periode terakhir dipotong tanpa
	// bentrok tahun/bulan dengan periode sebelumnya.
	items, field, msg := buildGeneratedPeriods(2026, "2026-01-26", "2026-03-10", false)
	if field != "" || msg != "" {
		t.Fatalf("unexpected validation error: %s %s", field, msg)
	}
	if len(items) != 2 {
		t.Fatalf("len = %d, want 2", len(items))
	}
	if items[0].Year != 2026 || items[0].Month != 2 || items[0].StartDate != "2026-01-26" || items[0].EndDate != "2026-02-25" {
		t.Errorf("item 0 = %+v", items[0])
	}
	if items[1].Year != 2026 || items[1].Month != 3 || items[1].StartDate != "2026-02-26" || items[1].EndDate != "2026-03-10" {
		t.Errorf("item 1 = %+v", items[1])
	}
}

func TestBuildGeneratedPeriodsValidation(t *testing.T) {
	cases := []struct {
		name  string
		year  int
		start string
		end   string
		field string
	}{
		{"bad year", 1800, "2026-01-01", "2026-12-31", "period_year"},
		{"bad start", 2026, "x", "2026-12-31", "start_date"},
		{"bad end", 2026, "2026-01-01", "x", "end_date"},
		{"end before start", 2026, "2026-12-31", "2026-01-01", "end_date"},
		{"year mismatch", 2025, "2026-01-01", "2026-12-31", "period_year"},
	}
	for _, tc := range cases {
		_, field, _ := buildGeneratedPeriods(tc.year, tc.start, tc.end, false)
		if field != tc.field {
			t.Errorf("%s: field = %q, want %q", tc.name, field, tc.field)
		}
	}
}

func TestBuildGeneratedPeriodsCycle25to24(t *testing.T) {
	items, field, msg := buildGeneratedPeriods(2025, "2024-12-25", "2025-12-24", false)
	if field != "" || msg != "" {
		t.Fatalf("unexpected validation error: %s %s", field, msg)
	}
	if len(items) != 12 {
		t.Fatalf("len = %d, want 12", len(items))
	}
	if items[0].Name != "Januari 2025" || items[0].StartDate != "2024-12-25" || items[0].EndDate != "2025-01-24" {
		t.Errorf("first = %+v", items[0])
	}
	if items[11].Name != "Desember 2025" || items[11].StartDate != "2025-11-25" || items[11].EndDate != "2025-12-24" {
		t.Errorf("last = %+v", items[11])
	}
}
