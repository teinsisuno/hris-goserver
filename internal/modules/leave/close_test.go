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
