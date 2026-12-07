-- M9 Non-Employee integrity report.
--
-- All sections are read-only. Do not run UPDATE/DELETE without a backup and
-- explicit approval. Historical rows are reported, not rewritten.

-- ─── 1. Master ─────────────────────────────────────────────────────────────

SELECT 'nonemployee.master.without_work_base' AS check_name, COUNT(*) AS rows_found
FROM non_employees
WHERE deleted_at IS NULL AND work_base_id IS NULL;

SELECT 'nonemployee.master.orphan_work_base' AS check_name, COUNT(*) AS rows_found
FROM non_employees ne
LEFT JOIN work_bases wb ON wb.id = ne.work_base_id
WHERE ne.deleted_at IS NULL AND ne.work_base_id IS NOT NULL
  AND (wb.id IS NULL OR wb.deleted_at IS NOT NULL);

SELECT 'nonemployee.master.code_pattern' AS check_name, COUNT(*) AS rows_found
FROM non_employees
WHERE deleted_at IS NULL AND code NOT REGEXP '^NE-[0-9]{4,}$';

SELECT 'nonemployee.master.duplicate_nik' AS check_name, nik, COUNT(*) AS rows_found
FROM non_employees
WHERE deleted_at IS NULL AND COALESCE(nik,'') <> ''
GROUP BY nik HAVING COUNT(*) > 1;

-- ─── 2. Income ─────────────────────────────────────────────────────────────

SELECT 'nonemployee.income.duplicate' AS check_name, COUNT(*) AS rows_found
FROM (
  SELECT non_employee_id, pay_period_id
  FROM non_employee_incomes
  WHERE deleted_at IS NULL
  GROUP BY non_employee_id, pay_period_id
  HAVING COUNT(*) > 1
) d;

SELECT 'nonemployee.income.without_work_base' AS check_name, COUNT(*) AS rows_found
FROM non_employee_incomes
WHERE deleted_at IS NULL AND work_base_id IS NULL;

SELECT 'nonemployee.income.orphan_non_employee' AS check_name, COUNT(*) AS rows_found
FROM non_employee_incomes i
LEFT JOIN non_employees ne ON ne.id = i.non_employee_id
WHERE i.deleted_at IS NULL AND ne.id IS NULL;

SELECT 'nonemployee.income.orphan_period' AS check_name, COUNT(*) AS rows_found
FROM non_employee_incomes i
LEFT JOIN pay_periods p ON p.id = i.pay_period_id
WHERE i.deleted_at IS NULL AND p.id IS NULL;

SELECT 'nonemployee.income.period_mismatch' AS check_name, COUNT(*) AS rows_found
FROM non_employee_incomes i
JOIN pay_periods p ON p.id = i.pay_period_id
WHERE i.deleted_at IS NULL
  AND (i.period_year <> p.period_year OR i.period_month <> p.period_month);

SELECT 'nonemployee.income.work_base_mismatch' AS check_name, COUNT(*) AS rows_found
FROM non_employee_incomes i
JOIN non_employees ne ON ne.id = i.non_employee_id
WHERE i.deleted_at IS NULL AND ne.deleted_at IS NULL
  AND COALESCE(i.work_base_id,0) <> COALESCE(ne.work_base_id,0);

SELECT 'nonemployee.income.dtp_deducted' AS check_name, COUNT(*) AS rows_found
FROM non_employee_incomes
WHERE deleted_at IS NULL AND is_dtp = 1 AND pph_deducted > 0;

SELECT 'nonemployee.income.non_dtp_mismatch' AS check_name, COUNT(*) AS rows_found
FROM non_employee_incomes
WHERE deleted_at IS NULL AND is_dtp = 0 AND pph_deducted <> pph_amount;

SELECT 'nonemployee.income.negative_amount' AS check_name, COUNT(*) AS rows_found
FROM non_employee_incomes
WHERE deleted_at IS NULL
  AND (honorarium < 0 OR tunjangan < 0 OR lain_lain < 0 OR gross_income < 0
       OR pph_amount < 0 OR pph_deducted < 0 OR net_income < 0);

SELECT 'nonemployee.income.inactive_master' AS check_name, COUNT(*) AS rows_found
FROM non_employee_incomes i
JOIN non_employees ne ON ne.id = i.non_employee_id
WHERE i.deleted_at IS NULL AND ne.deleted_at IS NULL AND ne.is_active = 0;

-- ─── 3. PPh configuration read-only ────────────────────────────────────────

SELECT 'nonemployee.pph_config.active' AS check_name, COUNT(*) AS rows_found
FROM pph_configs
WHERE deleted_at IS NULL AND is_active = 1;

SELECT 'nonemployee.ter_rates' AS check_name, pph_config_id, COUNT(*) AS rows_found
FROM ter_rates
GROUP BY pph_config_id;

SELECT 'nonemployee.progressive_rates' AS check_name, pph_config_id, COUNT(*) AS rows_found
FROM progressive_rates
GROUP BY pph_config_id;

-- ─── 4. RBAC ───────────────────────────────────────────────────────────────

SELECT 'nonemployee.permission_scopes' AS check_name, resource, COUNT(*) AS rows_found
FROM permission_scopes
WHERE resource LIKE 'non_employee%'
GROUP BY resource;
