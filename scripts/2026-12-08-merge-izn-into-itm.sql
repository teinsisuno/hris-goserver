-- Merge duplicate leave type IZN (Izin) into ITM (Izin Tidak Masuk).
--
-- ITM is a permit type without a quota: balance_type = none (never reduces
-- leave balance) but it still marks the employee absent from attendance.
-- The 3-day ITM policy is therefore retired.
--
-- Run on the target database:
--   mysql hris_go < scripts/2026-12-08-merge-izn-into-itm.sql
--
-- Safe to re-run: the guards turn it into a no-op once IZN is gone.

START TRANSACTION;

SET @itm := (SELECT id FROM leave_types WHERE code = 'ITM' AND deleted_at IS NULL ORDER BY id LIMIT 1);
SET @izn := (SELECT id FROM leave_types WHERE code = 'IZN' AND deleted_at IS NULL ORDER BY id LIMIT 1);

-- 1. ITM is not quota-managed; retire its quota policy.
UPDATE leave_types
   SET balance_type = 'none', updated_at = NOW()
 WHERE id = @itm AND balance_type <> 'none';

UPDATE leave_policies
   SET deleted_at = NOW(), updated_at = NOW()
 WHERE leave_type_id = @itm AND deleted_at IS NULL;

-- 2. Move request history and ledger rows from IZN to ITM.
UPDATE leave_requests
   SET leave_type_id = @itm, updated_at = NOW()
 WHERE leave_type_id = @izn AND @izn IS NOT NULL AND @itm IS NOT NULL;

UPDATE employee_leaves
   SET leave_type_id = @itm, updated_at = NOW()
 WHERE leave_type_id = @izn AND @izn IS NOT NULL AND @itm IS NOT NULL;

-- 3. Denormalized copies of the leave code.
UPDATE att_prepares
   SET status = 'itm', updated_at = NOW()
 WHERE status = 'izn' AND @itm IS NOT NULL;

UPDATE sch_employee_shift_rosters
   SET external_code = 'ITM', updated_at = NOW()
 WHERE external_code = 'IZN' AND @itm IS NOT NULL;

-- 4. Soft-delete IZN only after nothing references it anymore.
UPDATE leave_types
   SET deleted_at = NOW(), is_active = 0, updated_at = NOW()
 WHERE code = 'IZN' AND deleted_at IS NULL
   AND NOT EXISTS (SELECT 1 FROM leave_requests WHERE leave_type_id = leave_types.id)
   AND NOT EXISTS (SELECT 1 FROM employee_leaves WHERE leave_type_id = leave_types.id)
   AND NOT EXISTS (SELECT 1 FROM leave_policies WHERE leave_type_id = leave_types.id);

COMMIT;

-- ── Verification (all counters must be 0 except leave_types row) ─────────
SELECT '1. IZN still active' AS section;
SELECT COUNT(*) AS active_izn FROM leave_types WHERE code = 'IZN' AND deleted_at IS NULL;

SELECT '2. references still pointing to IZN id' AS section;
SELECT 'leave_requests' AS tabel, COUNT(*) AS baris
  FROM leave_requests r JOIN leave_types lt ON lt.id = r.leave_type_id
 WHERE lt.code = 'IZN' AND lt.deleted_at IS NULL
UNION ALL
SELECT 'employee_leaves', COUNT(*)
  FROM employee_leaves el JOIN leave_types lt ON lt.id = el.leave_type_id
 WHERE lt.code = 'IZN' AND lt.deleted_at IS NULL
UNION ALL
SELECT 'leave_policies', COUNT(*)
  FROM leave_policies lp JOIN leave_types lt ON lt.id = lp.leave_type_id
 WHERE lt.code = 'IZN' AND lt.deleted_at IS NULL
UNION ALL
SELECT 'att_prepares', COUNT(*) FROM att_prepares WHERE status = 'izn'
UNION ALL
SELECT 'sch_employee_shift_rosters', COUNT(*) FROM sch_employee_shift_rosters WHERE external_code = 'IZN';

SELECT '3. final leave type rows' AS section;
SELECT id, code, name, balance_type, is_active, deleted_at
  FROM leave_types WHERE code IN ('ITM', 'IZN') ORDER BY id;

SELECT '4. ITM still referenced correctly' AS section;
SELECT 'leave_requests' AS tabel, COUNT(*) AS baris FROM leave_requests r JOIN leave_types lt ON lt.id = r.leave_type_id WHERE lt.code = 'ITM'
UNION ALL
SELECT 'employee_leaves', COUNT(*) FROM employee_leaves el JOIN leave_types lt ON lt.id = el.leave_type_id WHERE lt.code = 'ITM';
