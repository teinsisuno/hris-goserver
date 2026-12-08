package commissioning

import (
	"net/http"
	"testing"

	"github.com/go-chi/chi/v5"

	"hris/internal/auth"
	"hris/internal/core"
)

func TestCommissioningRoutes(t *testing.T) {
	r := chi.NewRouter()
	Mount(r, &core.Deps{Auth: auth.NewManager(nil)})
	routes := map[string]bool{}
	if err := chi.Walk(r, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		routes[method+" "+route] = true
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{
		"GET /api/v1/commissioning/templates",
		"GET /api/v1/commissioning/sessions",
		"POST /api/v1/commissioning/sessions",
		"GET /api/v1/commissioning/sessions/{id}",
		"PATCH /api/v1/commissioning/sessions/{id}",
	} {
		if !routes[path] {
			t.Errorf("route hilang: %s", path)
		}
	}
}
