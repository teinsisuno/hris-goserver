package attendance

import (
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"hris/internal/httpx"
)

// Job types used by the Hitung Lembur dan UM engine.
const (
	jobTypeHitungLembur = "hitung_lembur"
	jobTypeHitungUang   = "hitung_uang_lembur"
)

// errDuplicateJob is returned by startJob when the same scope already has an
// active job, or one was created less than 30 seconds ago. Callers compare it
// with errors.Is and answer 409.
var errDuplicateJob = errors.New("attendance: duplicate job")

const attendanceJobsDDL = `CREATE TABLE IF NOT EXISTS attendance_jobs (
  id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  uuid CHAR(36) NOT NULL UNIQUE,
  type VARCHAR(50) NOT NULL,
  work_base_id BIGINT UNSIGNED NOT NULL,
  period_id BIGINT UNSIGNED NULL,
  start_date DATE NOT NULL,
  end_date DATE NOT NULL,
  status VARCHAR(20) NOT NULL DEFAULT 'queued',
  processed INT NOT NULL DEFAULT 0,
  total INT NOT NULL DEFAULT 0,
  message TEXT NULL,
  created_by BIGINT UNSIGNED NULL,
  created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  finished_at TIMESTAMP NULL,
  INDEX idx_jobs_scope (type, work_base_id, start_date, end_date, status)
)`

// ensureJobsTable creates the attendance_jobs table when it does not exist.
// The DDL is idempotent, so it is safe to call on every startup and before
// each startJob.
func (h *handler) ensureJobsTable() error {
	return h.deps.DB.Exec(attendanceJobsDDL).Error
}

// jobScopeKey builds the stable key identifying a job scope (type, work base
// and date range). Kept pure so it can be tested without a database.
func jobScopeKey(jobType string, workBaseID int64, start, end string) string {
	return strings.Join([]string{jobType, fmt.Sprintf("%d", workBaseID), start, end}, "|")
}

// isDuplicateJob reports whether an active job, or a job created within the
// last 30 seconds, already covers the same scope.
func (h *handler) isDuplicateJob(jobType string, workBaseID int64, start, end string) (bool, error) {
	var n int64
	err := h.deps.DB.Raw(`SELECT COUNT(*) FROM attendance_jobs
		WHERE type = ? AND work_base_id = ? AND start_date = ? AND end_date = ?
		  AND (status IN ('queued', 'running')
		       OR created_at > DATE_SUB(NOW(), INTERVAL 30 SECOND))`,
		jobType, workBaseID, start, end).Scan(&n).Error
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

// startJob inserts a queued job for the given scope and returns its uuid.
// periodID == 0 is stored as SQL NULL; created_by stays NULL.
func (h *handler) startJob(jobType string, wb, periodID int64, start, end string, total int) (string, error) {
	if err := h.ensureJobsTable(); err != nil {
		return "", err
	}
	dup, err := h.isDuplicateJob(jobType, wb, start, end)
	if err != nil {
		return "", err
	}
	if dup {
		return "", errDuplicateJob
	}

	id := randomUUID()
	var period any
	if periodID > 0 {
		period = periodID
	}
	if err := h.deps.DB.Exec(`INSERT INTO attendance_jobs
		(uuid, type, work_base_id, period_id, start_date, end_date,
		 status, processed, total, message, created_by, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, 'queued', 0, ?, NULL, NULL, NOW(), NOW())`,
		id, jobType, wb, period, start, end, total).Error; err != nil {
		return "", err
	}
	return id, nil
}

// updateJob marks a job running and stores its progress. It never resurrects a
// terminal job: only queued/running rows are updated.
func (h *handler) updateJob(id string, processed, total int, message string) {
	if err := h.deps.DB.Exec(`UPDATE attendance_jobs
		SET status = 'running', processed = ?, total = ?, message = ?
		WHERE uuid = ? AND status IN ('queued', 'running')`,
		processed, total, message, id).Error; err != nil {
		log.Printf("attendance: update job %s: %v", id, err)
	}
}

// finishJob stores the terminal status, message and finished_at timestamp.
func (h *handler) finishJob(id string, status, message string) {
	if err := h.deps.DB.Exec(`UPDATE attendance_jobs
		SET status = ?, message = ?, finished_at = NOW()
		WHERE uuid = ?`, status, message, id).Error; err != nil {
		log.Printf("attendance: finish job %s: %v", id, err)
	}
}

// recoverInterruptedJobs marks jobs left queued/running by a previous process
// as interrupted. Called once from Mount on startup.
func (h *handler) recoverInterruptedJobs() {
	if err := h.deps.DB.Exec(`UPDATE attendance_jobs
		SET status = 'interrupted', message = 'Server restart', finished_at = NOW()
		WHERE status IN ('queued', 'running')`).Error; err != nil {
		log.Printf("attendance: recover interrupted jobs: %v", err)
	}
}

// ─── Job endpoints ───────────────────────────────────────────────────

type jobRow struct {
	UUID       string         `gorm:"column:uuid"`
	Type       string         `gorm:"column:type"`
	Status     string         `gorm:"column:status"`
	Processed  int            `gorm:"column:processed"`
	Total      int            `gorm:"column:total"`
	Message    sql.NullString `gorm:"column:message"`
	CreatedAt  sql.NullTime   `gorm:"column:created_at"`
	FinishedAt sql.NullTime   `gorm:"column:finished_at"`
}

func jobRowJSON(j jobRow) map[string]any {
	return map[string]any{
		"id":          j.UUID,
		"type":        j.Type,
		"status":      j.Status,
		"processed":   j.Processed,
		"total":       j.Total,
		"message":     nullableString(j.Message),
		"created_at":  nullableDateTime(j.CreatedAt),
		"finished_at": nullableDateTime(j.FinishedAt),
	}
}

const jobSelectColumns = `uuid, type, status, processed, total, message, created_at, finished_at`

// GET /api/v1/attendance/prepare/jobs/{id}
func (h *handler) jobStatus(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	var row jobRow
	err := h.deps.DB.Raw(`SELECT `+jobSelectColumns+` FROM attendance_jobs
		WHERE uuid = ? LIMIT 1`, id).Scan(&row).Error
	if err != nil {
		httpx.JSON(w, http.StatusInternalServerError, httpx.H{"success": false, "message": "Gagal membaca data job."})
		return
	}
	if row.UUID == "" {
		httpx.JSON(w, http.StatusNotFound, httpx.H{"success": false, "message": "Job tidak ditemukan."})
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"success": true, "data": jobRowJSON(row)})
}

// GET /api/v1/attendance/prepare/jobs?limit=20
func (h *handler) jobHistory(w http.ResponseWriter, r *http.Request) {
	limit := intQuery(r, "limit", 20)
	if limit < 1 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}

	var rows []jobRow
	if err := h.deps.DB.Raw(`SELECT `+jobSelectColumns+` FROM attendance_jobs
		ORDER BY created_at DESC, id DESC LIMIT ?`, limit).Scan(&rows).Error; err != nil {
		httpx.JSON(w, http.StatusInternalServerError, httpx.H{"success": false, "message": "Gagal membaca data job."})
		return
	}

	data := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		data = append(data, jobRowJSON(row))
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"success": true, "data": data})
}

// jobTypeImport is persisted so import status survives a restart. Import has
// no work base/date scope, so it uses today's date and bypasses the duplicate
// guard that protects the calculation jobs.
const jobTypeImport = "import"

func (h *handler) startImportJob(createdBy int64) (string, error) {
	if err := h.ensureJobsTable(); err != nil {
		return "", err
	}
	id := randomUUID()
	day := today()
	if err := h.deps.DB.Exec(`INSERT INTO attendance_jobs
		(uuid, type, work_base_id, period_id, start_date, end_date,
		 status, processed, total, message, created_by, created_at, updated_at)
		VALUES (?, ?, 0, NULL, ?, ?, 'queued', 0, 0, NULL, ?, NOW(), NOW())`,
		id, jobTypeImport, day, day, nullableID(createdBy)).Error; err != nil {
		return "", err
	}
	return id, nil
}

func (h *handler) importJobStatus(id string) (jobRow, bool) {
	var rows []jobRow
	h.deps.DB.Raw(`SELECT `+jobSelectColumns+` FROM attendance_jobs
		WHERE uuid = ? AND type = ? LIMIT 1`, id, jobTypeImport).Scan(&rows)
	if len(rows) == 0 {
		return jobRow{}, false
	}
	return rows[0], true
}
