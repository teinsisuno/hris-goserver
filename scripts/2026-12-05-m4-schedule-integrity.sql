-- M4 Schedule — laporan integritas + indeks (aditif, aman dijalankan ulang).
-- Jalankan laporan lebih dulu. Unique index hanya dipasang bila data bersih.
-- Tidak ada DROP TABLE/kolom dan tidak ada DELETE otomatis.

-- 1. Duplikat roster per karyawan/tanggal (harus kosong sebelum unique index).
SELECT employee_id, `date`, COUNT(*) AS jumlah
FROM sch_employee_shift_rosters
GROUP BY employee_id, `date`
HAVING COUNT(*) > 1;

-- 2. Roster yatim: shift/pola/cuti yang dirujuk tidak ada.
SELECT r.id, r.employee_id, r.`date`, r.shift_id, r.work_pattern_id, r.leave_id
FROM sch_employee_shift_rosters r
LEFT JOIN sch_shifts s ON s.id = r.shift_id AND s.deleted_at IS NULL
LEFT JOIN sch_work_patterns p ON p.id = r.work_pattern_id AND p.deleted_at IS NULL
LEFT JOIN leave_requests l ON l.id = r.leave_id AND l.deleted_at IS NULL
WHERE r.deleted_at IS NULL
  AND ((r.shift_id IS NOT NULL AND s.id IS NULL)
    OR (r.work_pattern_id IS NOT NULL AND p.id IS NULL)
    OR (r.leave_id IS NOT NULL AND l.id IS NULL));

-- 3. Hari libur: duplikat, di luar tahun kalender, atau kalender sudah dihapus.
SELECT working_calendar_id, `date`, COUNT(*) AS jumlah
FROM sch_holidays
WHERE deleted_at IS NULL
GROUP BY working_calendar_id, `date`
HAVING COUNT(*) > 1;

SELECT h.id, h.working_calendar_id, h.`date`, c.year
FROM sch_holidays h
JOIN sch_working_calendars c ON c.id = h.working_calendar_id
WHERE h.deleted_at IS NULL AND YEAR(h.`date`) <> c.year;

SELECT h.id, h.working_calendar_id, h.`date`
FROM sch_holidays h
JOIN sch_working_calendars c ON c.id = h.working_calendar_id
WHERE h.deleted_at IS NULL AND c.deleted_at IS NOT NULL;

-- 4. Usage shift/pola yang membuat delete guard menolak.
SELECT s.id, s.code, COUNT(r.id) AS roster_rows
FROM sch_shifts s
LEFT JOIN sch_employee_shift_rosters r ON r.shift_id = s.id AND r.deleted_at IS NULL
WHERE s.deleted_at IS NULL
GROUP BY s.id, s.code
HAVING roster_rows > 0;

SELECT p.id, p.code, COUNT(r.id) AS roster_rows
FROM sch_work_patterns p
LEFT JOIN sch_employee_shift_rosters r ON r.work_pattern_id = p.id AND r.deleted_at IS NULL
WHERE p.deleted_at IS NULL
GROUP BY p.id, p.code
HAVING roster_rows > 0;

-- 5. Unique index roster per karyawan/tanggal, hanya bila tidak ada duplikat.
SET @dup_roster := (
  SELECT COUNT(*) FROM (
    SELECT employee_id, `date` FROM sch_employee_shift_rosters
    GROUP BY employee_id, `date` HAVING COUNT(*) > 1
  ) d
);
SET @exists := (
  SELECT COUNT(*) FROM information_schema.statistics
  WHERE table_schema = DATABASE()
    AND table_name = 'sch_employee_shift_rosters'
    AND index_name = 'sch_employee_shift_rosters_unique'
);
SET @sql := IF(@dup_roster = 0 AND @exists = 0,
  'ALTER TABLE sch_employee_shift_rosters ADD UNIQUE KEY sch_employee_shift_rosters_unique (employee_id, `date`)',
  'SELECT 1');
PREPARE stmt FROM @sql; EXECUTE stmt; DEALLOCATE PREPARE stmt;

-- 6. Unique index hari libur per kalender/tanggal, hanya bila tidak ada duplikat.
SET @dup_holiday := (
  SELECT COUNT(*) FROM (
    SELECT working_calendar_id, `date` FROM sch_holidays
    WHERE deleted_at IS NULL
    GROUP BY working_calendar_id, `date` HAVING COUNT(*) > 1
  ) d
);
SET @exists := (
  SELECT COUNT(*) FROM information_schema.statistics
  WHERE table_schema = DATABASE()
    AND table_name = 'sch_holidays'
    AND index_name = 'sch_holidays_calendar_date_unique'
);
SET @sql := IF(@dup_holiday = 0 AND @exists = 0,
  'ALTER TABLE sch_holidays ADD UNIQUE KEY sch_holidays_calendar_date_unique (working_calendar_id, `date`)',
  'SELECT 1');
PREPARE stmt FROM @sql; EXECUTE stmt; DEALLOCATE PREPARE stmt;

-- 7. Index pendukung pembaca lintas modul dan upsert.
SET @exists := (SELECT COUNT(*) FROM information_schema.statistics
  WHERE table_schema = DATABASE() AND table_name = 'sch_employee_shift_rosters'
    AND index_name = 'sch_employee_shift_rosters_date');
SET @sql := IF(@exists = 0,
  'ALTER TABLE sch_employee_shift_rosters ADD INDEX sch_employee_shift_rosters_date (`date`)', 'SELECT 1');
PREPARE stmt FROM @sql; EXECUTE stmt; DEALLOCATE PREPARE stmt;

SET @exists := (SELECT COUNT(*) FROM information_schema.statistics
  WHERE table_schema = DATABASE() AND table_name = 'sch_employee_shift_rosters'
    AND index_name = 'sch_employee_shift_rosters_pattern');
SET @sql := IF(@exists = 0,
  'ALTER TABLE sch_employee_shift_rosters ADD INDEX sch_employee_shift_rosters_pattern (work_pattern_id)', 'SELECT 1');
PREPARE stmt FROM @sql; EXECUTE stmt; DEALLOCATE PREPARE stmt;

SET @exists := (SELECT COUNT(*) FROM information_schema.statistics
  WHERE table_schema = DATABASE() AND table_name = 'sch_employee_shift_rosters'
    AND index_name = 'sch_employee_shift_rosters_leave');
SET @sql := IF(@exists = 0,
  'ALTER TABLE sch_employee_shift_rosters ADD INDEX sch_employee_shift_rosters_leave (leave_id)', 'SELECT 1');
PREPARE stmt FROM @sql; EXECUTE stmt; DEALLOCATE PREPARE stmt;

SET @exists := (SELECT COUNT(*) FROM information_schema.statistics
  WHERE table_schema = DATABASE() AND table_name = 'sch_shifts'
    AND index_name = 'sch_shifts_pattern_external');
SET @sql := IF(@exists = 0,
  'ALTER TABLE sch_shifts ADD INDEX sch_shifts_pattern_external (work_pattern_id, external_code)', 'SELECT 1');
PREPARE stmt FROM @sql; EXECUTE stmt; DEALLOCATE PREPARE stmt;

SET @exists := (SELECT COUNT(*) FROM information_schema.statistics
  WHERE table_schema = DATABASE() AND table_name = 'sch_work_pattern_details'
    AND index_name = 'sch_work_pattern_details_pattern_name');
SET @sql := IF(@exists = 0,
  'ALTER TABLE sch_work_pattern_details ADD INDEX sch_work_pattern_details_pattern_name (work_pattern_id, name)', 'SELECT 1');
PREPARE stmt FROM @sql; EXECUTE stmt; DEALLOCATE PREPARE stmt;

-- 8. Setelah backup dan persetujuan, duplikat roster dapat dibersihkan manual.
--    Pertahankan baris dengan shift_id tidak null lalu id terkecil, lalu hapus sisanya.
--    Contoh (JANGAN dijalankan tanpa backup):
--    DELETE r FROM sch_employee_shift_rosters r
--    JOIN (
--      SELECT employee_id, `date`, MIN(id) AS keep_id
--      FROM sch_employee_shift_rosters
--      GROUP BY employee_id, `date` HAVING COUNT(*) > 1
--    ) d ON d.employee_id = r.employee_id AND d.`date` = r.`date`
--    WHERE r.id <> d.keep_id;
