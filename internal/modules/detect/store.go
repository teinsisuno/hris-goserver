package detect

import (
	"crypto/rand"
	"encoding/hex"

	"gorm.io/gorm"
)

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
