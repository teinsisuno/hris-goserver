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
		r.Use(auth.RequireManagementReadOnly)

		// ── Pengaturan modul ─────────────────────────────────────────────
		r.With(auth.RequireView("leave_settings")).Get("/api/v1/leave/module-settings", h.getModuleSettings)
		r.With(auth.RequireUpdate("leave_settings")).Put("/api/v1/leave/module-settings", h.updateModuleSettings)

		// ── Jenis cuti ───────────────────────────────────────────────────
		r.With(auth.RequireAnyResourceScope(
			auth.ResourceScope{Resource: "leave", Scope: auth.ScopeView},
			auth.ResourceScope{Resource: "leave_types", Scope: auth.ScopeView},
			auth.ResourceScope{Resource: "leave_settings", Scope: auth.ScopeView},
		)).Get("/api/v1/leave/types", h.getTypes)
		r.With(auth.RequireCreate("leave_types")).Post("/api/v1/leave/types", h.storeType)
		r.With(auth.RequireUpdate("leave_types")).Put("/api/v1/leave/types/{type}", h.updateType)
		r.With(auth.RequireDelete("leave_types")).Delete("/api/v1/leave/types/{type}", h.destroyType)

		// ── Kebijakan ────────────────────────────────────────────────────
		r.With(auth.RequireAnyResourceScope(
			auth.ResourceScope{Resource: "leave", Scope: auth.ScopeView},
			auth.ResourceScope{Resource: "leave_settings", Scope: auth.ScopeView},
			auth.ResourceScope{Resource: "leave_quota", Scope: auth.ScopeView},
		)).Get("/api/v1/leave/policies", h.getPolicies)
		r.With(auth.RequireCreate("leave_settings")).Post("/api/v1/leave/policies", h.storePolicy)
		r.With(auth.RequireUpdate("leave_settings")).Put("/api/v1/leave/policies/{policy}", h.updatePolicy)
		r.With(auth.RequireDelete("leave_settings")).Delete("/api/v1/leave/policies/{policy}", h.destroyPolicy)

		// ── Periode ──────────────────────────────────────────────────────
		r.With(auth.RequireAnyResourceScope(
			auth.ResourceScope{Resource: "leave", Scope: auth.ScopeView},
			auth.ResourceScope{Resource: "leave_settings", Scope: auth.ScopeView},
			auth.ResourceScope{Resource: "leave_quota", Scope: auth.ScopeView},
		)).Get("/api/v1/leave/periods", h.getPeriods)
		r.With(auth.RequireCreate("leave_settings")).Post("/api/v1/leave/periods", h.storePeriod)
		r.With(auth.RequireUpdate("leave_settings")).Put("/api/v1/leave/periods/{period}", h.updatePeriod)
		r.With(auth.RequireDelete("leave_settings")).Delete("/api/v1/leave/periods/{period}", h.destroyPeriod)

		// ── Pengajuan ────────────────────────────────────────────────────
		r.With(auth.RequireView("leave")).Get("/api/v1/leave/requests", h.indexRequests)
		r.With(auth.RequireCreate("leave")).Post("/api/v1/leave/requests", h.storeRequest)

		// Static paths before {id}.
		r.With(auth.RequireCreate("leave")).Post("/api/v1/leave/requests/import/preview", h.importPreview)
		r.With(auth.RequireCreate("leave")).Post("/api/v1/leave/requests/import", h.importStore)
		r.With(auth.RequireUpdate("leave")).Post("/api/v1/leave/requests/bulk-approve", h.bulkApprove)
		r.With(auth.RequireUpdate("leave")).Post("/api/v1/leave/requests/bulk-reject", h.bulkReject)
		r.With(auth.RequireUpdate("leave")).Post("/api/v1/leave/requests/bulk-cancel", h.bulkCancel)
		r.With(auth.RequireAnyScope("leave", auth.ScopeCreate, auth.ScopeUpdate)).Post("/api/v1/leave/requests/approve-print", h.approveAndPrint)

		r.With(auth.RequireView("leave")).Get("/api/v1/leave/requests/{id}", h.showRequest)
		r.With(auth.RequireUpdate("leave")).Put("/api/v1/leave/requests/{id}", h.updateRequest)
		r.With(auth.RequireUpdate("leave")).Post("/api/v1/leave/requests/{id}/approve", h.approveRequest)
		r.With(auth.RequireUpdate("leave")).Post("/api/v1/leave/requests/{id}/reject", h.rejectRequest)
		r.With(auth.RequireUpdate("leave")).Post("/api/v1/leave/requests/{id}/cancel", h.cancelRequest)
		r.With(auth.RequireView("leave")).Get("/api/v1/leave/requests/{id}/print", h.printForm)
		r.With(auth.RequireUpdate("leave")).Patch("/api/v1/leave/requests/{id}/tanggal-masuk", h.updateTanggalMasuk)

		// ── Dokumen pendukung ────────────────────────────────────────────
		r.With(auth.RequireView("leave")).Get("/api/v1/leave/requests/{id}/documents", h.indexDocuments)
		r.With(auth.RequireAnyScope("leave", auth.ScopeCreate, auth.ScopeUpdate)).Post("/api/v1/leave/requests/{id}/documents", h.storeDocument)
		r.With(auth.RequireDelete("leave")).Delete("/api/v1/leave/documents/{id}", h.destroyDocument)

		// ── Saldo & buku besar ───────────────────────────────────────────
		r.With(auth.RequireView("leave")).Get("/api/v1/leave/balances", h.balances)
		r.With(auth.RequireView("leave")).Get("/api/v1/leave/employee-balance", h.employeeBalance)
		r.With(auth.RequireView("leave")).Get("/api/v1/leave/ledger", h.ledgerHistory)
		r.With(auth.RequireAnyScope("leave_settings", auth.ScopeCreate, auth.ScopeUpdate)).Post("/api/v1/leave/ledger/adjustment", h.storeAdjustment)

		// ── Kuota & periode ──────────────────────────────────────────────
		r.With(auth.RequireView("leave_quota")).Get("/api/v1/leave/accrual/preview", h.accrualPreview)
		r.With(auth.RequireCreate("leave_quota")).Post("/api/v1/leave/generate-quota", h.generateQuota)
		r.With(auth.RequireUpdate("leave_settings")).Post("/api/v1/leave/recap-period", h.recapPeriod)
		r.With(auth.RequireUpdate("leave_settings")).Post("/api/v1/leave/calibrate", h.calibrate)
		r.With(auth.RequireUpdate("leave_settings")).Post("/api/v1/leave/carry-forward/run", h.carryForwardRun)
		r.With(auth.RequireUpdate("leave_settings")).Post("/api/v1/leave/carry-forward/expire", h.carryForwardExpire)

		// ── Kalender & rekap ─────────────────────────────────────────────
		r.With(auth.RequireView("leave")).Get("/api/v1/leave/calendar", h.calendar)
		r.With(auth.RequireView("leave")).Get("/api/v1/leave/report/recap", h.recapReport)
		r.With(auth.RequireView("leave")).Get("/api/v1/leave/report/recap/export", h.recapReportExport)

		// ── Ekspor ───────────────────────────────────────────────────────
		r.With(auth.RequireView("leave")).Get("/api/v1/leave/export/requests", h.exportRequests)
		r.With(auth.RequireView("leave")).Get("/api/v1/leave/export/requests-pdf", h.exportRequestsPDF)
		r.With(auth.RequireView("leave")).Get("/api/v1/leave/export/balances", h.exportBalances)
	})
}
