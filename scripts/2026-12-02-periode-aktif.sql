-- Tandai periode kerja terbaru pada employee_work_histories.
-- Aktif = baris dengan start_date/id terbesar untuk karyawan itu, tanpa melihat
-- end_date; baris lain bernilai 0. Karyawan dengan satu periode berarti aktif.
-- Dijalankan manual ke hris_go dan database produksi (tidak ada migration runner).

ALTER TABLE employee_work_histories
  ADD COLUMN periode_aktif TINYINT(1) NOT NULL DEFAULT 0 AFTER actual_end;

-- Backfill data lama. Reset dulu agar skrip aman dijalankan ulang.
UPDATE employee_work_histories SET periode_aktif = 0;

UPDATE employee_work_histories wh
JOIN (
  SELECT id FROM (
    SELECT id, ROW_NUMBER() OVER (
      PARTITION BY employee_id ORDER BY start_date DESC, id DESC
    ) AS rn
    FROM employee_work_histories
    WHERE deleted_at IS NULL
  ) ranked
  WHERE rn = 1
) latest ON latest.id = wh.id
SET wh.periode_aktif = 1;
