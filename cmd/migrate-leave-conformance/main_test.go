package main

import (
	"testing"

	"hris/internal/modules/leave"
)

func fp(v float64) *float64 { return &v }

func TestDiffTypeProducesOnlyRealChanges(t *testing.T) {
	specs := map[string]leave.LeaveTypeSpec{}
	for _, spec := range leave.TargetLeaveTypeSpecs() {
		specs[spec.Code] = spec
	}

	ct := leave.LeaveType{Code: "CT", Name: "Cuti Tahunan", Category: "leave", BalanceType: "decrement",
		IsPaid: true, ApplicableGender: "all", DayCountBasis: "working", MaxDays: fp(12), SortOrder: 8, IsActive: true}
	if changes := diffType(ct, specs["CT"]); len(changes) != 0 {
		t.Fatalf("CT changes = %#v, want none", changes)
	}

	ctm := leave.LeaveType{Code: "CTM", Name: "Cuti Melahirkan", Category: "special", BalanceType: "decrement",
		IsPaid: true, ApplicableGender: "female", DayCountBasis: "calendar", MaxDays: fp(90), IsActive: true}
	changes := diffType(ctm, specs["CTM"])
	want := map[string]bool{"category": true, "balance_type": true, "max_days": true}
	for _, change := range changes {
		delete(want, change.Field)
	}
	if len(want) != 0 {
		t.Fatalf("CTM changes missing fields %v: %#v", want, changes)
	}
}

func TestNegateUsage(t *testing.T) {
	if got := negateUsage(-1); got != 1 {
		t.Fatalf("negateUsage(-1) = %v, want 1", got)
	}
	if got := negateUsage(2); got != 2 {
		t.Fatalf("negateUsage(2) = %v, want 2 (already positive)", got)
	}
}
