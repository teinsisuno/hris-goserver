// Package system menyediakan endpoint update aplikasi (khusus superadmin).
// Lihat docs/sistem-update.md.
package system

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"hris/internal/auth"
	"hris/internal/buildinfo"
	"hris/internal/core"
	"hris/internal/httpx"
	"hris/internal/updater"
)

type handler struct {
	deps *core.Deps
}

func Mount(r chi.Router, d *core.Deps) {
	h := &handler{deps: d}
	r.Group(func(r chi.Router) {
		r.Use(d.Auth.RequireAuth)
		r.Use(auth.RequireRole("superadmin"))
		r.Get("/api/system/update", h.status)
		r.Post("/api/system/update/check", h.check)
		r.Post("/api/system/update/apply", h.apply)
	})
}

func (h *handler) currentStatus() updater.Status {
	if h.deps == nil || h.deps.Updater == nil {
		return updater.Status{
			Enabled:        false,
			CurrentVersion: buildinfo.Version,
			Phase:          updater.PhaseIdle,
			SQLFiles:       []string{},
		}
	}
	return h.deps.Updater.Status()
}

func (h *handler) status(w http.ResponseWriter, _ *http.Request) {
	httpx.Data(w, h.currentStatus())
}

func (h *handler) check(w http.ResponseWriter, r *http.Request) {
	if h.deps == nil || h.deps.Updater == nil || !h.currentStatus().Enabled {
		httpx.Data(w, h.currentStatus())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	httpx.Data(w, h.deps.Updater.CheckNow(ctx))
}

func (h *handler) apply(w http.ResponseWriter, _ *http.Request) {
	if h.deps == nil || h.deps.Updater == nil {
		httpx.Err(w, http.StatusBadRequest, "Fitur update tidak aktif.")
		return
	}
	err := h.deps.Updater.ApplyAndRestart()
	switch {
	case err == nil:
		httpx.JSON(w, http.StatusOK, httpx.H{
			"message": "Update sedang dipasang. Server akan restart sebentar lagi.",
			"data":    h.deps.Updater.Status(),
		})
	case errors.Is(err, updater.ErrDisabled):
		httpx.Err(w, http.StatusBadRequest, "Fitur update tidak aktif.")
	case errors.Is(err, updater.ErrNotReady):
		httpx.Err(w, http.StatusConflict, "Update belum siap dipasang.")
	default:
		httpx.Err(w, http.StatusInternalServerError, "Gagal menjalankan pemasangan update.")
	}
}
