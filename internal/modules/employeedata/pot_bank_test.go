package employeedata

import "testing"

func TestPotBankForBankName(t *testing.T) {
	cases := []struct {
		name         string
		employeeBank string
		defaultBank  string
		want         float64
	}{
		{"sama persis", "UOB", "UOB", 0},
		{"sama case-insensitive", " uob ", "UOB", 0},
		{"beda bank", "BCA", "UOB", 2000},
		{"bank kosong", "", "UOB", 2000},
		{"default bank kosong fallback UOB", "UOB", "", 0},
		{"default custom sama", "Bank Mandiri", "Bank Mandiri", 0},
		{"default custom beda", "BCA", "Bank Mandiri", 2000},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := potBankForBankName(tc.employeeBank, tc.defaultBank); got != tc.want {
				t.Fatalf("potBankForBankName(%q, %q) = %v, want %v", tc.employeeBank, tc.defaultBank, got, tc.want)
			}
		})
	}
}
