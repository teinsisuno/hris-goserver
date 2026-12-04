package org

import (
	"github.com/go-chi/chi/v5"

	"hris/internal/auth"
	"hris/internal/core"
)

type handler struct{ deps *core.Deps }

// Mount registers organization routes (work bases, departments, positions and
// the single company/branch profile).
func Mount(r chi.Router, d *core.Deps) {
	h := &handler{deps: d}

	r.Group(func(r chi.Router) {
		r.Use(d.Auth.RequireAuth)
		r.Use(auth.RequireManagementReadOnly)
		r.Route("/api/organization", func(r chi.Router) {
			r.With(auth.RequireView("work_bases")).
				Get("/work-bases/options", h.workBasesOptions)
			r.With(auth.RequireView("work_bases")).
				Get("/work-bases", h.workBasesIndex)
			r.With(auth.RequireCreate("work_bases")).
				Post("/work-bases", h.workBasesStore)
			r.With(auth.RequireUpdate("work_bases")).
				Put("/work-bases/{id}", h.workBasesUpdate)

			r.With(auth.RequireCreate("work_bases")).
				Post("/work-bases/{id}/points", h.workBasePointsStore)
			r.With(auth.RequireUpdate("work_bases")).
				Put("/work-bases/{id}/points/{point_id}", h.workBasePointsUpdate)
			r.With(auth.RequireDelete("work_bases")).
				Delete("/work-bases/{id}/points/{point_id}", h.workBasePointsDestroy)

			r.With(auth.RequireView("departments")).
				Get("/departments/options", h.departmentsOptions)
			r.With(auth.RequireView("departments")).
				Get("/departments", h.departmentsIndex)
			r.With(auth.RequireCreate("departments")).
				Post("/departments", h.departmentsStore)
			r.With(auth.RequireUpdate("departments")).
				Put("/departments/{id}", h.departmentsUpdate)
			r.With(auth.RequireDelete("departments")).
				Delete("/departments/{id}", h.departmentsDestroy)

			r.With(auth.RequireView("positions")).
				Get("/positions/options", h.positionsOptions)
			r.With(auth.RequireView("positions")).
				Get("/positions", h.positionsIndex)
			r.With(auth.RequireCreate("positions")).
				Post("/positions", h.positionsStore)
			r.With(auth.RequireUpdate("positions")).
				Put("/positions/{id}", h.positionsUpdate)
			r.With(auth.RequireDelete("positions")).
				Delete("/positions/{id}", h.positionsDestroy)

			r.With(auth.RequireView("company_profile")).
				Get("/company-profile", h.companyProfileShow)
			r.With(auth.RequireUpdate("company_profile")).
				Post("/company-profile", h.companyProfileUpdate)
		})
	})
}
