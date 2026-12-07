package auth

import "testing"

func TestM9ResourceCatalog(t *testing.T) {
	cases := []struct {
		key   string
		want  Scope
		label string
	}{
		{"non_employees", ScopeAll, "Data Non Karyawan"},
		{"non_employee_income", ScopeAll, "PPh Non Karyawan"},
		{"non_employee_report", ScopeView, "Laporan PPh Non Karyawan"},
		{"non_employee_export", ScopeView, "Ekspor PPh Non Karyawan"},
	}
	for _, c := range cases {
		entry, ok := LookupResource(c.key)
		if !ok {
			t.Fatalf("%s tidak ada di katalog", c.key)
		}
		if got := entry.ScopeMask(); got != c.want {
			t.Errorf("%s ScopeMask = %d, want %d", c.key, got, c.want)
		}
		if entry.Module != "nonemployee" {
			t.Errorf("%s module = %q, want nonemployee", c.key, entry.Module)
		}
		if entry.Label != c.label {
			t.Errorf("%s label = %q, want %q", c.key, entry.Label, c.label)
		}
	}
}

func TestPermissionScopesM9(t *testing.T) {
	cases := []struct {
		permission string
		resource   string
		want       Scope
	}{
		{"manage non employees", "non_employees", ScopeAll},
		{"manage non employee pph data", "non_employee_income", ScopeAll},
		{"export non employee pph", "non_employee_export", ScopeView},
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

func TestPermissionScopesM9ViewNonEmployees(t *testing.T) {
	got := PermissionScopes("view non employees")
	want := map[string]Scope{
		"non_employees":       ScopeView,
		"non_employee_income": ScopeView,
		"non_employee_report": ScopeView,
	}
	if len(got) != len(want) {
		t.Fatalf("view non employees -> %#v, want three resources", got)
	}
	for _, entry := range got {
		if want[entry.Resource] != entry.Scope {
			t.Fatalf("view non employees -> %#v, want %#v", got, want)
		}
	}
}

func TestSanitizeScopeM9(t *testing.T) {
	got, err := SanitizeScope("non_employee_report", ScopeAll)
	if err != nil {
		t.Fatal(err)
	}
	if got != ScopeView {
		t.Fatalf("non_employee_report sanitized = %d, want V", got)
	}

	got, err = SanitizeScope("non_employee_export", ScopeAll)
	if err != nil {
		t.Fatal(err)
	}
	if got != ScopeView {
		t.Fatalf("non_employee_export sanitized = %d, want V", got)
	}
}
