package schedule

import (
	"net/http"
	"testing"

	"github.com/go-chi/chi/v5"

	"hris/internal/auth"
	"hris/internal/core"
)

func scheduleRoutes(t *testing.T) map[string]bool {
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

func TestScheduleRouteMatrix(t *testing.T) {
	routes := scheduleRoutes(t)
	want := []string{
		"GET /api/schedule/work-patterns",
		"GET /api/schedule/work-patterns/export",
		"GET /api/schedule/work-patterns/import/template",
		"POST /api/schedule/work-patterns",
		"POST /api/schedule/work-patterns/import/preview",
		"POST /api/schedule/work-patterns/import",
		"DELETE /api/schedule/work-patterns/{id}/details/group",
		"POST /api/schedule/work-patterns/{id}/details",
		"PUT /api/schedule/work-patterns/{id}",
		"DELETE /api/schedule/work-patterns/{id}",
		"GET /api/schedule/shift-families",
		"GET /api/schedule/shifts",
		"GET /api/schedule/shifts/export",
		"GET /api/schedule/shifts/import/template",
		"POST /api/schedule/shifts",
		"POST /api/schedule/shifts/import/preview",
		"POST /api/schedule/shifts/import",
		"PUT /api/schedule/shifts/{id}",
		"DELETE /api/schedule/shifts/{id}",
		"GET /api/schedule/calendars",
		"POST /api/schedule/calendars",
		"PUT /api/schedule/calendars/{id}",
		"DELETE /api/schedule/calendars/{id}",
		"POST /api/schedule/calendars/{id}/holidays",
		"PUT /api/schedule/calendars/{id}/holidays/{holiday_id}",
		"DELETE /api/schedule/calendars/{id}/holidays/{holiday_id}",
		"GET /api/schedule/roster",
		"GET /api/schedule/roster/employees",
		"GET /api/schedule/roster/export",
		"POST /api/schedule/roster/generate",
		"POST /api/schedule/roster/import",
		"GET /api/schedule/roster/import/template",
		"POST /api/schedule/roster/override",
		"POST /api/schedule/roster/update-cuti",
		"GET /api/schedule/work-pattern-assignments",
		"POST /api/schedule/work-pattern-assignments",
		"GET /api/schedule/work-pattern-groups",
		"POST /api/schedule/work-pattern-groups/bulk-update",
	}
	for _, route := range want {
		if !routes[route] {
			t.Errorf("route hilang: %s", route)
		}
	}
	if len(routes) != len(want) {
		t.Errorf("route terdaftar = %d, want %d", len(routes), len(want))
	}
}
