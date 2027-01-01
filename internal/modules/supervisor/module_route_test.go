package supervisor

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"hris/internal/auth"
	"hris/internal/core"
)

func TestSupervisorRouteMatrix(t *testing.T) {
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
		"GET /api/v1/supervisor/health",
		"POST /api/v1/supervisor/update-data",
		"GET /api/v1/supervisor/employee-data/karyawan",
		"POST /api/v1/supervisor/employee-data/karyawan",
		"GET /api/v1/supervisor/employee-data/karyawan/{id}/contracts",
		"PATCH /api/v1/supervisor/employee-data/karyawan/{id}/contracts/{cid}/mark-paid",
	}
	for _, route := range want {
		if !routes[route] {
			t.Errorf("route hilang: %s", route)
		}
	}
	for route := range routes {
		if strings.HasSuffix(route, "/") {
			t.Errorf("route trailing slash masih terdaftar: %s", route)
		}
	}
}

func TestSupervisorHealthHandler(t *testing.T) {
	h := &handler{}
	rec := httptest.NewRecorder()
	h.health(rec, httptest.NewRequest(http.MethodGet, "/api/v1/supervisor/health", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body["data"] == nil {
		t.Fatalf("respons harus memuat data: %s", rec.Body.String())
	}
}
