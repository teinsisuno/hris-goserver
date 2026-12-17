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
		rt.Use(auth.RequireManagementReadOnly)

		rt.Route("/api/schedule", func(sr chi.Router) {
			// ---- Pola kerja ----
			sr.With(auth.RequireView("work_patterns")).Get("/work-patterns", h.getWorkPatterns)
			sr.With(auth.RequireView("work_patterns")).Get("/work-patterns/export", h.exportWorkPatterns)
			sr.With(auth.RequireView("work_patterns")).Get("/work-patterns/import/template", h.workPatternImportTemplate)
			sr.With(auth.RequireCreate("work_patterns")).Post("/work-patterns", h.storeWorkPattern)
			sr.With(auth.RequireCreate("work_patterns")).Post("/work-patterns/import/preview", h.workPatternImportPreview)
			sr.With(auth.RequireCreate("work_patterns")).Post("/work-patterns/import", h.workPatternImportStore)
			sr.With(auth.RequireDelete("work_patterns")).Delete("/work-patterns/{id}/details/group", h.destroyWorkPatternDetailsGroup)
			sr.With(auth.RequireCreate("work_patterns")).Post("/work-patterns/{id}/details", h.storeWorkPatternDetails)
			sr.With(auth.RequireUpdate("work_patterns")).Put("/work-patterns/{id}", h.updateWorkPattern)
			sr.With(auth.RequireDelete("work_patterns")).Delete("/work-patterns/{id}", h.destroyWorkPattern)

			// ---- Shift ----
			sr.With(auth.RequireView("shifts")).Get("/shift-families", h.getShiftFamilies)
			sr.With(auth.RequireView("shifts")).Get("/shifts", h.getShifts)
			sr.With(auth.RequireView("shifts")).Get("/shifts/export", h.exportShifts)
			sr.With(auth.RequireView("shifts")).Get("/shifts/import/template", h.shiftImportTemplate)
			sr.With(auth.RequireCreate("shifts")).Post("/shifts", h.storeShift)
			sr.With(auth.RequireCreate("shifts")).Post("/shifts/import/preview", h.shiftImportPreview)
			sr.With(auth.RequireCreate("shifts")).Post("/shifts/import", h.shiftImportStore)
			sr.With(auth.RequireUpdate("shifts")).Put("/shifts/{id}", h.updateShift)
			sr.With(auth.RequireDelete("shifts")).Delete("/shifts/{id}", h.destroyShift)

			// ---- Kalender & hari libur ----
			sr.With(auth.RequireView("calendars")).Get("/calendars", h.getCalendars)
			sr.With(auth.RequireCreate("calendars")).Post("/calendars", h.storeCalendar)
			sr.With(auth.RequireUpdate("calendars")).Put("/calendars/{id}", h.updateCalendar)
			sr.With(auth.RequireDelete("calendars")).Delete("/calendars/{id}", h.destroyCalendar)
			sr.With(auth.RequireCreate("calendars")).Post("/calendars/{id}/holidays", h.storeHoliday)
			sr.With(auth.RequireUpdate("calendars")).Put("/calendars/{id}/holidays/{holiday_id}", h.updateHoliday)
			sr.With(auth.RequireDelete("calendars")).Delete("/calendars/{id}/holidays/{holiday_id}", h.destroyHoliday)

			// ---- Roster ----
			sr.With(auth.RequireView("rosters")).Get("/roster", h.getRoster)
			sr.With(auth.RequireView("rosters")).Get("/roster/employees", h.getRosterEmployees)
			sr.With(auth.RequireView("rosters")).Get("/roster/export", h.exportRoster)
			sr.With(auth.RequireCreate("rosters")).Post("/roster/generate", h.generateRoster)
			sr.With(auth.RequireCreate("rosters")).Post("/roster/import", h.importRoster)
			sr.With(auth.RequireCreate("rosters")).Get("/roster/import/template", h.rosterImportTemplate)
			sr.With(auth.RequireUpdate("rosters")).Post("/roster/override", h.overrideRoster)
			sr.With(auth.RequireUpdate("rosters")).Post("/roster/update-cuti", h.updateRosterCuti)

			// ---- Penugasan pola per karyawan ----
			sr.With(auth.RequireView("rosters")).Get("/work-pattern-assignments", h.getWorkPatternAssignments)
			sr.With(auth.RequireUpdate("rosters")).Post("/work-pattern-assignments", h.assignWorkPatterns)

			// ---- Grup pola kerja ----
			sr.With(auth.RequireView("rosters")).Get("/work-pattern-groups", h.workPatternGroupIndex)
			sr.With(auth.RequireUpdate("rosters")).Post("/work-pattern-groups/bulk-update", h.workPatternGroupBulkUpdate)
		})
	})
}
