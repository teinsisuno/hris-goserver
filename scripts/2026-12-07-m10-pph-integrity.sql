-- M10 PPh integrity report (read-only). Run with:
--   mysql -h127.0.0.1 -uroot hris_go < scripts/2026-12-07-m10-pph-integrity.sql
-- Every query returns check_name + rows_found; no UPDATE/DELETE.

SELECT 'pph.config.multiple_active' AS check_name, COUNT(*) AS rows_found
FROM pph_configs
WHERE deleted_at IS NULL AND is_active = 1
GROUP BY is_active
HAVING COUNT(*) > 1;

SELECT 'pph.config.end_before_effective' AS check_name, COUNT(*) AS rows_found
FROM pph_configs
WHERE deleted_at IS NULL AND end_date IS NOT NULL AND end_date < effective_date;

SELECT 'pph.config.effective_duplicate' AS check_name, COUNT(*) AS rows_found
FROM (
  SELECT effective_date
  FROM pph_configs
  WHERE deleted_at IS NULL
  GROUP BY effective_date
  HAVING COUNT(*) > 1
) x;

SELECT 'pph.ptkp.missing_status' AS check_name, COUNT(*) AS rows_found
FROM (
  SELECT c.id
  FROM pph_configs c
  LEFT JOIN ptkp_rates r ON r.pph_config_id = c.id AND r.status_code IN ('TK/0','TK/1','TK/2','TK/3','K/0','K/1','K/2','K/3')
  WHERE c.deleted_at IS NULL
  GROUP BY c.id
  HAVING COUNT(DISTINCT r.status_code) < 8
) x;

SELECT 'pph.ptkp.invalid_value' AS check_name, COUNT(*) AS rows_found
FROM ptkp_rates WHERE value <= 0;

SELECT 'pph.ter.empty_category' AS check_name, c.id AS pph_config_id, cat.category, COUNT(*) AS rows_found
FROM pph_configs c
CROSS JOIN (SELECT 'A' AS category UNION ALL SELECT 'B' UNION ALL SELECT 'C') cat
LEFT JOIN ter_rates t ON t.pph_config_id = c.id AND t.category = cat.category
WHERE c.deleted_at IS NULL AND t.id IS NULL
GROUP BY c.id, cat.category;

SELECT 'pph.ter.invalid_range' AS check_name, COUNT(*) AS rows_found
FROM ter_rates
WHERE rate < 0 OR rate > 100 OR (max_income IS NOT NULL AND min_income > max_income);

SELECT 'pph.progressive.invalid_range' AS check_name, COUNT(*) AS rows_found
FROM progressive_rates
WHERE rate < 0 OR rate > 100 OR (max_income IS NOT NULL AND min_income > max_income);

SELECT 'pph.employee_pph.duplicate_employee_period' AS check_name, COUNT(*) AS rows_found
FROM (
  SELECT employee_id, pay_period_id
  FROM employee_pph
  GROUP BY employee_id, pay_period_id
  HAVING COUNT(*) > 1
) x;

SELECT 'pph.employee_pph.orphan_employee' AS check_name, COUNT(*) AS rows_found
FROM employee_pph ep
LEFT JOIN employees e ON e.id = ep.employee_id AND e.deleted_at IS NULL
WHERE e.id IS NULL;

SELECT 'pph.employee_pph.orphan_period' AS check_name, COUNT(*) AS rows_found
FROM employee_pph ep
LEFT JOIN pay_periods p ON p.id = ep.pay_period_id AND p.deleted_at IS NULL
WHERE p.id IS NULL;

SELECT 'pph.employee_pph.orphan_work_base' AS check_name, COUNT(*) AS rows_found
FROM employee_pph ep
LEFT JOIN work_bases w ON w.id = ep.work_base_id
WHERE ep.work_base_id IS NOT NULL AND w.id IS NULL;

SELECT 'pph.employee_pph.config_not_effective' AS check_name, COUNT(*) AS rows_found
FROM employee_pph ep
JOIN pay_periods p ON p.id = ep.pay_period_id
LEFT JOIN pph_configs c ON c.id = ep.pph_config_id AND c.deleted_at IS NULL
WHERE ep.pph_config_id IS NOT NULL
  AND (c.id IS NULL OR c.effective_date > p.end_date OR (c.end_date IS NOT NULL AND c.end_date < p.end_date));

SELECT 'pph.employee_pph.work_base_not_member' AS check_name, COUNT(*) AS rows_found
FROM employee_pph ep
LEFT JOIN employee_period_members m
  ON m.employee_id = ep.employee_id AND m.pay_period_id = ep.pay_period_id AND m.work_base_id = ep.work_base_id
WHERE ep.work_base_id IS NOT NULL AND m.employee_id IS NULL;

SELECT 'pph.employee_pph.gross_mismatch' AS check_name, COUNT(*) AS rows_found
FROM employee_pph
WHERE ABS(gross_income - (gaji_pokok + premi + tunjangan + lembur_bonus_thr
  + bpjs_jkk_perusahaan + bpjs_jkm_perusahaan + bpjs_kes_perusahaan)) > 0.01;

SELECT 'pph.employee_pph.pengurang_mismatch' AS check_name, COUNT(*) AS rows_found
FROM employee_pph
WHERE ABS(total_pengurang - (biaya_jabatan + bpjs_jht_karyawan + bpjs_jp_karyawan + bpjs_kes_karyawan)) > 0.01;

SELECT 'pph.employee_pph.dtp_deducted' AS check_name, COUNT(*) AS rows_found
FROM employee_pph WHERE is_dtp = 1 AND pph_deducted <> 0;

SELECT 'pph.employee_pph.non_dtp_not_deducted' AS check_name, COUNT(*) AS rows_found
FROM employee_pph WHERE is_dtp = 0 AND pph_deducted <> pph_amount;

SELECT 'pph.employee_pph.december_missing_summary' AS check_name, COUNT(*) AS rows_found
FROM employee_pph ep
JOIN pay_periods p ON p.id = ep.pay_period_id
WHERE p.period_month = 12 AND ep.is_december_calc = 0;

SELECT 'pph.employee_pph.on_locked_payroll' AS check_name, COUNT(*) AS rows_found
FROM employee_pph ep
JOIN pay_records pr
  ON pr.employee_id = ep.employee_id AND pr.pay_period_id = ep.pay_period_id
  AND pr.deleted_at IS NULL AND pr.status = 'locked';

SELECT 'pph.config.used_by_employee_pph' AS check_name, pph_config_id, COUNT(*) AS rows_found
FROM employee_pph WHERE pph_config_id IS NOT NULL GROUP BY pph_config_id;

SELECT 'pph.config.used_by_nonemployee' AS check_name, pph_config_id, COUNT(*) AS rows_found
FROM non_employee_incomes WHERE pph_config_id IS NOT NULL AND deleted_at IS NULL GROUP BY pph_config_id;

SELECT 'pph.permission_scopes' AS check_name, COUNT(*) AS rows_found
FROM permission_scopes WHERE resource IN ('pph_roster','pph_configs','pph_report','pph_export');
