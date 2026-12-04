package leave

import (
	"github.com/go-chi/chi/v5"

	"hris/internal/auth"
	"hris/internal/core"
)

// Mount registers every /api/v1/leave route (ported from the Laravel module).
func Mount(r chi.Router, d *core.Deps) {
	h := newHandler(d)
	startAnniversaryNotifier(d)

	r.Group(func(r chi.Router) {
		r.Use(d.Auth.RequireAuth)

		// ── Pengaturan modul ─────────────────────────────────────────────
		r.With(auth.RequirePermission("view leave")).Get("/api/v1/leave/module-settings", h.getModuleSettings)
		r.With(auth.RequirePermission("manage leave settings")).Put("/api/v1/leave/module-settings", h.updateModuleSettings)

		// ── Jenis cuti ───────────────────────────────────────────────────
		r.With(auth.RequirePermission("view leave")).Get("/api/v1/leave/types", h.getTypes)
		r.With(auth.RequirePermission("manage leave types")).Post("/api/v1/leave/types", h.storeType)
		r.With(auth.RequirePermission("manage leave types")).Put("/api/v1/leave/types/{type}", h.updateType)
		r.With(auth.RequirePermission("manage leave types")).Delete("/api/v1/leave/types/{type}", h.destroyType)

		// ── Kebijakan ────────────────────────────────────────────────────
		r.With(auth.RequirePermission("view leave")).Get("/api/v1/leave/policies", h.getPolicies)
		r.With(auth.RequirePermission("manage leave settings")).Post("/api/v1/leave/policies", h.storePolicy)
		r.With(auth.RequirePermission("manage leave settings")).Put("/api/v1/leave/policies/{policy}", h.updatePolicy)
		r.With(auth.RequirePermission("manage leave settings")).Delete("/api/v1/leave/policies/{policy}", h.destroyPolicy)

		// ── Periode ──────────────────────────────────────────────────────
		r.With(auth.RequirePermission("view leave")).Get("/api/v1/leave/periods", h.getPeriods)
		r.With(auth.RequirePermission("manage leave settings")).Post("/api/v1/leave/periods", h.storePeriod)
		r.With(auth.RequirePermission("manage leave settings")).Put("/api/v1/leave/periods/{period}", h.updatePeriod)
		r.With(auth.RequirePermission("manage leave settings")).Delete("/api/v1/leave/periods/{period}", h.destroyPeriod)

		// ── Pengajuan ────────────────────────────────────────────────────
		r.With(auth.RequirePermission("view leave")).Get("/api/v1/leave/requests", h.indexRequests)
		r.With(auth.RequirePermission("manage leave")).Post("/api/v1/leave/requests", h.storeRequest)

		// Static paths before {id}.
		r.With(auth.RequirePermission("manage leave")).Post("/api/v1/leave/requests/import/preview", h.importPreview)
		r.With(auth.RequirePermission("manage leave")).Post("/api/v1/leave/requests/import", h.importStore)
		r.With(auth.RequirePermission("approve leave")).Post("/api/v1/leave/requests/bulk-approve", h.bulkApprove)
		r.With(auth.RequirePermission("approve leave")).Post("/api/v1/leave/requests/bulk-reject", h.bulkReject)
		r.With(auth.RequirePermission("cancel leave")).Post("/api/v1/leave/requests/bulk-cancel", h.bulkCancel)
		r.With(auth.RequirePermission("approve leave")).Post("/api/v1/leave/requests/approve-print", h.approveAndPrint)

		r.With(auth.RequirePermission("view leave")).Get("/api/v1/leave/requests/{id}", h.showRequest)
		r.With(auth.RequirePermission("manage leave")).Put("/api/v1/leave/requests/{id}", h.updateRequest)
		r.With(auth.RequirePermission("approve leave")).Post("/api/v1/leave/requests/{id}/approve", h.approveRequest)
		r.With(auth.RequirePermission("approve leave")).Post("/api/v1/leave/requests/{id}/reject", h.rejectRequest)
		r.With(auth.RequirePermission("cancel leave")).Post("/api/v1/leave/requests/{id}/cancel", h.cancelRequest)
		r.With(auth.RequirePermission("view leave")).Get("/api/v1/leave/requests/{id}/print", h.printForm)
		r.With(auth.RequirePermission("manage leave")).Patch("/api/v1/leave/requests/{id}/tanggal-masuk", h.updateTanggalMasuk)

		// ── Dokumen pendukung ────────────────────────────────────────────
		r.With(auth.RequirePermission("view leave")).Get("/api/v1/leave/requests/{id}/documents", h.indexDocuments)
		r.With(auth.RequirePermission("manage leave")).Post("/api/v1/leave/requests/{id}/documents", h.storeDocument)
		r.With(auth.RequirePermission("manage leave")).Delete("/api/v1/leave/documents/{id}", h.destroyDocument)

		// ── Perubahan cuti ───────────────────────────────────────────────
		r.With(auth.RequirePermission("view leave")).Get("/api/v1/leave/change-requests", h.indexChangeRequests)
		r.With(auth.RequirePermission("manage leave")).Post("/api/v1/leave/requests/{id}/change", h.storeChangeRequest)
		r.With(auth.RequirePermission("approve leave")).Post("/api/v1/leave/change-requests/{id}/approve", h.approveChangeRequest)
		r.With(auth.RequirePermission("approve leave")).Post("/api/v1/leave/change-requests/{id}/reject", h.rejectChangeRequest)

		// ── Saldo & buku besar ───────────────────────────────────────────
		r.With(auth.RequirePermission("view leave")).Get("/api/v1/leave/balances", h.balances)
		r.With(auth.RequirePermission("view leave")).Get("/api/v1/leave/employee-balance", h.employeeBalance)
		r.With(auth.RequirePermission("view leave")).Get("/api/v1/leave/ledger", h.ledgerHistory)
		r.With(auth.RequirePermission("manage leave settings")).Post("/api/v1/leave/ledger/adjustment", h.storeAdjustment)

		// ── Kuota & periode ──────────────────────────────────────────────
		r.With(auth.RequirePermission("generate leave quota")).Get("/api/v1/leave/accrual/preview", h.accrualPreview)
		r.With(auth.RequirePermission("generate leave quota")).Post("/api/v1/leave/generate-quota", h.generateQuota)
		r.With(auth.RequirePermission("manage leave settings")).Post("/api/v1/leave/recap-period", h.recapPeriod)
		r.With(auth.RequirePermission("manage leave settings")).Post("/api/v1/leave/calibrate", h.calibrate)
		r.With(auth.RequirePermission("manage leave settings")).Post("/api/v1/leave/normalize-period", h.normalizePeriod)

		// ── Kalender ─────────────────────────────────────────────────────
		r.With(auth.RequirePermission("view leave")).Get("/api/v1/leave/calendar", h.calendar)

		// ── Ekspor ───────────────────────────────────────────────────────
		r.With(auth.RequirePermission("export leave")).Get("/api/v1/leave/export/requests", h.exportRequests)
		r.With(auth.RequirePermission("export leave")).Get("/api/v1/leave/export/requests-pdf", h.exportRequestsPDF)
		r.With(auth.RequirePermission("export leave")).Get("/api/v1/leave/export/balances", h.exportBalances)
	})
}
