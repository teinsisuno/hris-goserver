package schedule

import (
	"github.com/go-chi/chi/v5"

	"hris/internal/auth"
	"hris/internal/core"
)

type handler struct{ deps *core.Deps }

// Mount registers the schedule module routes. Path base mirrors the Laravel
// module (app/Core/Modules/Schedule/Routes/api.php): /api/schedule/*.
func Mount(r chi.Router, d *core.Deps) {
	h := &handler{deps: d}

	r.Group(func(rt chi.Router) {
		rt.Use(d.Auth.RequireAuth)

		rt.Route("/api/schedule", func(sr chi.Router) {
			// ---- Pola kerja ----
			sr.With(auth.RequirePermission("view work patterns")).Get("/work-patterns", h.getWorkPatterns)
			sr.With(auth.RequirePermission("manage work patterns")).Post("/work-patterns", h.storeWorkPattern)
			sr.With(auth.RequirePermission("manage work patterns")).Delete("/work-patterns/{id}/details/group", h.destroyWorkPatternDetailsGroup)
			sr.With(auth.RequirePermission("manage work patterns")).Post("/work-patterns/{id}/details", h.storeWorkPatternDetails)
			sr.With(auth.RequirePermission("manage work patterns")).Put("/work-patterns/{id}", h.updateWorkPattern)
			sr.With(auth.RequirePermission("manage work patterns")).Delete("/work-patterns/{id}", h.destroyWorkPattern)

			// ---- Shift ----
			sr.With(auth.RequirePermission("view shifts")).Get("/shift-families", h.getShiftFamilies)
			sr.With(auth.RequirePermission("view shifts")).Get("/shifts", h.getShifts)
			sr.With(auth.RequirePermission("manage shifts")).Post("/shifts", h.storeShift)
			sr.With(auth.RequirePermission("manage shifts")).Put("/shifts/{id}", h.updateShift)
			sr.With(auth.RequirePermission("manage shifts")).Delete("/shifts/{id}", h.destroyShift)

			// ---- Kalender & hari libur ----
			sr.With(auth.RequirePermission("view calendars")).Get("/calendars", h.getCalendars)
			sr.With(auth.RequirePermission("manage calendars")).Post("/calendars", h.storeCalendar)
			sr.With(auth.RequirePermission("manage calendars")).Put("/calendars/{id}", h.updateCalendar)
			sr.With(auth.RequirePermission("manage calendars")).Delete("/calendars/{id}", h.destroyCalendar)
			sr.With(auth.RequirePermission("manage calendars")).Post("/calendars/{id}/holidays", h.storeHoliday)
			sr.With(auth.RequirePermission("manage calendars")).Put("/calendars/{id}/holidays/{holiday_id}", h.updateHoliday)
			sr.With(auth.RequirePermission("manage calendars")).Delete("/calendars/{id}/holidays/{holiday_id}", h.destroyHoliday)

			// ---- Roster ----
			sr.With(auth.RequirePermission("view rosters")).Get("/roster", h.getRoster)
			sr.With(auth.RequirePermission("view rosters")).Get("/roster/employees", h.getRosterEmployees)
			sr.With(auth.RequirePermission("generate rosters")).Post("/roster/generate", h.generateRoster)
			sr.With(auth.RequirePermission("import rosters")).Post("/roster/import", h.importRoster)
			sr.With(auth.RequirePermission("manage rosters")).Post("/roster/override", h.overrideRoster)
			sr.With(auth.RequirePermission("manage rosters")).Post("/roster/update-cuti", h.updateRosterCuti)

			// ---- Penugasan pola per karyawan ----
			sr.With(auth.RequirePermission("view rosters")).Get("/work-pattern-assignments", h.getWorkPatternAssignments)
			sr.With(auth.RequirePermission("manage rosters")).Post("/work-pattern-assignments", h.assignWorkPatterns)

			// ---- Grup pola kerja ----
			sr.With(auth.RequirePermission("view rosters")).Get("/work-pattern-groups", h.workPatternGroupIndex)
			sr.With(auth.RequirePermission("manage rosters")).Post("/work-pattern-groups/bulk-update", h.workPatternGroupBulkUpdate)
		})
	})
}
