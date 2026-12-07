package settings

import (
	"net/http"
	"testing"

	"github.com/go-chi/chi/v5"

	"hris/internal/auth"
	"hris/internal/core"
)

func settingsRoutes(t *testing.T) map[string]bool {
	t.Helper()
	r := chi.NewRouter()
	Mount(r, &core.Deps{Auth: auth.NewManager(nil)})
	routes := map[string]bool{}
	err := chi.Walk(r, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		routes[method+" "+route] = true
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return routes
}

func TestPageSettingsListRouteRemoved(t *testing.T) {
	routes := settingsRoutes(t)
	if routes["GET /api/v1/settings/page-settings"] {
		t.Error("GET /api/v1/settings/page-settings masih terdaftar")
	}
	if !routes["GET /api/v1/settings/page-settings/{pageKey}"] {
		t.Error("GET page-settings/{pageKey} harus tetap ada")
	}
	if !routes["PUT /api/v1/settings/page-settings/{pageKey}"] {
		t.Error("PUT page-settings/{pageKey} harus tetap ada")
	}
}

func TestPayrollConfigRoutesRemoved(t *testing.T) {
	routes := settingsRoutes(t)
	for _, route := range []string{
		"GET /api/v1/settings/payroll",
		"POST /api/v1/settings/payroll",
		"GET /api/v1/settings/payroll-lock-password",
		"PUT /api/v1/settings/payroll-lock-password",
		"GET /api/v1/settings/payroll-configs/components",
		"POST /api/v1/settings/payroll-configs/components",
		"GET /api/v1/settings/payroll-configs/overtime",
		"GET /api/v1/settings/payroll-configs/calculator",
		"GET /api/v1/settings/payroll-configs/thr",
	} {
		if routes[route] {
			t.Errorf("route payroll masih ada di settings: %s", route)
		}
	}
}
