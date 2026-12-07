-- M11 Payroll integrity report (read-only). Run with:
--   mysql -h127.0.0.1 -uroot hris_go < scripts/2026-12-08-m11-payroll-integrity.sql
-- Every query returns check_name + rows_found; no UPDATE/DELETE.

SELECT 'pay_records.orphan_period' AS check_name, COUNT(*) AS rows_found
FROM pay_records pr
LEFT JOIN pay_periods p ON p.id = pr.pay_period_id AND p.deleted_at IS NULL
WHERE pr.deleted_at IS NULL AND p.id IS NULL;

SELECT 'pay_records.orphan_employee' AS check_name, COUNT(*) AS rows_found
FROM pay_records pr
LEFT JOIN employees e ON e.id = pr.employee_id AND e.deleted_at IS NULL
WHERE pr.deleted_at IS NULL AND e.id IS NULL;

SELECT 'pay_records.duplicate_employee_period_segment' AS check_name, COUNT(*) AS rows_found
FROM (
  SELECT employee_id, pay_period_id, COALESCE(segment,'') AS segment
  FROM pay_records WHERE deleted_at IS NULL
  GROUP BY employee_id, pay_period_id, COALESCE(segment,'')
  HAVING COUNT(*) > 1
) x;

SELECT 'pay_records.invalid_status' AS check_name, COUNT(*) AS rows_found
FROM pay_records
WHERE deleted_at IS NULL AND status NOT IN ('draft','generated','locked');

SELECT 'pay_records.nonmember' AS check_name, COUNT(*) AS rows_found
FROM pay_records pr
LEFT JOIN employee_period_members m
  ON m.employee_id = pr.employee_id AND m.pay_period_id = pr.pay_period_id
WHERE pr.deleted_at IS NULL AND m.id IS NULL;

SELECT 'pay_records.bersih_mismatch' AS check_name, COUNT(*) AS rows_found
FROM pay_records
WHERE deleted_at IS NULL
  AND ABS(gaji_bersih - (gaji_kotor - (bpjs_tk + bpjs_ks + bpjs_pen + pph + cashbon + potongan_lain) + pblt)) > 0.02;

SELECT 'pay_records.final_pph_mismatch' AS check_name, COUNT(*) AS rows_found
FROM pay_records pr
JOIN employee_pph ep ON ep.employee_id = pr.employee_id AND ep.pay_period_id = pr.pay_period_id
WHERE pr.deleted_at IS NULL AND pr.status IN ('generated','locked')
  AND ABS(pr.pph - ep.pph_deducted) > 0.02;

SELECT 'pay_records.dtp_with_pph' AS check_name, COUNT(*) AS rows_found
FROM pay_records pr
JOIN employee_pph ep ON ep.employee_id = pr.employee_id AND ep.pay_period_id = pr.pay_period_id
WHERE pr.deleted_at IS NULL AND ep.is_dtp = 1 AND pr.pph <> 0;

SELECT 'pay_records.final_without_pph' AS check_name, COUNT(*) AS rows_found
FROM pay_records pr
LEFT JOIN employee_pph ep ON ep.employee_id = pr.employee_id AND ep.pay_period_id = pr.pay_period_id
WHERE pr.deleted_at IS NULL AND pr.status IN ('generated','locked') AND ep.id IS NULL;

SELECT 'periods.overlap' AS check_name, COUNT(*) AS rows_found
FROM pay_periods a
JOIN pay_periods b ON a.id < b.id
  AND a.deleted_at IS NULL AND b.deleted_at IS NULL
  AND a.start_date <= b.end_date AND b.start_date <= a.end_date;

SELECT 'periods.duplicate_year_month' AS check_name, COUNT(*) AS rows_found
FROM (
  SELECT period_year, period_month
  FROM pay_periods WHERE deleted_at IS NULL
  GROUP BY period_year, period_month HAVING COUNT(*) > 1
) x;

SELECT 'periods.missing_dates' AS check_name, COUNT(*) AS rows_found
FROM pay_periods
WHERE deleted_at IS NULL AND (start_date IS NULL OR end_date IS NULL);

SELECT 'thr.duplicate_employee_year' AS check_name, COUNT(*) AS rows_found
FROM (
  SELECT employee_id, thr_year
  FROM employee_thr WHERE deleted_at IS NULL
  GROUP BY employee_id, thr_year HAVING COUNT(*) > 1
) x;

SELECT 'thr.orphan_employee' AS check_name, COUNT(*) AS rows_found
FROM employee_thr t
LEFT JOIN employees e ON e.id = t.employee_id AND e.deleted_at IS NULL
WHERE t.deleted_at IS NULL AND e.id IS NULL;

SELECT 'thr.invalid_status' AS check_name, COUNT(*) AS rows_found
FROM employee_thr
WHERE deleted_at IS NULL AND status NOT IN ('draft','approved','paid');

SELECT 'thr.config.multiple_active' AS check_name, COUNT(*) AS rows_found
FROM (
  SELECT 1 FROM thr_configs WHERE deleted_at IS NULL AND is_active = 1
  GROUP BY is_active HAVING COUNT(*) > 1
) x;

SELECT 'thr.config.invalid_range' AS check_name, COUNT(*) AS rows_found
FROM thr_configs
WHERE deleted_at IS NULL AND (min_months < 0 OR (max_months IS NOT NULL AND max_months <= min_months) OR percentage < 0 OR percentage > 100);

SELECT 'payroll.permission_scopes' AS check_name, COUNT(*) AS rows_found
FROM permission_scopes
WHERE resource IN ('payroll_periods','payroll_records','payroll_configs','payroll_payslips','payroll_thr','payroll_export','payroll_lock');
