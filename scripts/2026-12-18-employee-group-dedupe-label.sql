-- 2026-12-18: bersihkan keanggotaan group ganda dalam satu label.
--
-- Aturan: per karyawan + group_label hanya boleh ada satu keanggotaan aktif.
-- Baris dengan id terbesar dipertahankan; baris lama di-soft-delete.
-- Idempoten: menjalankan ulang tidak mengubah baris yang sudah bersih.

START TRANSACTION;

UPDATE employee_group_members gm
JOIN employee_group_masters g
  ON g.id = gm.employee_group_master_id AND g.deleted_at IS NULL
JOIN employees e
  ON e.id = gm.employee_id AND e.deleted_at IS NULL
JOIN (
  SELECT ranked.id
  FROM (
    SELECT gm2.id,
           ROW_NUMBER() OVER (
             PARTITION BY gm2.employee_id, g2.group_label
             ORDER BY gm2.id DESC
           ) AS rn
    FROM employee_group_members gm2
    JOIN employee_group_masters g2
      ON g2.id = gm2.employee_group_master_id AND g2.deleted_at IS NULL
    JOIN employees e2
      ON e2.id = gm2.employee_id AND e2.deleted_at IS NULL
    WHERE gm2.deleted_at IS NULL
  ) ranked
  WHERE ranked.rn > 1
) dup ON dup.id = gm.id
SET gm.deleted_at = NOW(),
    gm.updated_at = NOW()
WHERE gm.deleted_at IS NULL;

COMMIT;

-- Verifikasi: harus 0.
SELECT COUNT(*) AS remaining_duplicate_employee_label_groups
FROM (
  SELECT gm.employee_id, g.group_label
  FROM employee_group_members gm
  JOIN employee_group_masters g
    ON g.id = gm.employee_group_master_id AND g.deleted_at IS NULL
  JOIN employees e
    ON e.id = gm.employee_id AND e.deleted_at IS NULL
  WHERE gm.deleted_at IS NULL
  GROUP BY gm.employee_id, g.group_label
  HAVING COUNT(*) > 1
) t;
