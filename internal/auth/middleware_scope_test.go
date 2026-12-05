package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func runScopeGuard(t *testing.T, user *User, guard func(http.Handler) http.Handler) int {
	t.Helper()
	h := guard(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	if user != nil {
		req = req.WithContext(WithUser(req.Context(), user))
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code
}

func TestRequireViewAllowsViewOnly(t *testing.T) {
	u := &User{Scopes: map[string]Scope{"settings": ScopeView}}
	if code := runScopeGuard(t, u, RequireView("settings")); code != http.StatusNoContent {
		t.Fatalf("status = %d", code)
	}
}

func TestRequireUpdateRejectsViewOnly(t *testing.T) {
	u := &User{Scopes: map[string]Scope{"settings": ScopeView}}
	if code := runScopeGuard(t, u, RequireUpdate("settings")); code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", code)
	}
}

func TestRequireDeleteAllowsManagePageSettings(t *testing.T) {
	u := &User{Scopes: NormalizeScopes([]string{"manage page settings"})}
	if code := runScopeGuard(t, u, RequireDelete("settings")); code != http.StatusNoContent {
		t.Fatalf("status = %d", code)
	}
}

func TestRequireAnyScope(t *testing.T) {
	u := &User{Scopes: map[string]Scope{"settings": ScopeUpdate}}
	if code := runScopeGuard(t, u, RequireAnyScope("settings", ScopeCreate, ScopeUpdate)); code != http.StatusNoContent {
		t.Fatalf("status = %d", code)
	}
	if code := runScopeGuard(t, u, RequireAnyScope("settings", ScopeCreate, ScopeDelete)); code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", code)
	}
}

func TestRequireScopeWithoutUser(t *testing.T) {
	if code := runScopeGuard(t, nil, RequireView("settings")); code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", code)
	}
}
