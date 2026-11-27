package misc

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"hris/internal/auth"
	"hris/internal/config"
	"hris/internal/core"
	"hris/internal/httpx"
)

type handler struct {
	deps    *core.Deps
	guard   *fmGuard
	initErr error
	verify  *auth.LoginLimiter
}

func Mount(r chi.Router, d *core.Deps) {
	h := &handler{deps: d, verify: auth.NewLoginLimiter()}
	h.guard, h.initErr = newFMGuard(config.FileManagerDir())

	r.Get("/api", h.root)

	// Mobile login (employee self-service, no permission gate).
	r.Post("/api/mobile/login", h.mobileLogin)

	// Pre-auth instance setup flow (desktop).
	r.Post("/api/v1/instance/store", h.instanceStore)
	r.Post("/api/v1/instance/verify", h.instanceVerify)

	r.Group(func(r chi.Router) {
		r.Use(d.Auth.RequireAuth)

		// --- File manager (superadmin: manage file manager) ---
		r.Group(func(r chi.Router) {
			r.Use(auth.RequirePermission("manage file manager"))
			r.Get("/api/v1/file-manager/browse", h.fmBrowse)
			r.Get("/api/v1/file-manager/tree", h.fmTree)
			r.Post("/api/v1/file-manager/folders", h.fmCreateFolder)
			r.Post("/api/v1/file-manager/rename", h.fmRename)
			r.Post("/api/v1/file-manager/move", h.fmMove)
			r.Post("/api/v1/file-manager/delete", h.fmDelete)
			r.Post("/api/v1/file-manager/upload", h.fmUpload)
			r.Get("/api/v1/file-manager/download", h.fmDownload)
			r.Get("/api/v1/file-manager/preview", h.fmPreview)
			r.Get("/api/v1/file-manager/excel", h.fmExcel)
		})

		// --- Audit logs ---
		r.With(auth.RequirePermission("view audit logs")).
			Get("/api/audit-logs", h.auditLogs)

		// --- Mobile self-service (employee record required, no permission gate) ---
		r.Get("/api/mobile/profile", h.mobileProfile)
		r.Get("/api/mobile/attendance", h.mobileAttendance)
		r.Get("/api/mobile/attendance/summary", h.mobileAttendanceSummary)

		// --- Web push ---
		r.Post("/api/v1/push-subscribe", h.pushSubscribe)

		// --- Instance ---
		r.Get("/api/v1/instance/show", h.instanceShow)

		// --- Konstanta ---
		r.Group(func(r chi.Router) {
			r.Use(auth.RequirePermission("view konstanta"))
			r.Get("/api/v1/konstanta", h.konstantaIndex)
			r.Get("/api/v1/konstanta/options", h.konstantaOptions)
			r.Get("/api/v1/konstanta/shift-external-codes", h.konstantaShiftCodes)
			r.Get("/api/v1/konstanta/groups", h.konstantaGroupsIndex)
			r.Get("/api/v1/konstanta/groups/{grup}", h.konstantaGroupRows)
		})
		r.Group(func(r chi.Router) {
			r.Use(auth.RequirePermission("manage konstanta"))
			r.Post("/api/v1/konstanta/shift-external-codes", h.konstantaStoreShiftCode)
			r.Put("/api/v1/konstanta/shift-external-codes/{id}", h.konstantaUpdateShiftCode)
			r.Delete("/api/v1/konstanta/shift-external-codes/{id}", h.konstantaDestroyShiftCode)
			r.Post("/api/v1/konstanta/groups/{grup}", h.konstantaGroupStore)
			r.Put("/api/v1/konstanta/groups/{grup}/{id}", h.konstantaGroupUpdate)
			r.Delete("/api/v1/konstanta/groups/{grup}/{id}", h.konstantaGroupDestroy)
		})

		// --- Karyawan titipan ---
		r.With(auth.RequirePermission("view karyawan titipan")).
			Get("/api/v1/karyawan-titipan/periods", h.titipanPeriods)
		r.With(auth.RequirePermission("view karyawan titipan")).
			Get("/api/v1/karyawan-titipan/roster", h.titipanRoster)
		r.With(auth.RequirePermission("view karyawan titipan")).
			Get("/api/v1/karyawan-titipan", h.titipanIndex)
		r.With(auth.RequirePermission("view karyawan titipan")).
			Get("/api/v1/karyawan-titipan/", h.titipanIndex)
		r.With(auth.RequirePermission("view karyawan titipan")).
			Get("/api/v1/karyawan-titipan/{id}", h.titipanShow)
		r.With(auth.RequirePermission("manage karyawan titipan")).
			Post("/api/v1/karyawan-titipan/roster/generate", h.titipanGenerate)
		r.With(auth.RequirePermission("manage karyawan titipan")).
			Post("/api/v1/karyawan-titipan/roster/regenerate", h.titipanRegenerate)
		r.With(auth.RequirePermission("manage karyawan titipan")).
			Put("/api/v1/karyawan-titipan/roster/{id}", h.titipanUpdateRoster)
		r.With(auth.RequirePermission("manage karyawan titipan")).
			Post("/api/v1/karyawan-titipan", h.titipanStore)
		r.With(auth.RequirePermission("manage karyawan titipan")).
			Post("/api/v1/karyawan-titipan/", h.titipanStore)
		r.With(auth.RequirePermission("manage karyawan titipan")).
			Put("/api/v1/karyawan-titipan/{id}", h.titipanUpdate)
		r.With(auth.RequirePermission("manage karyawan titipan")).
			Delete("/api/v1/karyawan-titipan/{id}", h.titipanDestroy)

		// --- Admin / roles / permissions (platform routes not mounted elsewhere) ---
		r.Group(func(r chi.Router) {
			r.Use(auth.RequirePermission("manage admins"))
			r.Get("/api/admins", h.adminsIndex)
			r.Post("/api/admins", h.adminsStore)
			r.Get("/api/admins/{id}", h.adminsShow)
			r.Put("/api/admins/{id}", h.adminsUpdate)
			r.Patch("/api/admins/{id}", h.adminsUpdate)
			r.Delete("/api/admins/{id}", h.adminsDestroy)
			r.Post("/api/admins/{id}/sync-roles", h.adminsSyncRoles)

			r.Get("/api/roles", h.rolesIndex)
			r.Post("/api/roles", h.rolesStore)
			r.Put("/api/roles/{id}", h.rolesUpdate)
			r.Delete("/api/roles/{id}", h.rolesDestroy)

			r.Get("/api/permissions", h.permissionsIndex)
			r.Post("/api/permissions", h.permissionsStore)
			r.Put("/api/permissions/{id}", h.permissionsUpdate)
			r.Delete("/api/permissions/{id}", h.permissionsDestroy)
		})
	})
}

func (h *handler) fm() (*fmGuard, error) {
	if h.guard != nil {
		return h.guard, nil
	}
	if h.initErr != nil {
		return nil, h.initErr
	}
	g, err := newFMGuard(config.FileManagerDir())
	if err != nil {
		h.initErr = err
		return nil, err
	}
	h.guard = g
	return g, nil
}

// root mirrors the old /api closure: app name, version and environment.
func (h *handler) root(w http.ResponseWriter, _ *http.Request) {
	httpx.JSON(w, http.StatusOK, httpx.H{
		"app":         "Laravel",
		"version":     "13.0.0",
		"environment": h.deps.Cfg.Env,
	})
}
