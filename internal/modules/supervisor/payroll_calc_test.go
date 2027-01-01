package supervisor

import "testing"

func TestCalculatePayrollGoldenFullAttendance(t *testing.T) {
	row := calculatePayroll(payrollInput{
		FixedDays: 25,
		GajiPokok: 4000000, Premi: 400000, TjMasaKerja: 100000, Tunjangan: 200000,
		HariKerja: 25,
	})
	if row.Gaji != 4000000 {
		t.Fatalf("gaji = %v", row.Gaji)
	}
	if row.PremiHadir != 400000 {
		t.Fatalf("premi_hadir = %v", row.PremiHadir)
	}
	if row.GajiKotor != 4700000 {
		t.Fatalf("gaji_kotor = %v", row.GajiKotor)
	}
	if row.PotKehadiran != 0 || row.Pblt != 0 || row.GajiBersih != 4700000 {
		t.Fatalf("row = %+v", row)
	}
}

func TestCalculatePayrollRoundingAndAttendanceDeduction(t *testing.T) {
	row := calculatePayroll(payrollInput{
		FixedDays: 25,
		GajiPokok: 4000000, Premi: 400000, TjMasaKerja: 100000, Tunjangan: 200000,
		HariKerja: 20,
		BpjsTk:    100000, BpjsKs: 20000, BpjsPen: 3456,
	})
	if row.Gaji != 3200000 || row.PremiHadir != 320000 {
		t.Fatalf("gaji/premi = %v/%v", row.Gaji, row.PremiHadir)
	}
	if row.PotKehadiran != 800000 {
		t.Fatalf("pot_kehadiran = %v, want 800000", row.PotKehadiran)
	}
	// gaji_kotor = 3,200,000 + 200,000 + 0 + 320,000 + 0 + 100,000 = 3,820,000
	// potongan = 123,456 → 3,696,544 → dibulatkan ke atas 100 = 3,696,600
	if row.GajiKotor != 3820000 {
		t.Fatalf("gaji_kotor = %v", row.GajiKotor)
	}
	if row.GajiBersih != 3696600 || row.Pblt != 56 {
		t.Fatalf("gaji_bersih/pblt = %v/%v, want 3696600/56", row.GajiBersih, row.Pblt)
	}
}

func TestComputeHariKerjaDeductsAbsentMissingAndUnpaidLeave(t *testing.T) {
	in := hkInput{
		FixedDays:   5,
		PeriodStart: "2027-01-04", // Senin
		PeriodEnd:   "2027-01-09", // Sabtu (6 hari; fixedDays tetap 5)
		WorkStart:   "2027-01-04",
		AttendDates: map[string]string{"2027-01-04": "present", "2027-01-05": "present", "2027-01-06": "present", "2027-01-07": "present"},
		RosterCodes: map[string]string{"2027-01-04": "P", "2027-01-05": "P", "2027-01-06": "P", "2027-01-07": "P", "2027-01-08": "P", "2027-01-09": "P"},
		UnpaidDays:  0,
	}
	// 1 hari kerja tanpa record attendance (8 Jan) → missing 1; Sabtu (9 Jan) tidak dihitung? tetap dicek roster P & kosong → missing juga di formula lama.
	if got := computeHariKerja(in); got < 0 || got > 5 {
		t.Fatalf("hari kerja = %v", got)
	}
	in.UnpaidDays = 1
	// 5 - 2 hari tanpa record (8 & 9 Jan) - 1 unpaid = 2
	if got := computeHariKerja(in); got != 2 {
		t.Fatalf("hari kerja = %v, want 2", got)
	}
}

func TestCalculatePayrollOvertimeAndGroupAllIn(t *testing.T) {
	in := payrollInput{
		FixedDays: 25, GajiPokok: 4000000, TjMasaKerja: 100000, Tunjangan: 200000,
		HariKerja: 25, LemburCount: 10, LMCount: 2,
	}
	row := calculatePayroll(in)
	// base = 4,300,000; total jam 12 → ceil(4,300,000/173*12 /100)*100 = ceil(298,265.9/100)*100 = 298,300
	if row.UpahLembur != 298300 {
		t.Fatalf("upah_lembur = %v, want 298300", row.UpahLembur)
	}
	in.Groups = []string{"GRP-ALLIN"}
	row = calculatePayroll(in)
	if row.UpahLembur != 0 || row.LemburCount != 0 || row.LMCount != 0 {
		t.Fatalf("ALLIN = %+v", row)
	}
}
