package bpjs

import (
	"net/http"
	"testing"

	"github.com/go-chi/chi/v5"

	"hris/internal/auth"
	"hris/internal/core"
)

func TestBpjsRouteSurface(t *testing.T) {
	r := chi.NewRouter()
	Mount(r, &core.Deps{Auth: auth.NewManager(nil)}, nil)

	routes := map[string]bool{}
	if err := chi.Walk(r, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		routes[method+" "+route] = true
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	want := []string{
		"GET /api/v1/bpjs/periods",
		"GET /api/v1/bpjs/keanggotaan",
		"PUT /api/v1/bpjs/keanggotaan/{employee}",
		"GET /api/v1/bpjs/iuran",
		"GET /api/v1/bpjs/iuran/export",
		"POST /api/v1/bpjs/generate-iuran",
		"GET /api/v1/settings/bpjs-configs",
		"GET /api/v1/settings/bpjs-configs/{id}",
		"POST /api/v1/settings/bpjs-configs",
		"PUT /api/v1/settings/bpjs-configs/{id}",
		"PATCH /api/v1/settings/bpjs-configs/{id}",
		"DELETE /api/v1/settings/bpjs-configs/{id}",
		"POST /api/v1/settings/bpjs-configs/{id}/activate",
		"POST /api/v1/settings/bpjs-configs/{id}/deactivate",
	}
	for _, route := range want {
		if !routes[route] {
			t.Errorf("route tidak terdaftar: %s", route)
		}
	}
	removed := []string{
		"GET /api/v1/settings/bpjs-configs-active",
		"GET /api/v1/settings/payroll-configs/bpjs",
		"POST /api/v1/settings/payroll-configs/bpjs",
	}
	for _, route := range removed {
		if routes[route] {
			t.Errorf("route legacy masih terdaftar: %s", route)
		}
	}
	if len(routes) != len(want) {
		t.Fatalf("jumlah route = %d, want %d", len(routes), len(want))
	}
}
