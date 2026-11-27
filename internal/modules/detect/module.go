package detect

import (
	"log"

	"github.com/go-chi/chi/v5"

	"hris/internal/auth"
	"hris/internal/core"
	"hris/internal/modules/detect/engine"
)

type handler struct {
	deps  *core.Deps
	store *Store
	cfg   engine.Config
}

// Mount registers the detection module. The engine reads only att_raw_logs;
// this module writes only to att_detect_* tables.
func Mount(r chi.Router, d *core.Deps) {
	h := &handler{deps: d, store: NewStore(d.DB), cfg: engine.DefaultConfig()}

	if err := h.store.EnsureSchema(); err != nil {
		log.Printf("detect: ensure schema: %v", err)
	}
	if err := h.store.RecoverStaleRuns(); err != nil {
		log.Printf("detect: recover stale runs: %v", err)
	}

	r.Group(func(r chi.Router) {
		r.Use(d.Auth.RequireAuth)

		r.With(auth.RequirePermission("view attendance logs")).Get("/api/v1/attendance/detect/runs", h.listRuns)
		r.With(auth.RequirePermission("view attendance logs")).Get("/api/v1/attendance/detect/runs/{uuid}", h.runStatus)
		r.With(auth.RequirePermission("edit attendances")).Post("/api/v1/attendance/detect/runs", h.startRun)

		r.With(auth.RequirePermission("view attendance logs")).Get("/api/v1/attendance/detect/sessions", h.detectSessions)
		r.With(auth.RequirePermission("view attendance logs")).Get("/api/v1/attendance/detect/sessions/{id}", h.detectSessionDetail)

		r.With(auth.RequirePermission("view attendances")).Get("/api/v1/attendance/detect/compare", h.detectCompare)

		r.With(auth.RequirePermission("view attendance logs")).Get("/api/v1/attendance/detect/variant-diff", h.variantDiff)
	})
}
