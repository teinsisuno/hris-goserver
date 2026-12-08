-- M12 Report RBAC scope migration (idempotent).
-- Adds the report resources to permission_scopes from the legacy grants, so
-- switching route guards to V/C/U/D does not lock out existing roles.
-- Run with:
--   mysql -h127.0.0.1 -uroot hris_go < scripts/2026-12-09-m12-rbac-report.sql

-- reports V: roles that can view operational reports or leave reports.
INSERT INTO permission_scopes (subject_type, subject_id, resource, scope, created_at, updated_at)
SELECT DISTINCT 'role', rp.role_id, 'reports', 1, NOW(), NOW()
FROM role_has_permissions rp
JOIN permissions p ON p.id = rp.permission_id
WHERE p.name IN ('view reports', 'view leave')
ON DUPLICATE KEY UPDATE scope = permission_scopes.scope | VALUES(scope), updated_at = NOW();

-- payroll_reports V: roles that can view payroll reports.
INSERT INTO permission_scopes (subject_type, subject_id, resource, scope, created_at, updated_at)
SELECT DISTINCT 'role', rp.role_id, 'payroll_reports', 1, NOW(), NOW()
FROM role_has_permissions rp
JOIN permissions p ON p.id = rp.permission_id
WHERE p.name = 'view payroll reports'
ON DUPLICATE KEY UPDATE scope = permission_scopes.scope | VALUES(scope), updated_at = NOW();

-- report_export V: roles that can export or print reports.
INSERT INTO permission_scopes (subject_type, subject_id, resource, scope, created_at, updated_at)
SELECT DISTINCT 'role', rp.role_id, 'report_export', 1, NOW(), NOW()
FROM role_has_permissions rp
JOIN permissions p ON p.id = rp.permission_id
WHERE p.name IN ('export reports', 'print reports', 'export leave')
ON DUPLICATE KEY UPDATE scope = permission_scopes.scope | VALUES(scope), updated_at = NOW();

-- report_configs V+C+U: roles that can manage report configuration.
INSERT INTO permission_scopes (subject_type, subject_id, resource, scope, created_at, updated_at)
SELECT DISTINCT 'role', rp.role_id, 'report_configs', 7, NOW(), NOW()
FROM role_has_permissions rp
JOIN permissions p ON p.id = rp.permission_id
WHERE p.name = 'manage report configs'
ON DUPLICATE KEY UPDATE scope = permission_scopes.scope | VALUES(scope), updated_at = NOW();

-- Direct user grants, if any, keep the same access as the legacy strings.
INSERT INTO permission_scopes (subject_type, subject_id, resource, scope, created_at, updated_at)
SELECT DISTINCT 'user', mp.model_id, 'reports', 1, NOW(), NOW()
FROM model_has_permissions mp
JOIN permissions p ON p.id = mp.permission_id
WHERE mp.model_type = 'App\\Core\\Modules\\Auth\\Models\\User' AND p.name IN ('view reports', 'view leave')
ON DUPLICATE KEY UPDATE scope = permission_scopes.scope | VALUES(scope), updated_at = NOW();

INSERT INTO permission_scopes (subject_type, subject_id, resource, scope, created_at, updated_at)
SELECT DISTINCT 'user', mp.model_id, 'payroll_reports', 1, NOW(), NOW()
FROM model_has_permissions mp
JOIN permissions p ON p.id = mp.permission_id
WHERE mp.model_type = 'App\\Core\\Modules\\Auth\\Models\\User' AND p.name = 'view payroll reports'
ON DUPLICATE KEY UPDATE scope = permission_scopes.scope | VALUES(scope), updated_at = NOW();

INSERT INTO permission_scopes (subject_type, subject_id, resource, scope, created_at, updated_at)
SELECT DISTINCT 'user', mp.model_id, 'report_export', 1, NOW(), NOW()
FROM model_has_permissions mp
JOIN permissions p ON p.id = mp.permission_id
WHERE mp.model_type = 'App\\Core\\Modules\\Auth\\Models\\User' AND p.name IN ('export reports', 'print reports', 'export leave')
ON DUPLICATE KEY UPDATE scope = permission_scopes.scope | VALUES(scope), updated_at = NOW();

INSERT INTO permission_scopes (subject_type, subject_id, resource, scope, created_at, updated_at)
SELECT DISTINCT 'user', mp.model_id, 'report_configs', 7, NOW(), NOW()
FROM model_has_permissions mp
JOIN permissions p ON p.id = mp.permission_id
WHERE mp.model_type = 'App\\Core\\Modules\\Auth\\Models\\User' AND p.name = 'manage report configs'
ON DUPLICATE KEY UPDATE scope = permission_scopes.scope | VALUES(scope), updated_at = NOW();

-- Report the result.
SELECT resource, COUNT(*) AS rows_found, MAX(scope) AS max_scope
FROM permission_scopes
WHERE resource IN ('reports', 'payroll_reports', 'report_export', 'report_configs')
GROUP BY resource
ORDER BY resource;
