package auth

import "testing"

func TestM8ResourceCatalog(t *testing.T) {
	cases := []struct {
		key   string
		want  Scope
		label string
	}{
		{"bpjs_membership", ScopeView | ScopeUpdate, "Keanggotaan BPJS"},
		{"bpjs_contributions", ScopeView | ScopeCreate, "Iuran BPJS"},
		{"bpjs_configs", ScopeAll, "Konfigurasi BPJS"},
		{"bpjs_export", ScopeView, "Ekspor BPJS"},
	}
	for _, c := range cases {
		entry, ok := LookupResource(c.key)
		if !ok {
			t.Fatalf("%s tidak ada di katalog", c.key)
		}
		if got := entry.ScopeMask(); got != c.want {
			t.Errorf("%s ScopeMask = %d, want %d", c.key, got, c.want)
		}
		if entry.Module != "bpjs" {
			t.Errorf("%s module = %q, want bpjs", c.key, entry.Module)
		}
		if entry.Label != c.label {
			t.Errorf("%s label = %q, want %q", c.key, entry.Label, c.label)
		}
	}
}

func TestPermissionScopesM8(t *testing.T) {
	cases := []struct {
		permission string
		resource   string
		want       Scope
	}{
		{"view employee bpjs", "bpjs_membership", ScopeView},
		{"edit employee bpjs", "bpjs_membership", ScopeUpdate},
		{"generate bpjs contributions", "bpjs_contributions", ScopeCreate},
		{"export bpjs", "bpjs_export", ScopeView},
		{"manage bpjs configs", "bpjs_configs", ScopeAll},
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

func TestPermissionScopesM8ViewBpjs(t *testing.T) {
	got := PermissionScopes("view bpjs")
	want := map[string]Scope{
		"bpjs_contributions": ScopeView,
		"bpjs_configs":       ScopeView,
	}
	if len(got) != len(want) {
		t.Fatalf("view bpjs -> %#v, want two resources", got)
	}
	for _, entry := range got {
		if want[entry.Resource] != entry.Scope {
			t.Fatalf("view bpjs -> %#v, want %#v", got, want)
		}
	}
}

func TestRetiredBpjsPermissionM8(t *testing.T) {
	if !IsRetiredPermission("manage bpjs membership") {
		t.Fatal("manage bpjs membership harus retired")
	}
	if got := PermissionScopes("manage bpjs membership"); len(got) != 0 {
		t.Fatalf("manage bpjs membership -> %#v, want no scopes", got)
	}
}

func TestSanitizeScopeM8(t *testing.T) {
	got, err := SanitizeScope("bpjs_membership", ScopeAll)
	if err != nil {
		t.Fatal(err)
	}
	if got != ScopeView|ScopeUpdate {
		t.Fatalf("bpjs_membership sanitized = %d, want V+U", got)
	}

	got, err = SanitizeScope("bpjs_contributions", ScopeAll)
	if err != nil {
		t.Fatal(err)
	}
	if got != ScopeView|ScopeCreate {
		t.Fatalf("bpjs_contributions sanitized = %d, want V+C", got)
	}

	got, err = SanitizeScope("bpjs_export", ScopeAll)
	if err != nil {
		t.Fatal(err)
	}
	if got != ScopeView {
		t.Fatalf("bpjs_export sanitized = %d, want V", got)
	}
}
