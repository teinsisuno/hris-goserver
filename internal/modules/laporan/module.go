package laporan

import (
	"github.com/go-chi/chi/v5"

	"hris/internal/auth"
	"hris/internal/core"
)

// Mount registers the new Laporan module routes under /api/v1/laporan/...
// Paths are distinct from the legacy reports module (which still serves
// /api/v1/reports and /api/v1/laporan/{kehadiran,payroll,cuti} until each
// old page is removed).
func Mount(r chi.Router, d *core.Deps) {
	h := newHandler(d)

	// Dirutekan tanpa Route("/api/v1/laporan") karena modul lama `reports`
	// masih me-mount prefix yang sama sampai halaman-halaman lamanya dihapus.
	// r.Group mendaftarkan path lengkap di mux akar tanpa konflik Mount.
	r.Group(func(r chi.Router) {
		r.Use(d.Auth.RequireAuth)
		r.Use(auth.RequireManagementReadOnly)

		r.With(auth.RequireAnyResourceScope(
			auth.ResourceScope{Resource: "reports", Scope: auth.ScopeView},
			auth.ResourceScope{Resource: "payroll_reports", Scope: auth.ScopeView},
			auth.ResourceScope{Resource: "payroll_records", Scope: auth.ScopeView},
		)).Get("/api/v1/laporan/options", h.options)

		r.With(auth.RequireView("payroll_reports")).Get("/api/v1/laporan/gaji", h.gajiData)
		r.With(auth.RequireView("payroll_reports")).Get("/api/v1/laporan/gaji/export", h.gajiExport)

		r.With(auth.RequireView("reports")).Get("/api/v1/laporan/uang-makan", h.uangMakanData)
		r.With(auth.RequireView("reports")).Get("/api/v1/laporan/uang-makan/export", h.uangMakanExport)

		r.With(auth.RequireView("employee_compensations")).Get("/api/v1/laporan/kompensasi", h.kompensasiData)
		r.With(auth.RequireView("employee_compensations")).Get("/api/v1/laporan/kompensasi/export", h.kompensasiExport)

		r.With(auth.RequireView("payroll_reports")).Get("/api/v1/laporan/resume-gaji", h.resumeGajiData)
		r.With(auth.RequireView("payroll_reports")).Get("/api/v1/laporan/resume-gaji/export", h.resumeGajiExport)

		r.With(auth.RequireView("reports")).Get("/api/v1/laporan/rekap-gaji", h.rekapGajiData)
		r.With(auth.RequireView("reports")).Get("/api/v1/laporan/rekap-gaji/export", h.rekapGajiExport)

		r.With(auth.RequireView("reports")).Get("/api/v1/laporan/absensi-staff", h.absensiStaffData)
		r.With(auth.RequireView("reports")).Get("/api/v1/laporan/absensi-staff/export", h.absensiStaffExport)
		r.With(auth.RequireView("reports")).Get("/api/v1/laporan/absensi-staff/export-group", h.absensiStaffExportGroup)

		r.With(auth.RequireView("reports")).Get("/api/v1/laporan/lembur-staff", h.lemburStaffData)
		r.With(auth.RequireView("reports")).Get("/api/v1/laporan/lembur-staff/export", h.lemburStaffExport)

		r.With(auth.RequireView("reports")).Get("/api/v1/laporan/resume-um-staff", h.resumeUmStaffData)
		r.With(auth.RequireView("reports")).Get("/api/v1/laporan/resume-um-staff/export", h.resumeUmStaffExport)

		r.With(auth.RequireView("reports")).Get("/api/v1/laporan/rekap-absensi-staff", h.rekapAbsensiStaffData)
		r.With(auth.RequireView("reports")).Get("/api/v1/laporan/rekap-absensi-staff/export", h.rekapAbsensiStaffExport)

		r.With(auth.RequireView("payroll_reports")).Get("/api/v1/laporan/rincian-bpjs", h.rincianBpjsData)
		r.With(auth.RequireView("bpjs_export")).Get("/api/v1/laporan/rincian-bpjs/export", h.rincianBpjsExport)

		r.With(auth.RequireView("payroll_reports")).Get("/api/v1/laporan/pph-kompensasi", h.pphKompensasiData)
		r.With(auth.RequireView("payroll_reports")).Get("/api/v1/laporan/pph-kompensasi/export-pph", h.pphKompensasiExportPph)
		r.With(auth.RequireView("payroll_reports")).Get("/api/v1/laporan/pph-kompensasi/export-kompensasi", h.pphKompensasiExportKompensasi)

		r.With(auth.RequireAnyResourceScope(
			auth.ResourceScope{Resource: "reports", Scope: auth.ScopeView},
			auth.ResourceScope{Resource: "payroll_reports", Scope: auth.ScopeView},
			auth.ResourceScope{Resource: "employee_compensations", Scope: auth.ScopeView},
		)).Get("/api/v1/laporan/export-group/options", h.exportGroupOptions)
		r.With(auth.RequireAnyResourceScope(
			auth.ResourceScope{Resource: "reports", Scope: auth.ScopeView},
			auth.ResourceScope{Resource: "payroll_reports", Scope: auth.ScopeView},
			auth.ResourceScope{Resource: "employee_compensations", Scope: auth.ScopeView},
		)).Get("/api/v1/laporan/export-group", h.exportGroup)

		r.With(auth.RequireView("payroll_reports")).Get("/api/v1/laporan/configs/{page}", h.configShow)
		r.With(auth.RequireUpdate("report_configs")).Put("/api/v1/laporan/configs/{page}", h.configUpdate)
	})
}
