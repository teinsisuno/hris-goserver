-- M11 Payroll schema changes (additive only, idempotent).
-- Backup wajib sebelum menjalankan skrip ini.
-- Jalankan:
--   mysql -h127.0.0.1 -uroot hris_go < scripts/2026-12-08-m11-payroll.sql

SET @col_exists := (
  SELECT COUNT(*) FROM information_schema.columns
  WHERE table_schema = DATABASE() AND table_name = 'pay_records' AND column_name = 'potongan_lain'
);
SET @ddl := IF(@col_exists = 0,
  'ALTER TABLE pay_records ADD COLUMN potongan_lain DECIMAL(15,2) NOT NULL DEFAULT 0.00 AFTER pblt',
  'SELECT 1');
PREPARE stmt FROM @ddl;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;
