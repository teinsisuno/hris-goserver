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
		r.Route("/api/organization", func(r chi.Router) {
			r.With(auth.RequirePermission("view work bases")).
				Get("/work-bases/options", h.workBasesOptions)
			r.With(auth.RequirePermission("view work bases")).
				Get("/work-bases", h.workBasesIndex)
			r.With(auth.RequirePermission("manage work bases")).
				Post("/work-bases", h.workBasesStore)
			r.With(auth.RequirePermission("manage work bases")).
				Put("/work-bases/{id}", h.workBasesUpdate)
			r.With(auth.RequirePermission("manage work bases")).
				Delete("/work-bases/{id}", h.workBasesDestroy)

			r.With(auth.RequirePermission("view work bases")).
				Get("/work-bases/{id}/points", h.workBasePointsIndex)
			r.With(auth.RequirePermission("manage work bases")).
				Post("/work-bases/{id}/points", h.workBasePointsStore)
			r.With(auth.RequirePermission("manage work bases")).
				Put("/work-bases/{id}/points/{point_id}", h.workBasePointsUpdate)
			r.With(auth.RequirePermission("manage work bases")).
				Delete("/work-bases/{id}/points/{point_id}", h.workBasePointsDestroy)

			r.With(auth.RequirePermission("view departments")).
				Get("/departments/options", h.departmentsOptions)
			r.With(auth.RequirePermission("view departments")).
				Get("/departments", h.departmentsIndex)
			r.With(auth.RequirePermission("create departments")).
				Post("/departments", h.departmentsStore)
			r.With(auth.RequirePermission("view departments")).
				Get("/departments/{id}", h.departmentsShow)
			r.With(auth.RequirePermission("edit departments")).
				Put("/departments/{id}", h.departmentsUpdate)
			r.With(auth.RequirePermission("delete departments")).
				Delete("/departments/{id}", h.departmentsDestroy)

			r.With(auth.RequirePermission("view positions")).
				Get("/positions/options", h.positionsOptions)
			r.With(auth.RequirePermission("view positions")).
				Get("/positions", h.positionsIndex)
			r.With(auth.RequirePermission("create positions")).
				Post("/positions", h.positionsStore)
			r.With(auth.RequirePermission("view positions")).
				Get("/positions/{id}", h.positionsShow)
			r.With(auth.RequirePermission("edit positions")).
				Put("/positions/{id}", h.positionsUpdate)
			r.With(auth.RequirePermission("delete positions")).
				Delete("/positions/{id}", h.positionsDestroy)

			r.With(auth.RequirePermission("view companies")).
				Get("/company-profile", h.companyProfileShow)
			r.With(auth.RequirePermission("manage company profile")).
				Post("/company-profile", h.companyProfileUpdate)
		})
	})
}
