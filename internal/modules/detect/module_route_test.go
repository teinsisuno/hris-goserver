package detect

import (
	"net/http"
	"testing"

	"github.com/go-chi/chi/v5"

	"hris/internal/auth"
	"hris/internal/core"
)

func TestDetectRouteMatrix(t *testing.T) {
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
		"GET /api/v1/attendance/detect/runs",
		"GET /api/v1/attendance/detect/runs/{uuid}",
		"POST /api/v1/attendance/detect/runs",
		"GET /api/v1/attendance/detect/sessions",
		"GET /api/v1/attendance/detect/sessions/{id}",
		"GET /api/v1/attendance/detect/compare",
		"GET /api/v1/attendance/detect/variant-diff",
	}
	if len(routes) != len(want) {
		t.Errorf("route terdaftar = %d, want %d", len(routes), len(want))
	}
	for _, route := range want {
		if !routes[route] {
			t.Errorf("route hilang: %s", route)
		}
	}
}
