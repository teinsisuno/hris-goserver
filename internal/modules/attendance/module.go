package attendance

import (
	"log"
	"net/http"

	"github.com/go-chi/chi/v5"

	"hris/internal/auth"
	"hris/internal/core"
)

type handler struct{ deps *core.Deps }

// Mount registers the attendance module routes. Static routes are declared
// before wildcard routes, matching the Laravel route file.
func Mount(r chi.Router, d *core.Deps) {
	h := &handler{deps: d}

	// Ensure the job table exists, then mark any job left over from a previous
	// process as interrupted.
	if err := h.ensureJobsTable(); err != nil {
		log.Printf("attendance: ensure jobs table: %v", err)
	}
	h.recoverInterruptedJobs()

	r.Group(func(r chi.Router) {
		r.Use(d.Auth.RequireAuth)

		// ========== ATTENDANCE LOGS ==========
		r.With(auth.RequirePermission("view attendance logs")).Get("/api/v1/attendance/logs/cek", h.logsCek)
		r.With(auth.RequirePermission("view attendance logs")).Get("/api/v1/attendance/logs/raw-finger/periods", h.rawFingerPeriods)
		r.With(auth.RequirePermission("view attendance logs")).Get("/api/v1/attendance/logs/raw-finger", h.rawFinger)
		r.With(auth.RequirePermission("import attendances")).Get("/api/v1/attendance/logs/import/template", h.importTemplate)
		r.With(auth.RequirePermission("import attendances")).Post("/api/v1/attendance/logs/import", h.importStore)
		r.With(auth.RequirePermission("import attendances")).Get("/api/v1/attendance/logs/import/status/{batch}", h.importStatus)
		r.With(auth.RequirePermission("view attendance logs")).Get("/api/v1/attendance/logs/stats", h.logsStats)
		r.With(auth.RequirePermission("import attendances")).Post("/api/v1/attendance/logs/import-bin", h.importBin)
		r.With(auth.RequirePermission("view attendance logs")).Get("/api/v1/attendance/logs", h.logsIndex)
		r.With(auth.RequirePermission("delete attendance logs")).Delete("/api/v1/attendance/logs/batch/{batch}", h.logsDeleteBatch)

		// ========== ATTENDANCE PREPARE ==========
		r.With(auth.RequirePermission("sync attendances")).Post("/api/v1/attendance/prepare/sync", h.prepareSync)
		r.With(auth.RequirePermission("view attendances")).Get("/api/v1/attendance/prepare/list", h.prepareList)
		r.With(auth.RequirePermission("view attendances")).Get("/api/v1/attendance/prepare/stats", h.prepareStats)
		r.With(auth.RequirePermission("view attendances")).Get("/api/v1/attendance/prepare/overtime-summary", h.prepareOvertimeSummary)
		r.With(auth.RequirePermission("export attendances")).Get("/api/v1/attendance/prepare/overtime-summary/export", h.prepareOvertimeSummaryExport)
		r.With(auth.RequirePermission("view attendances")).Get("/api/v1/attendance/prepare/overtime-navigation", h.prepareOvertimeNavigation)
		r.With(auth.RequirePermission("export attendances")).Get("/api/v1/attendance/prepare/overtime-detail/export", h.prepareOvertimeDetailExport)
		r.With(auth.RequirePermission("export attendances")).Get("/api/v1/attendance/prepare/overtime-roster/export", h.prepareRosterExport)
		r.With(auth.RequirePermission("edit attendances")).Post("/api/v1/attendance/prepare/lengkapi", h.prepareLengkapi)
		r.With(auth.RequirePermission("edit attendances")).Post("/api/v1/attendance/prepare/lengkapi-jkt", h.prepareLengkapiJKT)
		r.With(auth.RequirePermission("calculate overtime")).Post("/api/v1/attendance/prepare/hitung-lembur", h.prepareHitungLembur)
		r.With(auth.RequirePermission("calculate overtime")).Post("/api/v1/attendance/prepare/hitung-uang-lembur", h.prepareHitungUangLembur)
		r.With(auth.RequirePermission("calculate overtime")).Post("/api/v1/attendance/prepare/manual-overtime", h.prepareManualOvertime)
		r.With(auth.RequirePermission("lock attendances")).Post("/api/v1/attendance/prepare/lock", h.prepareLock)
		r.With(auth.RequirePermission("view attendances")).Get("/api/v1/attendance/prepare/employee-groups", h.prepareEmployeeGroups)
		r.With(auth.RequirePermission("view attendances")).Get("/api/v1/attendance/prepare/jobs", h.jobHistory)
		r.With(auth.RequirePermission("view attendances")).Get("/api/v1/attendance/prepare/jobs/{id}", h.jobStatus)

		// ========== ATTENDANCE AUDIT ==========
		r.With(auth.RequirePermission("edit attendances")).Post("/api/v1/attendance/audit", h.auditStart)
		r.With(auth.RequirePermission("view attendances")).Get("/api/v1/attendance/audit/employees", h.auditEmployees)
		r.With(auth.RequirePermission("view attendances")).Get("/api/v1/attendance/audit/{auditId}", h.auditStatus)
		r.With(auth.RequirePermission("view attendances")).Get("/api/v1/attendance/audit/{auditId}/results", h.auditResults)
		r.With(auth.RequirePermission("view attendances")).Get("/api/v1/attendance/audit/{auditId}/bulk/preview", h.auditBulkPreview)
		r.With(auth.RequirePermission("edit attendances")).Post("/api/v1/attendance/audit/{auditId}/bulk", h.auditBulkApply)
		r.With(auth.RequirePermission("edit attendances")).Post("/api/v1/attendance/audit/row", h.auditRow)

		// ========== CONSECUTIVE DAYS ==========
		r.With(auth.RequirePermission("view attendances")).Get("/api/v1/attendance/consecutive", h.consecutiveList)
		r.With(auth.RequirePermission("export attendances")).Get("/api/v1/attendance/consecutive/export", h.consecutiveExport)
		r.With(auth.RequirePermission("manage consecutive days")).Get("/api/v1/attendance/consecutive/import/status/{batch}", h.consecutiveImportStatus)
		r.With(auth.RequirePermission("manage consecutive days")).Post("/api/v1/attendance/consecutive/import", h.consecutiveImportStore)
		r.With(auth.RequirePermission("manage consecutive days")).Post("/api/v1/attendance/consecutive", h.consecutiveStore)
		r.With(auth.RequirePermission("manage consecutive days")).Put("/api/v1/attendance/consecutive/{id}", h.consecutiveUpdate)
		r.With(auth.RequirePermission("manage consecutive days")).Delete("/api/v1/attendance/consecutive/{id}", h.consecutiveDestroy)

		// ========== RESUME KEHADIRAN ==========
		r.With(auth.RequirePermission("view attendances")).Get("/api/v1/attendance/recap", h.recapList)
		r.With(auth.RequirePermission("export attendances")).Get("/api/v1/attendance/recap/export", h.recapExport)
		r.With(auth.RequirePermission("edit attendances")).Post("/api/v1/attendance/recap/save", h.recapSave)

		// ========== ATTENDANCE CONFIGS ==========
		r.With(auth.RequirePermission("view attendances")).Get("/api/v1/attendance/configs", h.configIndex)
		r.With(auth.RequirePermission("view attendances")).Get("/api/v1/attendance/configs/{page}", h.configShow)
		r.With(auth.RequirePermission("manage attendance configs")).Put("/api/v1/attendance/configs/{page}", h.configUpdate)

		// ========== MANUAL SYNC ==========
		r.With(auth.RequirePermission("view attendances")).Get("/api/v1/attendance/manual-sync/data", h.manualSyncData)
		r.With(auth.RequirePermission("view attendances")).Get("/api/v1/attendance/manual-sync/employees", h.manualSyncEmployees)
		r.With(auth.RequirePermission("sync attendances")).Post("/api/v1/attendance/manual-sync/fetch", h.manualSyncFetch)
		r.With(auth.RequirePermission("view attendances")).Get("/api/v1/attendance/manual-sync/groups", h.manualSyncGroups)
		r.With(auth.RequirePermission("sync attendances")).Post("/api/v1/attendance/manual-sync/save", h.manualSyncSave)
		r.With(auth.RequirePermission("sync attendances")).Post("/api/v1/attendance/manual-sync/push-prepare", h.manualSyncPushPrepare)
		r.With(auth.RequirePermission("sync attendances")).Post("/api/v1/attendance/manual-sync/lengkapi", h.manualSyncLengkapi)
	})

	// Keep net/http imported for handler signatures in other files.
	_ = http.MethodGet
}
