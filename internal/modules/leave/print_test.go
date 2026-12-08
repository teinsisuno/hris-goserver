package leave

import "testing"

func ptrFloat(v float64) *float64 { return &v }

func TestPrintSisaInfoDecrementUsesTypeNameAndBalance(t *testing.T) {
	typ := &LeaveType{Name: "Cuti Tahunan", BalanceType: "decrement"}

	label, value := printSisaInfo(typ, ptrFloat(12))

	if label != "Sisa Cuti Tahunan" {
		t.Fatalf("label = %q, want %q", label, "Sisa Cuti Tahunan")
	}
	if value != "12" {
		t.Fatalf("value = %q, want %q", value, "12")
	}
}

func TestPrintSisaInfoNoneBalanceShowsNone(t *testing.T) {
	typ := &LeaveType{Name: "Cuti Sakit", BalanceType: "none"}

	label, value := printSisaInfo(typ, ptrFloat(0))

	if label != "Sisa Cuti Sakit" {
		t.Fatalf("label = %q, want %q", label, "Sisa Cuti Sakit")
	}
	if value != "none" {
		t.Fatalf("value = %q, want %q", value, "none")
	}
}

func TestPrintSisaInfoIncrementBalanceShowsNone(t *testing.T) {
	typ := &LeaveType{Name: "Cuti Ibadah", BalanceType: "increment"}

	_, value := printSisaInfo(typ, ptrFloat(0))

	if value != "none" {
		t.Fatalf("value = %q, want %q", value, "none")
	}
}

func TestPrintSisaInfoNoneBalanceIgnoresStaleSnapshot(t *testing.T) {
	typ := &LeaveType{Name: "Izin Tidak Masuk", BalanceType: "none"}

	_, value := printSisaInfo(typ, ptrFloat(5))

	if value != "none" {
		t.Fatalf("value = %q, want %q", value, "none")
	}
}

func TestPrintSisaInfoDecrementNilSnapshotIsZero(t *testing.T) {
	typ := &LeaveType{Name: "Cuti Tahunan", BalanceType: "decrement"}

	_, value := printSisaInfo(typ, nil)

	if value != "0" {
		t.Fatalf("value = %q, want %q", value, "0")
	}
}

func TestPrintSisaInfoDecrementKeepsHalfDay(t *testing.T) {
	typ := &LeaveType{Name: "Cuti Tahunan", BalanceType: "decrement"}

	_, value := printSisaInfo(typ, ptrFloat(12.5))

	if value != "12.5" {
		t.Fatalf("value = %q, want %q", value, "12.5")
	}
}
