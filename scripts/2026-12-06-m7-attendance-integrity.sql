-- M7 Attendance integrity report.
--
-- Data preservation rule for M7:
--   * att_raw_logs MUST be preserved. No DELETE/UPDATE on att_raw_logs.
--   * Other attendance-derived tables may be cleaned/corrected.
--
-- Sections 1-2 are read-only reports. Section 3 is optional cleanup and is
-- commented out by default. Run with a backup and explicit approval.

-- ─── 1. Read-only report ────────────────────────────────────────────────────

SELECT 'attendance.duplicate.att_prepares' AS check_name, COUNT(*) AS rows_found
FROM (
  SELECT employee_id, date
  FROM att_prepares
  WHERE deleted_at IS NULL
  GROUP BY employee_id, date
  HAVING COUNT(*) > 1
) d;

SELECT 'attendance.duplicate.att_manual_detect' AS check_name, COUNT(*) AS rows_found
FROM (
  SELECT employee_id, date
  FROM att_manual_detect
  GROUP BY employee_id, date
  HAVING COUNT(*) > 1
) d;

SELECT 'attendance.duplicate.employee_overtime' AS check_name, COUNT(*) AS rows_found
FROM (
  SELECT employee_id, pay_periode_id, date
  FROM employee_overtime
  WHERE deleted_at IS NULL
  GROUP BY employee_id, pay_periode_id, date
  HAVING COUNT(*) > 1
) d;

SELECT 'attendance.duplicate.att_records' AS check_name, COUNT(*) AS rows_found
FROM (
  SELECT employee_id, pay_period_id, segment
  FROM att_records
  WHERE deleted_at IS NULL
  GROUP BY employee_id, pay_period_id, segment
  HAVING COUNT(*) > 1
) d;

SELECT 'attendance.prepares.outside_period' AS check_name, COUNT(*) AS rows_found
FROM att_prepares p
WHERE p.deleted_at IS NULL
  AND NOT EXISTS (
    SELECT 1 FROM pay_periods pp
    WHERE pp.deleted_at IS NULL AND p.date BETWEEN pp.start_date AND pp.end_date
  );

SELECT 'attendance.prepares.period_mismatch' AS check_name, COUNT(*) AS rows_found
FROM att_prepares p
WHERE p.deleted_at IS NULL
  AND EXISTS (
    SELECT 1 FROM pay_periods pp
    WHERE pp.deleted_at IS NULL AND p.date BETWEEN pp.start_date AND pp.end_date
      AND (p.periode_start <> pp.start_date OR p.periode_end <> pp.end_date)
  );

SELECT 'attendance.raw_logs.processed' AS check_name, is_processed, COUNT(*) AS rows_found
FROM att_raw_logs
GROUP BY is_processed;

SELECT 'attendance.att_records.segment_null' AS check_name, COUNT(*) AS rows_found
FROM att_records
WHERE deleted_at IS NULL AND segment IS NULL;

SELECT 'attendance.prepares.orphan_employee' AS check_name, COUNT(*) AS rows_found
FROM att_prepares p
LEFT JOIN employees e ON e.id = p.employee_id
WHERE p.deleted_at IS NULL AND e.id IS NULL;

SELECT 'attendance.employee_overtime.orphan_employee' AS check_name, COUNT(*) AS rows_found
FROM employee_overtime eo
LEFT JOIN employees e ON e.id = eo.employee_id
WHERE eo.deleted_at IS NULL AND e.id IS NULL;

SELECT 'attendance.status.distribution' AS check_name, status, COUNT(*) AS rows_found
FROM att_prepares
WHERE deleted_at IS NULL
GROUP BY status
ORDER BY rows_found DESC;

SELECT 'attendance.review.distribution' AS check_name, review_status, COUNT(*) AS rows_found
FROM att_prepares
WHERE deleted_at IS NULL
GROUP BY review_status
ORDER BY rows_found DESC;

SELECT 'attendance.scopes' AS check_name, resource, COUNT(*) AS rows_found
FROM permission_scopes
WHERE resource IN ('attendances', 'attendance_logs', 'attendance_export', 'overtime', 'consecutive_days', 'attendance_configs')
GROUP BY resource
ORDER BY resource;

SELECT 'attendance.deferred.attendance_autologs' AS check_name, COUNT(*) AS rows_found
FROM attendance_autologs;

-- ─── 2. Optional indexes (safe, additive) ───────────────────────────────────

-- CREATE INDEX idx_att_raw_logs_code_datetime ON att_raw_logs (employee_code, scan_datetime);
-- CREATE INDEX idx_att_consecutive_emp_range ON att_consecutive_days (employee_id, start_date, end_date);

-- ─── 3. Optional cleanup (requires backup and approval) ─────────────────────
--
-- att_raw_logs is intentionally never touched.
--
-- 3a. Normalize att_records.segment so the unique key is effective for all rows.
-- UPDATE att_records SET segment = '' WHERE segment IS NULL;
-- ALTER TABLE att_records MODIFY segment VARCHAR(10) NOT NULL DEFAULT '';
--
-- 3b. Repair prepare period bounds to the pay period that owns the date.
-- UPDATE att_prepares p
-- JOIN pay_periods pp
--   ON pp.deleted_at IS NULL AND p.date BETWEEN pp.start_date AND pp.end_date
-- SET p.periode_start = pp.start_date,
--     p.periode_end = pp.end_date
-- WHERE p.deleted_at IS NULL
--   AND (p.periode_start <> pp.start_date OR p.periode_end <> pp.end_date);
--
-- 3c. Mark raw logs as processed for rows already consumed by a prepare row.
-- UPDATE att_raw_logs l
-- JOIN employees e ON e.employee_code = l.employee_code
-- JOIN att_prepares p ON p.employee_id = e.id
--   AND DATE(p.date) = DATE(l.scan_datetime)
--   AND p.deleted_at IS NULL
-- SET l.is_processed = 1,
--     l.processed_at = NOW()
-- WHERE l.is_processed = 0;
