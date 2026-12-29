package payroll

import "testing"

func TestInsentifForValues(t *testing.T) {
	values := map[string]float64{"GAJI_POKOK": 4000000, "INSENTIF": 120000}

	if got := insentifForValues(values, 250000); got != 250000 {
		t.Fatalf("manual non-zero harus dipakai, got %v", got)
	}
	if got := insentifForValues(values, 0); got != 120000 {
		t.Fatalf("manual 0 harus jatuh ke hak komponen, got %v", got)
	}
	if got := insentifForValues(map[string]float64{"GAJI_POKOK": 4000000}, 0); got != 0 {
		t.Fatalf("tanpa komponen INSENTIF dan manual 0 harus 0, got %v", got)
	}
}
