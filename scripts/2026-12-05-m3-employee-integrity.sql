-- M3 Employee — indeks integritas (aditif, aman dijalankan berulang).
-- Jalankan setelah memeriksa query duplikat di bagian 1. Tidak ada DROP TABLE/kolom.

-- 1. Laporan duplikat (harus kosong sebelum unique index dipasang).
SELECT employee_id, pay_period_id, work_base_id, COUNT(*) AS jumlah
FROM employee_period_members
GROUP BY employee_id, pay_period_id, work_base_id
HAVING COUNT(*) > 1;

SELECT karyawan_titipan_id, `date`, COUNT(*) AS jumlah
FROM karyawan_titipan_rosters
GROUP BY karyawan_titipan_id, `date`
HAVING COUNT(*) > 1;

-- 2. Unique index membership periode.
SET @exists := (
  SELECT COUNT(*) FROM information_schema.statistics
  WHERE table_schema = DATABASE()
    AND table_name = 'employee_period_members'
    AND index_name = 'employee_period_members_unique'
);
SET @sql := IF(@exists = 0,
  'ALTER TABLE employee_period_members ADD UNIQUE KEY employee_period_members_unique (employee_id, pay_period_id, work_base_id)',
  'SELECT 1');
PREPARE stmt FROM @sql; EXECUTE stmt; DEALLOCATE PREPARE stmt;

-- 3. Unique index roster titipan per hari.
SET @exists := (
  SELECT COUNT(*) FROM information_schema.statistics
  WHERE table_schema = DATABASE()
    AND table_name = 'karyawan_titipan_rosters'
    AND index_name = 'karyawan_titipan_rosters_unique'
);
SET @sql := IF(@exists = 0,
  'ALTER TABLE karyawan_titipan_rosters ADD UNIQUE KEY karyawan_titipan_rosters_unique (karyawan_titipan_id, `date`)',
  'SELECT 1');
PREPARE stmt FROM @sql; EXECUTE stmt; DEALLOCATE PREPARE stmt;

-- 4. Index pencarian gaji efektif.
SET @exists := (
  SELECT COUNT(*) FROM information_schema.statistics
  WHERE table_schema = DATABASE()
    AND table_name = 'employee_salaries'
    AND index_name = 'employee_salaries_employee_effective'
);
SET @sql := IF(@exists = 0,
  'ALTER TABLE employee_salaries ADD INDEX employee_salaries_employee_effective (employee_id, effective_date)',
  'SELECT 1');
PREPARE stmt FROM @sql; EXECUTE stmt; DEALLOCATE PREPARE stmt;

-- 5. Index kontrak terbaru.
SET @exists := (
  SELECT COUNT(*) FROM information_schema.statistics
  WHERE table_schema = DATABASE()
    AND table_name = 'employee_contracts'
    AND index_name = 'employee_contracts_employee_latest'
);
SET @sql := IF(@exists = 0,
  'ALTER TABLE employee_contracts ADD INDEX employee_contracts_employee_latest (employee_id, is_latest, deleted_at)',
  'SELECT 1');
PREPARE stmt FROM @sql; EXECUTE stmt; DEALLOCATE PREPARE stmt;
