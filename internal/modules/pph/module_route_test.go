package pph

import (
	"net/http"
	"testing"

	"github.com/go-chi/chi/v5"

	"hris/internal/auth"
	"hris/internal/core"
)

func TestPPhRouteSurface(t *testing.T) {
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
		"GET /api/v1/pph/periods",
		"GET /api/v1/pph/roster",
		"POST /api/v1/pph/roster/generate",
		"PUT /api/v1/pph/roster/{id}",
		"DELETE /api/v1/pph/roster/{id}",
		"GET /api/v1/pph/annual",
		"GET /api/v1/pph/annual/export",
		"GET /api/v1/pph/config",
		"PUT /api/v1/pph/config/general",
		"PUT /api/v1/pph/config/ptkp",
		"PUT /api/v1/pph/config/ter",
		"PUT /api/v1/pph/config/progressive",
		"POST /api/v1/pph/config/publish",
	}
	for _, route := range want {
		if !routes[route] {
			t.Errorf("route tidak terdaftar: %s", route)
		}
	}
	if routes["GET /api/v1/pph/config/versions"] {
		t.Error("route mati GET /config/versions masih terdaftar")
	}
	if len(routes) != len(want) {
		t.Fatalf("jumlah route = %d, want %d", len(routes), len(want))
	}
}
