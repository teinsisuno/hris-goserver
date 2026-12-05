package settingsdata

import (
	"net/http"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"hris/internal/auth"
	"hris/internal/core"
)

func registeredRoutes(t *testing.T) map[string]bool {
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

func TestKaryawanExtraMovedToEmployeeRoutes(t *testing.T) {
	routes := registeredRoutes(t)
	removed := []string{
		"GET /api/v1/settings/extra-employees",
		"POST /api/v1/settings/extra-employees",
		"GET /api/v1/settings/employee-reserves",
		"POST /api/v1/settings/employee-reserves",
		"GET /api/v1/settings/employee-data/categories",
		"GET /api/v1/settings/employee-data/by-group/{code}",
	}
	for _, route := range removed {
		if routes[route] {
			t.Errorf("route lama masih terdaftar: %s", route)
		}
	}
	if !routes["GET /api/v1/employees/karyawan-extra"] {
		t.Error("GET /api/v1/employees/karyawan-extra tidak terdaftar")
	}
	if !routes["POST /api/v1/employees/karyawan-extra"] {
		t.Error("POST /api/v1/employees/karyawan-extra tidak terdaftar")
	}
}

func TestSalaryGradesHasSingleCanonicalAPISurface(t *testing.T) {
	routes := registeredRoutes(t)
	canonical := []string{
		"GET /api/v1/settings/salary-grades",
		"POST /api/v1/settings/salary-grades",
		"GET /api/v1/settings/salary-grades/{id}",
		"PUT /api/v1/settings/salary-grades/{id}",
		"PATCH /api/v1/settings/salary-grades/{id}",
		"DELETE /api/v1/settings/salary-grades/{id}",
	}
	for _, route := range canonical {
		if !routes[route] {
			t.Errorf("route kanonik tidak terdaftar: %s", route)
		}
	}
	for route := range routes {
		if strings.Contains(route, "/api/organization/salary-grades") {
			t.Errorf("route duplikat masih terdaftar: %s", route)
		}
	}
}
