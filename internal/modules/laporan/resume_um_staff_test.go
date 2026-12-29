package laporan

import "testing"

func TestResumeUmStaffPeriodLabel(t *testing.T) {
	p := &period{Name: "April 2026", StartDate: "2026-03-25", EndDate: "2026-04-24"}
	got := resumeUmStaffPeriodLabel(p)
	want := "RESUME UANG MAKAN & LEMBUR 25 MARET - 24 APRIL 2026"
	if got != want {
		t.Fatalf("period label = %q, want %q", got, want)
	}
}

func TestResumeUmStaffPeriodLabelDifferentYear(t *testing.T) {
	p := &period{Name: "Januari 2027", StartDate: "2026-12-25", EndDate: "2027-01-24"}
	got := resumeUmStaffPeriodLabel(p)
	want := "RESUME UANG MAKAN & LEMBUR 25 DESEMBER 2026 - 24 JANUARI 2027"
	if got != want {
		t.Fatalf("period label = %q, want %q", got, want)
	}
}
