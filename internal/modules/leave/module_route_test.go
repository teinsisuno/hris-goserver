package leave

import (
	"net/http"
	"testing"

	"github.com/go-chi/chi/v5"

	"hris/internal/auth"
	"hris/internal/core"
)

func TestLeaveRouteMatrix(t *testing.T) {
	t.Setenv("HRIS_DISABLE_BACKGROUND_JOBS", "1")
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
		"GET /api/v1/leave/module-settings",
		"PUT /api/v1/leave/module-settings",
		"GET /api/v1/leave/types",
		"POST /api/v1/leave/types",
		"PUT /api/v1/leave/types/{type}",
		"DELETE /api/v1/leave/types/{type}",
		"GET /api/v1/leave/policies",
		"POST /api/v1/leave/policies",
		"PUT /api/v1/leave/policies/{policy}",
		"DELETE /api/v1/leave/policies/{policy}",
		"GET /api/v1/leave/periods",
		"POST /api/v1/leave/periods",
		"PUT /api/v1/leave/periods/{period}",
		"DELETE /api/v1/leave/periods/{period}",
		"GET /api/v1/leave/requests",
		"POST /api/v1/leave/requests",
		"POST /api/v1/leave/requests/import/preview",
		"POST /api/v1/leave/requests/import",
		"POST /api/v1/leave/requests/bulk-approve",
		"POST /api/v1/leave/requests/bulk-reject",
		"POST /api/v1/leave/requests/bulk-cancel",
		"POST /api/v1/leave/requests/approve-print",
		"GET /api/v1/leave/requests/{id}",
		"PUT /api/v1/leave/requests/{id}",
		"POST /api/v1/leave/requests/{id}/approve",
		"POST /api/v1/leave/requests/{id}/reject",
		"POST /api/v1/leave/requests/{id}/cancel",
		"GET /api/v1/leave/requests/{id}/print",
		"PATCH /api/v1/leave/requests/{id}/tanggal-masuk",
		"GET /api/v1/leave/requests/{id}/documents",
		"POST /api/v1/leave/requests/{id}/documents",
		"DELETE /api/v1/leave/documents/{id}",
		"GET /api/v1/leave/balances",
		"GET /api/v1/leave/employee-balance",
		"GET /api/v1/leave/ledger",
		"POST /api/v1/leave/ledger/adjustment",
		"GET /api/v1/leave/accrual/preview",
		"POST /api/v1/leave/generate-quota",
		"POST /api/v1/leave/recap-period",
		"POST /api/v1/leave/calibrate",
		"POST /api/v1/leave/carry-forward/run",
		"POST /api/v1/leave/carry-forward/expire",
		"GET /api/v1/leave/calendar",
		"GET /api/v1/leave/report/recap",
		"GET /api/v1/leave/report/recap/export",
		"GET /api/v1/leave/export/requests",
		"GET /api/v1/leave/export/requests-pdf",
		"GET /api/v1/leave/export/balances",
	}
	for _, route := range want {
		if !routes[route] {
			t.Errorf("route hilang: %s", route)
		}
	}
	if len(routes) != len(want) {
		t.Errorf("route terdaftar = %d, want %d", len(routes), len(want))
	}
	for _, route := range []string{
		"POST /api/v1/leave/normalize-period",
		"GET /api/v1/leave/change-requests",
		"POST /api/v1/leave/requests/{id}/change",
		"POST /api/v1/leave/change-requests/{id}/approve",
		"POST /api/v1/leave/change-requests/{id}/reject",
	} {
		if routes[route] {
			t.Errorf("route retired masih terdaftar: %s", route)
		}
	}
}
