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

func TestManualPayrollColumns(t *testing.T) {
	// Periode normal: revisi dan pot_bank dari kolom manual member.
	revisi, pph, potongan := manualPayrollColumns(false, "", 1000, 200, -50000, 75000)
	if revisi != -50000 || pph != 1000 || potongan != 75000 {
		t.Fatalf("normal = (%v,%v,%v), want (-50000,1000,75000)", revisi, pph, potongan)
	}
	// Split segmen A: kolom manual member; PPh/potongan komponen tidak diulang.
	revisi, pph, potongan = manualPayrollColumns(true, "A", 1000, 200, -50000, 75000)
	if revisi != -50000 || pph != 0 || potongan != 75000 {
		t.Fatalf("split A = (%v,%v,%v), want (-50000,0,75000)", revisi, pph, potongan)
	}
	// Split segmen A tanpa isian manual: default 0 seperti sebelumnya.
	revisi, pph, potongan = manualPayrollColumns(true, "A", 1000, 200, 0, 0)
	if revisi != 0 || pph != 0 || potongan != 0 {
		t.Fatalf("split A default = (%v,%v,%v), want (0,0,0)", revisi, pph, potongan)
	}
	// Split segmen B: revisi tetap dari kolom manual member; potongan komponen.
	revisi, pph, potongan = manualPayrollColumns(true, "B", 1000, 200, -50000, 75000)
	if revisi != -50000 || pph != 1000 || potongan != 200 {
		t.Fatalf("split B = (%v,%v,%v), want (-50000,1000,200)", revisi, pph, potongan)
	}
}
