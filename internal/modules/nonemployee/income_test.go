package nonemployee

import "testing"

func TestValidateIncomeRequiresWorkBase(t *testing.T) {
	h := testHandler()
	v, in := h.validateIncome(map[string]any{
		"non_employee_id": 1,
		"period_id":       10,
	}, nil)
	if len(v["work_base_id"]) == 0 {
		t.Fatal("work_base_id wajib menghasilkan error")
	}
	if in.WorkBaseID != 0 {
		t.Fatalf("WorkBaseID = %d, want 0", in.WorkBaseID)
	}
}

func TestValidateIncomeAcceptsWorkBase(t *testing.T) {
	h := testHandler()
	v, in := h.validateIncome(map[string]any{
		"non_employee_id": 1,
		"period_id":       10,
		"work_base_id":    1,
		"honorarium":      1_000_000,
	}, nil)
	if !v.empty() {
		t.Fatalf("tidak boleh ada error: %v", v)
	}
	if in.WorkBaseID != 1 {
		t.Fatalf("WorkBaseID = %d, want 1", in.WorkBaseID)
	}
}
