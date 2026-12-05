package settings

import (
	"github.com/go-chi/chi/v5"

	"hris/internal/auth"
	"hris/internal/core"
	"hris/internal/platform/pagesettings"
)

type pageSettingsService interface {
	Get(pageKey string) (pagesettings.Record, bool, error)
	Save(pageKey string, settings []byte, userID int64, userName string) (pagesettings.Record, error)
	Reset(pageKey string) error
}

type handler struct {
	deps         *core.Deps
	pageSettings pageSettingsService
}

// Mount registers the /api/v1/settings endpoints owned by this package.
func Mount(r chi.Router, d *core.Deps) {
	h := &handler{
		deps:         d,
		pageSettings: pagesettings.New(pagesettings.NewGormStore(d.DB), pagesettings.DefaultRegistry()),
	}

	r.Group(func(r chi.Router) {
		r.Use(d.Auth.RequireAuth)

		// Pengaturan per halaman (page settings).
		r.With(auth.RequireView("settings")).
			Get("/api/v1/settings/page-settings/{pageKey}", h.pageSettingShow)
		r.With(auth.RequireUpdate("settings")).
			Put("/api/v1/settings/page-settings/{pageKey}", h.pageSettingUpdate)
		r.With(auth.RequireDelete("settings")).
			Delete("/api/v1/settings/page-settings/{pageKey}", h.pageSettingDestroy)

		// Pengaturan platform.
		r.With(auth.RequireView("settings")).
			Get("/api/v1/settings/general", h.getGeneral)
		r.With(auth.RequireUpdate("settings")).
			Post("/api/v1/settings/general", h.updateGeneral)
		r.With(auth.RequirePermission("manage page settings")).
			Get("/api/v1/settings/employee", h.getEmployeeDefaults)
		r.With(auth.RequirePermission("manage page settings")).
			Post("/api/v1/settings/employee", h.updateEmployeeDefaults)
		r.With(auth.RequirePermission("manage page settings")).
			Get("/api/v1/settings/payroll", h.getPayrollSettings)
		r.With(auth.RequirePermission("manage page settings")).
			Post("/api/v1/settings/payroll", h.updatePayrollSettings)

		// Password unlock payroll.
		r.With(auth.RequirePermission("manage payroll lock password")).
			Get("/api/v1/settings/payroll-lock-password", h.getPayrollLockPassword)
		r.With(auth.RequirePermission("manage payroll lock password")).
			Put("/api/v1/settings/payroll-lock-password", h.updatePayrollLockPassword)

		// Tipe pola kerja.
		r.With(auth.RequirePermission("view work patterns")).
			Get("/api/v1/settings/work-pattern-types", h.getWorkPatternTypes)
		r.With(auth.RequirePermission("manage work patterns")).
			Put("/api/v1/settings/work-pattern-types/{id}", h.updateWorkPatternType)

		// Payroll configs.
		r.With(auth.RequirePermission("manage payroll configs")).
			Get("/api/v1/settings/payroll-configs/components", h.getComponents)
		r.With(auth.RequirePermission("manage payroll configs")).
			Post("/api/v1/settings/payroll-configs/components", h.storeComponent)
		r.With(auth.RequirePermission("manage payroll configs")).
			Put("/api/v1/settings/payroll-configs/components/{id}", h.updateComponent)
		r.With(auth.RequirePermission("manage payroll configs")).
			Delete("/api/v1/settings/payroll-configs/components/{id}", h.destroyComponent)

		r.With(auth.RequirePermission("manage payroll configs")).
			Get("/api/v1/settings/payroll-configs/bpjs", h.getBpjs)
		r.With(auth.RequirePermission("manage payroll configs")).
			Post("/api/v1/settings/payroll-configs/bpjs", h.updateBpjs)

		r.With(auth.RequirePermission("view work patterns")).
			Get("/api/v1/settings/payroll-configs/work-patterns", h.getWorkPatterns)

		r.With(auth.RequirePermission("manage payroll configs")).
			Get("/api/v1/settings/payroll-configs/overtime", h.getOvertime)
		r.With(auth.RequirePermission("manage payroll configs")).
			Post("/api/v1/settings/payroll-configs/overtime", h.storeOvertime)
		r.With(auth.RequirePermission("manage payroll configs")).
			Put("/api/v1/settings/payroll-configs/overtime/{id}", h.updateOvertime)
		r.With(auth.RequirePermission("manage payroll configs")).
			Delete("/api/v1/settings/payroll-configs/overtime/{id}", h.destroyOvertime)

		r.With(auth.RequirePermission("manage payroll configs")).
			Get("/api/v1/settings/payroll-configs/calculator", h.getCalculator)
		r.With(auth.RequirePermission("manage payroll configs")).
			Post("/api/v1/settings/payroll-configs/calculator", h.storeCalculator)
		r.With(auth.RequirePermission("manage payroll configs")).
			Put("/api/v1/settings/payroll-configs/calculator/{id}", h.updateCalculator)
		r.With(auth.RequirePermission("manage payroll configs")).
			Delete("/api/v1/settings/payroll-configs/calculator/{id}", h.destroyCalculator)

		r.With(auth.RequirePermission("manage payroll configs")).
			Get("/api/v1/settings/payroll-configs/thr", h.getThr)
		r.With(auth.RequirePermission("manage payroll configs")).
			Post("/api/v1/settings/payroll-configs/thr", h.storeThr)
		r.With(auth.RequirePermission("manage payroll configs")).
			Put("/api/v1/settings/payroll-configs/thr/{id}", h.updateThr)
		r.With(auth.RequirePermission("manage payroll configs")).
			Delete("/api/v1/settings/payroll-configs/thr/{id}", h.destroyThr)

		// Cek jadwal.
		r.With(auth.RequirePermission("view rosters")).
			Get("/api/v1/settings/cek-jadwal", h.cekJadwalIndex)
		r.With(auth.RequirePermission("manage rosters")).
			Put("/api/v1/settings/cek-jadwal/{id}/work-pattern", h.cekJadwalUpdateWorkPattern)
		r.With(auth.RequirePermission("manage rosters")).
			Put("/api/v1/settings/cek-jadwal/{id}/kode", h.cekJadwalUpdateKode)
	})
}
