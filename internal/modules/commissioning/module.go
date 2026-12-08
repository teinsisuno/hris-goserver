package commissioning

import (
	"github.com/go-chi/chi/v5"

	"hris/internal/auth"
	"hris/internal/core"
)

type handler struct {
	deps *core.Deps
}

func Mount(r chi.Router, d *core.Deps) {
	h := &handler{deps: d}

	r.Group(func(r chi.Router) {
		r.Use(d.Auth.RequireAuth)
		r.Use(auth.RequireManagementReadOnly)

		view := auth.RequireAnyResourceScope(
			auth.ResourceScope{Resource: "commissioning", Scope: auth.ScopeView},
			auth.ResourceScope{Resource: "commissioning_dev", Scope: auth.ScopeView},
			auth.ResourceScope{Resource: "commissioning_hr", Scope: auth.ScopeView},
		)

		r.With(view).Get("/api/v1/commissioning/templates", h.listTemplates)
		r.With(view).Get("/api/v1/commissioning/sessions", h.listSessions)
		r.With(auth.RequireCreate("commissioning")).Post("/api/v1/commissioning/sessions", h.createSession)
		r.With(view).Get("/api/v1/commissioning/sessions/{id}", h.showSession)
		r.With(auth.RequireUpdate("commissioning")).Patch("/api/v1/commissioning/sessions/{id}", h.updateSession)
		r.With(auth.RequireAnyResourceScope(
			auth.ResourceScope{Resource: "commissioning_dev", Scope: auth.ScopeUpdate},
			auth.ResourceScope{Resource: "commissioning_hr", Scope: auth.ScopeUpdate},
			auth.ResourceScope{Resource: "commissioning", Scope: auth.ScopeUpdate},
		)).Put("/api/v1/commissioning/sessions/{id}/items/{itemId}/dev", h.updateDevItem)
		r.With(auth.RequireAnyResourceScope(
			auth.ResourceScope{Resource: "commissioning_dev", Scope: auth.ScopeUpdate},
			auth.ResourceScope{Resource: "commissioning_hr", Scope: auth.ScopeUpdate},
			auth.ResourceScope{Resource: "commissioning", Scope: auth.ScopeUpdate},
		)).Put("/api/v1/commissioning/sessions/{id}/items/{itemId}/hr", h.updateHRItem)
		r.With(auth.RequireAnyResourceScope(
			auth.ResourceScope{Resource: "commissioning_dev", Scope: auth.ScopeUpdate},
			auth.ResourceScope{Resource: "commissioning_hr", Scope: auth.ScopeUpdate},
			auth.ResourceScope{Resource: "commissioning", Scope: auth.ScopeUpdate},
		)).Post("/api/v1/commissioning/sessions/{id}/items/{itemId}/findings", h.createFinding)
		r.With(auth.RequireAnyResourceScope(
			auth.ResourceScope{Resource: "commissioning_dev", Scope: auth.ScopeUpdate},
			auth.ResourceScope{Resource: "commissioning_hr", Scope: auth.ScopeUpdate},
			auth.ResourceScope{Resource: "commissioning", Scope: auth.ScopeUpdate},
		)).Put("/api/v1/commissioning/sessions/{id}/findings/{findingId}", h.updateFinding)
		r.With(view).Get("/api/v1/commissioning/sessions/{id}/signatures/{party}/image", h.signatureImage)
		r.With(auth.RequireAnyResourceScope(
			auth.ResourceScope{Resource: "commissioning_dev", Scope: auth.ScopeUpdate},
			auth.ResourceScope{Resource: "commissioning_hr", Scope: auth.ScopeUpdate},
			auth.ResourceScope{Resource: "commissioning", Scope: auth.ScopeUpdate},
		)).Post("/api/v1/commissioning/sessions/{id}/sign", h.signSession)
		r.With(auth.RequireUpdate("commissioning")).Post("/api/v1/commissioning/sessions/{id}/cancel", h.cancelSession)
		r.With(auth.RequireRole("superadmin")).Post("/api/v1/commissioning/sessions/{id}/reopen", h.reopenSession)
		r.With(view).Get("/api/v1/commissioning/sessions/{id}/export.xlsx", h.exportXLSX)
		r.With(view).Get("/api/v1/commissioning/sessions/{id}/export.pdf", h.exportPDF)
	})
}
