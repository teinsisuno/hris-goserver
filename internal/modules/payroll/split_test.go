package payroll

import "testing"

func TestSegmentDeductionsOnlyOnSecondSegment(t *testing.T) {
	pph, potongan := segmentDeductions(true, 1000, 200)
	if pph != 0 || potongan != 0 {
		t.Fatalf("segment A deductions = (%v,%v), want 0,0", pph, potongan)
	}
	pph, potongan = segmentDeductions(false, 1000, 200)
	if pph != 1000 || potongan != 200 {
		t.Fatalf("segment B deductions = (%v,%v), want 1000,200", pph, potongan)
	}
}
