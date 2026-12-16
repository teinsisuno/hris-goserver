package attendance

import (
	"log"
	"net/http"

	"github.com/go-chi/chi/v5"

	"hris/internal/auth"
	"hris/internal/core"
	"hris/internal/modules/leave"
	"hris/internal/modules/schedule"
	"hris/internal/platform/pagesettings"
)

type handler struct {
	deps     *core.Deps
	schedule *schedule.Service
	leave    *leave.ReadService
	pages    *pagesettings.Service
	config   *ConfigService
	read     *ReadService
}

func newHandler(d *core.Deps) *handler {
	return &handler{
		deps:     d,
		schedule: schedule.NewService(d.DB),
		leave:    leave.NewReadService(d.DB),
		pages:    pagesettings.New(pagesettings.NewGormStore(d.DB), pagesettings.DefaultRegistry()),
		config:   NewConfigService(d.DB),
		read:     NewReadService(d.DB),
	}
}

func viewAttendanceForOvertime() func(http.Handler) http.Handler {
	return auth.RequireAnyResourceScope(
		auth.ResourceScope{Resource: "attendances", Scope: auth.ScopeView},
		auth.ResourceScope{Resource: "overtime", Scope: auth.ScopeView},
	)
}

// Mount registers the attendance module routes. Static routes are declared
// before wildcard routes, matching the Laravel route file.
func Mount(r chi.Router, d *core.Deps) {
	h := newHandler(d)

	// Ensure the job table exists, then mark any job left over from a previous
	// process as interrupted. Route tests mount the module with a nil DB.
	if d.DB != nil {
		if err := h.ensureJobsTable(); err != nil {
			log.Printf("attendance: ensure jobs table: %v", err)
		}
		h.recoverInterruptedJobs()
	}

	r.Group(func(r chi.Router) {
		r.Use(d.Auth.RequireAuth)
		r.Use(auth.RequireManagementReadOnly)

		// ========== ATTENDANCE LOGS ==========
		r.With(auth.RequireView("attendance_logs")).Get("/api/v1/attendance/logs/cek", h.logsCek)
		r.With(auth.RequireView("attendance_logs")).Get("/api/v1/attendance/logs/raw-finger/periods", h.rawFingerPeriods)
		r.With(auth.RequireView("attendance_logs")).Get("/api/v1/attendance/logs/raw-finger", h.rawFinger)
		r.With(auth.RequireCreate("attendance_logs")).Get("/api/v1/attendance/logs/import/template", h.importTemplate)
		r.With(auth.RequireCreate("attendance_logs")).Post("/api/v1/attendance/logs/import", h.importStore)
		r.With(auth.RequireCreate("attendance_logs")).Get("/api/v1/attendance/logs/import/status/{batch}", h.importStatus)
		r.With(auth.RequireView("attendance_logs")).Get("/api/v1/attendance/logs/stats", h.logsStats)
		r.With(auth.RequireCreate("attendance_logs")).Post("/api/v1/attendance/logs/import-bin", h.importBin)
		r.With(auth.RequireView("attendance_logs")).Get("/api/v1/attendance/logs", h.logsIndex)
		r.With(auth.RequireDelete("attendance_logs")).Delete("/api/v1/attendance/logs/batch/{batch}", h.logsDeleteBatch)

		// ========== ATTENDANCE PREPARE ==========
		r.With(auth.RequireCreate("attendances")).Post("/api/v1/attendance/prepare/sync", h.prepareSync)
		r.With(viewAttendanceForOvertime()).Get("/api/v1/attendance/prepare/list", h.prepareList)
		r.With(viewAttendanceForOvertime()).Get("/api/v1/attendance/prepare/stats", h.prepareStats)
		r.With(viewAttendanceForOvertime()).Get("/api/v1/attendance/prepare/overtime-summary", h.prepareOvertimeSummary)
		r.With(auth.RequireView("attendance_export")).Get("/api/v1/attendance/prepare/overtime-summary/export", h.prepareOvertimeSummaryExport)
		r.With(viewAttendanceForOvertime()).Get("/api/v1/attendance/prepare/overtime-navigation", h.prepareOvertimeNavigation)
		r.With(auth.RequireView("attendance_export")).Get("/api/v1/attendance/prepare/overtime-detail/export", h.prepareOvertimeDetailExport)
		r.With(auth.RequireView("attendance_export")).Get("/api/v1/attendance/prepare/overtime-roster/export", h.prepareRosterExport)
		r.With(auth.RequireUpdate("attendances")).Post("/api/v1/attendance/prepare/lengkapi", h.prepareLengkapi)
		r.With(auth.RequireUpdate("attendances")).Post("/api/v1/attendance/prepare/lengkapi-jkt", h.prepareLengkapiJKT)
		r.With(auth.RequireCreate("overtime")).Post("/api/v1/attendance/prepare/hitung-lembur", h.prepareHitungLembur)
		r.With(auth.RequireCreate("overtime")).Post("/api/v1/attendance/prepare/hitung-uang-lembur", h.prepareHitungUangLembur)
		r.With(auth.RequireCreate("overtime")).Post("/api/v1/attendance/prepare/manual-overtime", h.prepareManualOvertime)
		r.With(auth.RequireUpdate("attendances")).Post("/api/v1/attendance/prepare/lock", h.prepareLock)
		r.With(viewAttendanceForOvertime()).Get("/api/v1/attendance/prepare/employee-groups", h.prepareEmployeeGroups)
		r.With(viewAttendanceForOvertime()).Get("/api/v1/attendance/prepare/jobs", h.jobHistory)
		r.With(viewAttendanceForOvertime()).Get("/api/v1/attendance/prepare/jobs/{id}", h.jobStatus)

		// ========== ATTENDANCE AUDIT ==========
		r.With(auth.RequireUpdate("attendances")).Post("/api/v1/attendance/audit", h.auditStart)
		r.With(auth.RequireView("attendances")).Get("/api/v1/attendance/audit/employees", h.auditEmployees)
		r.With(auth.RequireView("attendances")).Get("/api/v1/attendance/audit/{auditId}", h.auditStatus)
		r.With(auth.RequireView("attendances")).Get("/api/v1/attendance/audit/{auditId}/results", h.auditResults)
		r.With(auth.RequireView("attendances")).Get("/api/v1/attendance/audit/{auditId}/bulk/preview", h.auditBulkPreview)
		r.With(auth.RequireUpdate("attendances")).Post("/api/v1/attendance/audit/{auditId}/bulk", h.auditBulkApply)
		r.With(auth.RequireUpdate("attendances")).Post("/api/v1/attendance/audit/row", h.auditRow)

		// ========== CONSECUTIVE DAYS ==========
		r.With(auth.RequireView("consecutive_days")).Get("/api/v1/attendance/consecutive", h.consecutiveList)
		r.With(auth.RequireView("attendance_export")).Get("/api/v1/attendance/consecutive/export", h.consecutiveExport)
		r.With(auth.RequireCreate("consecutive_days")).Get("/api/v1/attendance/consecutive/import/status/{batch}", h.consecutiveImportStatus)
		r.With(auth.RequireCreate("consecutive_days")).Post("/api/v1/attendance/consecutive/import", h.consecutiveImportStore)
		r.With(auth.RequireCreate("consecutive_days")).Post("/api/v1/attendance/consecutive", h.consecutiveStore)
		r.With(auth.RequireUpdate("consecutive_days")).Put("/api/v1/attendance/consecutive/{id}", h.consecutiveUpdate)
		r.With(auth.RequireDelete("consecutive_days")).Delete("/api/v1/attendance/consecutive/{id}", h.consecutiveDestroy)

		// ========== RESUME KEHADIRAN ==========
		r.With(auth.RequireView("attendances")).Get("/api/v1/attendance/recap", h.recapList)
		r.With(auth.RequireView("attendance_export")).Get("/api/v1/attendance/recap/export", h.recapExport)
		r.With(auth.RequireUpdate("attendances")).Post("/api/v1/attendance/recap/save", h.recapSave)

		// ========== ATTENDANCE CONFIGS ==========
		configRead := auth.RequireAnyResourceScope(
			auth.ResourceScope{Resource: "attendance_configs", Scope: auth.ScopeView},
			auth.ResourceScope{Resource: "attendances", Scope: auth.ScopeView},
		)
		r.With(configRead).Get("/api/v1/attendance/configs", h.configIndex)
		r.With(configRead).Get("/api/v1/attendance/configs/{page}", h.configShow)
		r.With(auth.RequireUpdate("attendance_configs")).Put("/api/v1/attendance/configs/{page}", h.configUpdate)

		// Aturan lembur dan konfigurasi kalkulasi (pindahan dari Settings).
		r.With(auth.RequireView("attendance_configs")).Get("/api/v1/attendance/overtime-rules", h.getOvertime)
		r.With(auth.RequireCreate("attendance_configs")).Post("/api/v1/attendance/overtime-rules", h.storeOvertime)
		r.With(auth.RequireUpdate("attendance_configs")).Put("/api/v1/attendance/overtime-rules/{id}", h.updateOvertime)
		r.With(auth.RequireDelete("attendance_configs")).Delete("/api/v1/attendance/overtime-rules/{id}", h.destroyOvertime)

		r.With(auth.RequireView("attendance_configs")).Get("/api/v1/attendance/calculator-configs", h.getCalculator)
		r.With(auth.RequireCreate("attendance_configs")).Post("/api/v1/attendance/calculator-configs", h.storeCalculator)
		r.With(auth.RequireUpdate("attendance_configs")).Put("/api/v1/attendance/calculator-configs/{id}", h.updateCalculator)
		r.With(auth.RequireDelete("attendance_configs")).Delete("/api/v1/attendance/calculator-configs/{id}", h.destroyCalculator)

		// ========== MANUAL SYNC ==========
		r.With(auth.RequireView("attendances")).Get("/api/v1/attendance/manual-sync/data", h.manualSyncData)
		r.With(auth.RequireView("attendances")).Get("/api/v1/attendance/manual-sync/employees", h.manualSyncEmployees)
		r.With(auth.RequireCreate("attendances")).Post("/api/v1/attendance/manual-sync/fetch", h.manualSyncFetch)
		r.With(auth.RequireView("attendances")).Get("/api/v1/attendance/manual-sync/groups", h.manualSyncGroups)
		r.With(auth.RequireCreate("attendances")).Post("/api/v1/attendance/manual-sync/save", h.manualSyncSave)
		r.With(auth.RequireCreate("attendances")).Post("/api/v1/attendance/manual-sync/push-prepare", h.manualSyncPushPrepare)
		r.With(auth.RequireCreate("attendances")).Post("/api/v1/attendance/manual-sync/lengkapi", h.manualSyncLengkapi)
		r.With(auth.RequireCreate("attendances")).Post("/api/v1/attendance/manual-sync/worktime", h.manualSyncWorktime)

		// ========== AUTO SYNC KEHADIRAN ==========
		r.With(auth.RequireView("attendances")).Get("/api/v1/attendance/auto-sync/data", h.autoSyncData)
		r.With(auth.RequireView("attendances")).Get("/api/v1/attendance/auto-sync/employees", h.autoSyncEmployees)
		r.With(auth.RequireView("attendances")).Get("/api/v1/attendance/auto-sync/stats", h.autoSyncStats)
		r.With(auth.RequireCreate("attendances")).Post("/api/v1/attendance/auto-sync/fetch", h.autoSyncFetch)
		r.With(auth.RequireUpdate("attendances")).Post("/api/v1/attendance/auto-sync/lengkapi", h.autoSyncLengkapi)
		r.With(auth.RequireUpdate("attendances")).Post("/api/v1/attendance/auto-sync/worktime", h.autoSyncWorktime)
		r.With(auth.RequireView("attendances")).Post("/api/v1/attendance/auto-sync/preview", h.autoSyncPreview)
		r.With(auth.RequireUpdate("attendances")).Post("/api/v1/attendance/auto-sync/save", h.autoSyncSave)
		r.With(auth.RequireUpdate("attendances")).Post("/api/v1/attendance/auto-sync/lock", h.autoSyncLock)
	})

	// Keep net/http imported for handler signatures in other files.
	_ = http.MethodGet
}
