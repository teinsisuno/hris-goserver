-- M2-03: tabel scope V/C/U/D untuk role dan user.
-- Idempotent: aman dijalankan berulang.
--
-- Isi tabel diisi oleh `go run ./cmd/migrate-scopes -apply`, bukan oleh skrip
-- ini. Runtime tidak memakai fallback ke permission string lama.

CREATE TABLE IF NOT EXISTS permission_scopes (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  subject_type VARCHAR(16) NOT NULL,
  subject_id BIGINT UNSIGNED NOT NULL,
  resource VARCHAR(100) NOT NULL,
  scope TINYINT UNSIGNED NOT NULL DEFAULT 0,
  created_at DATETIME NULL,
  updated_at DATETIME NULL,
  PRIMARY KEY (id),
  UNIQUE KEY permission_scopes_subject_resource_unique (subject_type, subject_id, resource)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- Role management dibuat bila belum ada. Hak aksesnya diisi oleh
-- `cmd/migrate-scopes`; default minimum adalah akses dashboard.
INSERT INTO roles (name, guard_name, created_at, updated_at)
SELECT 'management', 'web', NOW(), NOW()
WHERE NOT EXISTS (SELECT 1 FROM roles WHERE name = 'management');

INSERT INTO role_has_permissions (permission_id, role_id)
SELECT p.id, r.id
FROM permissions p
JOIN roles r ON r.name = 'management'
WHERE p.name IN ('view admin dashboard', 'view supervisor dashboard', 'switch application')
  AND NOT EXISTS (
    SELECT 1 FROM role_has_permissions rp
    WHERE rp.permission_id = p.id AND rp.role_id = r.id
  );
