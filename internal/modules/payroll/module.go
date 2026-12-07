package payroll

import (
	"github.com/go-chi/chi/v5"

	"hris/internal/auth"
	"hris/internal/core"
)

type handler struct{ deps *core.Deps }

// Mount registers the /api/v1/payroll routes. BPJS has its own module and is
// mounted by the router.
func Mount(r chi.Router, d *core.Deps) {
	h := &handler{deps: d}
	perm := auth.RequirePermission

	r.Group(func(r chi.Router) {
		r.Use(d.Auth.RequireAuth)

		r.Route("/api/v1/payroll", func(r chi.Router) {
			// Periode penggajian
			r.With(perm("view payroll")).Get("/periods", h.periodsIndex)
			r.With(perm("manage payroll periods")).Post("/periods", h.periodStore)
			r.With(perm("view payroll")).Get("/periods/{id}", h.periodShow)
			r.With(perm("manage payroll periods")).Put("/periods/{id}", h.periodUpdate)
			r.With(perm("manage payroll periods")).Patch("/periods/{id}", h.periodUpdate)
			r.With(perm("manage payroll periods")).Delete("/periods/{id}", h.periodDestroy)

			// Gaji karyawan — static routes before {id} wildcards
			r.With(perm("view payroll")).Get("/gaji-karyawan", h.gajiIndex)
			r.With(perm("generate payroll")).Post("/gaji-karyawan/simpan", h.gajiSimpan)
			r.With(perm("close payroll")).Post("/gaji-karyawan/finalisasi", h.gajiFinalisasi)
			r.With(perm("lock payroll")).Post("/gaji-karyawan/lock", h.gajiLock)
			r.With(perm("unlock payroll")).Post("/gaji-karyawan/unlock", h.gajiUnlock)
			r.With(perm("generate payroll")).Post("/gaji-karyawan/sync-missing", h.gajiSyncMissing)
			r.With(perm("edit payroll")).Put("/gaji-karyawan/bulk-update-cabang", h.gajiBulkUpdateCabang)
			r.With(perm("edit payroll")).Put("/gaji-karyawan/{id}/upah-lembur", h.gajiUpahLembur)
			r.With(perm("edit payroll")).Put("/gaji-karyawan/{id}/transfer-info", h.gajiTransferInfo)

			// Konfigurasi
			r.With(perm("view payroll")).Get("/configs/{type}", h.configShow)
			r.With(perm("manage payroll configs")).Put("/configs/{type}", h.configUpdate)

			// Slip gaji
			r.With(perm("print payslip")).Get("/payslips", h.payslipIndex)

			// THR
			r.With(perm("view thr")).Get("/thr", h.thrIndex)
			r.With(perm("generate thr")).Post("/thr/generate", h.thrGenerate)
			r.With(perm("generate thr")).Put("/thr/{id}", h.thrUpdate)
			r.With(perm("generate thr")).Delete("/thr/{id}", h.thrDestroy)
		})
	})
}
