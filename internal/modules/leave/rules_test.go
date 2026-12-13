package leave

import "testing"

func mustDate(t *testing.T, s string) Date {
	t.Helper()
	d, ok := parseDate(s)
	if !ok {
		t.Fatalf("invalid date %q", s)
	}
	return Date{Time: d}
}

func TestAssertAllowedRejectsZeroDays(t *testing.T) {
	typ := &LeaveType{Name: "CT", BalanceType: "none", Policy: &LeavePolicy{}}
	period := &LeavePeriod{StartDate: mustDate(t, "2099-01-01"), EndDate: mustDate(t, "2099-12-31")}
	svc := &RuleService{settings: &LeaveSettings{values: map[string]any{}}}
	v := svc.AssertAllowed(typ, 1, period, "2099-01-01", "2099-01-01", 0, true, nil, true, true)
	if len(v) == 0 || v[0].Rule != "no_working_days" {
		t.Fatalf("violations = %#v, want no_working_days", v)
	}
}

func TestAssertAllowedRequiresAttachment(t *testing.T) {
	typ := &LeaveType{Name: "SKT", BalanceType: "none", IsActive: true, ApplicableGender: "all", RequiresAttachment: true, Policy: &LeavePolicy{}}
	period := &LeavePeriod{StartDate: mustDate(t, "2099-01-01"), EndDate: mustDate(t, "2099-12-31")}
	svc := &RuleService{settings: &LeaveSettings{values: map[string]any{}}}
	v := svc.AssertAllowed(typ, 1, period, "2099-01-01", "2099-01-01", 1, false, nil, true, true)
	if len(v) == 0 || v[0].Rule != "attachment" {
		t.Fatalf("violations = %#v, want attachment", v)
	}
	v = svc.AssertAllowed(typ, 1, period, "2099-01-01", "2099-01-01", 1, true, nil, true, true)
	for _, violation := range v {
		if violation.Rule == "attachment" {
			t.Fatalf("attachment violation with document: %#v", v)
		}
	}
}

// Setting global "Lampiran wajib secara bawaan" hanya boleh berlaku untuk
// Cuti Sakit (SKT). Jenis cuti lain tidak boleh ikut diwajibkan lampiran.
func TestGlobalAttachmentSettingOnlyAppliesToSickType(t *testing.T) {
	period := &LeavePeriod{StartDate: mustDate(t, "2099-01-01"), EndDate: mustDate(t, "2099-12-31")}
	svc := &RuleService{settings: &LeaveSettings{values: map[string]any{"attachment_required_by_default": true}}}

	ct := &LeaveType{Code: "CT", Name: "Cuti Tahunan", BalanceType: "none", IsActive: true, ApplicableGender: "all", Policy: &LeavePolicy{}}
	for _, violation := range svc.AssertAllowed(ct, 1, period, "2099-01-01", "2099-01-01", 1, false, nil, true, true) {
		if violation.Rule == "attachment" {
			t.Fatalf("CT tidak boleh diwajibkan lampiran: %#v", violation)
		}
	}

	skt := &LeaveType{Code: "SKT", Name: "Cuti Sakit", BalanceType: "increment", IsActive: true, ApplicableGender: "all", Policy: &LeavePolicy{}}
	found := false
	for _, violation := range svc.AssertAllowed(skt, 1, period, "2099-01-01", "2099-01-01", 1, false, nil, true, true) {
		if violation.Rule == "attachment" {
			found = true
		}
	}
	if !found {
		t.Fatal("SKT harus tetap diwajibkan lampiran saat setting global menyala")
	}
}

func TestPeriodCoversRangeRejectsPartialOverlap(t *testing.T) {
	period := &LeavePeriod{
		StartDate: mustDate(t, "2026-01-01"),
		EndDate:   mustDate(t, "2026-12-31"),
	}
	if periodCoversRange(period, mustDate(t, "2025-12-28"), mustDate(t, "2026-01-02")) {
		t.Fatal("rentang yang mulai di luar periode harus ditolak")
	}
	if periodCoversRange(period, mustDate(t, "2026-12-28"), mustDate(t, "2027-01-02")) {
		t.Fatal("rentang yang berakhir di luar periode harus ditolak")
	}
	if !periodCoversRange(period, mustDate(t, "2026-01-01"), mustDate(t, "2026-12-31")) {
		t.Fatal("rentang yang seluruhnya di dalam periode harus diterima")
	}
}
