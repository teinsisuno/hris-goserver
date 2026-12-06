-- M5 Kasbon — laporan integritas read-only (aman dijalankan berulang).
-- Tidak ada ALTER TABLE, DELETE, atau DROP. Unique key
-- employee_kasbon_period_unique (employee_id, pay_period_id) sudah ada di DB.

-- 1. Duplikat per karyawan/periode (harus kosong; membuktikan unique key).
SELECT employee_id, pay_period_id, COUNT(*) AS jumlah
FROM employee_kasbon
GROUP BY employee_id, pay_period_id
HAVING COUNT(*) > 1;

-- 2. Baris aktif yang karyawannya tidak ada di Karyawan Periode periode itu.
SELECT k.id, k.employee_id, k.pay_period_id, k.amount
FROM employee_kasbon k
LEFT JOIN employee_period_members m
  ON m.employee_id = k.employee_id AND m.pay_period_id = k.pay_period_id
WHERE k.deleted_at IS NULL AND m.id IS NULL;

-- 3. Nominal negatif pada baris aktif.
SELECT id, employee_id, pay_period_id, amount
FROM employee_kasbon
WHERE deleted_at IS NULL AND amount < 0;

-- 4. UUID kosong pada baris aktif.
SELECT id, employee_id, pay_period_id
FROM employee_kasbon
WHERE deleted_at IS NULL AND (uuid IS NULL OR uuid = '');

-- 5. Karyawan atau periode yang sudah soft-deleted tetapi baris kasbon masih aktif.
SELECT k.id, k.employee_id, k.pay_period_id
FROM employee_kasbon k
JOIN employees e ON e.id = k.employee_id
WHERE k.deleted_at IS NULL AND e.deleted_at IS NOT NULL;

SELECT k.id, k.employee_id, k.pay_period_id
FROM employee_kasbon k
JOIN pay_periods p ON p.id = k.pay_period_id
WHERE k.deleted_at IS NULL AND p.deleted_at IS NOT NULL;

-- 6. Informasi: karyawan dengan lebih dari satu work base pada periode yang sama.
--    Kasbon tetap satu baris per karyawan/periode; laporan ini menjelaskan
--    mengapa baris yang sama dapat tampil di lebih dari satu buku.
SELECT employee_id, pay_period_id, COUNT(DISTINCT work_base_id) AS jumlah_work_base
FROM employee_period_members
GROUP BY employee_id, pay_period_id
HAVING jumlah_work_base > 1;
