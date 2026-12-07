package pph

import (
	"github.com/go-chi/chi/v5"

	"hris/internal/auth"
	"hris/internal/core"
)

type handler struct{ deps *core.Deps }

// Mount registers the /api/v1/pph routes (Pajak Karyawan, Laporan Tahunan,
// Konfigurasi).
func Mount(r chi.Router, d *core.Deps) {
	h := &handler{deps: d}

	r.Group(func(r chi.Router) {
		r.Use(d.Auth.RequireAuth)
		r.Use(auth.RequireManagementReadOnly)

		// Referensi yang dipakai ketiga halaman.
		r.With(auth.RequireAnyResourceScope(
			auth.ResourceScope{Resource: "pph_roster", Scope: auth.ScopeView},
			auth.ResourceScope{Resource: "pph_report", Scope: auth.ScopeView},
			auth.ResourceScope{Resource: "pph_configs", Scope: auth.ScopeView},
		)).Get("/api/v1/pph/periods", h.periods)

		r.With(auth.RequireView("pph_roster")).Get("/api/v1/pph/roster", h.rosterIndex)
		r.With(auth.RequireAnyScope("pph_roster", auth.ScopeCreate, auth.ScopeUpdate)).
			Post("/api/v1/pph/roster/generate", h.rosterGenerate)
		r.With(auth.RequireUpdate("pph_roster")).Put("/api/v1/pph/roster/{id}", h.rosterUpdate)
		r.With(auth.RequireDelete("pph_roster")).Delete("/api/v1/pph/roster/{id}", h.rosterDestroy)

		r.With(auth.RequireView("pph_report")).Get("/api/v1/pph/annual", h.annualIndex)
		r.With(auth.RequireView("pph_export")).Get("/api/v1/pph/annual/export", h.annualExport)

		r.With(auth.RequireView("pph_configs")).Get("/api/v1/pph/config", h.configShow)
		r.With(auth.RequireUpdate("pph_configs")).Put("/api/v1/pph/config/general", h.configSaveGeneral)
		r.With(auth.RequireUpdate("pph_configs")).Put("/api/v1/pph/config/ptkp", h.configSavePtkp)
		r.With(auth.RequireUpdate("pph_configs")).Put("/api/v1/pph/config/ter", h.configSaveTer)
		r.With(auth.RequireUpdate("pph_configs")).Put("/api/v1/pph/config/progressive", h.configSaveProgressive)
		r.With(auth.RequireAnyScope("pph_configs", auth.ScopeCreate, auth.ScopeUpdate)).
			Post("/api/v1/pph/config/publish", h.configPublish)
	})
}
