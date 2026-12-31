package supervisor

import "testing"

func TestSummarizeAttendance(t *testing.T) {
	rows := []attDailyRow{
		{EmployeeID: 1, EmployeeCode: "E1", Name: "Budi", Date: "2027-01-01", Status: "present", Lembur: 120, LM: 0, LateDuration: 10},
		{EmployeeID: 1, EmployeeCode: "E1", Name: "Budi", Date: "2027-01-02", Status: "leave", IzinDuration: 0, SakitDuration: 0},
		{EmployeeID: 1, EmployeeCode: "E1", Name: "Budi", Date: "2027-01-03", Status: "izin", IzinDuration: 1},
		{EmployeeID: 1, EmployeeCode: "E1", Name: "Budi", Date: "2027-01-04", Status: "sakit", SakitDuration: 1},
		{EmployeeID: 1, EmployeeCode: "E1", Name: "Budi", Date: "2027-01-05", Status: "absent"},
		{EmployeeID: 1, EmployeeCode: "E1", Name: "Budi", Date: "2027-01-06", Status: "holiday"},
		{EmployeeID: 1, EmployeeCode: "E1", Name: "Budi", Date: "2027-01-07", Status: "off"},
		{EmployeeID: 1, EmployeeCode: "E1", Name: "Budi", Date: "2027-01-08", Status: "present", Lembur: 180, LM: 60, LateDuration: 5},
	}
	out := summarizeAttendance(rows)
	if len(out) != 1 {
		t.Fatalf("out = %v", out)
	}
	s := out[0]
	if s.Hadir != 2 || s.Cuti != 1 || s.Izin != 1 || s.Sakit != 1 || s.Absen != 1 || s.Libur != 1 || s.Off != 1 {
		t.Fatalf("summary = %+v", s)
	}
	if s.Lembur != 300 || s.LM != 60 || s.LateMinutes != 15 {
		t.Fatalf("summary lembur = %+v", s)
	}
}

func TestValidateAdjustmentScope(t *testing.T) {
	if err := validateAdjustmentScope(2, 2); err != nil {
		t.Fatalf("scope sama harus boleh: %v", err)
	}
	if err := validateAdjustmentScope(2, 3); err == nil {
		t.Fatal("beda work_base harus ditolak")
	}
}
