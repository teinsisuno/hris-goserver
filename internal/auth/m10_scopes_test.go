package auth

import "testing"

func TestM10ResourceCatalog(t *testing.T) {
	cases := []struct {
		key   string
		want  Scope
		label string
	}{
		{"pph_roster", ScopeAll, "PPh Karyawan"},
		{"pph_configs", ScopeAll, "Konfigurasi PPh"},
		{"pph_report", ScopeView, "Laporan Pajak Tahunan"},
		{"pph_export", ScopeView, "Ekspor PPh"},
	}
	for _, c := range cases {
		entry, ok := LookupResource(c.key)
		if !ok {
			t.Fatalf("%s tidak ada di katalog", c.key)
		}
		if got := entry.ScopeMask(); got != c.want {
			t.Errorf("%s ScopeMask = %d, want %d", c.key, got, c.want)
		}
		if entry.Module != "pph" {
			t.Errorf("%s module = %q, want pph", c.key, entry.Module)
		}
		if entry.Label != c.label {
			t.Errorf("%s label = %q, want %q", c.key, entry.Label, c.label)
		}
	}
}

func TestPermissionScopesM10(t *testing.T) {
	cases := []struct {
		permission string
		resource   string
		want       Scope
	}{
		{"manage pph data", "pph_roster", ScopeUpdate | ScopeDelete},
		{"generate pph", "pph_roster", ScopeCreate | ScopeUpdate},
		{"export pph", "pph_export", ScopeView},
		{"manage pph configs", "pph_configs", ScopeAll},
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

func TestPermissionScopesM10ViewPph(t *testing.T) {
	got := PermissionScopes("view pph")
	want := map[string]Scope{
		"pph_roster":  ScopeView,
		"pph_report":  ScopeView,
		"pph_configs": ScopeView,
	}
	if len(got) != len(want) {
		t.Fatalf("view pph -> %#v, want three resources", got)
	}
	for _, entry := range got {
		if want[entry.Resource] != entry.Scope {
			t.Fatalf("view pph -> %#v, want %#v", got, want)
		}
	}
}

func TestSanitizeScopeM10(t *testing.T) {
	for _, resource := range []string{"pph_report", "pph_export"} {
		got, err := SanitizeScope(resource, ScopeAll)
		if err != nil {
			t.Fatal(err)
		}
		if got != ScopeView {
			t.Fatalf("%s sanitized = %d, want V", resource, got)
		}
	}
}
