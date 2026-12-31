package supervisor

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"hris/internal/auth"
	"hris/internal/core"
	"hris/internal/httpx"
)

type handler struct {
	deps *core.Deps
}

// Mount mendaftarkan route engine Supervisor di bawah /api/v1/supervisor.
func Mount(r chi.Router, d *core.Deps) {
	h := &handler{deps: d}

	r.Group(func(r chi.Router) {
		r.Use(d.Auth.RequireAuth)
		r.Use(auth.RequireManagementReadOnly)

		r.With(view("view supervisor dashboard")).Get("/api/v1/supervisor/health", h.health)
		r.With(write("manage supervisor data")).Post("/api/v1/supervisor/update-data", h.updateData)
	})
}

func view(permission string) func(http.Handler) http.Handler {
	return auth.RequirePermission(permission)
}

func write(permission string) func(http.Handler) http.Handler {
	return auth.RequirePermission(permission)
}

func (h *handler) health(w http.ResponseWriter, _ *http.Request) {
	httpx.JSON(w, http.StatusOK, httpx.H{"data": map[string]any{"status": "ok"}})
}
