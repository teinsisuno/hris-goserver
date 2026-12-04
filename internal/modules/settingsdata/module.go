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
				r.Use(auth.RequireManagementReadOnly)

				r.With(auth.RequireView("employees")).
					Get("/categories", h.categoriesIndex)
				r.With(auth.RequireCreate("employee_grouping")).
					Post("/categories", h.categoriesUnavailable)
				r.With(auth.RequireUpdate("employee_grouping")).
					Put("/categories/{id}", h.categoriesUnavailable)
				r.With(auth.RequireDelete("employee_grouping")).
					Delete("/categories/{id}", h.categoriesUnavailable)

				r.With(auth.RequireView("employees")).
					Get("/groups", h.groupsIndex)
				r.With(auth.RequireCreate("employee_grouping")).
					Post("/groups", h.groupsStore)
				r.With(auth.RequireUpdate("employee_grouping")).
					Put("/groups/{id}", h.groupsUpdate)
				r.With(auth.RequireDelete("employee_grouping")).
					Delete("/groups/{id}", h.groupsDestroy)

				r.With(auth.RequireView("employees")).
					Get("/group-settings", h.groupSettingsIndex)
				r.With(auth.RequireCreate("employee_grouping")).
					Post("/group-settings", h.groupSettingsStore)
				r.With(auth.RequireUpdate("employee_grouping")).
					Put("/group-settings/{id}", h.groupSettingsUpdate)
				r.With(auth.RequireDelete("employee_grouping")).
					Delete("/group-settings/{id}", h.groupSettingsDestroy)

				r.With(auth.RequireView("employees")).
					Get("/by-group/{code}", h.employeesByGroup)
				r.With(auth.RequireView("employees")).
					Get("/pay-periods", h.payPeriods)
			})

			// Karyawan Extra (EXTRA EMP). Pindah ke modul Employee pada M3-09.
			r.Group(func(r chi.Router) {
				r.Use(auth.RequireManagementReadOnly)
				r.With(auth.RequireView("karyawan_extra")).
					Get("/extra-employees", h.extraEmployeesIndex)
				r.With(auth.RequireCreate("karyawan_extra")).
					Post("/extra-employees", h.extraEmployeesStore)
				r.With(auth.RequireView("karyawan_extra")).
					Get("/extra-employees/{id}", h.extraEmployeesShow)
				r.With(auth.RequireUpdate("karyawan_extra")).
					Put("/extra-employees/{id}", h.extraEmployeesUpdate)
				r.With(auth.RequireUpdate("karyawan_extra")).
					Patch("/extra-employees/{id}", h.extraEmployeesUpdate)
				r.With(auth.RequireDelete("karyawan_extra")).
					Delete("/extra-employees/{id}", h.extraEmployeesDestroy)
			})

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

	})
}

func (h *handler) mountSalaryGrades(r chi.Router, prefix string) {
	r.With(auth.RequireView("salary_grades")).
		Get(prefix, h.salaryGradesIndex)
	r.With(auth.RequireCreate("salary_grades")).
		Post(prefix, h.salaryGradesStore)
	r.With(auth.RequireView("salary_grades")).
		Get(prefix+"/{id}", h.salaryGradesShow)
	r.With(auth.RequireUpdate("salary_grades")).
		Put(prefix+"/{id}", h.salaryGradesUpdate)
	r.With(auth.RequireUpdate("salary_grades")).
		Patch(prefix+"/{id}", h.salaryGradesUpdate)
	r.With(auth.RequireDelete("salary_grades")).
		Delete(prefix+"/{id}", h.salaryGradesDestroy)
}
