-- Modul Non Karyawan (freelance, intern, komisaris).
-- Dua tabel milik modul ini saja; tidak ada tabel existing yang diubah.
-- Dijalankan manual ke hris_go dan database produksi (tidak ada migration runner).

CREATE TABLE IF NOT EXISTS non_employees (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  uuid CHAR(36) NOT NULL,
  code VARCHAR(30) NOT NULL,
  name VARCHAR(200) NOT NULL,
  category ENUM('freelance','intern','komisaris') NOT NULL,
  calc_method ENUM('bukan_pegawai','ter_bulanan','ter_harian','bebas') NOT NULL DEFAULT 'bukan_pegawai',
  nik VARCHAR(16) NULL,
  npwp VARCHAR(50) NULL,
  has_npwp TINYINT(1) NOT NULL DEFAULT 0,
  ptkp_status VARCHAR(10) NULL,
  gender CHAR(1) NULL,
  work_base_id BIGINT UNSIGNED NULL,
  position_title VARCHAR(150) NULL,
  contract_start DATE NULL,
  contract_end DATE NULL,
  bank_name VARCHAR(100) NULL,
  bank_account_number VARCHAR(100) NULL,
  bank_account_name VARCHAR(200) NULL,
  email VARCHAR(200) NULL,
  phone VARCHAR(50) NULL,
  address TEXT NULL,
  is_active TINYINT(1) NOT NULL DEFAULT 1,
  notes TEXT NULL,
  created_by BIGINT UNSIGNED NULL,
  updated_by BIGINT UNSIGNED NULL,
  created_at TIMESTAMP NULL,
  updated_at TIMESTAMP NULL,
  deleted_at TIMESTAMP NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uq_non_employees_uuid (uuid),
  UNIQUE KEY uq_non_employees_code (code),
  KEY idx_non_employees_work_base (work_base_id),
  KEY idx_non_employees_category (category),
  KEY idx_non_employees_nik (nik),
  KEY idx_non_employees_npwp (npwp),
  KEY idx_non_employees_active (is_active)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS non_employee_incomes (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  uuid CHAR(36) NOT NULL,
  non_employee_id BIGINT UNSIGNED NOT NULL,
  pay_period_id BIGINT UNSIGNED NOT NULL,
  work_base_id BIGINT UNSIGNED NULL,
  period_year SMALLINT NOT NULL,
  period_month TINYINT NOT NULL,
  category ENUM('freelance','intern','komisaris') NOT NULL,
  calc_method ENUM('bukan_pegawai','ter_bulanan','ter_harian','bebas') NOT NULL,
  pph_config_id BIGINT UNSIGNED NULL,
  npwp VARCHAR(50) NULL,
  has_npwp TINYINT(1) NOT NULL DEFAULT 0,
  ptkp_status VARCHAR(10) NULL,
  honorarium DECIMAL(15,2) NOT NULL DEFAULT 0.00,
  tunjangan DECIMAL(15,2) NOT NULL DEFAULT 0.00,
  lain_lain DECIMAL(15,2) NOT NULL DEFAULT 0.00,
  gross_income DECIMAL(15,2) NOT NULL DEFAULT 0.00,
  hari_kerja SMALLINT NOT NULL DEFAULT 0,
  dpp_percent DECIMAL(5,2) NOT NULL DEFAULT 0.00,
  dpp DECIMAL(15,2) NOT NULL DEFAULT 0.00,
  ter_category VARCHAR(2) NULL,
  tax_rate DECIMAL(8,4) NOT NULL DEFAULT 0.0000,
  pph_amount DECIMAL(15,2) NOT NULL DEFAULT 0.00,
  is_dtp TINYINT(1) NOT NULL DEFAULT 0,
  pph_deducted DECIMAL(15,2) NOT NULL DEFAULT 0.00,
  net_income DECIMAL(15,2) NOT NULL DEFAULT 0.00,
  payment_date DATE NULL,
  reference_no VARCHAR(100) NULL,
  notes TEXT NULL,
  created_by BIGINT UNSIGNED NULL,
  updated_by BIGINT UNSIGNED NULL,
  created_at TIMESTAMP NULL,
  updated_at TIMESTAMP NULL,
  deleted_at TIMESTAMP NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uq_non_employee_incomes_uuid (uuid),
  KEY idx_nei_masa (period_year, period_month, work_base_id),
  KEY idx_nei_period (pay_period_id, work_base_id),
  KEY idx_nei_employee (non_employee_id, period_year)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- Empat izin baru. Tidak menyentuh izin lain, tidak mengubah role selain
-- memberi izin ini ke superadmin (role lain diberikan lewat menu Admin -> Roles).
INSERT INTO permissions (name, guard_name, source, is_custom, created_at, updated_at)
SELECT v.name, 'web', 'custom', 0, NOW(), NOW()
FROM (
  SELECT 'view non employees' AS name
  UNION ALL SELECT 'manage non employees'
  UNION ALL SELECT 'manage non employee pph data'
  UNION ALL SELECT 'export non employee pph'
) v
WHERE NOT EXISTS (
  SELECT 1 FROM permissions p WHERE p.name = v.name AND p.guard_name = 'web'
);

INSERT INTO role_has_permissions (permission_id, role_id)
SELECT p.id, r.id
FROM permissions p
JOIN roles r ON r.name = 'superadmin'
WHERE p.name IN ('view non employees','manage non employees',
                 'manage non employee pph data','export non employee pph')
  AND NOT EXISTS (
    SELECT 1 FROM role_has_permissions rp
    WHERE rp.permission_id = p.id AND rp.role_id = r.id
  );
