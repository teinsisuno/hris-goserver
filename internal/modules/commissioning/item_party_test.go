package commissioning

import (
	"testing"

	"hris/internal/auth"
)

func TestCanUpdateParty(t *testing.T) {
	dev := &auth.User{Scopes: map[string]auth.Scope{
		"commissioning_dev": auth.ScopeView | auth.ScopeUpdate,
	}}
	hr := &auth.User{Scopes: map[string]auth.Scope{
		"commissioning_hr": auth.ScopeView | auth.ScopeUpdate,
	}}
	both := &auth.User{Scopes: map[string]auth.Scope{
		"commissioning_dev": auth.ScopeView | auth.ScopeUpdate,
		"commissioning_hr":  auth.ScopeView | auth.ScopeUpdate,
	}}
	super := &auth.User{IsSuperadmin: true}

	if !canUpdateParty(dev, "dev") || canUpdateParty(dev, "hr") {
		t.Fatal("dev hanya boleh party dev")
	}
	if !canUpdateParty(hr, "hr") || canUpdateParty(hr, "dev") {
		t.Fatal("hr hanya boleh party hr")
	}
	if !canUpdateParty(both, "dev") || !canUpdateParty(both, "hr") {
		t.Fatal("user dengan dua scope boleh keduanya")
	}
	if !canUpdateParty(super, "dev") || !canUpdateParty(super, "hr") {
		t.Fatal("superadmin boleh keduanya")
	}
}
