package bpjs

import (
	"github.com/go-chi/chi/v5"
	"gorm.io/gorm"

	"hris/internal/auth"
	"hris/internal/core"
)

// SalaryResolver resolves the salary components BPJS uses as its wage base.
// It is injected by the router (payroll.SalaryValues) so the BPJS package does
// not import Payroll while Payroll reads contributions through ReadService.
type SalaryResolver func(db *gorm.DB, employeeID, periodID int64) (map[string]float64, error)

type handler struct {
	deps   *core.Deps
	salary SalaryResolver
	read   *ReadService
}

// Mount registers the BPJS membership/contribution endpoints and the BPJS
// configuration endpoints. URL paths are unchanged from the legacy modules.
func Mount(r chi.Router, d *core.Deps, salary SalaryResolver) {
	h := &handler{deps: d, salary: salary, read: NewReadService(d.DB)}

	r.Group(func(r chi.Router) {
		r.Use(d.Auth.RequireAuth)
		r.Use(auth.RequireManagementReadOnly)

		// Membership and contributions.
		r.With(auth.RequireAnyResourceScope(
			auth.ResourceScope{Resource: "bpjs_membership", Scope: auth.ScopeView},
			auth.ResourceScope{Resource: "bpjs_contributions", Scope: auth.ScopeView},
		)).Get("/api/v1/bpjs/periods", h.periods)
		r.With(auth.RequireView("bpjs_membership")).
			Get("/api/v1/bpjs/keanggotaan", h.membershipIndex)
		r.With(auth.RequireUpdate("bpjs_membership")).
			Put("/api/v1/bpjs/keanggotaan/{employee}", h.membershipUpdate)

		r.With(auth.RequireView("bpjs_contributions")).
			Get("/api/v1/bpjs/iuran", h.iuranIndex)
		r.With(auth.RequireView("bpjs_export")).
			Get("/api/v1/bpjs/iuran/export", h.iuranExport)
		r.With(auth.RequireCreate("bpjs_contributions")).
			Post("/api/v1/bpjs/generate-iuran", h.generateIuran)

		// Configuration.
		r.With(auth.RequireView("bpjs_configs")).
			Get("/api/v1/settings/bpjs-configs", h.configIndex)
		r.With(auth.RequireView("bpjs_configs")).
			Get("/api/v1/settings/bpjs-configs/{id}", h.configShow)
		r.With(auth.RequireCreate("bpjs_configs")).
			Post("/api/v1/settings/bpjs-configs", h.configStore)
		r.With(auth.RequireUpdate("bpjs_configs")).
			Put("/api/v1/settings/bpjs-configs/{id}", h.configUpdate)
		r.With(auth.RequireUpdate("bpjs_configs")).
			Patch("/api/v1/settings/bpjs-configs/{id}", h.configUpdate)
		r.With(auth.RequireDelete("bpjs_configs")).
			Delete("/api/v1/settings/bpjs-configs/{id}", h.configDestroy)
		r.With(auth.RequireUpdate("bpjs_configs")).
			Post("/api/v1/settings/bpjs-configs/{id}/activate", h.configActivate)
		r.With(auth.RequireUpdate("bpjs_configs")).
			Post("/api/v1/settings/bpjs-configs/{id}/deactivate", h.configDeactivate)
	})
}
