package supervisor

import "testing"

func TestRecalcAfterRevisi(t *testing.T) {
	row := payrollRow{
		Gaji: 4000000, Tunjangan: 200000, UpahLembur: 100000, PremiHadir: 400000,
		TjMasaKerja: 50000, BpjsTk: 100000, PPh: 0, Cashbon: 0,
	}
	kotor, pblt, bersih := recalcAfterRevisi(row, -25000)
	// kotor = 4,000,000+200,000+100,000+400,000-25,000+50,000 = 4,725,000
	if kotor != 4725000 {
		t.Fatalf("kotor = %v, want 4725000", kotor)
	}
	if bersih != 4625000 || pblt != 0 {
		t.Fatalf("bersih/pblt = %v/%v, want 4625000/0", bersih, pblt)
	}
	kotor, pblt, bersih = recalcAfterRevisi(row, 0)
	if kotor != 4750000 {
		t.Fatalf("kotor = %v, want 4750000", kotor)
	}
	if bersih != 4650000 {
		t.Fatalf("bersih = %v, want 4650000", bersih)
	}
	_ = pblt
}
