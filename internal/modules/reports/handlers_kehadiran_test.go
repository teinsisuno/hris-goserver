package reports

import (
	"testing"

	"hris/internal/httpx"
)

func TestMapAttendanceStatusSakitDanCuti(t *testing.T) {
	cases := []struct {
		status    string
		isHoliday bool
		want      string
	}{
		{"sakit", false, "S"},
		{"sakit", true, "S"},
		{"skt", false, "S"},
		{"SAKIT", false, "S"},
		{"cuti", false, "C"},
		{"CUTI", false, "C"},
		{"ct", false, "C"},
		{"izin", false, "I"},
		{"hadir", false, "H"},
		{"hadir", true, "L"},
	}
	for _, tc := range cases {
		if got := mapAttendanceStatus(tc.status, tc.isHoliday); got != tc.want {
			t.Errorf("mapAttendanceStatus(%q, %v) = %q, want %q", tc.status, tc.isHoliday, got, tc.want)
		}
	}
}

func TestApplyKehadiranRevisiOnlyJakarta(t *testing.T) {
	jakarta := sectionPlan{Label: "A. GROUP JAKARTA"}
	other := sectionPlan{Label: "B. PRODUKSI"}
	rows := []httpx.H{
		{"id": int64(1), "total_uang_makan": 150000.0},
		{"id": int64(2), "total_uang_makan": 50000.0},
		{"id": int64(3), "total_uang_makan": 1000.0},
	}
	revisi := map[int64]float64{1: -25000, 2: 0, 3: 333.333}

	applyKehadiranRevisi(other, rows, revisi)
	if num(rows[0]["total_uang_makan"]) != 150000 || num(rows[2]["total_uang_makan"]) != 1000 {
		t.Fatalf("non-Jakarta section berubah: %+v", rows)
	}

	applyKehadiranRevisi(jakarta, rows, revisi)
	if num(rows[0]["total_uang_makan"]) != 125000 {
		t.Fatalf("negatif revisi = %v, want 125000", rows[0]["total_uang_makan"])
	}
	if num(rows[1]["total_uang_makan"]) != 50000 {
		t.Fatalf("revisi nol = %v, want 50000", rows[1]["total_uang_makan"])
	}
	if num(rows[2]["total_uang_makan"]) != 1333.33 {
		t.Fatalf("revisi desimal = %v, want 1333.33", rows[2]["total_uang_makan"])
	}
}

func TestApplyKehadiranRevisiBucketJakarta(t *testing.T) {
	plan := sectionPlan{Label: "A", Buckets: []groupBucket{{Code: "JAKARTA"}}}
	rows := []httpx.H{{"id": int64(7), "total_uang_makan": 20000.0}}
	applyKehadiranRevisi(plan, rows, map[int64]float64{7: 15000, 99: 999})
	if num(rows[0]["total_uang_makan"]) != 35000 {
		t.Fatalf("bucket Jakarta = %v, want 35000", rows[0]["total_uang_makan"])
	}
}
