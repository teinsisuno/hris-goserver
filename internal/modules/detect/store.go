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
	Mode           string     `json:"mode"`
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
  mode VARCHAR(20) NOT NULL DEFAULT 'pattern',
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
	return s.ensureRunModeColumn()
}

// ensureRunModeColumn menambah kolom mode pada tabel yang dibuat sebelum
// varian deteksi ada. CREATE TABLE IF NOT EXISTS tidak mengubah tabel lama.
func (s *Store) ensureRunModeColumn() error {
	return s.ensureRunModeColumnOn("att_detect_runs")
}

func (s *Store) ensureRunModeColumnOn(table string) error {
	var n int64
	if err := s.db.Raw(`SELECT COUNT(*) FROM information_schema.columns
		WHERE table_schema = DATABASE() AND table_name = ?
		  AND column_name = 'mode'`, table).Scan(&n).Error; err != nil {
		return err
	}
	if n == 0 {
		return s.db.Exec(`ALTER TABLE ` + table + `
			ADD COLUMN mode VARCHAR(20) NOT NULL DEFAULT 'pattern' AFTER status`).Error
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

// GetStoredSession returns one session by database id.
func (s *Store) GetStoredSession(id int64) (*StoredSession, error) {
	var runUUID string
	if err := s.db.Raw(`SELECT r.uuid FROM att_detect_sessions se
		JOIN att_detect_runs r ON r.id = se.run_id WHERE se.id = ?`, id).Scan(&runUUID).Error; err != nil {
		return nil, err
	}
	if runUUID == "" {
		return nil, nil
	}
	all, err := s.LoadStoredSessions(runUUID)
	if err != nil {
		return nil, err
	}
	for i := range all {
		if all[i].ID == id {
			return &all[i], nil
		}
	}
	return nil, nil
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
		Mode           string       `gorm:"column:mode"`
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
		status, mode, phase, processed, total, message, config_snapshot, input_watermark,
		data_warnings, summary, created_by, created_at, updated_at, finished_at
		FROM att_detect_runs WHERE uuid = ? LIMIT 1`, uuid).Scan(&row).Error; err != nil {
		return nil, err
	}
	if row.ID == 0 {
		return nil, nil
	}
	run := &Run{
		ID: row.ID, UUID: row.UUID, WorkBaseID: row.WorkBaseID, PayPeriodID: row.PayPeriodID,
		StartDate: row.StartDate, EndDate: row.EndDate, Status: row.Status, Mode: row.Mode, Phase: row.Phase,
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

// EmployeeCodeMap maps every employee_code and NIP to its employee id.
func (s *Store) EmployeeCodeMap(empIDs []int64) (map[string]int64, map[int64]string, error) {
	codeToEmp := make(map[string]int64)
	empToCode := make(map[int64]string)
	if len(empIDs) == 0 {
		return codeToEmp, empToCode, nil
	}
	var rows []struct {
		ID           int64          `gorm:"column:id"`
		EmployeeCode string         `gorm:"column:employee_code"`
		NIP          sql.NullString `gorm:"column:nip"`
	}
	if err := s.db.Raw(`SELECT id, employee_code, nip FROM employees WHERE id IN ? ORDER BY id`, empIDs).Scan(&rows).Error; err != nil {
		return nil, nil, err
	}
	for _, r := range rows {
		if r.EmployeeCode != "" {
			codeToEmp[r.EmployeeCode] = r.ID
			empToCode[r.ID] = r.EmployeeCode
		}
		if r.NIP.Valid && r.NIP.String != "" {
			codeToEmp[r.NIP.String] = r.ID
			if empToCode[r.ID] == "" {
				empToCode[r.ID] = r.NIP.String
			}
		}
	}
	return codeToEmp, empToCode, nil
}

// FindEmployeeIDs applies S15: period membership for the work base, narrowed to
// employees whose work history overlaps the period.
func (s *Store) FindEmployeeIDs(workBaseID, periodID int64, start, end time.Time) ([]int64, error) {
	var ids []int64
	err := s.db.Raw(`SELECT DISTINCT m.employee_id FROM employee_period_members m
		JOIN employees e ON e.id = m.employee_id AND e.deleted_at IS NULL
		WHERE m.pay_period_id = ? AND m.work_base_id = ?
		  AND EXISTS (
			SELECT 1 FROM employee_work_histories wh
			WHERE wh.employee_id = m.employee_id AND wh.deleted_at IS NULL
			  AND wh.work_base_id = ? AND wh.start_date <= ?
			  AND (wh.end_date IS NULL OR wh.end_date >= ?)
		  )
		ORDER BY m.employee_id`,
		periodID, workBaseID, workBaseID, end.Format("2006-01-02"), start.Format("2006-01-02")).Scan(&ids).Error
	if err != nil {
		return nil, err
	}
	if ids == nil {
		ids = []int64{}
	}
	return ids, nil
}

// EmployeeShiftHints derives each employee's shift direction from their work
// pattern. It deliberately uses the pattern's own shifts, not the per-date
// shift row on the roster, because the shift entered on a given day may be
// wrong. A missing pattern yields no hint.
func (s *Store) EmployeeShiftHints(empIDs []int64, start, end time.Time) (map[int64]engine.ShiftHint, error) {
	out := make(map[int64]engine.ShiftHint)
	if len(empIDs) == 0 {
		return out, nil
	}

	var rows []struct {
		EmployeeID    int64 `gorm:"column:employee_id"`
		WorkPatternID int64 `gorm:"column:work_pattern_id"`
		Count         int64 `gorm:"column:n"`
	}
	if err := s.db.Raw(`SELECT employee_id, work_pattern_id, COUNT(*) AS n
		FROM sch_employee_shift_rosters
		WHERE employee_id IN ? AND date BETWEEN ? AND ? AND work_pattern_id IS NOT NULL
		GROUP BY employee_id, work_pattern_id`, empIDs,
		start.Format("2006-01-02"), end.Format("2006-01-02")).Scan(&rows).Error; err != nil {
		return out, err
	}

	patternOf := make(map[int64]int64)
	best := make(map[int64]int64)
	for _, r := range rows {
		if r.Count > best[r.EmployeeID] {
			best[r.EmployeeID] = r.Count
			patternOf[r.EmployeeID] = r.WorkPatternID
		}
	}
	patternIDs := make([]int64, 0, len(patternOf))
	seen := make(map[int64]bool)
	for _, pid := range patternOf {
		if !seen[pid] {
			seen[pid] = true
			patternIDs = append(patternIDs, pid)
		}
	}
	if len(patternIDs) == 0 {
		return out, nil
	}

	var shifts []struct {
		WorkPatternID int64   `gorm:"column:work_pattern_id"`
		StartMinutes  float64 `gorm:"column:start_minutes"`
		EndMinutes    float64 `gorm:"column:end_minutes"`
		Overnight     bool    `gorm:"column:is_overnight"`
	}
	if err := s.db.Raw(`SELECT work_pattern_id,
			TIME_TO_SEC(work_hour_start)/60 AS start_minutes,
			TIME_TO_SEC(work_hour_end)/60 AS end_minutes,
			is_overnight
		FROM sch_shifts
		WHERE work_pattern_id IN ? AND deleted_at IS NULL
		  AND work_hour_start IS NOT NULL AND work_hour_end IS NOT NULL`,
		patternIDs).Scan(&shifts).Error; err != nil {
		return out, err
	}

	windows := make(map[int64][]engine.ShiftWindow)
	for _, sh := range shifts {
		windows[sh.WorkPatternID] = append(windows[sh.WorkPatternID], engine.ShiftWindow{
			StartMinutes: sh.StartMinutes,
			EndMinutes:   sh.EndMinutes,
			Overnight:    sh.Overnight,
		})
	}
	for empID, pid := range patternOf {
		if list := windows[pid]; len(list) > 0 {
			out[empID] = engine.HintFromShifts(list)
		}
	}
	return out, nil
}

// EmployeeRosterShiftHints returns the shift direction recorded on the roster
// for each (employee, date). Unlike EmployeeShiftHints it follows the roster
// row of that date, not the employee's work pattern.
func (s *Store) EmployeeRosterShiftHints(empIDs []int64, start, end time.Time) (map[int64]engine.ShiftHint, error) {
	out := make(map[int64]engine.ShiftHint)
	if len(empIDs) == 0 {
		return out, nil
	}

	var rows []struct {
		EmployeeID int64  `gorm:"column:employee_id"`
		Day        string `gorm:"column:day"`
		ShiftID    int64  `gorm:"column:shift_id"`
	}
	if err := s.db.Raw(`SELECT r.employee_id, DATE_FORMAT(r.date,'%Y-%m-%d') AS day, r.shift_id
		FROM sch_employee_shift_rosters r
		WHERE r.employee_id IN ? AND r.date BETWEEN ? AND ? AND r.shift_id IS NOT NULL
		  AND r.deleted_at IS NULL
		ORDER BY r.employee_id, r.date, r.id`, empIDs,
		start.Format("2006-01-02"), end.Format("2006-01-02")).Scan(&rows).Error; err != nil {
		return out, err
	}

	type rosterEntry struct {
		empID   int64
		day     string
		shiftID int64
	}
	entries := make([]rosterEntry, 0, len(rows))
	seenDay := make(map[string]bool)
	shiftIDs := make([]int64, 0)
	seenShift := make(map[int64]bool)
	for _, r := range rows {
		key := fmt.Sprintf("%d|%s", r.EmployeeID, r.Day)
		if seenDay[key] {
			continue // baris pertama (id terkecil) menang
		}
		seenDay[key] = true
		entries = append(entries, rosterEntry{empID: r.EmployeeID, day: r.Day, shiftID: r.ShiftID})
		if !seenShift[r.ShiftID] {
			seenShift[r.ShiftID] = true
			shiftIDs = append(shiftIDs, r.ShiftID)
		}
	}
	if len(shiftIDs) == 0 {
		return out, nil
	}

	var shifts []struct {
		ID           int64   `gorm:"column:id"`
		StartMinutes float64 `gorm:"column:start_minutes"`
		EndMinutes   float64 `gorm:"column:end_minutes"`
		Overnight    bool    `gorm:"column:is_overnight"`
	}
	if err := s.db.Raw(`SELECT id,
			TIME_TO_SEC(work_hour_start)/60 AS start_minutes,
			TIME_TO_SEC(work_hour_end)/60 AS end_minutes,
			is_overnight
		FROM sch_shifts
		WHERE id IN ? AND deleted_at IS NULL
		  AND work_hour_start IS NOT NULL AND work_hour_end IS NOT NULL`,
		shiftIDs).Scan(&shifts).Error; err != nil {
		return out, err
	}
	windows := make(map[int64]engine.ShiftWindow, len(shifts))
	for _, sh := range shifts {
		if sh.StartMinutes == 0 && sh.EndMinutes == 0 {
			continue
		}
		windows[sh.ID] = engine.ShiftWindow{
			StartMinutes: sh.StartMinutes,
			EndMinutes:   sh.EndMinutes,
			Overnight:    sh.Overnight,
		}
	}

	for _, e := range entries {
		w, ok := windows[e.shiftID]
		if !ok {
			continue
		}
		hint := out[e.empID]
		if hint.ByDate == nil {
			hint.ByDate = make(map[string]engine.ShiftHint)
		}
		hint.ByDate[e.day] = engine.HintFromShifts([]engine.ShiftWindow{w})
		out[e.empID] = hint
	}
	return out, nil
}

// LoadRawTaps returns matched scans grouped by employee. Logs whose code maps
// to no scoped employee are ignored here and counted separately.
func (s *Store) LoadRawTaps(empIDs []int64, from, to time.Time) (map[int64][]engine.RawTap, error) {
	out := make(map[int64][]engine.RawTap)
	codeToEmp, _, err := s.EmployeeCodeMap(empIDs)
	if err != nil || len(codeToEmp) == 0 {
		return out, err
	}
	var rows []struct {
		ID           int64     `gorm:"column:id"`
		EmployeeCode string    `gorm:"column:employee_code"`
		ScanDatetime time.Time `gorm:"column:scan_datetime"`
	}
	if err := s.db.Raw(`SELECT id, employee_code, scan_datetime FROM att_raw_logs
		WHERE scan_datetime BETWEEN ? AND ? ORDER BY scan_datetime, id`,
		from, to).Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, r := range rows {
		empID, ok := codeToEmp[r.EmployeeCode]
		if !ok {
			continue
		}
		out[empID] = append(out[empID], engine.RawTap{LogID: r.ID, EmpID: empID, ScanAt: r.ScanDatetime})
	}
	return out, nil
}

// CountUnmappedTaps counts scans in range whose code belongs to no scoped
// employee.
func (s *Store) CountUnmappedTaps(empIDs []int64, from, to time.Time) (int64, error) {
	codeToEmp, _, err := s.EmployeeCodeMap(empIDs)
	if err != nil {
		return 0, err
	}
	codes := make([]string, 0, len(codeToEmp))
	for code := range codeToEmp {
		codes = append(codes, code)
	}
	var n int64
	if len(codes) == 0 {
		if err := s.db.Raw(`SELECT COUNT(*) FROM att_raw_logs WHERE scan_datetime BETWEEN ? AND ?`, from, to).Scan(&n).Error; err != nil {
			return 0, err
		}
		return n, nil
	}
	if err := s.db.Raw(`SELECT COUNT(*) FROM att_raw_logs
		WHERE scan_datetime BETWEEN ? AND ? AND (employee_code IS NULL OR employee_code NOT IN ?)`,
		from, to, codes).Scan(&n).Error; err != nil {
		return 0, err
	}
	return n, nil
}

// MaxScanTime returns the latest scan in range for the scoped employees.
func (s *Store) MaxScanTime(empIDs []int64, from, to time.Time) (time.Time, bool, error) {
	codeToEmp, _, err := s.EmployeeCodeMap(empIDs)
	if err != nil || len(codeToEmp) == 0 {
		return time.Time{}, false, err
	}
	codes := make([]string, 0, len(codeToEmp))
	for code := range codeToEmp {
		codes = append(codes, code)
	}
	var max sql.NullTime
	if err := s.db.Raw(`SELECT MAX(scan_datetime) FROM att_raw_logs
		WHERE scan_datetime BETWEEN ? AND ? AND employee_code IN ?`,
		from, to, codes).Scan(&max).Error; err != nil {
		return time.Time{}, false, err
	}
	if !max.Valid {
		return time.Time{}, false, nil
	}
	return max.Time, true, nil
}

// RunParams describes a new queued run.
type RunParams struct {
	WorkBaseID     int64
	PayPeriodID    int64
	StartDate      string
	EndDate        string
	Mode           string
	CreatedBy      *int64
	ConfigSnapshot []byte
}

// InsertQueuedRun creates a queued run and returns its uuid.
func (s *Store) InsertQueuedRun(p RunParams) (string, error) {
	uuid := randomUUID()
	var createdBy any
	if p.CreatedBy != nil {
		createdBy = *p.CreatedBy
	}
	config := p.ConfigSnapshot
	if len(config) == 0 {
		config = []byte("{}")
	}
	mode := p.Mode
	if mode == "" {
		mode = "pattern"
	}
	err := s.db.Exec(`INSERT INTO att_detect_runs
		(uuid, work_base_id, pay_period_id, start_date, end_date, status, mode, phase, config_snapshot, created_by)
		VALUES (?, ?, ?, ?, ?, 'queued', ?, 'queued', ?, ?)`,
		uuid, p.WorkBaseID, p.PayPeriodID, p.StartDate, p.EndDate, mode, string(config), createdBy).Error
	return uuid, err
}

// ActiveRun returns the queued/running run for a scope, if any.
func (s *Store) ActiveRun(workBaseID, periodID int64, mode string) (*Run, error) {
	var uuid string
	if err := s.db.Raw(`SELECT uuid FROM att_detect_runs
		WHERE work_base_id = ? AND pay_period_id = ? AND mode = ? AND status IN ('queued','running')
		ORDER BY id DESC LIMIT 1`, workBaseID, periodID, mode).Scan(&uuid).Error; err != nil {
		return nil, err
	}
	if uuid == "" {
		return nil, nil
	}
	return s.GetRun(uuid)
}

// LatestDoneOther returns the newest done run for the scope other than keep.
func (s *Store) LatestDoneOther(workBaseID, periodID int64, keepUUID, mode string) (*Run, error) {
	var uuid string
	if err := s.db.Raw(`SELECT uuid FROM att_detect_runs
		WHERE work_base_id = ? AND pay_period_id = ? AND status = 'done' AND mode = ? AND uuid <> ?
		ORDER BY id DESC LIMIT 1`, workBaseID, periodID, mode, keepUUID).Scan(&uuid).Error; err != nil {
		return nil, err
	}
	if uuid == "" {
		return nil, nil
	}
	return s.GetRun(uuid)
}

func (s *Store) UpdateRunProgress(uuid, phase string, processed, total int, message string) error {
	return s.db.Exec(`UPDATE att_detect_runs
		SET status = 'running', phase = ?, processed = ?, total = ?, message = ?
		WHERE uuid = ? AND status IN ('queued','running')`,
		phase, processed, total, message, uuid).Error
}

func (s *Store) UpdateRunInputs(uuid string, watermark, warnings []byte) error {
	return s.db.Exec(`UPDATE att_detect_runs SET input_watermark = ?, data_warnings = ? WHERE uuid = ?`,
		string(watermark), string(warnings), uuid).Error
}

func (s *Store) FinishRun(uuid, status, message string, summary []byte) error {
	// summary adalah kolom JSON: string kosong ditolak MySQL ("The document is
	// empty"), sehingga run gagal tetap berstatus running. Tanpa ringkasan,
	// kirim NULL.
	var summaryArg any
	if len(summary) > 0 {
		summaryArg = string(summary)
	}
	return s.db.Exec(`UPDATE att_detect_runs
		SET status = ?, message = ?, summary = ?, finished_at = NOW()
		WHERE uuid = ?`, status, message, summaryArg, uuid).Error
}

func (s *Store) MarkSuperseded(workBaseID, periodID int64, keepUUID, mode string) error {
	return s.db.Exec(`UPDATE att_detect_runs SET status = 'superseded'
		WHERE work_base_id = ? AND pay_period_id = ? AND uuid <> ? AND status = 'done' AND mode = ?`,
		workBaseID, periodID, keepUUID, mode).Error
}

func (s *Store) MarkStale(uuid string) error {
	return s.db.Exec(`UPDATE att_detect_runs SET status = 'stale' WHERE uuid = ? AND status = 'done'`, uuid).Error
}

// ListRuns returns the newest runs for a scope.
func (s *Store) ListRuns(workBaseID, periodID int64) ([]Run, error) {
	var uuids []string
	if err := s.db.Raw(`SELECT uuid FROM att_detect_runs
		WHERE work_base_id = ? AND pay_period_id = ?
		ORDER BY id DESC LIMIT 50`, workBaseID, periodID).Scan(&uuids).Error; err != nil {
		return nil, err
	}
	runs := make([]Run, 0, len(uuids))
	for _, uuid := range uuids {
		run, err := s.GetRun(uuid)
		if err != nil {
			return nil, err
		}
		if run != nil {
			runs = append(runs, *run)
		}
	}
	return runs, nil
}

// IsActive reports whether uuid is the newest done run for its scope.
func (s *Store) LatestDoneRun(workBaseID, periodID int64, mode string) (*Run, error) {
	var uuid string
	if err := s.db.Raw(`SELECT uuid FROM att_detect_runs
		WHERE work_base_id = ? AND pay_period_id = ? AND status = 'done' AND mode = ?
		ORDER BY id DESC LIMIT 1`, workBaseID, periodID, mode).Scan(&uuid).Error; err != nil {
		return nil, err
	}
	if uuid == "" {
		return nil, nil
	}
	return s.GetRun(uuid)
}

func (s *Store) IsActive(run *Run) (bool, error) {
	var uuid string
	if err := s.db.Raw(`SELECT uuid FROM att_detect_runs
		WHERE work_base_id = ? AND pay_period_id = ? AND status = 'done' AND mode = ?
		ORDER BY id DESC LIMIT 1`, run.WorkBaseID, run.PayPeriodID, run.Mode).Scan(&uuid).Error; err != nil {
		return false, err
	}
	return uuid == run.UUID, nil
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
