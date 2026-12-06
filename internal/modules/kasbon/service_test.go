package kasbon

import "testing"

func TestAmountMapKeepsAllRowsAndLastDuplicate(t *testing.T) {
	got := amountMap([]kasbonAmount{
		{EmployeeID: 1, Amount: 100},
		{EmployeeID: 2, Amount: 0},
		{EmployeeID: 1, Amount: 250},
	})
	if len(got) != 2 {
		t.Fatalf("len = %d, want 2", len(got))
	}
	if got[1] != 250 {
		t.Fatalf("employee 1 = %v, want 250 (baris terakhir)", got[1])
	}
	if amount, ok := got[2]; !ok || amount != 0 {
		t.Fatalf("employee 2 = %v (ok=%v), want 0", amount, ok)
	}
}
