package auth

import "testing"

func TestM4ResourceCatalog(t *testing.T) {
	want := map[string]Scope{
		"work_patterns": ScopeAll,
		"shifts":        ScopeAll,
		"calendars":     ScopeAll,
		"rosters":       ScopeView | ScopeCreate | ScopeUpdate,
	}
	for resource, wantMask := range want {
		entry, ok := LookupResource(resource)
		if !ok {
			t.Fatalf("%s tidak ada di katalog", resource)
		}
		if got := entry.ScopeMask(); got != wantMask {
			t.Fatalf("%s ScopeMask = %d, want %d", resource, got, wantMask)
		}
		if entry.Module != "schedule" {
			t.Fatalf("%s module = %q, want schedule", resource, entry.Module)
		}
		if entry.Label == "" {
			t.Fatalf("%s label kosong", resource)
		}
	}
}

func TestPermissionScopesM4(t *testing.T) {
	cases := []struct {
		permission string
		resource   string
		want       Scope
	}{
		{"view work patterns", "work_patterns", ScopeView},
		{"manage work patterns", "work_patterns", ScopeAll},
		{"view shifts", "shifts", ScopeView},
		{"manage shifts", "shifts", ScopeAll},
		{"view calendars", "calendars", ScopeView},
		{"manage calendars", "calendars", ScopeAll},
		{"view rosters", "rosters", ScopeView},
		{"generate rosters", "rosters", ScopeCreate},
		{"import rosters", "rosters", ScopeCreate},
		{"manage rosters", "rosters", ScopeAll},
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

func TestSanitizeScopeM4(t *testing.T) {
	got, err := SanitizeScope("rosters", ScopeAll)
	if err != nil {
		t.Fatal(err)
	}
	if got != ScopeView|ScopeCreate|ScopeUpdate {
		t.Fatalf("rosters sanitized = %d, want V+C+U", got)
	}

	got, err = SanitizeScope("shifts", ScopeAll)
	if err != nil {
		t.Fatal(err)
	}
	if got != ScopeAll {
		t.Fatalf("shifts sanitized = %d, want All", got)
	}
}
