package auth

import "testing"

func TestM5ResourceCatalog(t *testing.T) {
	entry, ok := LookupResource("kasbon")
	if !ok {
		t.Fatal("kasbon tidak ada di katalog")
	}
	want := ScopeView | ScopeCreate | ScopeUpdate
	if got := entry.ScopeMask(); got != want {
		t.Fatalf("kasbon ScopeMask = %d, want %d (V+C+U)", got, want)
	}
	if entry.Module != "kasbon" {
		t.Fatalf("kasbon module = %q, want kasbon", entry.Module)
	}
	if entry.Label == "" {
		t.Fatal("kasbon label kosong")
	}
	if entry.AllowDelete {
		t.Fatal("kasbon tidak boleh mengekspos Delete")
	}
}

func TestPermissionScopesM5(t *testing.T) {
	cases := []struct {
		permission string
		resource   string
		want       Scope
	}{
		{"view kasbon", "kasbon", ScopeView},
		{"create kasbon", "kasbon", ScopeCreate},
		{"edit kasbon", "kasbon", ScopeUpdate},
		{"delete kasbon", "kasbon", ScopeDelete},
	}
	for _, c := range cases {
		got := PermissionScopes(c.permission)
		if len(got) != 1 {
			t.Fatalf("%q -> %#v, want one resource", c.permission, got)
		}
		if got[0].Resource != c.resource || got[0].Scope != c.want {
			t.Fatalf("%q -> %#v, want %s=%d", c.permission, got, c.resource, c.want)
		}
	}
}

func TestKasbonProcessPermissionsRetired(t *testing.T) {
	for _, permission := range []string{
		"approve kasbon",
		"disburse kasbon",
		"pay kasbon installments",
		"push kasbon to payroll",
	} {
		if !IsRetiredPermission(permission) {
			t.Errorf("%q harus retired", permission)
		}
		if got := PermissionScopes(permission); len(got) != 0 {
			t.Errorf("%q -> %#v, retired harus kosong", permission, got)
		}
	}
}

func TestSanitizeScopeM5(t *testing.T) {
	got, err := SanitizeScope("kasbon", ScopeAll)
	if err != nil {
		t.Fatal(err)
	}
	if got != ScopeView|ScopeCreate|ScopeUpdate {
		t.Fatalf("kasbon sanitized = %d, want V+C+U", got)
	}

	got, err = SanitizeScope("kasbon", ScopeDelete)
	if err != nil {
		t.Fatal(err)
	}
	if got != 0 {
		t.Fatalf("kasbon delete-only sanitized = %d, want 0", got)
	}
}
