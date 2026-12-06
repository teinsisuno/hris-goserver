package leave

import "testing"

func TestPlanClosePositiveWithCarry(t *testing.T) {
	got := planClose(10, 6, true)
	if got.carry != 6 || got.expiry != 4 {
		t.Fatalf("planClose(10,6,true) = %#v, want carry 6 expiry 4", got)
	}
}

func TestPlanCloseNegativeCarriesDebt(t *testing.T) {
	got := planClose(-3, 0, true)
	if got.carry != -3 || got.expiry != 0 {
		t.Fatalf("planClose(-3,0,true) = %#v, want carry -3 expiry 0", got)
	}
}

func TestPlanCloseAutoCarryOffLeavesBalance(t *testing.T) {
	got := planClose(10, 0, false)
	if got.carry != 0 || got.expiry != 0 {
		t.Fatalf("planClose(10,0,false) = %#v, want no carry/expiry", got)
	}
}

func TestExpireAmountKeepsFreshAccrual(t *testing.T) {
	// Carry entry 5, usage since carry 2, current balance 13 -> expire 3,
	// leaving the 10 fresh days untouched.
	if got := expireAmount(5, 2, 13); got != 3 {
		t.Fatalf("expireAmount(5,2,13) = %v, want 3", got)
	}
	if got := expireAmount(5, 5, 13); got != 0 {
		t.Fatalf("fully consumed carry = %v, want 0", got)
	}
	if got := expireAmount(5, 0, 2); got != 2 {
		t.Fatalf("balance cap = %v, want 2", got)
	}
}

func TestOnlyDecrementConsumesBalance(t *testing.T) {
	if !(&LeaveType{BalanceType: "decrement"}).consumesBalance() {
		t.Fatal("decrement harus consumesBalance")
	}
	for _, typ := range []string{"none", "increment"} {
		if (&LeaveType{BalanceType: typ}).consumesBalance() {
			t.Fatalf("%s tidak boleh consumesBalance", typ)
		}
	}
}
