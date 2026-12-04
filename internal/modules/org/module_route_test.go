package org

import (
	"net/http"
	"testing"

	"github.com/go-chi/chi/v5"

	"hris/internal/auth"
	"hris/internal/core"
)

func orgRoutes(t *testing.T) map[string]bool {
	t.Helper()
	r := chi.NewRouter()
	Mount(r, &core.Deps{Auth: auth.NewManager(nil)})
	routes := map[string]bool{}
	if err := chi.Walk(r, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		routes[method+" "+route] = true
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return routes
}

func TestOrgDeadRoutesRemoved(t *testing.T) {
	routes := orgRoutes(t)
	for _, route := range []string{
		"DELETE /api/organization/work-bases/{id}",
		"GET /api/organization/work-bases/{id}/points",
		"GET /api/organization/departments/{id}",
		"GET /api/organization/positions/{id}",
	} {
		if routes[route] {
			t.Errorf("route mati masih terdaftar: %s", route)
		}
	}
}

func TestOrgCoreRoutesRegistered(t *testing.T) {
	routes := orgRoutes(t)
	for _, route := range []string{
		"GET /api/organization/work-bases",
		"POST /api/organization/work-bases",
		"PUT /api/organization/work-bases/{id}",
		"POST /api/organization/work-bases/{id}/points",
		"PUT /api/organization/work-bases/{id}/points/{point_id}",
		"DELETE /api/organization/work-bases/{id}/points/{point_id}",
		"GET /api/organization/departments",
		"POST /api/organization/departments",
		"PUT /api/organization/departments/{id}",
		"DELETE /api/organization/departments/{id}",
		"GET /api/organization/positions",
		"POST /api/organization/positions",
		"PUT /api/organization/positions/{id}",
		"DELETE /api/organization/positions/{id}",
		"GET /api/organization/company-profile",
		"POST /api/organization/company-profile",
	} {
		if !routes[route] {
			t.Errorf("route Org hilang: %s", route)
		}
	}
}
