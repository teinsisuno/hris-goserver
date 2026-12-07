-- M11 Payroll schema changes (additive only).
-- Backup wajib sebelum menjalankan skrip ini.
-- Jalankan:
--   mysql -h127.0.0.1 -uroot hris_go < scripts/2026-12-08-m11-payroll.sql

ALTER TABLE pay_records
  ADD COLUMN potongan_lain DECIMAL(15,2) NOT NULL DEFAULT 0.00 AFTER pblt;
