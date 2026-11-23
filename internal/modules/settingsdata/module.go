package settingsdata

import (
	"github.com/go-chi/chi/v5"

	"hris/internal/auth"
	"hris/internal/core"
)

type handler struct{ deps *core.Deps }

// Mount registers the settings-data module: salary grades, BPJS configs,
// report configs, employee grouping data, extra employees and reserves.
func Mount(r chi.Router, d *core.Deps) {
	h := &handler{deps: d}

	r.Group(func(r chi.Router) {
		r.Use(d.Auth.RequireAuth)

		r.Route("/api/v1/settings", func(r chi.Router) {
			h.mountSalaryGrades(r, "/salary-grades")

			// BPJS configs (versioned percentages).
			r.With(auth.RequirePermission("manage bpjs configs")).
				Post("/bpjs-configs/{id}/activate", h.bpjsActivate)
			r.With(auth.RequirePermission("manage bpjs configs")).
				Post("/bpjs-configs/{id}/deactivate", h.bpjsDeactivate)
			r.With(auth.RequirePermission("view bpjs")).
				Get("/bpjs-configs-active", h.bpjsActive)
			r.With(auth.RequirePermission("view bpjs")).
				Get("/bpjs-configs", h.bpjsIndex)
			r.With(auth.RequirePermission("manage bpjs configs")).
				Post("/bpjs-configs", h.bpjsStore)
			r.With(auth.RequirePermission("view bpjs")).
				Get("/bpjs-configs/{id}", h.bpjsShow)
			r.With(auth.RequirePermission("manage bpjs configs")).
				Put("/bpjs-configs/{id}", h.bpjsUpdate)
			r.With(auth.RequirePermission("manage bpjs configs")).
				Patch("/bpjs-configs/{id}", h.bpjsUpdate)
			r.With(auth.RequirePermission("manage bpjs configs")).
				Delete("/bpjs-configs/{id}", h.bpjsDestroy)

			// Report configs.
			r.With(auth.RequirePermission("view reports")).
				Get("/report-configs", h.reportConfigsIndex)
			r.With(auth.RequirePermission("view reports")).
				Get("/report-configs/{report_type}", h.reportConfigShow)
			r.With(auth.RequirePermission("manage report configs")).
				Put("/report-configs/{report_type}", h.reportConfigUpdate)

			// Employee data (categories, groups, group settings, by-group, periods).
			r.Route("/employee-data", func(r chi.Router) {
				r.With(auth.RequirePermission("view employees")).
					Get("/categories", h.categoriesIndex)
				r.With(auth.RequirePermission("manage employee grouping")).
					Post("/categories", h.categoriesUnavailable)
				r.With(auth.RequirePermission("manage employee grouping")).
					Put("/categories/{id}", h.categoriesUnavailable)
				r.With(auth.RequirePermission("manage employee grouping")).
					Delete("/categories/{id}", h.categoriesUnavailable)

				r.With(auth.RequirePermission("view employees")).
					Get("/groups", h.groupsIndex)
				r.With(auth.RequirePermission("manage employee grouping")).
					Post("/groups", h.groupsStore)
				r.With(auth.RequirePermission("manage employee grouping")).
					Put("/groups/{id}", h.groupsUpdate)
				r.With(auth.RequirePermission("manage employee grouping")).
					Delete("/groups/{id}", h.groupsDestroy)

				r.With(auth.RequirePermission("view employees")).
					Get("/group-settings", h.groupSettingsIndex)
				r.With(auth.RequirePermission("manage employee grouping")).
					Post("/group-settings", h.groupSettingsStore)
				r.With(auth.RequirePermission("manage employee grouping")).
					Put("/group-settings/{id}", h.groupSettingsUpdate)
				r.With(auth.RequirePermission("manage employee grouping")).
					Delete("/group-settings/{id}", h.groupSettingsDestroy)

				r.With(auth.RequirePermission("view employees")).
					Get("/by-group/{code}", h.employeesByGroup)
				r.With(auth.RequirePermission("view employees")).
					Get("/pay-periods", h.payPeriods)
			})

			// Extra employees (Karyawan Titipan).
			r.With(auth.RequirePermission("view karyawan titipan")).
				Get("/extra-employees", h.extraEmployeesIndex)
			r.With(auth.RequirePermission("manage karyawan titipan")).
				Post("/extra-employees", h.extraEmployeesStore)
			r.With(auth.RequirePermission("view karyawan titipan")).
				Get("/extra-employees/{id}", h.extraEmployeesShow)
			r.With(auth.RequirePermission("manage karyawan titipan")).
				Put("/extra-employees/{id}", h.extraEmployeesUpdate)
			r.With(auth.RequirePermission("manage karyawan titipan")).
				Patch("/extra-employees/{id}", h.extraEmployeesUpdate)
			r.With(auth.RequirePermission("manage karyawan titipan")).
				Delete("/extra-employees/{id}", h.extraEmployeesDestroy)

			// Employee reserves (Data Insentif).
			r.With(auth.RequirePermission("manage employee reserves")).
				Get("/employee-reserves", h.reservesIndex)
			r.With(auth.RequirePermission("manage employee reserves")).
				Post("/employee-reserves", h.reservesStore)
			r.With(auth.RequirePermission("manage employee reserves")).
				Get("/employee-reserves/{id}", h.reservesShow)
			r.With(auth.RequirePermission("manage employee reserves")).
				Put("/employee-reserves/{id}", h.reservesUpdate)
			r.With(auth.RequirePermission("manage employee reserves")).
				Delete("/employee-reserves/{id}", h.reservesDestroy)
		})

		// Backend gap found in audit: the Vue Salary Grades page calls
		// /api/organization/salary-grades, which Laravel never routed. The
		// handlers are registered on the parent router (not Route/Mount) so
		// they can coexist with the organization module's subrouter.
		r.With(auth.RequirePermission("view salary_grades")).
			Get("/api/organization/salary-grades", h.salaryGradesIndex)
		r.With(auth.RequirePermission("create salary_grades")).
			Post("/api/organization/salary-grades", h.salaryGradesStore)
		r.With(auth.RequirePermission("view salary_grades")).
			Get("/api/organization/salary-grades/{id}", h.salaryGradesShow)
		r.With(auth.RequirePermission("edit salary_grades")).
			Put("/api/organization/salary-grades/{id}", h.salaryGradesUpdate)
		r.With(auth.RequirePermission("edit salary_grades")).
			Patch("/api/organization/salary-grades/{id}", h.salaryGradesUpdate)
		r.With(auth.RequirePermission("delete salary_grades")).
			Delete("/api/organization/salary-grades/{id}", h.salaryGradesDestroy)
	})
}

func (h *handler) mountSalaryGrades(r chi.Router, prefix string) {
	r.With(auth.RequirePermission("view salary_grades")).
		Get(prefix, h.salaryGradesIndex)
	r.With(auth.RequirePermission("create salary_grades")).
		Post(prefix, h.salaryGradesStore)
	r.With(auth.RequirePermission("view salary_grades")).
		Get(prefix+"/{id}", h.salaryGradesShow)
	r.With(auth.RequirePermission("edit salary_grades")).
		Put(prefix+"/{id}", h.salaryGradesUpdate)
	r.With(auth.RequirePermission("edit salary_grades")).
		Patch(prefix+"/{id}", h.salaryGradesUpdate)
	r.With(auth.RequirePermission("delete salary_grades")).
		Delete(prefix+"/{id}", h.salaryGradesDestroy)
}
