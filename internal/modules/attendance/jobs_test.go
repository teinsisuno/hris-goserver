package attendance

import (
	"database/sql"
	"errors"
	"os"
	"testing"
	"time"

	"gorm.io/gorm"

	"hris/internal/config"
	"hris/internal/core"
	"hris/internal/db"
)

// TestJobScopeKeyStable is pure and must run without a database.
func TestJobScopeKeyStable(t *testing.T) {
	a := jobScopeKey("hitung_lembur", 1, "2026-11-01", "2026-11-30")
	b := jobScopeKey("hitung_lembur", 1, "2026-11-01", "2026-11-30")
	c := jobScopeKey("hitung_lembur", 2, "2026-11-01", "2026-11-30")
	if a != b || a == c || a == "" {
		t.Fatalf("scope key not stable: %q %q %q", a, b, c)
	}
}

// jobTestDB opens the development database, ensures the jobs table and returns
// a handler wired to it. Skipped unless HRIS_ATT_IT=1.
func jobTestDB(t *testing.T) (*gorm.DB, *handler) {
	t.Helper()
	if os.Getenv("HRIS_ATT_IT") != "1" {
		t.Skip("set HRIS_ATT_IT=1 to run against the development database")
	}
	cfg := config.Load()
	gdb, err := db.Open(cfg.DSN)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	h := &handler{deps: &core.Deps{DB: gdb, Cfg: cfg}}
	if err := h.ensureJobsTable(); err != nil {
		t.Fatalf("ensure jobs table: %v", err)
	}
	return gdb, h
}

// jobScratchWorkBase returns a unique work-base id so parallel/repeat runs do
// not touch each other's scratch rows. The dev database holds real data, so
// only rows under this id are deleted.
func jobScratchWorkBase() int64 {
	return 3_000_000_000 + time.Now().UnixNano()%1_000_000_000
}

// HRIS_ATT_IT=1 go test ./internal/modules/attendance -run TestJobDuplicateGuard -v
func TestJobDuplicateGuard(t *testing.T) {
	gdb, h := jobTestDB(t)

	wb := jobScratchWorkBase()
	cleanup := func() {
		if err := gdb.Exec(`DELETE FROM attendance_jobs WHERE work_base_id = ?`, wb).Error; err != nil {
			t.Logf("cleanup work_base_id=%d: %v", wb, err)
		}
	}
	cleanup()
	t.Cleanup(cleanup)

	const (
		start = "2026-11-01"
		end   = "2026-11-30"
	)

	id, err := h.startJob(jobTypeHitungLembur, wb, 0, start, end, 10)
	if err != nil {
		t.Fatalf("first startJob: %v", err)
	}
	if id == "" {
		t.Fatal("first startJob returned empty id")
	}

	// Second start while the first is still queued must be rejected.
	if _, err := h.startJob(jobTypeHitungLembur, wb, 0, start, end, 10); !errors.Is(err, errDuplicateJob) {
		t.Fatalf("second startJob err = %v, want errDuplicateJob", err)
	}

	// Finishing the job does not lift the 30-second guard.
	h.finishJob(id, "done", "selesai")
	if _, err := h.startJob(jobTypeHitungLembur, wb, 0, start, end, 10); !errors.Is(err, errDuplicateJob) {
		t.Fatalf("startJob immediately after finish err = %v, want errDuplicateJob (<30s)", err)
	}

	// Backdating the previous job by 31 seconds allows a new start.
	if err := gdb.Exec(`UPDATE attendance_jobs SET created_at = DATE_SUB(NOW(), INTERVAL 31 SECOND)
		WHERE uuid = ?`, id).Error; err != nil {
		t.Fatalf("backdate created_at: %v", err)
	}
	id2, err := h.startJob(jobTypeHitungLembur, wb, 0, start, end, 10)
	if err != nil {
		t.Fatalf("startJob after backdate: %v", err)
	}
	if id2 == "" {
		t.Fatal("startJob after backdate returned empty id")
	}
}

// HRIS_ATT_IT=1 go test ./internal/modules/attendance -run TestJobRecoverInterrupted -v
func TestJobRecoverInterrupted(t *testing.T) {
	gdb, h := jobTestDB(t)

	wb := jobScratchWorkBase()
	cleanup := func() {
		if err := gdb.Exec(`DELETE FROM attendance_jobs WHERE work_base_id = ?`, wb).Error; err != nil {
			t.Logf("cleanup work_base_id=%d: %v", wb, err)
		}
	}
	cleanup()
	t.Cleanup(cleanup)

	queued := randomUUID()
	running := randomUUID()
	insert := func(uuid, status string) {
		t.Helper()
		if err := gdb.Exec(`INSERT INTO attendance_jobs
			(uuid, type, work_base_id, period_id, start_date, end_date, status, processed, total, message, created_at, updated_at)
			VALUES (?, ?, ?, NULL, '2026-11-01', '2026-11-30', ?, 3, 10, 'in flight', NOW(), NOW())`,
			uuid, jobTypeHitungUang, wb, status).Error; err != nil {
			t.Fatalf("insert %s job: %v", status, err)
		}
	}
	insert(queued, "queued")
	insert(running, "running")

	// recoverInterruptedJobs touches every queued/running row in the real dev
	// database, so snapshot non-scratch active rows and put them back on
	// cleanup.
	type jobSnapshot struct {
		UUID       string         `gorm:"column:uuid"`
		Status     string         `gorm:"column:status"`
		Message    sql.NullString `gorm:"column:message"`
		FinishedAt sql.NullTime   `gorm:"column:finished_at"`
	}
	var others []jobSnapshot
	if err := gdb.Raw(`SELECT uuid, status, message, finished_at FROM attendance_jobs
		WHERE status IN ('queued', 'running') AND work_base_id <> ?`, wb).Scan(&others).Error; err != nil {
		t.Fatalf("snapshot active non-scratch jobs: %v", err)
	}
	t.Cleanup(func() {
		for _, o := range others {
			if err := gdb.Exec(`UPDATE attendance_jobs SET status = ?, message = ?, finished_at = ?
				WHERE uuid = ?`, o.Status, o.Message, o.FinishedAt, o.UUID).Error; err != nil {
				t.Logf("restore non-scratch job %s: %v", o.UUID, err)
			}
		}
	})

	h.recoverInterruptedJobs()

	var rows []struct {
		UUID       string         `gorm:"column:uuid"`
		Status     string         `gorm:"column:status"`
		Message    sql.NullString `gorm:"column:message"`
		FinishedAt sql.NullTime   `gorm:"column:finished_at"`
	}
	if err := gdb.Raw(`SELECT uuid, status, message, finished_at FROM attendance_jobs
		WHERE uuid IN ?`, []string{queued, running}).Scan(&rows).Error; err != nil {
		t.Fatalf("read recovered jobs: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("recovered rows = %d, want 2", len(rows))
	}
	for _, row := range rows {
		if row.Status != "interrupted" {
			t.Errorf("job %s status = %q, want interrupted", row.UUID, row.Status)
		}
		if !row.Message.Valid || row.Message.String != "Server restart" {
			t.Errorf("job %s message = %v, want \"Server restart\"", row.UUID, row.Message)
		}
		if !row.FinishedAt.Valid {
			t.Errorf("job %s finished_at is NULL, want set", row.UUID)
		}
	}
}
