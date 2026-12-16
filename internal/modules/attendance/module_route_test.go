package attendance

import (
	"net/http"
	"testing"

	"github.com/go-chi/chi/v5"

	"hris/internal/auth"
	"hris/internal/core"
)

func TestAttendanceRouteMatrix(t *testing.T) {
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
		"GET /api/v1/attendance/logs/cek",
		"GET /api/v1/attendance/logs/raw-finger/periods",
		"GET /api/v1/attendance/logs/raw-finger",
		"GET /api/v1/attendance/logs/import/template",
		"POST /api/v1/attendance/logs/import",
		"GET /api/v1/attendance/logs/import/status/{batch}",
		"GET /api/v1/attendance/logs/stats",
		"POST /api/v1/attendance/logs/import-bin",
		"GET /api/v1/attendance/logs",
		"DELETE /api/v1/attendance/logs/batch/{batch}",

		"POST /api/v1/attendance/prepare/sync",
		"GET /api/v1/attendance/prepare/list",
		"GET /api/v1/attendance/prepare/stats",
		"GET /api/v1/attendance/prepare/overtime-summary",
		"GET /api/v1/attendance/prepare/overtime-summary/export",
		"GET /api/v1/attendance/prepare/overtime-navigation",
		"GET /api/v1/attendance/prepare/overtime-detail/export",
		"GET /api/v1/attendance/prepare/overtime-roster/export",
		"POST /api/v1/attendance/prepare/lengkapi",
		"POST /api/v1/attendance/prepare/lengkapi-jkt",
		"POST /api/v1/attendance/prepare/hitung-lembur",
		"POST /api/v1/attendance/prepare/hitung-uang-lembur",
		"POST /api/v1/attendance/prepare/manual-overtime",
		"POST /api/v1/attendance/prepare/lock",
		"GET /api/v1/attendance/prepare/employee-groups",
		"GET /api/v1/attendance/prepare/jobs",
		"GET /api/v1/attendance/prepare/jobs/{id}",
		"GET /api/v1/attendance/manual-sync/data",
		"GET /api/v1/attendance/manual-sync/employees",
		"POST /api/v1/attendance/manual-sync/fetch",
		"GET /api/v1/attendance/manual-sync/groups",
		"POST /api/v1/attendance/manual-sync/save",
		"POST /api/v1/attendance/manual-sync/push-prepare",
		"POST /api/v1/attendance/manual-sync/lengkapi",
		"POST /api/v1/attendance/manual-sync/worktime",

		"GET /api/v1/attendance/auto-sync/data",
		"GET /api/v1/attendance/auto-sync/employees",
		"GET /api/v1/attendance/auto-sync/stats",
		"POST /api/v1/attendance/auto-sync/fetch",
		"POST /api/v1/attendance/auto-sync/lengkapi",
		"POST /api/v1/attendance/auto-sync/worktime",
		"POST /api/v1/attendance/auto-sync/preview",
		"POST /api/v1/attendance/auto-sync/save",
		"POST /api/v1/attendance/auto-sync/lock",

		"POST /api/v1/attendance/audit",
		"GET /api/v1/attendance/audit/employees",
		"GET /api/v1/attendance/audit/{auditId}",
		"GET /api/v1/attendance/audit/{auditId}/results",
		"GET /api/v1/attendance/audit/{auditId}/bulk/preview",
		"POST /api/v1/attendance/audit/{auditId}/bulk",
		"POST /api/v1/attendance/audit/row",

		"GET /api/v1/attendance/consecutive",
		"GET /api/v1/attendance/consecutive/export",
		"GET /api/v1/attendance/consecutive/import/status/{batch}",
		"POST /api/v1/attendance/consecutive/import",
		"POST /api/v1/attendance/consecutive",
		"PUT /api/v1/attendance/consecutive/{id}",
		"DELETE /api/v1/attendance/consecutive/{id}",

		"GET /api/v1/attendance/recap",
		"GET /api/v1/attendance/recap/export",
		"POST /api/v1/attendance/recap/save",

		"GET /api/v1/attendance/configs",
		"GET /api/v1/attendance/configs/{page}",
		"PUT /api/v1/attendance/configs/{page}",

		"GET /api/v1/attendance/overtime-rules",
		"POST /api/v1/attendance/overtime-rules",
		"PUT /api/v1/attendance/overtime-rules/{id}",
		"DELETE /api/v1/attendance/overtime-rules/{id}",
		"GET /api/v1/attendance/calculator-configs",
		"POST /api/v1/attendance/calculator-configs",
		"PUT /api/v1/attendance/calculator-configs/{id}",
		"DELETE /api/v1/attendance/calculator-configs/{id}",
	}
	if len(routes) != len(want) {
		t.Errorf("route terdaftar = %d, want %d", len(routes), len(want))
	}
	for _, route := range want {
		if !routes[route] {
			t.Errorf("route hilang: %s", route)
		}
	}
	for _, route := range []string{
		"GET /api/v1/attendance/logs/legacy",
		"POST /api/v1/attendance/prepare/legacy",
	} {
		if routes[route] {
			t.Errorf("route retired masih terdaftar: %s", route)
		}
	}
}
