package commissioning

import (
	"testing"

	"hris/internal/auth"
)

func TestFindingAuthorization(t *testing.T) {
	dev := &auth.User{ID: 7, Scopes: map[string]auth.Scope{
		"commissioning_dev": auth.ScopeView | auth.ScopeUpdate,
	}}
	hr := &auth.User{ID: 8, Scopes: map[string]auth.Scope{
		"commissioning_hr": auth.ScopeView | auth.ScopeUpdate,
	}}
	super := &auth.User{ID: 1, IsSuperadmin: true}

	open := Finding{Status: "open", CreatedBy: ptrInt64(7)}
	if !canCreateFinding(dev) || !canCreateFinding(hr) {
		t.Fatal("dev/hr harus bisa membuat temuan")
	}
	if !canTransitionFinding(dev, open, "fixed") {
		t.Fatal("dev harus bisa fixed")
	}
	if canTransitionFinding(hr, open, "fixed") {
		t.Fatal("hr tidak boleh fixed")
	}

	fixed := Finding{Status: "fixed", FixedBy: ptrInt64(7), CreatedBy: ptrInt64(8)}
	if !canTransitionFinding(hr, fixed, "verified") {
		t.Fatal("hr harus bisa verifikasi")
	}
	if canTransitionFinding(dev, fixed, "verified") {
		t.Fatal("dev tidak boleh verifikasi")
	}
	selfFixed := Finding{Status: "fixed", FixedBy: ptrInt64(8), CreatedBy: ptrInt64(7)}
	if canTransitionFinding(hr, selfFixed, "verified") {
		t.Fatal("verifikator tidak boleh orang yang sama dengan yang fixed")
	}
	if !canTransitionFinding(super, selfFixed, "verified") {
		t.Fatal("superadmin boleh verifikasi")
	}
	if canTransitionFinding(dev, fixed, "cancelled") {
		t.Fatal("dev bukan pembuat tidak boleh cancel")
	}
	if !canTransitionFinding(super, fixed, "cancelled") {
		t.Fatal("superadmin boleh cancel")
	}
}

func TestVerifiedFindingIsFinal(t *testing.T) {
	verified := Finding{Status: "verified", CreatedBy: ptrInt64(7)}
	if findingEditable("verified") {
		t.Fatal("temuan verified tidak boleh diedit")
	}
	if canTransitionFinding(&auth.User{ID: 1, IsSuperadmin: true}, verified, "cancelled") {
		t.Fatal("verified tidak boleh dibatalkan, termasuk superadmin")
	}
}

func TestCancelFindingRequiresNote(t *testing.T) {
	if err := validateCancelNote(""); err == nil {
		t.Fatal("cancel tanpa catatan harus ditolak")
	}
	if err := validateCancelNote("duplikat dengan temuan lain"); err != nil {
		t.Fatal(err)
	}
}

func ptrInt64(v int64) *int64 { return &v }
