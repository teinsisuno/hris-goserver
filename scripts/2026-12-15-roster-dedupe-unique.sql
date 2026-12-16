-- 2026-12-15: dedup roster per (employee_id, date) + unique index.
-- Idempoten; backup baris duplikat sebelum DELETE.
-- DELETE dibatalkan bila masih ada att_manual_detect.roster_id yang menunjuk
-- baris yang akan dihapus.

CREATE TABLE IF NOT EXISTS sch_employee_shift_rosters_dup_backup_20261215
  LIKE sch_employee_shift_rosters;

START TRANSACTION;

INSERT IGNORE INTO sch_employee_shift_rosters_dup_backup_20261215
SELECT r.*
FROM sch_employee_shift_rosters r
JOIN (
  SELECT employee_id, `date`
  FROM sch_employee_shift_rosters
  GROUP BY employee_id, `date`
  HAVING COUNT(*) > 1
) d ON d.employee_id = r.employee_id AND d.`date` = r.`date`;

SET @ref_count := (
  SELECT COUNT(*)
  FROM att_manual_detect d
  JOIN (
    SELECT id FROM (
      SELECT id,
             ROW_NUMBER() OVER (
               PARTITION BY employee_id, `date`
               ORDER BY (deleted_at IS NULL) DESC, id DESC
             ) AS rn
      FROM sch_employee_shift_rosters
    ) ranked
    WHERE ranked.rn > 1
  ) drop_rows ON drop_rows.id = d.roster_id
);
SELECT @ref_count AS att_manual_detect_refs_to_dropped_rows;

SET @sql := IF(@ref_count = 0,
  'DELETE r FROM sch_employee_shift_rosters r JOIN (SELECT id FROM (SELECT id, ROW_NUMBER() OVER (PARTITION BY employee_id, `date` ORDER BY (deleted_at IS NULL) DESC, id DESC) AS rn FROM sch_employee_shift_rosters) ranked WHERE ranked.rn > 1) drop_rows ON drop_rows.id = r.id',
  'SELECT ''DEDUP DIBATALKAN: att_manual_detect masih mereferensikan baris yang akan dihapus'' AS guard');
PREPARE stmt FROM @sql; EXECUTE stmt; DEALLOCATE PREPARE stmt;

COMMIT;

SET @exists := (
  SELECT COUNT(*) FROM information_schema.statistics
  WHERE table_schema = DATABASE()
    AND table_name = 'sch_employee_shift_rosters'
    AND index_name = 'sch_employee_shift_rosters_unique'
);
SET @sql := IF(@exists = 0,
  'ALTER TABLE sch_employee_shift_rosters ADD UNIQUE KEY sch_employee_shift_rosters_unique (employee_id, `date`)',
  'SELECT 1');
PREPARE stmt FROM @sql; EXECUTE stmt; DEALLOCATE PREPARE stmt;

-- Verifikasi
SELECT COUNT(*) AS remaining_duplicate_keys FROM (
  SELECT employee_id, `date`
  FROM sch_employee_shift_rosters
  GROUP BY employee_id, `date`
  HAVING COUNT(*) > 1
) t;
SHOW INDEX FROM sch_employee_shift_rosters
  WHERE Key_name = 'sch_employee_shift_rosters_unique';
