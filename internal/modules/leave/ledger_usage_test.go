package leave

import "testing"

func TestUsageAmountByBalanceType(t *testing.T) {
	cases := []struct {
		balance string
		days    float64
		want    float64
		apply   bool
	}{
		{"decrement", 2, -2, true},
		{"increment", 2, 2, true},
		{"none", 2, 0, false},
		{"", 2, 0, false},
	}
	for _, c := range cases {
		got, apply := usageAmount(c.balance, c.days)
		if got != c.want || apply != c.apply {
			t.Fatalf("usageAmount(%q, %v) = (%v, %v), want (%v, %v)", c.balance, c.days, got, apply, c.want, c.apply)
		}
	}
}

func TestReverseUsageAmountByBalanceType(t *testing.T) {
	cases := []struct {
		balance string
		days    float64
		want    float64
		apply   bool
	}{
		{"decrement", 2, 2, true},
		{"increment", 2, -2, true},
		{"none", 2, 0, false},
	}
	for _, c := range cases {
		got, apply := reverseUsageAmount(c.balance, c.days)
		if got != c.want || apply != c.apply {
			t.Fatalf("reverseUsageAmount(%q, %v) = (%v, %v), want (%v, %v)", c.balance, c.days, got, apply, c.want, c.apply)
		}
	}
}

func TestUsageTypeLabelByBalanceType(t *testing.T) {
	if got := usageTypeLabel("decrement"); got != "Pemakaian Cuti" {
		t.Fatalf("decrement label = %q", got)
	}
	if got := usageTypeLabel("increment"); got != "Akumulasi Pemakaian" {
		t.Fatalf("increment label = %q", got)
	}
}
