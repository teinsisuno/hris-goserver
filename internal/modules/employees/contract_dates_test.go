package employees

import "testing"

func TestContractEndDatePreservesDayOfMonth(t *testing.T) {
	got, err := contractEndDate("2026-10-09", 3)
	if err != nil {
		t.Fatal(err)
	}
	if got != "2027-01-09" {
		t.Fatalf("end = %s, want 2027-01-09", got)
	}
}

func TestContractEndDateClampsToMonthEnd(t *testing.T) {
	cases := []struct {
		start  string
		months int
		want   string
	}{
		{"2026-01-31", 1, "2026-02-28"},
		{"2024-01-31", 1, "2024-02-29"},
		{"2026-03-31", 1, "2026-04-30"},
		{"2026-01-30", 1, "2026-02-28"},
	}
	for _, c := range cases {
		got, err := contractEndDate(c.start, c.months)
		if err != nil {
			t.Fatalf("%s + %d: %v", c.start, c.months, err)
		}
		if got != c.want {
			t.Errorf("%s + %d = %s, want %s", c.start, c.months, got, c.want)
		}
	}
}

func TestContractEndDateRejectsInvalid(t *testing.T) {
	if _, err := contractEndDate("2026-02-30", 1); err == nil {
		t.Fatal("tanggal tidak valid harus ditolak")
	}
	if _, err := contractEndDate("2026-01-01", 0); err == nil {
		t.Fatal("durasi 0 harus ditolak")
	}
}

func TestNextContractStart(t *testing.T) {
	got, err := nextContractStart("2027-01-09")
	if err != nil {
		t.Fatal(err)
	}
	if got != "2027-01-10" {
		t.Fatalf("next start = %s, want 2027-01-10", got)
	}
}
