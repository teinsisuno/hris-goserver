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
	perm := auth.RequirePermission

	r.Group(func(r chi.Router) {
		r.Use(d.Auth.RequireAuth)

		r.Route("/api/v1/pph", func(r chi.Router) {
			r.With(perm("view pph")).Get("/periods", h.periods)

			r.With(perm("view pph")).Get("/roster", h.rosterIndex)
			r.With(perm("generate pph")).Post("/roster/generate", h.rosterGenerate)
			r.With(perm("manage pph data")).Put("/roster/{id}", h.rosterUpdate)
			r.With(perm("manage pph data")).Delete("/roster/{id}", h.rosterDestroy)

			r.With(perm("view pph")).Get("/annual", h.annualIndex)
			r.With(perm("export pph")).Get("/annual/export", h.annualExport)

			r.With(perm("view pph")).Get("/config", h.configShow)
			r.With(perm("view pph")).Get("/config/versions", h.configVersions)
			r.With(perm("manage pph configs")).Put("/config/general", h.configSaveGeneral)
			r.With(perm("manage pph configs")).Put("/config/ptkp", h.configSavePtkp)
			r.With(perm("manage pph configs")).Put("/config/ter", h.configSaveTer)
			r.With(perm("manage pph configs")).Put("/config/progressive", h.configSaveProgressive)
			r.With(perm("manage pph configs")).Post("/config/publish", h.configPublish)
		})
	})
}
