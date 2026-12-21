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
		// Konfigurasi submenu sidebar dibaca semua user terautentikasi
		// (sidebar dimuat juga oleh user tanpa izin view settings).
		r.Get("/api/v1/settings/sidebar-hidden-menus", h.getSidebarHiddenMenus)
		r.With(auth.RequirePermission("manage page settings")).
			Get("/api/v1/settings/employee", h.getEmployeeDefaults)
		r.With(auth.RequirePermission("manage page settings")).
			Post("/api/v1/settings/employee", h.updateEmployeeDefaults)

		// Tipe pola kerja.
		r.With(auth.RequirePermission("view work patterns")).
			Get("/api/v1/settings/work-pattern-types", h.getWorkPatternTypes)
		r.With(auth.RequirePermission("manage work patterns")).
			Put("/api/v1/settings/work-pattern-types/{id}", h.updateWorkPatternType)

		// Cek jadwal.
		r.With(auth.RequirePermission("view rosters")).
			Get("/api/v1/settings/cek-jadwal", h.cekJadwalIndex)
		r.With(auth.RequirePermission("manage rosters")).
			Put("/api/v1/settings/cek-jadwal/{id}/work-pattern", h.cekJadwalUpdateWorkPattern)
		r.With(auth.RequirePermission("manage rosters")).
			Put("/api/v1/settings/cek-jadwal/{id}/kode", h.cekJadwalUpdateKode)
	})
}
