package payroll

import "testing"

func TestValidPayrollSections(t *testing.T) {
	if !validPayrollSections(map[string]any{"A": []any{"ALL IN"}}) {
		t.Fatal("map section valid seharusnya diterima")
	}
	if validPayrollSections(map[string]any{}) {
		t.Fatal("sections kosong harus ditolak")
	}
	if validPayrollSections(map[string]any{"A": []any{}}) {
		t.Fatal("section tanpa kode harus ditolak")
	}
	if !validPayrollSections(map[string]any{"A": []any{}, "B": []any{"ALL IN"}}) {
		t.Fatal("section kosong sementara harus diterima bila ada grup lain")
	}
	if !validPayrollSections([]any{map[string]any{"key": "A", "codes": []any{"ALL IN"}}}) {
		t.Fatal("list section valid seharusnya diterima")
	}
}
