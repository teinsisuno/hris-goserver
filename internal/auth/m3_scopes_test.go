package auth

import "testing"

func scopeOf(resources []PermissionResource, resource string) (Scope, bool) {
	for _, r := range resources {
		if r.Resource == resource {
			return r.Scope, true
		}
	}
	return 0, false
}

func TestPermissionScopesM3(t *testing.T) {
	cases := []struct {
		permission string
		want       map[string]Scope
	}{
		{"view employees", map[string]Scope{"employees": ScopeView}},
		{"import employees", map[string]Scope{"employees": ScopeCreate}},
		{"terminate employees", map[string]Scope{"employee_movements": ScopeCreate | ScopeUpdate}},
		{"view employee movements", map[string]Scope{"employee_movements": ScopeView}},
		{"manage employee movements", map[string]Scope{"employee_movements": ScopeAll}},
		{"view employee salaries", map[string]Scope{"employee_salaries": ScopeView}},
		{"edit employee salaries", map[string]Scope{"employee_salaries": ScopeUpdate}},
		{"view employee contracts", map[string]Scope{"employee_contracts": ScopeView}},
		{"view compensations", map[string]Scope{"employee_compensations": ScopeView}},
		{"manage compensations", map[string]Scope{"employee_compensations": ScopeAll}},
		{"manage employee grouping", map[string]Scope{"employee_grouping": ScopeAll}},
		{"view karyawan titipan", map[string]Scope{
			"karyawan_titipan": ScopeView,
			"karyawan_extra":   ScopeView,
		}},
		{"manage karyawan titipan", map[string]Scope{
			"karyawan_titipan": ScopeAll,
			"karyawan_extra":   ScopeAll,
		}},
		{"view employee data", map[string]Scope{"employees": ScopeView}},
	}
	for _, c := range cases {
		got := PermissionScopes(c.permission)
		if len(got) != len(c.want) {
			t.Fatalf("%q -> %#v, want %#v", c.permission, got, c.want)
		}
		for resource, want := range c.want {
			scope, ok := scopeOf(got, resource)
			if !ok || scope != want {
				t.Fatalf("%q -> %#v, want %s=%d", c.permission, got, resource, want)
			}
		}
	}
}

func TestRetiredPermissionM3(t *testing.T) {
	if !IsRetiredPermission("manage employee reserves") {
		t.Fatal("manage employee reserves harus retired")
	}
	if got := PermissionScopes("manage employee reserves"); len(got) != 0 {
		t.Fatalf("retired permission tidak boleh memetakan scope, got %#v", got)
	}
	if IsRetiredPermission("view employees") {
		t.Fatal("view employees bukan retired")
	}
}

func TestLegacyScopesKaryawanTitipanMapsBoth(t *testing.T) {
	got := LegacyScopes([]string{"view karyawan titipan"})
	if got["karyawan_titipan"] != ScopeView {
		t.Fatalf("karyawan_titipan = %d, want V", got["karyawan_titipan"])
	}
	if got["karyawan_extra"] != ScopeView {
		t.Fatalf("karyawan_extra = %d, want V", got["karyawan_extra"])
	}

	got = LegacyScopes([]string{"manage karyawan titipan"})
	if got["karyawan_titipan"] != ScopeAll || got["karyawan_extra"] != ScopeAll {
		t.Fatalf("manage karyawan titipan harus All di dua resource, got %#v", got)
	}
}

func TestM3ResourceCatalog(t *testing.T) {
	want := map[string]Scope{
		"employees":              ScopeAll,
		"employee_movements":     ScopeView | ScopeCreate | ScopeUpdate,
		"employee_salaries":      ScopeView | ScopeCreate | ScopeUpdate,
		"employee_contracts":     ScopeAll,
		"employee_compensations": ScopeAll,
		"employee_grouping":      ScopeAll,
		"karyawan_titipan":       ScopeAll,
		"karyawan_extra":         ScopeAll,
	}
	for resource, wantMask := range want {
		entry, ok := LookupResource(resource)
		if !ok {
			t.Fatalf("%s tidak ada di katalog", resource)
		}
		if got := entry.ScopeMask(); got != wantMask {
			t.Fatalf("%s ScopeMask = %d, want %d", resource, got, wantMask)
		}
		if entry.Module != "employee" {
			t.Fatalf("%s module = %q, want employee", resource, entry.Module)
		}
		if entry.Label == "" {
			t.Fatalf("%s label kosong", resource)
		}
	}
}

func TestSanitizeScopeM3(t *testing.T) {
	got, err := SanitizeScope("employee_movements", ScopeAll)
	if err != nil {
		t.Fatal(err)
	}
	if got != ScopeView|ScopeCreate|ScopeUpdate {
		t.Fatalf("employee_movements sanitized = %d, want V+C+U", got)
	}

	got, err = SanitizeScope("employee_salaries", ScopeAll)
	if err != nil {
		t.Fatal(err)
	}
	if got != ScopeView|ScopeCreate|ScopeUpdate {
		t.Fatalf("employee_salaries sanitized = %d, want V+C+U", got)
	}
}
