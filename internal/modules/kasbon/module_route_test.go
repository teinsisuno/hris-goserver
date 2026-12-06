package kasbon

import (
	"net/http"
	"testing"

	"github.com/go-chi/chi/v5"

	"hris/internal/auth"
	"hris/internal/core"
)

func TestKasbonRouteMatrix(t *testing.T) {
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

	want := []string{
		"GET /api/v1/kasbon/periods",
		"POST /api/v1/kasbon/save",
		"GET /api/v1/kasbon",
	}
	for _, route := range want {
		if !routes[route] {
			t.Errorf("route hilang: %s", route)
		}
	}
	if len(routes) != len(want) {
		t.Errorf("route terdaftar = %d, want %d", len(routes), len(want))
	}
	if routes["GET /api/v1/kasbon/"] {
		t.Error("route duplikat trailing slash masih terdaftar")
	}
}
