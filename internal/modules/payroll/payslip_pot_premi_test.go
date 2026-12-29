package payroll

import "testing"

func TestPremiOnly(t *testing.T) {
	if got := premiOnly(2500000, 400000); got != 2100000 {
		t.Fatalf("premiOnly = %v, want 2100000", got)
	}
	if got := premiOnly(100000, 150000); got != 0 {
		t.Fatalf("premiOnly negatif harus 0, got %v", got)
	}
}

func TestPotPremiAmount(t *testing.T) {
	cases := []struct {
		name     string
		premi    float64
		fixed    int
		days     float64
		expected float64
	}{
		{"non split 0.5 + 2 hari", 2500000, 25, 2.5, 250000},
		{"split segmen A 0.5 hari", 2500000, 25, 0.5, 50000},
		{"split segmen B 2 hari", 2500000, 25, 2, 200000},
		{"tanpa potongan", 2500000, 25, 0, 0},
		{"premi nol", 0, 25, 2, 0},
		{"fixed nol", 2500000, 0, 2, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := potPremiAmount(tc.premi, tc.fixed, tc.days); got != tc.expected {
				t.Fatalf("potPremiAmount(%v, %d, %v) = %v, want %v",
					tc.premi, tc.fixed, tc.days, got, tc.expected)
			}
		})
	}
}
