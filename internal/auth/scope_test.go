package auth

import "testing"

func TestPermissionScopeM1(t *testing.T) {
	cases := []struct {
		permission string
		resource   string
		scope      Scope
		ok         bool
	}{
		{"view konstanta", "konstanta", ScopeView, true},
		{"manage konstanta", "konstanta", ScopeAll, true},
		{"view salary_grades", "salary_grades", ScopeView, true},
		{"create salary_grades", "salary_grades", ScopeCreate, true},
		{"edit salary_grades", "salary_grades", ScopeUpdate, true},
		{"delete salary_grades", "salary_grades", ScopeDelete, true},
		{"view settings", "settings", ScopeView, true},
		{"manage page settings", "settings", ScopeView | ScopeUpdate | ScopeDelete, true},
		{"view employees", "employees", ScopeView, true},
		{"sync attendances", "attendances", ScopeCreate, true},
		{"approve leave", "leave", ScopeUpdate, true},
		{"switch application", "dashboard.switch", ScopeView, true},
	}
	for _, c := range cases {
		resource, scope, ok := PermissionScope(c.permission)
		if ok != c.ok || resource != c.resource || scope != c.scope {
			t.Errorf("%q = (%q, %d, %v), want (%q, %d, %v)",
				c.permission, resource, scope, ok, c.resource, c.scope, c.ok)
		}
	}
}

func TestNormalizeScopesDropsWriteWithoutView(t *testing.T) {
	scopes := NormalizeScopes([]string{"edit salary_grades"})
	if len(scopes) != 0 {
		t.Fatalf("edit tanpa view harus dibuang, got %#v", scopes)
	}
}

func TestNormalizeScopesKeepsViewAndUpdate(t *testing.T) {
	scopes := NormalizeScopes([]string{"view salary_grades", "edit salary_grades"})
	want := ScopeView | ScopeUpdate
	if scopes["salary_grades"] != want {
		t.Fatalf("salary_grades = %d, want %d", scopes["salary_grades"], want)
	}
}

func TestNormalizeScopesManagePageSettings(t *testing.T) {
	scopes := NormalizeScopes([]string{"manage page settings"})
	want := ScopeView | ScopeUpdate | ScopeDelete
	if scopes["settings"] != want {
		t.Fatalf("settings = %d, want %d", scopes["settings"], want)
	}
}

func TestNormalizeScopesViewSettings(t *testing.T) {
	scopes := NormalizeScopes([]string{"view settings"})
	if scopes["settings"] != ScopeView {
		t.Fatalf("settings = %d, want V", scopes["settings"])
	}
}

func TestUserCanScope(t *testing.T) {
	u := &User{Scopes: NormalizeScopes([]string{"view settings", "manage page settings"})}
	if !u.CanScope("settings", ScopeView) {
		t.Fatal("view settings harus punya V")
	}
	if !u.CanScope("settings", ScopeUpdate) {
		t.Fatal("manage page settings harus punya U")
	}
	if !u.CanScope("settings", ScopeDelete) {
		t.Fatal("manage page settings harus punya D")
	}
	if u.CanScope("settings", ScopeCreate) {
		t.Fatal("manage page settings tidak memberi C")
	}
}

func TestScopeHas(t *testing.T) {
	s := ScopeView | ScopeUpdate
	if !s.Has(ScopeView) || !s.Has(ScopeUpdate) {
		t.Fatal("scope harus punya V dan U")
	}
	if s.Has(ScopeDelete) {
		t.Fatal("scope tidak boleh punya D")
	}
	if s.Has(0) {
		t.Fatal("scope 0 tidak boleh dianggap punya akses")
	}
}
