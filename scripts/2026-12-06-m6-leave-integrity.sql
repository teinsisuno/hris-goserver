-- M6 Leave integrity report (READ-ONLY).
-- Run on the target database before deploy:
--   mysql hris_go < scripts/2026-12-06-m6-leave-integrity.sql
-- No ALTER, DELETE, UPDATE, or DROP is executed here.

SELECT '=== 1. row counts ===' AS section;
SELECT 'leave_types' AS tabel, COUNT(*) AS baris FROM leave_types
UNION ALL SELECT 'leave_policies', COUNT(*) FROM leave_policies
UNION ALL SELECT 'leave_periods', COUNT(*) FROM leave_periods
UNION ALL SELECT 'leave_requests', COUNT(*) FROM leave_requests
UNION ALL SELECT 'leave_request_days', COUNT(*) FROM leave_request_days
UNION ALL SELECT 'leave_documents', COUNT(*) FROM leave_documents
UNION ALL SELECT 'leave_change_requests', COUNT(*) FROM leave_change_requests
UNION ALL SELECT 'employee_leaves', COUNT(*) FROM employee_leaves;

SELECT '=== 2. duplicate employee/date day rows (must be empty) ===' AS section;
SELECT employee_id, date, COUNT(*) AS c
FROM leave_request_days
GROUP BY employee_id, date
HAVING c > 1;

SELECT '=== 3. requests outside their leave period ===' AS section;
SELECT r.id, r.employee_id, r.start_date, r.end_date, p.name, p.start_date AS period_start, p.end_date AS period_end
FROM leave_requests r
JOIN leave_periods p ON p.id = r.leave_period_id
WHERE r.deleted_at IS NULL
  AND (r.start_date < p.start_date OR r.end_date > p.end_date);

SELECT '=== 4. requests without period / overlapping periods ===' AS section;
SELECT COUNT(*) AS requests_without_period FROM leave_requests WHERE leave_period_id IS NULL AND deleted_at IS NULL;
SELECT a.id AS period_a, b.id AS period_b, a.start_date, a.end_date, b.start_date, b.end_date
FROM leave_periods a
JOIN leave_periods b ON a.id < b.id AND a.deleted_at IS NULL AND b.deleted_at IS NULL
WHERE a.start_date <= b.end_date AND b.start_date <= a.end_date;

SELECT '=== 5. approved requests with days > 0 but no usage ledger ===' AS section;
SELECT r.id, r.employee_id, r.leave_type_id, r.leave_period_id, r.days_requested, r.status
FROM leave_requests r
WHERE r.status = 'approved' AND r.deleted_at IS NULL AND r.days_requested > 0
  AND NOT EXISTS (
    SELECT 1 FROM employee_leaves e
    WHERE e.idempotency_key = CONCAT('usage:leave_request:', r.id)
  );

SELECT '=== 6. usage ledger for non-approved request without reversal ===' AS section;
SELECT e.id, e.employee_id, e.leave_type_id, e.reference_id, e.amount, r.status
FROM employee_leaves e
JOIN leave_requests r ON r.id = e.reference_id
WHERE e.transaction_type = 'usage' AND e.reference_type = 'leave_request'
  AND r.status <> 'approved'
  AND NOT EXISTS (
    SELECT 1 FROM employee_leaves rev
    WHERE rev.idempotency_key = CONCAT('usage-reversal:leave_request:', r.id)
  );

SELECT '=== 7. approved zero-day requests (should be none) ===' AS section;
SELECT id, employee_id, leave_type_id, leave_period_id, start_date, end_date, days_requested
FROM leave_requests
WHERE status = 'approved' AND deleted_at IS NULL AND days_requested = 0;

SELECT '=== 8. usage rows by balance type (non-decrement is historical noise) ===' AS section;
SELECT lt.balance_type, COUNT(*) AS rows_count, ROUND(SUM(el.amount), 2) AS total_days
FROM employee_leaves el
JOIN leave_types lt ON lt.id = el.leave_type_id
WHERE el.deleted_at IS NULL AND el.transaction_type = 'usage'
GROUP BY lt.balance_type;

SELECT '=== 9. negative balances (all types vs decrement only) ===' AS section;
SELECT 'all_types' AS scope, COUNT(*) AS negative_groups FROM (
  SELECT 1 FROM employee_leaves
  WHERE deleted_at IS NULL
  GROUP BY employee_id, leave_type_id, leave_period_id
  HAVING SUM(amount) < 0
) x
UNION ALL
SELECT 'decrement_only', COUNT(*) FROM (
  SELECT 1 FROM employee_leaves el
  JOIN leave_types lt ON lt.id = el.leave_type_id AND lt.balance_type = 'decrement'
  WHERE el.deleted_at IS NULL
  GROUP BY el.employee_id, el.leave_type_id, el.leave_period_id
  HAVING SUM(el.amount) < 0
) y;

SELECT '=== 10. closed periods that still hold a decrement balance ===' AS section;
SELECT p.id, p.name, p.status, ROUND(SUM(el.amount), 2) AS sisa
FROM leave_periods p
JOIN employee_leaves el ON el.leave_period_id = p.id AND el.deleted_at IS NULL
JOIN leave_types lt ON lt.id = el.leave_type_id AND lt.balance_type = 'decrement'
WHERE p.deleted_at IS NULL AND p.status = 'closed'
GROUP BY p.id, p.name, p.status
HAVING sisa <> 0;

SELECT '=== 11. pending requests in closed periods ===' AS section;
SELECT r.id, r.employee_id, r.leave_period_id, r.start_date, r.end_date
FROM leave_requests r
JOIN leave_periods p ON p.id = r.leave_period_id
WHERE r.status = 'pending' AND r.deleted_at IS NULL AND p.status = 'closed';

SELECT '=== 12. is_generated flag vs accrual existence ===' AS section;
SELECT p.id, p.name, p.is_generated,
  (SELECT COUNT(*) FROM employee_leaves el
   WHERE el.leave_period_id = p.id AND el.transaction_type = 'accrual' AND el.deleted_at IS NULL) AS accrual_rows
FROM leave_periods p
WHERE p.deleted_at IS NULL;

SELECT '=== 13. permission and scope readiness ===' AS section;
SELECT id, name FROM permissions WHERE name LIKE '%leave%' ORDER BY id;
SELECT resource, COUNT(*) AS rows_count FROM permission_scopes
WHERE resource IN ('leave', 'leave_types', 'leave_settings', 'leave_quota')
GROUP BY resource;

SELECT '=== 14. direct user grants for leave permissions (expected 0) ===' AS section;
SELECT COUNT(*) AS direct_leave_grants
FROM model_has_permissions mp
JOIN permissions p ON p.id = mp.permission_id
WHERE p.name LIKE '%leave%';
