package detect

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"

	"gorm.io/gorm"

	"hris/internal/modules/detect/engine"
)

// Run is one detection run with its progress and summary payloads.
type Run struct {
	ID             int64      `json:"id"`
	UUID           string     `json:"uuid"`
	WorkBaseID     int64      `json:"work_base_id"`
	PayPeriodID    int64      `json:"pay_period_id"`
	StartDate      string     `json:"start_date"`
	EndDate        string     `json:"end_date"`
	Status         string     `json:"status"`
	Phase          string     `json:"phase"`
	Processed      int        `json:"processed"`
	Total          int        `json:"total"`
	Message        string     `json:"message"`
	ConfigSnapshot []byte     `json:"-"`
	InputWatermark []byte     `json:"-"`
	DataWarnings   []byte     `json:"data_warnings"`
	Summary        []byte     `json:"summary"`
	CreatedBy      *int64     `json:"created_by"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
	FinishedAt     *time.Time `json:"finished_at"`
}

// StoredSession is a persisted session with its database identity.
type StoredSession struct {
	ID      int64
	UUID    string
	Session engine.Session
}

// Store owns the att_detect_* tables. The detection engine never writes to
// any HR table; everything it persists lives here.
type Store struct {
	db *gorm.DB
}

func NewStore(db *gorm.DB) *Store {
	return &Store{db: db}
}

var detectDDL = []string{
	`CREATE TABLE IF NOT EXISTS att_detect_runs (
  id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  uuid CHAR(36) NOT NULL UNIQUE,
  work_base_id BIGINT UNSIGNED NOT NULL,
  pay_period_id BIGINT UNSIGNED NOT NULL,
  start_date DATE NOT NULL,
  end_date DATE NOT NULL,
  status VARCHAR(20) NOT NULL DEFAULT 'queued',
  phase VARCHAR(30) NOT NULL DEFAULT '',
  processed INT NOT NULL DEFAULT 0,
  total INT NOT NULL DEFAULT 0,
  message TEXT NULL,
  config_snapshot JSON NULL,
  input_watermark JSON NULL,
  data_warnings JSON NULL,
  summary JSON NULL,
  created_by BIGINT UNSIGNED NULL,
  created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  finished_at TIMESTAMP NULL,
  INDEX idx_detect_runs_scope (work_base_id, pay_period_id, status),
  INDEX idx_detect_runs_created (created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
	`CREATE TABLE IF NOT EXISTS att_detect_sessions (
  id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  uuid CHAR(36) NOT NULL UNIQUE,
  run_id BIGINT UNSIGNED NOT NULL,
  employee_id BIGINT UNSIGNED NOT NULL,
  employee_code VARCHAR(50) NOT NULL DEFAULT '',
  work_date DATE NOT NULL,
  seq INT NOT NULL DEFAULT 1,
  in_time DATETIME NULL,
  out_time DATETIME NULL,
  duration_seconds INT NOT NULL DEFAULT 0,
  status VARCHAR(20) NOT NULL,
  type VARCHAR(20) NOT NULL,
  confidence DECIMAL(5,4) NOT NULL DEFAULT 0,
  needs_audit TINYINT(1) NOT NULL DEFAULT 0,
  audit_codes JSON NULL,
  evidence JSON NULL,
  in_log_ids JSON NULL,
  out_log_ids JSON NULL,
  tap_count INT NOT NULL DEFAULT 0,
  created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
  UNIQUE KEY uk_detect_session (run_id, employee_id, work_date, seq),
  INDEX idx_detect_sessions_date (run_id, work_date),
  INDEX idx_detect_sessions_emp (run_id, employee_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
	`CREATE TABLE IF NOT EXISTS att_detect_profiles (
  id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  run_id BIGINT UNSIGNED NOT NULL,
  employee_id BIGINT UNSIGNED NOT NULL,
  computed_before DATE NOT NULL,
  in_modes JSON NULL,
  out_modes JSON NULL,
  duration_pattern JSON NULL,
  samples INT NOT NULL DEFAULT 0,
  from_population TINYINT(1) NOT NULL DEFAULT 0,
  created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
  UNIQUE KEY uk_detect_profile (run_id, employee_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
	`CREATE TABLE IF NOT EXISTS att_detect_anomalies (
  id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  run_id BIGINT UNSIGNED NOT NULL,
  session_id BIGINT UNSIGNED NOT NULL,
  employee_id BIGINT UNSIGNED NOT NULL,
  work_date DATE NOT NULL,
  code VARCHAR(40) NOT NULL,
  severity VARCHAR(10) NOT NULL DEFAULT 'warning',
  message VARCHAR(255) NOT NULL DEFAULT '',
  created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
  INDEX idx_detect_anom_run (run_id, code),
  INDEX idx_detect_anom_session (session_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
}

func (s *Store) EnsureSchema() error {
	for _, ddl := range detectDDL {
		if err := s.db.Exec(ddl).Error; err != nil {
			return err
		}
	}
	return nil
}

// RecoverStaleRuns marks runs left behind by a previous process as failed so
// they never look active again.
func (s *Store) RecoverStaleRuns() error {
	return s.db.Exec(`UPDATE att_detect_runs
		SET status = 'failed', message = 'proses terputus', finished_at = NOW()
		WHERE status IN ('queued', 'running')`).Error
}

// InsertResults writes sessions, their anomalies, and profile snapshots for a
// run in one transaction. It never touches HR tables.
func (s *Store) InsertResults(runUUID string, results []engine.Result, profiles map[int64]engine.Profile) error {
	var runID int64
	if err := s.db.Raw(`SELECT id FROM att_detect_runs WHERE uuid = ?`, runUUID).Scan(&runID).Error; err != nil {
		return err
	}
	if runID == 0 {
		return fmt.Errorf("detect: run %s not found", runUUID)
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		for _, res := range results {
			for _, sess := range res.Sessions {
				uuid := randomUUID()
				inArg, outArg := nullableTimeArg(sess.InTime), nullableTimeArg(sess.OutTime)
				if err := tx.Exec(`INSERT INTO att_detect_sessions
					(uuid, run_id, employee_id, employee_code, work_date, seq, in_time, out_time,
					 duration_seconds, status, type, confidence, needs_audit, audit_codes, evidence,
					 in_log_ids, out_log_ids, tap_count)
					VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
					uuid, runID, sess.EmpID, sess.EmpCode, sess.WorkDate.Format("2006-01-02"), sess.Seq,
					inArg, outArg, int(sess.Duration.Seconds()), string(sess.Status), string(sess.Type),
					sess.Confidence, sess.NeedsAudit, jsonArg(sess.AuditCodes), jsonArg(sess.Evidence),
					jsonArg(sess.InLogIDs), jsonArg(sess.OutLogIDs), sess.TapCount).Error; err != nil {
					return err
				}
				var sessionID int64
				if err := tx.Raw(`SELECT id FROM att_detect_sessions WHERE uuid = ?`, uuid).Scan(&sessionID).Error; err != nil {
					return err
				}
				for _, code := range sess.AuditCodes {
					if err := tx.Exec(`INSERT INTO att_detect_anomalies
						(run_id, session_id, employee_id, work_date, code, severity)
						VALUES (?, ?, ?, ?, ?, 'warning')`,
						runID, sessionID, sess.EmpID, sess.WorkDate.Format("2006-01-02"), code).Error; err != nil {
						return err
					}
				}
			}
		}

		for empID, p := range profiles {
			duration := map[string]any{
				"median":  p.DurationMedian,
				"stddev":  p.DurationStdDev,
				"samples": p.DurationSamples,
			}
			if err := tx.Exec(`INSERT INTO att_detect_profiles
				(run_id, employee_id, computed_before, in_modes, out_modes, duration_pattern, samples, from_population)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?)
				ON DUPLICATE KEY UPDATE samples = VALUES(samples), from_population = VALUES(from_population)`,
				runID, empID, p.ComputedBefore.Format("2006-01-02"), jsonArg(p.InModes), jsonArg(p.OutModes),
				jsonArg(duration), p.Samples, p.FromPopulation).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

// LoadStoredSessions reads a run's sessions in display order.
func (s *Store) LoadStoredSessions(runUUID string) ([]StoredSession, error) {
	var rows []struct {
		ID              int64          `gorm:"column:id"`
		UUID            string         `gorm:"column:uuid"`
		EmployeeID      int64          `gorm:"column:employee_id"`
		EmployeeCode    string         `gorm:"column:employee_code"`
		WorkDate        time.Time      `gorm:"column:work_date"`
		Seq             int            `gorm:"column:seq"`
		InTime          sql.NullTime   `gorm:"column:in_time"`
		OutTime         sql.NullTime   `gorm:"column:out_time"`
		DurationSeconds int            `gorm:"column:duration_seconds"`
		Status          string         `gorm:"column:status"`
		Type            string         `gorm:"column:type"`
		Confidence      float64        `gorm:"column:confidence"`
		NeedsAudit      bool           `gorm:"column:needs_audit"`
		AuditCodes      []byte         `gorm:"column:audit_codes"`
		Evidence        []byte         `gorm:"column:evidence"`
		InLogIDs        []byte         `gorm:"column:in_log_ids"`
		OutLogIDs       []byte         `gorm:"column:out_log_ids"`
		TapCount        int            `gorm:"column:tap_count"`
	}
	if err := s.db.Raw(`SELECT id, uuid, employee_id, employee_code, work_date, seq, in_time, out_time,
		duration_seconds, status, type, confidence, needs_audit, audit_codes, evidence,
		in_log_ids, out_log_ids, tap_count
		FROM att_detect_sessions
		WHERE run_id = (SELECT id FROM att_detect_runs WHERE uuid = ?)
		ORDER BY employee_id, work_date, seq`, runUUID).Scan(&rows).Error; err != nil {
		return nil, err
	}

	out := make([]StoredSession, 0, len(rows))
	for _, r := range rows {
		sess := engine.Session{
			EmpID:      r.EmployeeID,
			EmpCode:    r.EmployeeCode,
			WorkDate:   r.WorkDate,
			Seq:        r.Seq,
			Duration:   time.Duration(r.DurationSeconds) * time.Second,
			Status:     engine.SessionStatus(r.Status),
			Type:       engine.SessionType(r.Type),
			Confidence: r.Confidence,
			NeedsAudit: r.NeedsAudit,
			TapCount:   r.TapCount,
		}
		if r.InTime.Valid {
			t := r.InTime.Time
			sess.InTime = &t
		}
		if r.OutTime.Valid {
			t := r.OutTime.Time
			sess.OutTime = &t
		}
		unmarshalArg(r.AuditCodes, &sess.AuditCodes)
		unmarshalArg(r.Evidence, &sess.Evidence)
		unmarshalArg(r.InLogIDs, &sess.InLogIDs)
		unmarshalArg(r.OutLogIDs, &sess.OutLogIDs)
		out = append(out, StoredSession{ID: r.ID, UUID: r.UUID, Session: sess})
	}
	return out, nil
}

// GetRun reads one run by uuid.
func (s *Store) GetRun(uuid string) (*Run, error) {
	var row struct {
		ID             int64        `gorm:"column:id"`
		UUID           string       `gorm:"column:uuid"`
		WorkBaseID     int64        `gorm:"column:work_base_id"`
		PayPeriodID    int64        `gorm:"column:pay_period_id"`
		StartDate      string       `gorm:"column:start_date"`
		EndDate        string       `gorm:"column:end_date"`
		Status         string       `gorm:"column:status"`
		Phase          string       `gorm:"column:phase"`
		Processed      int          `gorm:"column:processed"`
		Total          int          `gorm:"column:total"`
		Message        sql.NullString `gorm:"column:message"`
		ConfigSnapshot []byte       `gorm:"column:config_snapshot"`
		InputWatermark []byte       `gorm:"column:input_watermark"`
		DataWarnings   []byte       `gorm:"column:data_warnings"`
		Summary        []byte       `gorm:"column:summary"`
		CreatedBy      sql.NullInt64 `gorm:"column:created_by"`
		CreatedAt      time.Time    `gorm:"column:created_at"`
		UpdatedAt      time.Time    `gorm:"column:updated_at"`
		FinishedAt     sql.NullTime `gorm:"column:finished_at"`
	}
	if err := s.db.Raw(`SELECT id, uuid, work_base_id, pay_period_id,
		DATE_FORMAT(start_date,'%Y-%m-%d') AS start_date,
		DATE_FORMAT(end_date,'%Y-%m-%d') AS end_date,
		status, phase, processed, total, message, config_snapshot, input_watermark,
		data_warnings, summary, created_by, created_at, updated_at, finished_at
		FROM att_detect_runs WHERE uuid = ? LIMIT 1`, uuid).Scan(&row).Error; err != nil {
		return nil, err
	}
	if row.ID == 0 {
		return nil, nil
	}
	run := &Run{
		ID: row.ID, UUID: row.UUID, WorkBaseID: row.WorkBaseID, PayPeriodID: row.PayPeriodID,
		StartDate: row.StartDate, EndDate: row.EndDate, Status: row.Status, Phase: row.Phase,
		Processed: row.Processed, Total: row.Total, Message: row.Message.String,
		ConfigSnapshot: row.ConfigSnapshot, InputWatermark: row.InputWatermark,
		DataWarnings: row.DataWarnings, Summary: row.Summary,
		CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}
	if row.CreatedBy.Valid {
		id := row.CreatedBy.Int64
		run.CreatedBy = &id
	}
	if row.FinishedAt.Valid {
		t := row.FinishedAt.Time
		run.FinishedAt = &t
	}
	return run, nil
}

func nullableTimeArg(t *time.Time) any {
	if t == nil {
		return nil
	}
	return *t
}

func jsonArg(v any) any {
	b, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	return string(b)
}

func unmarshalArg(raw []byte, dst any) {
	if len(raw) == 0 {
		return
	}
	_ = json.Unmarshal(raw, dst)
}

func randomUUID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	dst := make([]byte, 36)
	hex.Encode(dst[0:8], b[0:4])
	dst[8] = '-'
	hex.Encode(dst[9:13], b[4:6])
	dst[13] = '-'
	hex.Encode(dst[14:18], b[6:8])
	dst[18] = '-'
	hex.Encode(dst[19:23], b[8:10])
	dst[23] = '-'
	hex.Encode(dst[24:36], b[10:16])
	return string(dst)
}
