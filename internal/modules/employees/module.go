package employees

import (
	"net/http"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"

	"hris/internal/auth"
	"hris/internal/core"
)

type handler struct {
	deps  *core.Deps
	token *tokenStore

	prevStatusOnce sync.Once
	prevStatusCol  bool
}

func newHandler(d *core.Deps) *handler {
	h := &handler{deps: d, token: newTokenStore(60 * time.Minute)}
	h.prevStatusOnce.Do(func() { h.prevStatusCol = h.columnExists("employee_terminations", "previous_employment_status") })
	return h
}

// Mount registers every route this module owns. Static paths are registered
// before the `{employee}` wildcard, mirroring the Laravel route order.
func Mount(r chi.Router, d *core.Deps) {
	h := newHandler(d)

	r.Group(func(r chi.Router) {
		r.Use(d.Auth.RequireAuth)
		r.Use(auth.RequireManagementReadOnly)

		// ── Impor karyawan ──────────────────────────────────────────────
		r.Group(func(r chi.Router) {
			r.Use(auth.RequireCreate("employees"))
			r.Get("/api/v1/employees/import/columns", h.importColumns)
			r.Post("/api/v1/employees/import/preview", h.importPreview)
			r.Post("/api/v1/employees/import", h.importStore)
		})

		// ── Pengelolaan Karyawan ────────────────────────────────────────
		r.With(auth.RequireView("employee_movements")).
			Get("/api/v1/employees/management", h.managementIndex)

		// ── Urutan karyawan ─────────────────────────────────────────────
		r.With(auth.RequireView("employee_grouping")).
			Get("/api/v1/employees/ordering", h.orderingIndex)
		r.With(auth.RequireAnyScope("employee_grouping", auth.ScopeCreate, auth.ScopeUpdate)).
			Post("/api/v1/employees/ordering/auto-number", h.orderingAutoNumber)
		r.With(auth.RequireAnyScope("employee_grouping", auth.ScopeCreate, auth.ScopeUpdate)).
			Post("/api/v1/employees/ordering/reorder", h.orderingReorder)

		// ── Ekspor ──────────────────────────────────────────────────────
		r.With(auth.RequireView("employees")).
			Get("/api/v1/employees/export", h.export)

		// ── Baca daftar & detail ────────────────────────────────────────
		r.Group(func(r chi.Router) {
			r.Use(auth.RequireView("employees"))
			r.Get("/api/v1/employees", h.index)
			r.Get("/api/v1/employees/stats", h.stats)
			r.Get("/api/v1/employees/options", h.options)
			r.Get("/api/v1/employees/placement", h.placementIndex)

			r.Get("/api/v1/employees/{employee}", h.show)
			r.Get("/api/v1/employees/{employee}/work-histories", h.workHistoriesIndex)
			r.Get("/api/v1/employees/{employee}/position-histories", h.positionHistoriesIndex)
			r.Get("/api/v1/employees/{employee}/families", h.familiesIndex)
			r.Get("/api/v1/employees/{employee}/documents", h.documentsIndex)
		})

		// ── CRUD karyawan ───────────────────────────────────────────────
		r.With(auth.RequireCreate("employees")).
			Post("/api/v1/employees", h.store)

		r.With(auth.RequireUpdate("employees")).Group(func(r chi.Router) {
			// PUT is the contract; POST is accepted as well because the Vue
			// edit form sends multipart via POST + `_method=PUT`.
			r.Put("/api/v1/employees/{employee}", h.update)
			r.Post("/api/v1/employees/{employee}", h.update)
			r.Patch("/api/v1/employees/{employee}", h.update)
			r.Patch("/api/v1/employees/{employee}/toggle-status", h.toggleStatus)

			r.Post("/api/v1/employees/placement", h.placementStore)

			r.Post("/api/v1/employees/{employee}/families", h.familyStore)
			r.Put("/api/v1/employees/{employee}/families/{family}", h.familyUpdate)
			r.Post("/api/v1/employees/{employee}/families/{family}", h.familyUpdate)
			r.Delete("/api/v1/employees/{employee}/families/{family}", h.familyDestroy)

			r.Post("/api/v1/employees/{employee}/documents", h.documentStore)
			r.Put("/api/v1/employees/{employee}/documents/{document}", h.documentUpdate)
			r.Post("/api/v1/employees/{employee}/documents/{document}", h.documentUpdate)
			r.Delete("/api/v1/employees/{employee}/documents/{document}", h.documentDestroy)
			r.Post("/api/v1/employees/{employee}/documents/{document}/verify", h.documentVerify)
		})

		r.With(auth.RequireView("employees")).
			Get("/api/v1/employees/{employee}/documents/{document}/download", h.documentDownload)

		r.With(auth.RequireDelete("employees")).
			Delete("/api/v1/employees/{employee}", h.destroy)

		// ── Mesin pergerakan ────────────────────────────────────────────
		r.With(auth.RequireCreate("employee_movements")).
			Post("/api/v1/employees/{employee}/movements", h.movementStore)

		// Manual CRUD riwayat kerja adalah jalur perbaikan superadmin, bukan
		// tombol pergerakan. Tombol pergerakan memakai POST /movements di atas.
		r.With(auth.RequireRole("superadmin")).Group(func(r chi.Router) {
			r.Post("/api/v1/employees/{employee}/work-histories", h.workHistoryStore)
			r.Post("/api/v1/employees/{employee}/work-histories/historical", h.workHistoryHistoricalStore)
			r.Patch("/api/v1/employees/{employee}/work-histories/{history}", h.workHistoryUpdate)
			r.Put("/api/v1/employees/{employee}/work-histories/{history}", h.workHistoryUpdate)
			r.Delete("/api/v1/employees/{employee}/work-histories/{history}", h.workHistoryDestroy)
			r.Patch("/api/v1/employees/{employee}/work-histories/{history}/periode-aktif", h.workHistorySetActive)

			// Nama lama halaman Riwayat Pekerjaan — alias ke mesin yang sama.
			// Halaman ini akan dihapus pada M3-09.
			r.Post("/api/v1/employees/{employee}/position-histories", h.positionHistoryStore)
			r.Patch("/api/v1/employees/{employee}/position-histories/{history}", h.workHistoryUpdate)
			r.Put("/api/v1/employees/{employee}/position-histories/{history}", h.workHistoryUpdate)
			r.Delete("/api/v1/employees/{employee}/position-histories/{history}", h.workHistoryDestroy)
		})

		// ── Pengakhiran ─────────────────────────────────────────────────
		r.With(auth.RequireView("employee_movements")).
			Get("/api/v1/employees/{employee}/terminations", h.terminationIndex)

		r.With(auth.RequireCreate("employee_movements")).
			Post("/api/v1/employees/{employee}/terminations", h.terminationStore)

		r.With(auth.RequireUpdate("employee_movements")).Group(func(r chi.Router) {
			r.Put("/api/v1/employees/{employee}/terminations/{termination}", h.terminationUpdate)
			r.Post("/api/v1/employees/{employee}/terminations/{termination}", h.terminationUpdate)
			r.Delete("/api/v1/employees/{employee}/terminations/{termination}", h.terminationDestroy)
			r.Post("/api/v1/employees/{employee}/terminations/{termination}/approve", h.terminationApprove)
			r.Post("/api/v1/employees/{employee}/terminations/{termination}/reject", h.terminationReject)
		})
	})
}

func userFrom(r *http.Request) *auth.User {
	return auth.UserFrom(r.Context())
}
