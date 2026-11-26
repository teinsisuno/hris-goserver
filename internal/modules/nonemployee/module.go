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
	perm := auth.RequirePermission

	r.Group(func(r chi.Router) {
		r.Use(d.Auth.RequireAuth)

		// ── Statis dulu (jangan sampai tertangkap /{id}) ─────────────────
		r.With(perm("view non employees")).
			Get("/api/v1/non-employees/periods", h.periods)
		r.With(perm("view non employees")).
			Get("/api/v1/non-employees/options", h.options)

		// ── PPh: pencatatan ──────────────────────────────────────────────
		r.With(perm("manage non employee pph data")).
			Post("/api/v1/non-employees/pph/preview", h.pphPreview)
		r.With(perm("manage non employee pph data")).
			Post("/api/v1/non-employees/pph/incomes", h.incomeStore)
		r.With(perm("manage non employee pph data")).
			Put("/api/v1/non-employees/pph/incomes/{id}", h.incomeUpdate)
		r.With(perm("manage non employee pph data")).
			Delete("/api/v1/non-employees/pph/incomes/{id}", h.incomeDestroy)
		r.With(perm("manage non employee pph data")).
			Post("/api/v1/non-employees/pph/recalculate", h.pphRecalculate)

		// ── PPh: laporan ─────────────────────────────────────────────────
		r.With(perm("view non employees")).
			Get("/api/v1/non-employees/pph/recap", h.pphRecap)
		r.With(perm("view non employees")).
			Get("/api/v1/non-employees/pph/annual", h.pphAnnual)
		r.With(perm("export non employee pph")).
			Get("/api/v1/non-employees/pph/recap/export", h.pphRecapExport)
		r.With(perm("export non employee pph")).
			Get("/api/v1/non-employees/pph/annual/export", h.pphAnnualExport)

		// ── Master ───────────────────────────────────────────────────────
		r.With(perm("view non employees")).Get("/api/v1/non-employees", h.index)
		r.With(perm("view non employees")).Get("/api/v1/non-employees/", h.index)
		r.With(perm("manage non employees")).Post("/api/v1/non-employees", h.store)
		r.With(perm("manage non employees")).Post("/api/v1/non-employees/", h.store)
		r.With(perm("view non employees")).Get("/api/v1/non-employees/{id}", h.show)
		r.With(perm("manage non employees")).Put("/api/v1/non-employees/{id}", h.update)
		r.With(perm("manage non employees")).Delete("/api/v1/non-employees/{id}", h.destroy)
	})
}
