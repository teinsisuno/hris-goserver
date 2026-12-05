package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"hris/internal/httpx"
)

func TestPermissionScopeOrgAndDashboard(t *testing.T) {
	cases := []struct {
		permission string
		resource   string
		scope      Scope
		ok         bool
	}{
		{"view companies", "company_profile", ScopeView, true},
		{"manage company profile", "company_profile", ScopeView | ScopeCreate | ScopeUpdate, true},
		{"view work bases", "work_bases", ScopeView, true},
		{"manage work bases", "work_bases", ScopeAll, true},
		{"view departments", "departments", ScopeView, true},
		{"create departments", "departments", ScopeCreate, true},
		{"edit departments", "departments", ScopeUpdate, true},
		{"delete departments", "departments", ScopeDelete, true},
		{"view positions", "positions", ScopeView, true},
		{"manage admins", "admins", ScopeAll, true},
		{"view admin dashboard", "admin.dashboard", ScopeView, true},
		{"view supervisor dashboard", "supervisor.dashboard", ScopeView, true},
		{"switch application", "dashboard.switch", ScopeView, true},
		{"adjust supervisor attendance", "supervisor_attendance", ScopeUpdate, true},
		{"disburse kasbon", "kasbon", ScopeUpdate, true},
		{"pay kasbon installments", "kasbon", ScopeUpdate, true},
		{"pay supervisor contracts", "supervisor_contracts", ScopeUpdate, true},
		{"push kasbon to payroll", "kasbon", ScopeUpdate, true},
	}
	for _, c := range cases {
		resource, scope, ok := PermissionScope(c.permission)
		if ok != c.ok || resource != c.resource || scope != c.scope {
			t.Errorf("%q = (%q, %d, %v), want (%q, %d, %v)",
				c.permission, resource, scope, ok, c.resource, c.scope, c.ok)
		}
	}
}

func TestLegacyScopesAddsViewForWriteOnly(t *testing.T) {
	scopes := LegacyScopes([]string{"edit departments"})
	if scopes["departments"] != ScopeView|ScopeUpdate {
		t.Fatalf("departments = %d, want V+U", scopes["departments"])
	}
}

func TestLegacyScopesManageIsAll(t *testing.T) {
	scopes := LegacyScopes([]string{"manage work bases"})
	if scopes["work_bases"] != ScopeAll {
		t.Fatalf("work_bases = %d, want all", scopes["work_bases"])
	}
}

func TestApplyScopePolicyRoleDefault(t *testing.T) {
	got := ApplyScopePolicy(
		[]string{"hrmanager"},
		map[string]Scope{"departments": ScopeView | ScopeCreate},
		nil,
	)
	if got["departments"] != ScopeView|ScopeCreate {
		t.Fatalf("departments = %d, want V+C", got["departments"])
	}
}

func TestApplyScopePolicyUserOverridesRole(t *testing.T) {
	got := ApplyScopePolicy(
		[]string{"hrmanager"},
		map[string]Scope{"departments": ScopeView | ScopeCreate | ScopeUpdate},
		map[string]Scope{"departments": ScopeView},
	)
	if got["departments"] != ScopeView {
		t.Fatalf("departments = %d, want V only", got["departments"])
	}
}

func TestApplyScopePolicyUserZeroRevokes(t *testing.T) {
	got := ApplyScopePolicy(
		[]string{"hrmanager"},
		map[string]Scope{"departments": ScopeView | ScopeUpdate},
		map[string]Scope{"departments": 0},
	)
	if _, ok := got["departments"]; ok {
		t.Fatalf("departments harus dicabut, got %#v", got)
	}
}

func TestApplyScopePolicyManagementIsViewOnly(t *testing.T) {
	got := ApplyScopePolicy(
		[]string{"management"},
		map[string]Scope{"departments": ScopeAll, "admin.dashboard": ScopeView},
		nil,
	)
	if got["departments"] != ScopeView {
		t.Fatalf("departments = %d, want V only", got["departments"])
	}
	if got["admin.dashboard"] != ScopeView {
		t.Fatalf("admin.dashboard = %d, want V", got["admin.dashboard"])
	}
}

func TestApplyScopePolicySuperadminGetsCatalog(t *testing.T) {
	got := ApplyScopePolicy([]string{"superadmin"}, nil, nil)
	for _, resource := range Resources() {
		want := resource.ScopeMask()
		if got[resource.Key] != want {
			t.Fatalf("%s = %d, want %d", resource.Key, got[resource.Key], want)
		}
	}
}

func TestUserCanSuperadminBypassLegacyPermission(t *testing.T) {
	u := &User{Roles: []string{"superadmin"}, IsSuperadmin: true}
	if !u.Can("view employees") {
		t.Fatal("superadmin harus lolos guard permission lama tanpa string permission")
	}
}

func TestUserCanScopeSuperadminBypass(t *testing.T) {
	u := &User{Roles: []string{"superadmin"}, IsSuperadmin: true}
	if !u.CanScope("departments", ScopeDelete) {
		t.Fatal("superadmin harus punya semua scope tanpa baris")
	}
	if !u.CanScope("dashboard.switch", ScopeView) {
		t.Fatal("superadmin harus bisa switch dashboard")
	}
}

func TestCatalogOnlyScopes(t *testing.T) {
	got := CatalogOnlyScopes(map[string]Scope{
		"departments": ScopeView,
		"employees":   ScopeAll,
		"unknown":     ScopeAll,
	})
	if got["departments"] != ScopeView {
		t.Fatalf("departments = %d", got["departments"])
	}
	if got["employees"] != ScopeAll {
		t.Fatalf("employees = %d, want All", got["employees"])
	}
	if _, ok := got["unknown"]; ok {
		t.Fatal("resource tak dikenal harus disaring")
	}
}

func TestUserMigrationOverridesPreservesRoleAccess(t *testing.T) {
	role := map[string]Scope{"departments": ScopeView | ScopeCreate | ScopeUpdate}
	direct := map[string]Scope{"departments": ScopeView}
	got := UserMigrationOverrides(role, direct)
	if _, ok := got["departments"]; ok {
		t.Fatalf("direct yang lebih rendah tidak boleh menurunkan role, got %#v", got)
	}

	direct = map[string]Scope{"departments": ScopeView | ScopeDelete}
	got = UserMigrationOverrides(role, direct)
	if got["departments"] != ScopeAll {
		t.Fatalf("departments = %d, want all", got["departments"])
	}
}

func TestApplyScopePolicyNoLegacyFallback(t *testing.T) {
	got := ApplyScopePolicy([]string{"hrmanager"}, nil, nil)
	if len(got) != 0 {
		t.Fatalf("tanpa baris scope harus kosong, got %#v", got)
	}
}

func TestResourceCatalogCount(t *testing.T) {
	if len(Resources()) != 23 {
		t.Fatalf("katalog = %d resource, want 23", len(Resources()))
	}
	if _, ok := LookupResource("departments"); !ok {
		t.Fatal("departments harus ada di katalog")
	}
	if _, ok := LookupResource("unknown"); ok {
		t.Fatal("resource tak dikenal tidak boleh ada")
	}
}

func TestRequireRole(t *testing.T) {
	u := &User{Roles: []string{"superadmin"}}
	if code := runScopeGuard(t, u, RequireRole("superadmin")); code != http.StatusNoContent {
		t.Fatalf("superadmin status = %d", code)
	}
	other := &User{Roles: []string{"hrmanager"}}
	if code := runScopeGuard(t, other, RequireRole("superadmin")); code != http.StatusForbidden {
		t.Fatalf("hrmanager status = %d, want 403", code)
	}
}

func TestAuthResourceUsesScopes(t *testing.T) {
	u := &User{
		Roles:  []string{"hrmanager"},
		Scopes: map[string]Scope{"admin.dashboard": ScopeView, "dashboard.switch": ScopeView},
	}
	res := AuthResource(u)
	if res["home_dashboard"] != "admin" {
		t.Fatalf("home_dashboard = %v, want admin", res["home_dashboard"])
	}
	can, _ := res["can"].(httpx.H)
	if can["switch_application"] != true {
		t.Fatalf("switch_application = %v, want true", can["switch_application"])
	}
	if res["is_superadmin"] != false {
		t.Fatalf("is_superadmin = %v, want false", res["is_superadmin"])
	}
}

func TestRequireManagementReadOnlyAllowsSuperadmin(t *testing.T) {
	u := &User{Roles: []string{"superadmin", "management"}, IsSuperadmin: true}
	post := httptest.NewRequest(http.MethodPost, "/", nil)
	post = post.WithContext(WithUser(post.Context(), u))
	rec := httptest.NewRecorder()
	RequireManagementReadOnly(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})).ServeHTTP(rec, post)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("superadmin+management POST = %d, want 204", rec.Code)
	}
}

func TestRequireManagementReadOnly(t *testing.T) {
	u := &User{Roles: []string{"management"}, Scopes: map[string]Scope{"departments": ScopeView}}
	post := httptest.NewRequest(http.MethodPost, "/", nil)
	post = post.WithContext(WithUser(post.Context(), u))
	rec := httptest.NewRecorder()
	RequireManagementReadOnly(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})).ServeHTTP(rec, post)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("POST management = %d, want 403", rec.Code)
	}

	get := httptest.NewRequest(http.MethodGet, "/", nil)
	get = get.WithContext(WithUser(get.Context(), u))
	rec = httptest.NewRecorder()
	RequireManagementReadOnly(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})).ServeHTTP(rec, get)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("GET management = %d, want 204", rec.Code)
	}
}
