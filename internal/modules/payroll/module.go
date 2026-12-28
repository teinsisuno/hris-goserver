package payroll

import (
	"github.com/go-chi/chi/v5"

	"hris/internal/auth"
	"hris/internal/core"
)

type handler struct{ deps *core.Deps }

// Mount registers the /api/v1/payroll routes.
func Mount(r chi.Router, d *core.Deps) {
	h := &handler{deps: d}

	r.Group(func(r chi.Router) {
		r.Use(d.Auth.RequireAuth)
		r.Use(auth.RequireManagementReadOnly)

		r.Route("/api/v1/payroll", func(r chi.Router) {
			periodRead := auth.RequireAnyResourceScope(
				auth.ResourceScope{Resource: "payroll_periods", Scope: auth.ScopeView},
				auth.ResourceScope{Resource: "payroll_records", Scope: auth.ScopeView},
				auth.ResourceScope{Resource: "payroll_payslips", Scope: auth.ScopeView},
				auth.ResourceScope{Resource: "payroll_thr", Scope: auth.ScopeView},
				auth.ResourceScope{Resource: "payroll_configs", Scope: auth.ScopeView},
				auth.ResourceScope{Resource: "payroll_export", Scope: auth.ScopeView},
			)

			// Periode penggajian
			r.With(periodRead).Get("/periods", h.periodsIndex)
			r.With(auth.RequireCreate("payroll_periods")).Post("/periods", h.periodStore)
			r.With(auth.RequireCreate("payroll_periods")).Post("/periods/generate", h.periodGenerate)
			r.With(auth.RequireView("payroll_periods")).Get("/periods/{id}", h.periodShow)
			r.With(auth.RequireUpdate("payroll_periods")).Put("/periods/{id}", h.periodUpdate)
			r.With(auth.RequireUpdate("payroll_periods")).Patch("/periods/{id}", h.periodUpdate)
			r.With(auth.RequireDelete("payroll_periods")).Delete("/periods/{id}", h.periodDestroy)

			// Gaji karyawan — static routes before {id} wildcards
			r.With(auth.RequireView("payroll_records")).Get("/gaji-karyawan", h.gajiIndex)
			r.With(auth.RequireAnyScope("payroll_records", auth.ScopeCreate, auth.ScopeUpdate)).Post("/gaji-karyawan/simpan", h.gajiSimpan)
			r.With(auth.RequireUpdate("payroll_records")).Post("/gaji-karyawan/finalisasi", h.gajiFinalisasi)
			r.With(auth.RequireUpdate("payroll_records")).Post("/gaji-karyawan/lock", h.gajiLock)
			r.With(auth.RequireUpdate("payroll_records")).Post("/gaji-karyawan/unlock", h.gajiUnlock)
			r.With(auth.RequireAnyScope("payroll_records", auth.ScopeCreate, auth.ScopeUpdate)).Post("/gaji-karyawan/sync-missing", h.gajiSyncMissing)
			r.With(auth.RequireUpdate("payroll_records")).Put("/gaji-karyawan/bulk-update-cabang", h.gajiBulkUpdateCabang)
			r.With(auth.RequireUpdate("payroll_records")).Put("/gaji-karyawan/{id}/upah-lembur", h.gajiUpahLembur)
			r.With(auth.RequireUpdate("payroll_records")).Put("/gaji-karyawan/{id}/transfer-info", h.gajiTransferInfo)
			r.With(auth.RequireView("payroll_export")).Get("/gaji-karyawan/export", h.gajiExport)

			// Konfigurasi section gaji — payroll_records boleh membaca karena
			// halaman Transfer Bank memakai section untuk memisahkan All In/Print.
			r.With(auth.RequireAnyResourceScope(
				auth.ResourceScope{Resource: "payroll_configs", Scope: auth.ScopeView},
				auth.ResourceScope{Resource: "payroll_records", Scope: auth.ScopeView},
				auth.ResourceScope{Resource: "payroll_payslips", Scope: auth.ScopeView},
			)).Get("/configs/{type}", h.configShow)
			r.With(auth.RequireUpdate("payroll_configs")).Put("/configs/{type}", h.configUpdate)

			// Komponen gaji
			r.With(auth.RequireView("payroll_configs")).Get("/salary-components", h.getComponents)
			r.With(auth.RequireCreate("payroll_configs")).Post("/salary-components", h.storeComponent)
			r.With(auth.RequireUpdate("payroll_configs")).Put("/salary-components/{id}", h.updateComponent)
			r.With(auth.RequireDelete("payroll_configs")).Delete("/salary-components/{id}", h.destroyComponent)

			// Konfigurasi THR
			r.With(auth.RequireView("payroll_configs")).Get("/thr-configs", h.getThr)
			r.With(auth.RequireCreate("payroll_configs")).Post("/thr-configs", h.storeThr)
			r.With(auth.RequireUpdate("payroll_configs")).Put("/thr-configs/{id}", h.updateThr)
			r.With(auth.RequireDelete("payroll_configs")).Delete("/thr-configs/{id}", h.destroyThr)

			// Pengaturan umum payroll dan password kunci
			r.With(auth.RequireView("payroll_configs")).Get("/settings", h.getPayrollSettings)
			r.With(auth.RequireUpdate("payroll_configs")).Post("/settings", h.updatePayrollSettings)
			r.With(auth.RequireView("payroll_lock")).Get("/lock-password", h.getPayrollLockPassword)
			r.With(auth.RequireUpdate("payroll_lock")).Put("/lock-password", h.updatePayrollLockPassword)

			// Slip gaji
			r.With(auth.RequireView("payroll_payslips")).Get("/payslips", h.payslipIndex)

			// THR
			r.With(auth.RequireView("payroll_thr")).Get("/thr", h.thrIndex)
			r.With(auth.RequireAnyScope("payroll_thr", auth.ScopeCreate, auth.ScopeUpdate)).Post("/thr/generate", h.thrGenerate)
			r.With(auth.RequireView("payroll_export")).Get("/thr/export", h.thrExport)
			r.With(auth.RequireUpdate("payroll_thr")).Put("/thr/{id}", h.thrUpdate)
			r.With(auth.RequireUpdate("payroll_thr")).Post("/thr/{id}/status", h.thrStatus)
			r.With(auth.RequireDelete("payroll_thr")).Delete("/thr/{id}", h.thrDestroy)
		})
	})
}
