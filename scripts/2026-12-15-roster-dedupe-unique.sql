-- 2026-12-15: dedup roster per (employee_id, date) + unique index.
-- Idempoten; backup baris duplikat sebelum DELETE.
-- Baris yang dipertahankan: deleted_at IS NULL lebih dulu, lalu id terbesar
-- (baris terbaru). Referensi att_manual_detect.roster_id ke baris yang akan
-- dihapus dipindahkan ke baris yang dipertahankan untuk (employee_id, date)
-- yang sama; pemetaan lamanya dicatat di att_manual_detect_roster_remap_20261215.

CREATE TABLE IF NOT EXISTS sch_employee_shift_rosters_dup_backup_20261215
  LIKE sch_employee_shift_rosters;

CREATE TABLE IF NOT EXISTS att_manual_detect_roster_remap_20261215 (
  detect_id bigint unsigned NOT NULL,
  old_roster_id bigint unsigned NOT NULL,
  new_roster_id bigint unsigned NOT NULL,
  PRIMARY KEY (detect_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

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

-- Catat & pindahkan referensi att_manual_detect dari baris yang akan dihapus
-- ke baris yang dipertahankan untuk (employee_id, date) yang sama.
INSERT INTO att_manual_detect_roster_remap_20261215 (detect_id, old_roster_id, new_roster_id)
SELECT d.id, d.roster_id, kept.id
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
JOIN (
  SELECT id, employee_id, `date` FROM (
    SELECT id, employee_id, `date`,
           ROW_NUMBER() OVER (
             PARTITION BY employee_id, `date`
             ORDER BY (deleted_at IS NULL) DESC, id DESC
           ) AS rn
    FROM sch_employee_shift_rosters
  ) ranked_keep
  WHERE ranked_keep.rn = 1
) kept ON kept.employee_id = d.employee_id AND kept.`date` = d.`date`
ON DUPLICATE KEY UPDATE new_roster_id = VALUES(new_roster_id);

UPDATE att_manual_detect d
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
JOIN (
  SELECT id, employee_id, `date` FROM (
    SELECT id, employee_id, `date`,
           ROW_NUMBER() OVER (
             PARTITION BY employee_id, `date`
             ORDER BY (deleted_at IS NULL) DESC, id DESC
           ) AS rn
    FROM sch_employee_shift_rosters
  ) ranked_keep
  WHERE ranked_keep.rn = 1
) kept ON kept.employee_id = d.employee_id AND kept.`date` = d.`date`
SET d.roster_id = kept.id;

DELETE r FROM sch_employee_shift_rosters r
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
) drop_rows ON drop_rows.id = r.id;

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
SELECT COUNT(*) AS dangling_detect_refs
FROM att_manual_detect d
LEFT JOIN sch_employee_shift_rosters r ON r.id = d.roster_id
WHERE d.roster_id IS NOT NULL AND r.id IS NULL;
SELECT COUNT(*) AS remapped_detect_refs FROM att_manual_detect_roster_remap_20261215;
SHOW INDEX FROM sch_employee_shift_rosters
  WHERE Key_name = 'sch_employee_shift_rosters_unique';
