package supervisor

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"hris/internal/auth"
	"hris/internal/core"
)

func TestSharedReadOnlyRoutesAreGetOnly(t *testing.T) {
	r := chi.NewRouter()
	Mount(r, &core.Deps{Auth: auth.NewManager(nil)})
	methods := map[string][]string{}
	_ = chi.Walk(r, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		for _, prefix := range []string{
			"/api/v1/supervisor/master/",
			"/api/v1/supervisor/employee-data/kompensasi",
			"/api/v1/supervisor/employee-data/bpjs-karyawan/",
			"/api/v1/supervisor/employee-data/pph/",
		} {
			if strings.HasPrefix(route, prefix) {
				methods[route] = append(methods[route], method)
			}
		}
		return nil
	})
	if len(methods) == 0 {
		t.Fatal("tidak ada route shared terdaftar")
	}
	for route, list := range methods {
		for _, m := range list {
			if m != http.MethodGet {
				t.Errorf("route %s terdaftar %s, harus GET saja", route, m)
			}
		}
	}
}

func TestSharedReadOnlyRequiresPermission(t *testing.T) {
	h := view("view supervisor departments")(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	req := httptest.NewRequest(http.MethodGet, "/api/v1/supervisor/master/departments", nil)
	req = req.WithContext(auth.WithUser(req.Context(), &auth.User{ID: 1, Name: "User"}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", rec.Code)
	}
}
