package misc

import (
	"net/http"
	"testing"

	"github.com/go-chi/chi/v5"

	"hris/internal/auth"
	"hris/internal/core"
)

func miscRoutes(t *testing.T) map[string]bool {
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

func TestKonstantaListRouteRemoved(t *testing.T) {
	routes := miscRoutes(t)
	if routes["GET /api/v1/konstanta"] {
		t.Error("GET /api/v1/konstanta masih terdaftar")
	}
	for _, route := range []string{
		"GET /api/v1/konstanta/options",
		"GET /api/v1/konstanta/shift-external-codes",
		"GET /api/v1/konstanta/groups",
		"GET /api/v1/konstanta/groups/{grup}",
	} {
		if !routes[route] {
			t.Errorf("route yang masih dipakai hilang: %s", route)
		}
	}
}
