package reports

import (
	"github.com/go-chi/chi/v5"

	"hris/internal/auth"
	"hris/internal/core"
)

// Mount registers every report route under /api/v1/reports and /api/v1/laporan.
// Static paths are registered before any wildcard; these modules have none.
func Mount(r chi.Router, d *core.Deps) {
	h := newHandler(d)

	r.Route("/api/v1/reports", func(r chi.Router) {
		r.Use(d.Auth.RequireAuth)
		r.Use(auth.RequireManagementReadOnly)

		// ── Legacy lembur (harian / bulanan / resume) ──
		r.With(auth.RequireView("reports")).Get("/lembur/harian", h.legacyLemburHarian)
		r.With(auth.RequireView("report_export")).Get("/lembur/harian/export", h.exportLegacyLemburHarian)
		r.With(auth.RequireView("report_export")).Get("/lembur/harian/print", h.printLegacyLemburHarian)
		r.With(auth.RequireView("reports")).Get("/lembur/bulanan", h.legacyLemburBulanan)
		r.With(auth.RequireView("report_export")).Get("/lembur/bulanan/export", h.exportLegacyLemburBulanan)
		r.With(auth.RequireView("report_export")).Get("/lembur/bulanan/print", h.printLegacyLemburBulanan)
		r.With(auth.RequireView("reports")).Get("/lembur/resume", h.legacyLemburResume)
		r.With(auth.RequireView("report_export")).Get("/lembur/resume/export", h.exportLegacyLemburResume)
		r.With(auth.RequireView("report_export")).Get("/lembur/resume/print", h.printLegacyLemburResume)

		// ── Lembur & Uang Makan (canonical, S15 + Group Karyawan) ──
		r.With(auth.RequireView("reports")).Get("/lembur-uang-makan/options", h.lemburUangMakanOptions)
		r.With(auth.RequireView("reports")).Get("/lembur-uang-makan/detail", h.lemburUangMakanDetail)
		r.With(auth.RequireView("report_export")).Get("/lembur-uang-makan/detail/export", h.exportLemburUangMakanDetail)
		r.With(auth.RequireView("reports")).Get("/lembur-uang-makan/resume", h.lemburUangMakanResume)
		r.With(auth.RequireView("report_export")).Get("/lembur-uang-makan/resume/export", h.exportLemburUangMakanResume)

		// ── Legacy uang makan ──
		r.With(auth.RequireView("reports")).Get("/uang-makan/harian", h.legacyUangMakanHarian)
		r.With(auth.RequireView("report_export")).Get("/uang-makan/harian/export", h.exportLegacyUangMakanHarian)
		r.With(auth.RequireView("report_export")).Get("/uang-makan/harian/print", h.printLegacyUangMakanHarian)
		r.With(auth.RequireView("reports")).Get("/uang-makan/bulanan", h.legacyUangMakanBulanan)
		r.With(auth.RequireView("report_export")).Get("/uang-makan/bulanan/export", h.exportLegacyUangMakanBulanan)
		r.With(auth.RequireView("report_export")).Get("/uang-makan/bulanan/print", h.printLegacyUangMakanBulanan)
		r.With(auth.RequireView("reports")).Get("/uang-makan/resume", h.legacyUangMakanResume)
		r.With(auth.RequireView("report_export")).Get("/uang-makan/resume/export", h.exportLegacyUangMakanResume)
		r.With(auth.RequireView("report_export")).Get("/uang-makan/resume/print", h.printLegacyUangMakanResume)
		r.With(auth.RequireView("reports")).Get("/uang-makan/rekap", h.uangMakanRekap)
		r.With(auth.RequireView("report_export")).Get("/uang-makan/rekap/export", h.exportUangMakanRekap)
		r.With(auth.RequireView("report_export")).Get("/uang-makan/rekap/print", h.printUangMakanRekap)
		r.With(auth.RequireView("reports")).Get("/uang-makan/rekap-resume", h.uangMakanRekapResume)
		r.With(auth.RequireView("report_export")).Get("/uang-makan/rekap-resume/export", h.exportUangMakanRekapResume)
		r.With(auth.RequireView("report_export")).Get("/uang-makan/rekap-resume/print", h.printUangMakanRekapResume)

		// ── BPJS ──
		r.With(auth.RequireView("payroll_reports")).Get("/bpjs/bpjs", h.bpjsReport)
		r.With(auth.RequireView("bpjs_export")).Get("/bpjs/bpjs/export", h.exportBpjsReport)

		// ── Rekap Gaji ──
		r.With(auth.RequireView("payroll_reports")).Get("/rekap-gaji", h.rekapGaji)
		r.With(auth.RequireView("payroll_reports")).Get("/rekap-gaji/export", h.exportRekapGaji)
		r.With(auth.RequireView("payroll_reports")).Get("/rekap-gaji/groups", h.rekapGajiGroups)

		// ── Rekap Kerja ──
		r.With(auth.RequireView("reports")).Get("/rekap-kerja", h.rekapKerja)
		r.With(auth.RequireView("report_export")).Get("/rekap-kerja/export", h.exportRekapKerja)
		r.With(auth.RequireView("report_export")).Get("/rekap-kerja/export-combined", h.exportRekapKerja)
		r.With(auth.RequireView("reports")).Get("/rekap-kerja/groups", h.rekapKerjaGroups)

		// ── Rekap PPh & Kompensasi ──
		r.With(auth.RequireView("payroll_reports")).Get("/rekap-pph-kompensasi", h.rekapPphKompensasi)
		r.With(auth.RequireView("payroll_reports")).Get("/rekap-pph-kompensasi/groups", h.rekapPphKompensasiGroups)
		r.With(auth.RequireView("payroll_reports")).Get("/rekap-pph-kompensasi/export-pph", h.exportRekapPph)
		r.With(auth.RequireView("payroll_reports")).Get("/rekap-pph-kompensasi/export-kompensasi", h.exportRekapKompensasi)

		// ── Pengaturan section laporan (milik Report) ──
		r.With(auth.RequireAnyResourceScope(
			auth.ResourceScope{Resource: "reports", Scope: auth.ScopeView},
			auth.ResourceScope{Resource: "payroll_reports", Scope: auth.ScopeView},
		)).Get("/options", h.reportOptions)
		r.With(auth.RequireAnyResourceScope(
			auth.ResourceScope{Resource: "reports", Scope: auth.ScopeView},
			auth.ResourceScope{Resource: "payroll_reports", Scope: auth.ScopeView},
		)).Get("/configs/{report_type}", h.reportConfigShow)
		r.With(auth.RequireUpdate("report_configs")).Put("/configs/{report_type}", h.reportConfigUpdate)
	})

	r.Route("/api/v1/laporan", func(r chi.Router) {
		r.Use(d.Auth.RequireAuth)
		r.Use(auth.RequireManagementReadOnly)

		// ── Kehadiran ──
		r.With(auth.RequireView("reports")).Get("/kehadiran", h.kehadiranReport)
		r.With(auth.RequireView("report_export")).Get("/kehadiran/export", h.exportKehadiranReport)

		// ── Payroll report ──
		r.With(auth.RequireView("payroll_reports")).Get("/payroll/laporan-payroll", h.laporanPayroll)
		r.With(auth.RequireView("payroll_reports")).Get("/payroll/laporan-payroll/export", h.exportLaporanPayroll)
		r.With(auth.RequireView("payroll_reports")).Get("/payroll/kirim-all", h.kirimAll)
		r.With(auth.RequireView("payroll_reports")).Get("/payroll/kirim-all/export", h.exportKirimAll)
		r.With(auth.RequireView("payroll_reports")).Get("/payroll/detail", h.payrollDetail)
		r.With(auth.RequireView("payroll_reports")).Get("/payroll/detail/export", h.exportPayrollDetail)
		r.With(auth.RequireView("payroll_reports")).Get("/payroll/resume", h.payrollResume)
		r.With(auth.RequireView("payroll_reports")).Get("/payroll/resume/export", h.exportPayrollResume)

		// ── Cuti ──
		r.With(auth.RequireView("reports")).Get("/cuti/rekap", h.leaveRekap)
		r.With(auth.RequireView("reports"), auth.RequireView("report_export")).Get("/cuti/rekap/export", h.exportLeaveRekap)
		r.With(auth.RequireView("reports")).Get("/cuti/saldo", h.leaveSaldo)
		r.With(auth.RequireView("reports"), auth.RequireView("report_export")).Get("/cuti/saldo/export", h.exportLeaveSaldo)
		r.With(auth.RequireView("reports")).Get("/cuti/tren", h.leaveTren)
		r.With(auth.RequireView("reports"), auth.RequireView("report_export")).Get("/cuti/tren/export", h.exportLeaveTren)
	})
}
