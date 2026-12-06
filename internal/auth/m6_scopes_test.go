package auth

import "testing"

func TestM6ResourceCatalog(t *testing.T) {
	cases := []struct {
		key   string
		want  Scope
		label string
	}{
		{"leave", ScopeAll, "Cuti"},
		{"leave_types", ScopeAll, "Jenis Cuti"},
		{"leave_settings", ScopeAll, "Kebijakan & Periode Cuti"},
		{"leave_quota", ScopeView | ScopeCreate, "Generate Kuota Cuti"},
	}
	for _, c := range cases {
		entry, ok := LookupResource(c.key)
		if !ok {
			t.Fatalf("%s tidak ada di katalog", c.key)
		}
		if got := entry.ScopeMask(); got != c.want {
			t.Errorf("%s ScopeMask = %d, want %d", c.key, got, c.want)
		}
		if entry.Module != "leave" {
			t.Errorf("%s module = %q, want leave", c.key, entry.Module)
		}
		if entry.Label != c.label {
			t.Errorf("%s label = %q, want %q", c.key, entry.Label, c.label)
		}
	}
}

func TestPermissionScopesM6(t *testing.T) {
	cases := []struct {
		permission string
		resource   string
		want       Scope
	}{
		{"view leave", "leave", ScopeView},
		{"export leave", "leave", ScopeView},
		{"manage leave", "leave", ScopeAll},
		{"approve leave", "leave", ScopeUpdate},
		{"cancel leave", "leave", ScopeUpdate},
		{"generate leave quota", "leave_quota", ScopeCreate},
		{"manage leave types", "leave_types", ScopeAll},
		{"manage leave settings", "leave_settings", ScopeAll},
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

func TestSanitizeScopeM6(t *testing.T) {
	got, err := SanitizeScope("leave_quota", ScopeAll)
	if err != nil {
		t.Fatal(err)
	}
	if got != ScopeView|ScopeCreate {
		t.Fatalf("leave_quota sanitized = %d, want V+C", got)
	}

	got, err = SanitizeScope("leave", ScopeAll)
	if err != nil {
		t.Fatal(err)
	}
	if got != ScopeAll {
		t.Fatalf("leave sanitized = %d, want All", got)
	}
}
