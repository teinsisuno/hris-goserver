package nonemployee

import (
	"net/http"
	"testing"

	"github.com/go-chi/chi/v5"

	"hris/internal/auth"
	"hris/internal/core"
)

func TestNonEmployeeRouteSurface(t *testing.T) {
	r := chi.NewRouter()
	Mount(r, &core.Deps{Auth: auth.NewManager(nil)})

	routes := map[string]bool{}
	if err := chi.Walk(r, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		routes[method+" "+route] = true
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	want := []string{
		"GET /api/v1/non-employees/periods",
		"GET /api/v1/non-employees/options",
		"POST /api/v1/non-employees/pph/preview",
		"POST /api/v1/non-employees/pph/incomes",
		"PUT /api/v1/non-employees/pph/incomes/{id}",
		"DELETE /api/v1/non-employees/pph/incomes/{id}",
		"POST /api/v1/non-employees/pph/recalculate",
		"GET /api/v1/non-employees/pph/recap",
		"GET /api/v1/non-employees/pph/annual",
		"GET /api/v1/non-employees/pph/recap/export",
		"GET /api/v1/non-employees/pph/annual/export",
		"GET /api/v1/non-employees",
		"POST /api/v1/non-employees",
		"GET /api/v1/non-employees/{id}",
		"PUT /api/v1/non-employees/{id}",
		"DELETE /api/v1/non-employees/{id}",
	}
	for _, route := range want {
		if !routes[route] {
			t.Errorf("route tidak terdaftar: %s", route)
		}
	}
	if routes["GET /api/v1/non-employees/"] {
		t.Error("alias trailing slash GET masih terdaftar")
	}
	if routes["POST /api/v1/non-employees/"] {
		t.Error("alias trailing slash POST masih terdaftar")
	}
	if len(routes) != len(want) {
		t.Fatalf("jumlah route = %d, want %d", len(routes), len(want))
	}
}
