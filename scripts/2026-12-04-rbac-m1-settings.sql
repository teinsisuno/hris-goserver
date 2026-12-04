-- M1-03: permission "view settings" untuk Settings dan page_settings.
-- Idempotent: aman dijalankan berulang.
--
-- Catatan migrasi:
-- Sebelum M1-03, GET /api/v1/settings/page-settings/{pageKey} dapat dibaca
-- semua user yang login. Agar perilaku baca tidak putus, permission ini
-- diberikan ke semua role yang sudah ada. Admin dapat mencabutnya per role
-- lewat halaman Admin -> Roles setelah migrasi.

INSERT INTO permissions (name, guard_name, source, is_custom, created_at, updated_at)
SELECT 'view settings', 'web', 'custom', 0, NOW(), NOW()
WHERE NOT EXISTS (
  SELECT 1 FROM permissions p
  WHERE p.name = 'view settings' AND p.guard_name = 'web'
);

INSERT INTO role_has_permissions (permission_id, role_id)
SELECT p.id, r.id
FROM permissions p
JOIN roles r ON r.guard_name = 'web'
WHERE p.name = 'view settings'
  AND NOT EXISTS (
    SELECT 1 FROM role_has_permissions rp
    WHERE rp.permission_id = p.id AND rp.role_id = r.id
  );
