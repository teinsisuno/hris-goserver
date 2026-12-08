-- Commissioning / serah terima Core.
-- Semua tabel baru dan aditif; tidak ada tabel Core yang diubah.
-- Tidak ada foreign key ke tabel Core. Jalankan manual ke database hris_go.
--   mysql -h127.0.0.1 -uroot hris_go < scripts/2026-12-08-commissioning.sql

CREATE TABLE IF NOT EXISTS commissioning_templates (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  uuid CHAR(36) NOT NULL,
  code VARCHAR(50) NOT NULL,
  version INT NOT NULL,
  title VARCHAR(200) NOT NULL,
  source_doc VARCHAR(255) NOT NULL DEFAULT '',
  checksum CHAR(64) NOT NULL,
  is_active TINYINT(1) NOT NULL DEFAULT 1,
  created_by BIGINT UNSIGNED NULL,
  created_at TIMESTAMP NULL,
  updated_at TIMESTAMP NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uq_commissioning_templates_uuid (uuid),
  UNIQUE KEY uq_commissioning_templates_code_version (code, version)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS commissioning_template_sections (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  template_id BIGINT UNSIGNED NOT NULL,
  no INT NOT NULL,
  title VARCHAR(200) NOT NULL,
  sort_order INT NOT NULL DEFAULT 0,
  created_at TIMESTAMP NULL,
  updated_at TIMESTAMP NULL,
  PRIMARY KEY (id),
  KEY idx_commissioning_template_sections_template (template_id, sort_order)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS commissioning_template_items (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  template_id BIGINT UNSIGNED NOT NULL,
  section_id BIGINT UNSIGNED NOT NULL,
  page_no VARCHAR(20) NOT NULL DEFAULT '',
  page_title VARCHAR(200) NOT NULL DEFAULT '',
  process_text TEXT NOT NULL,
  is_backfill TINYINT(1) NOT NULL DEFAULT 0,
  sort_order INT NOT NULL DEFAULT 0,
  created_at TIMESTAMP NULL,
  updated_at TIMESTAMP NULL,
  PRIMARY KEY (id),
  KEY idx_commissioning_template_items_template (template_id, sort_order),
  KEY idx_commissioning_template_items_section (section_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS commissioning_sessions (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  uuid CHAR(36) NOT NULL,
  template_id BIGINT UNSIGNED NOT NULL,
  template_code VARCHAR(50) NOT NULL DEFAULT '',
  template_version INT NOT NULL DEFAULT 0,
  title VARCHAR(200) NOT NULL,
  app_version VARCHAR(100) NOT NULL DEFAULT '',
  company_name VARCHAR(200) NOT NULL DEFAULT '',
  branch_name VARCHAR(200) NOT NULL DEFAULT '',
  status VARCHAR(30) NOT NULL DEFAULT 'in_progress',
  notes TEXT NULL,
  lock_version INT NOT NULL DEFAULT 1,
  snapshot_hash CHAR(64) NOT NULL DEFAULT '',
  started_at TIMESTAMP NULL,
  ready_at TIMESTAMP NULL,
  completed_at TIMESTAMP NULL,
  cancelled_at TIMESTAMP NULL,
  reopen_count INT NOT NULL DEFAULT 0,
  last_reopened_by BIGINT UNSIGNED NULL,
  last_reopened_at TIMESTAMP NULL,
  reopen_reason TEXT NULL,
  created_by BIGINT UNSIGNED NULL,
  created_at TIMESTAMP NULL,
  updated_at TIMESTAMP NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uq_commissioning_sessions_uuid (uuid),
  KEY idx_commissioning_sessions_status (status),
  KEY idx_commissioning_sessions_created (created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS commissioning_session_sections (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  session_id BIGINT UNSIGNED NOT NULL,
  no INT NOT NULL,
  title VARCHAR(200) NOT NULL,
  sort_order INT NOT NULL DEFAULT 0,
  created_at TIMESTAMP NULL,
  updated_at TIMESTAMP NULL,
  PRIMARY KEY (id),
  KEY idx_commissioning_session_sections_session (session_id, sort_order)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS commissioning_session_items (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  session_id BIGINT UNSIGNED NOT NULL,
  section_id BIGINT UNSIGNED NOT NULL,
  template_item_id BIGINT UNSIGNED NOT NULL,
  page_no VARCHAR(20) NOT NULL DEFAULT '',
  page_title VARCHAR(200) NOT NULL DEFAULT '',
  process_text TEXT NOT NULL,
  is_backfill TINYINT(1) NOT NULL DEFAULT 0,
  sort_order INT NOT NULL DEFAULT 0,
  dev_status VARCHAR(10) NOT NULL DEFAULT 'pending',
  dev_note TEXT NULL,
  dev_checked_by BIGINT UNSIGNED NULL,
  dev_checked_at TIMESTAMP NULL,
  hr_status VARCHAR(10) NOT NULL DEFAULT 'pending',
  hr_note TEXT NULL,
  hr_checked_by BIGINT UNSIGNED NULL,
  hr_checked_at TIMESTAMP NULL,
  priority VARCHAR(2) NULL,
  pic VARCHAR(100) NULL,
  target_date DATE NULL,
  lock_version INT NOT NULL DEFAULT 1,
  created_at TIMESTAMP NULL,
  updated_at TIMESTAMP NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uq_commissioning_session_items_template (session_id, template_item_id),
  KEY idx_commissioning_session_items_session (session_id, section_id, sort_order),
  KEY idx_commissioning_session_items_dev (session_id, dev_status),
  KEY idx_commissioning_session_items_hr (session_id, hr_status)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS commissioning_findings (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  uuid CHAR(36) NOT NULL,
  session_id BIGINT UNSIGNED NOT NULL,
  session_item_id BIGINT UNSIGNED NOT NULL,
  code VARCHAR(20) NOT NULL,
  priority VARCHAR(2) NOT NULL DEFAULT 'P2',
  symptom TEXT NOT NULL,
  expectation TEXT NULL,
  pic VARCHAR(100) NULL,
  target_date DATE NULL,
  status VARCHAR(20) NOT NULL DEFAULT 'open',
  created_by BIGINT UNSIGNED NULL,
  created_at TIMESTAMP NULL,
  fixed_by BIGINT UNSIGNED NULL,
  fixed_at TIMESTAMP NULL,
  verified_by BIGINT UNSIGNED NULL,
  verified_at TIMESTAMP NULL,
  notes TEXT NULL,
  updated_at TIMESTAMP NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uq_commissioning_findings_uuid (uuid),
  UNIQUE KEY uq_commissioning_findings_code (session_id, code),
  KEY idx_commissioning_findings_session (session_id, status),
  KEY idx_commissioning_findings_item (session_item_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS commissioning_signatures (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  uuid CHAR(36) NOT NULL,
  session_id BIGINT UNSIGNED NOT NULL,
  party VARCHAR(10) NOT NULL,
  signer_user_id BIGINT UNSIGNED NOT NULL,
  signer_name VARCHAR(200) NOT NULL,
  signer_role VARCHAR(100) NOT NULL DEFAULT '',
  method VARCHAR(10) NOT NULL,
  image_blob MEDIUMBLOB NOT NULL,
  image_mime VARCHAR(30) NOT NULL DEFAULT 'image/png',
  image_sha256 CHAR(64) NOT NULL,
  snapshot_hash CHAR(64) NOT NULL,
  signed_at TIMESTAMP NULL,
  ip_address VARCHAR(45) NULL,
  user_agent VARCHAR(255) NULL,
  revoked_at TIMESTAMP NULL,
  revoked_by BIGINT UNSIGNED NULL,
  revoke_reason TEXT NULL,
  created_at TIMESTAMP NULL,
  updated_at TIMESTAMP NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uq_commissioning_signatures_uuid (uuid),
  KEY idx_commissioning_signatures_session (session_id, party, revoked_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
