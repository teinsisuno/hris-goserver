-- M8 BPJS integrity report.
--
-- All sections are read-only. Do not run UPDATE/DELETE without a backup and
-- explicit approval. Historical rows are reported, not rewritten.

-- ─── 1. Membership duplicates / orphans ────────────────────────────────────

SELECT 'bpjs.membership.duplicate' AS check_name, COUNT(*) AS rows_found
FROM (
  SELECT employee_id, pay_period_id
  FROM employee_bpjs
  WHERE deleted_at IS NULL
  GROUP BY employee_id, pay_period_id
  HAVING COUNT(*) > 1
) d;

SELECT 'bpjs.membership.null_period' AS check_name, COUNT(*) AS rows_found
FROM employee_bpjs
WHERE deleted_at IS NULL AND pay_period_id IS NULL;

SELECT 'bpjs.membership.orphan_employee' AS check_name, COUNT(*) AS rows_found
FROM employee_bpjs b
LEFT JOIN employees e ON e.id = b.employee_id
WHERE b.deleted_at IS NULL AND e.id IS NULL;

SELECT 'bpjs.membership.orphan_period' AS check_name, COUNT(*) AS rows_found
FROM employee_bpjs b
LEFT JOIN pay_periods p ON p.id = b.pay_period_id
WHERE b.deleted_at IS NULL AND b.pay_period_id IS NOT NULL AND p.id IS NULL;

SELECT 'bpjs.membership.without_membership' AS check_name, COUNT(*) AS rows_found
FROM employee_bpjs b
LEFT JOIN employee_period_members m
  ON m.employee_id = b.employee_id AND m.pay_period_id = b.pay_period_id
WHERE b.deleted_at IS NULL AND m.id IS NULL;

SELECT 'bpjs.membership.missing_row' AS check_name, m.pay_period_id, COUNT(*) AS rows_found
FROM employee_period_members m
LEFT JOIN employee_bpjs b
  ON b.employee_id = m.employee_id AND b.pay_period_id = m.pay_period_id AND b.deleted_at IS NULL
WHERE b.id IS NULL
  AND EXISTS (
    SELECT 1 FROM employee_bpjs x
    WHERE x.pay_period_id = m.pay_period_id AND x.deleted_at IS NULL
      AND x.last_generated_at IS NOT NULL
  )
GROUP BY m.pay_period_id;

-- ─── 2. Membership values ──────────────────────────────────────────────────

SELECT 'bpjs.membership.non_peserta_with_amount' AS check_name, COUNT(*) AS rows_found
FROM employee_bpjs
WHERE deleted_at IS NULL
  AND has_bpjs_tk = 0 AND has_bpjs_ks = 0 AND has_bpjs_pen = 0
  AND (employer_jht + employer_jkk + employer_jkm + employer_kesehatan + employer_jp
       + employee_jht + employee_kesehatan + employee_jp) > 0;

SELECT 'bpjs.membership.zero_base_generated' AS check_name, COUNT(*) AS rows_found
FROM employee_bpjs
WHERE deleted_at IS NULL AND bpjs_base_salary = 0 AND last_generated_at IS NOT NULL;

SELECT 'bpjs.membership.dependents_out_of_range' AS check_name, COUNT(*) AS rows_found
FROM employee_bpjs
WHERE deleted_at IS NULL AND (kesehatan_dependents < 0 OR kesehatan_dependents > 5);

SELECT 'bpjs.membership.numbers_in_table' AS check_name, COUNT(*) AS rows_found
FROM employee_bpjs
WHERE deleted_at IS NULL
  AND (COALESCE(bpjs_ketenagakerjaan_no,'') <> '' OR COALESCE(bpjs_kesehatan_no,'') <> '');

SELECT 'bpjs.profile.numbers' AS check_name, COUNT(*) AS rows_found
FROM employee_profiles
WHERE deleted_at IS NULL
  AND (COALESCE(bpjs_ketenagakerjaan,'') <> '' OR COALESCE(bpjs_kesehatan,'') <> '');

-- ─── 3. Configuration ──────────────────────────────────────────────────────

SELECT 'bpjs.config.active_count' AS check_name, COUNT(*) AS rows_found
FROM bpjs_configs
WHERE deleted_at IS NULL AND is_active = 1;

SELECT 'bpjs.config.duplicate_effective_date' AS check_name, effective_date, COUNT(*) AS rows_found
FROM bpjs_configs
WHERE deleted_at IS NULL
GROUP BY effective_date
HAVING COUNT(*) > 1;

SELECT 'bpjs.config.no_active_for_generated_rows' AS check_name, COUNT(*) AS rows_found
FROM employee_bpjs b
WHERE b.deleted_at IS NULL AND b.last_generated_at IS NOT NULL
  AND NOT EXISTS (
    SELECT 1 FROM bpjs_configs c
    WHERE c.deleted_at IS NULL AND c.is_active = 1
      AND c.effective_date <= (SELECT p.end_date FROM pay_periods p WHERE p.id = b.pay_period_id)
  );

-- ─── 4. Payroll state ──────────────────────────────────────────────────────

SELECT 'bpjs.payroll.locked_rows' AS check_name, pay_period_id, COUNT(*) AS rows_found
FROM pay_records
WHERE deleted_at IS NULL AND status = 'locked'
GROUP BY pay_period_id;

SELECT 'bpjs.payroll.generated_rows' AS check_name, pay_period_id, COUNT(*) AS rows_found
FROM pay_records
WHERE deleted_at IS NULL AND status = 'generated'
GROUP BY pay_period_id;

-- ─── 5. RBAC ───────────────────────────────────────────────────────────────

SELECT 'bpjs.permission_scopes' AS check_name, resource, COUNT(*) AS rows_found
FROM permission_scopes
WHERE resource LIKE 'bpjs%'
GROUP BY resource;
