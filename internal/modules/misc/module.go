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
		r.With(auth.RequireView("konstanta")).
			Get("/api/v1/konstanta/options", h.konstantaOptions)
		r.With(auth.RequireView("konstanta")).
			Get("/api/v1/konstanta/shift-external-codes", h.konstantaShiftCodes)
		r.With(auth.RequireView("konstanta")).
			Get("/api/v1/konstanta/groups", h.konstantaGroupsIndex)
		r.With(auth.RequireView("konstanta")).
			Get("/api/v1/konstanta/groups/{grup}", h.konstantaGroupRows)
		r.With(auth.RequireCreate("konstanta")).
			Post("/api/v1/konstanta/shift-external-codes", h.konstantaStoreShiftCode)
		r.With(auth.RequireUpdate("konstanta")).
			Put("/api/v1/konstanta/shift-external-codes/{id}", h.konstantaUpdateShiftCode)
		r.With(auth.RequireDelete("konstanta")).
			Delete("/api/v1/konstanta/shift-external-codes/{id}", h.konstantaDestroyShiftCode)
		r.With(auth.RequireCreate("konstanta")).
			Post("/api/v1/konstanta/groups/{grup}", h.konstantaGroupStore)
		r.With(auth.RequireUpdate("konstanta")).
			Put("/api/v1/konstanta/groups/{grup}/{id}", h.konstantaGroupUpdate)
		r.With(auth.RequireDelete("konstanta")).
			Delete("/api/v1/konstanta/groups/{grup}/{id}", h.konstantaGroupDestroy)

		// --- Karyawan titipan (M3: pindah ke modul Employee) ---
		r.Group(func(r chi.Router) {
			r.Use(auth.RequireManagementReadOnly)
			r.With(auth.RequireView("karyawan_titipan")).
				Get("/api/v1/karyawan-titipan/periods", h.titipanPeriods)
			r.With(auth.RequireView("karyawan_titipan")).
				Get("/api/v1/karyawan-titipan/roster", h.titipanRoster)
			r.With(auth.RequireView("karyawan_titipan")).
				Get("/api/v1/karyawan-titipan", h.titipanIndex)
			r.With(auth.RequireView("karyawan_titipan")).
				Get("/api/v1/karyawan-titipan/", h.titipanIndex)
			r.With(auth.RequireView("karyawan_titipan")).
				Get("/api/v1/karyawan-titipan/{id}", h.titipanShow)
			r.With(auth.RequireCreate("karyawan_titipan")).
				Post("/api/v1/karyawan-titipan/roster/generate", h.titipanGenerate)
			r.With(auth.RequireCreate("karyawan_titipan")).
				Post("/api/v1/karyawan-titipan/roster/regenerate", h.titipanRegenerate)
			r.With(auth.RequireUpdate("karyawan_titipan")).
				Put("/api/v1/karyawan-titipan/roster/{id}", h.titipanUpdateRoster)
			r.With(auth.RequireCreate("karyawan_titipan")).
				Post("/api/v1/karyawan-titipan", h.titipanStore)
			r.With(auth.RequireCreate("karyawan_titipan")).
				Post("/api/v1/karyawan-titipan/", h.titipanStore)
			r.With(auth.RequireUpdate("karyawan_titipan")).
				Put("/api/v1/karyawan-titipan/{id}", h.titipanUpdate)
			r.With(auth.RequireDelete("karyawan_titipan")).
				Delete("/api/v1/karyawan-titipan/{id}", h.titipanDestroy)
		})

		// --- Admin / roles / permissions (platform routes not mounted elsewhere) ---
		r.Group(func(r chi.Router) {
			r.Use(auth.RequireManagementReadOnly)

			r.With(auth.RequireView("admins")).Get("/api/admins", h.adminsIndex)
			r.With(auth.RequireCreate("admins")).Post("/api/admins", h.adminsStore)
			r.With(auth.RequireUpdate("admins")).Put("/api/admins/{id}", h.adminsUpdate)
			r.With(auth.RequireDelete("admins")).Delete("/api/admins/{id}", h.adminsDestroy)
			r.With(auth.RequireUpdate("admins")).Post("/api/admins/{id}/sync-roles", h.adminsSyncRoles)

			r.With(auth.RequireView("admins")).Get("/api/roles", h.rolesIndex)
			r.With(auth.RequireCreate("admins")).Post("/api/roles", h.rolesStore)
			r.With(auth.RequireUpdate("admins")).Put("/api/roles/{id}", h.rolesUpdate)
			r.With(auth.RequireDelete("admins")).Delete("/api/roles/{id}", h.rolesDestroy)

			// Katalog permission bersifat read-only; mutasi dihapus.
			r.With(auth.RequireView("admins")).Get("/api/permissions", h.permissionsIndex)

			// Matriks V/C/U/D — superadmin only.
			r.With(auth.RequireRole("superadmin")).Get("/api/rbac/resources", h.rbacResources)
			r.With(auth.RequireRole("superadmin")).Get("/api/roles/{id}/scopes", h.roleScopesShow)
			r.With(auth.RequireRole("superadmin")).Put("/api/roles/{id}/scopes", h.roleScopesUpdate)
			r.With(auth.RequireRole("superadmin")).Get("/api/users/{id}/scopes", h.userScopesShow)
			r.With(auth.RequireRole("superadmin")).Put("/api/users/{id}/scopes", h.userScopesUpdate)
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
