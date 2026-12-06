package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRequireAnyResourceScopeAllowsAnyListedResource(t *testing.T) {
	u := &User{
		Roles:  []string{"hrmanager"},
		Scopes: map[string]Scope{"leave_types": ScopeView},
	}
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req = req.WithContext(WithUser(req.Context(), u))
	rec := httptest.NewRecorder()
	RequireAnyResourceScope(
		ResourceScope{"leave", ScopeView},
		ResourceScope{"leave_types", ScopeView},
	)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})).ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", rec.Code)
	}
}

func TestRequireAnyResourceScopeRejectsWithoutAny(t *testing.T) {
	u := &User{
		Roles:  []string{"hr_ast"},
		Scopes: map[string]Scope{"leave": ScopeView},
	}
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req = req.WithContext(WithUser(req.Context(), u))
	rec := httptest.NewRecorder()
	RequireAnyResourceScope(
		ResourceScope{"leave_settings", ScopeView},
		ResourceScope{"leave_types", ScopeView},
	)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})).ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", rec.Code)
	}
}
