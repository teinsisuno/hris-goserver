package nonemployee

import (
	"github.com/go-chi/chi/v5"

	"hris/internal/auth"
	"hris/internal/core"
)

type handler struct{ deps *core.Deps }

// Mount registers /api/v1/non-employees. Modul ini berdiri sendiri: hanya
// tabel non_employees & non_employee_incomes yang ditulis, tabel lain dibaca.
func Mount(r chi.Router, d *core.Deps) {
	h := &handler{deps: d}

	r.Group(func(r chi.Router) {
		r.Use(d.Auth.RequireAuth)
		r.Use(auth.RequireManagementReadOnly)

		// Referensi yang dipakai ketiga halaman.
		r.With(auth.RequireAnyResourceScope(
			auth.ResourceScope{Resource: "non_employees", Scope: auth.ScopeView},
			auth.ResourceScope{Resource: "non_employee_income", Scope: auth.ScopeView},
			auth.ResourceScope{Resource: "non_employee_report", Scope: auth.ScopeView},
		)).Get("/api/v1/non-employees/periods", h.periods)
		r.With(auth.RequireAnyResourceScope(
			auth.ResourceScope{Resource: "non_employees", Scope: auth.ScopeView},
			auth.ResourceScope{Resource: "non_employee_income", Scope: auth.ScopeView},
			auth.ResourceScope{Resource: "non_employee_report", Scope: auth.ScopeView},
		)).Get("/api/v1/non-employees/options", h.options)

		// PPh: pencatatan.
		r.With(auth.RequireAnyScope("non_employee_income", auth.ScopeCreate, auth.ScopeUpdate)).
			Post("/api/v1/non-employees/pph/preview", h.pphPreview)
		r.With(auth.RequireCreate("non_employee_income")).
			Post("/api/v1/non-employees/pph/incomes", h.incomeStore)
		r.With(auth.RequireUpdate("non_employee_income")).
			Put("/api/v1/non-employees/pph/incomes/{id}", h.incomeUpdate)
		r.With(auth.RequireDelete("non_employee_income")).
			Delete("/api/v1/non-employees/pph/incomes/{id}", h.incomeDestroy)
		r.With(auth.RequireAnyScope("non_employee_income", auth.ScopeCreate, auth.ScopeUpdate)).
			Post("/api/v1/non-employees/pph/recalculate", h.pphRecalculate)

		// PPh: laporan.
		r.With(auth.RequireView("non_employee_income")).
			Get("/api/v1/non-employees/pph/recap", h.pphRecap)
		r.With(auth.RequireView("non_employee_report")).
			Get("/api/v1/non-employees/pph/annual", h.pphAnnual)
		r.With(auth.RequireView("non_employee_export")).
			Get("/api/v1/non-employees/pph/recap/export", h.pphRecapExport)
		r.With(auth.RequireView("non_employee_export")).
			Get("/api/v1/non-employees/pph/annual/export", h.pphAnnualExport)

		// Master.
		r.With(auth.RequireView("non_employees")).
			Get("/api/v1/non-employees", h.index)
		r.With(auth.RequireCreate("non_employees")).
			Post("/api/v1/non-employees", h.store)
		r.With(auth.RequireView("non_employees")).
			Get("/api/v1/non-employees/{id}", h.show)
		r.With(auth.RequireUpdate("non_employees")).
			Put("/api/v1/non-employees/{id}", h.update)
		r.With(auth.RequireDelete("non_employees")).
			Delete("/api/v1/non-employees/{id}", h.destroy)
	})
}
