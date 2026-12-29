# Daftar Tabel dan Kolom Database HRIS

Dokumen ini dihasilkan dari skema acuan `internal/provision/sql/schema.sql` (118 tabel).
Pengelompokan modul mengikuti kepemilikan tabel di `internal/platform/dbpolicy/policy.go:160`.

- Total tabel: **118**
- Total kolom: **1968**


> **Sudah dipisah per engine:**
> - Engine Core (113 tabel): `docs/daftar-tabel-engine-core.md`
> - Engine Supervisor (5 tabel `supervisor_*` + rencana `sup_*`): `docs/daftar-tabel-engine-supervisor.md`

---

## Modul Auth & Platform

### 1. `users`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) DEFAULT NULL |
| name | varchar(255) NOT NULL |
| email | varchar(255) NOT NULL |
| email_verified_at | timestamp NULL DEFAULT NULL |
| password | varchar(255) NOT NULL |
| remember_token | varchar(100) DEFAULT NULL |
| employee_number | varchar(50) DEFAULT NULL |
| phone | varchar(50) DEFAULT NULL |
| is_active | tinyint(1) NOT NULL DEFAULT '1' |
| last_login_at | timestamp NULL DEFAULT NULL |
| last_login_ip | varchar(255) DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |
| deleted_at | timestamp NULL DEFAULT NULL |

### 2. `roles`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| name | varchar(255) NOT NULL |
| guard_name | varchar(255) NOT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |

### 3. `permissions`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| name | varchar(255) NOT NULL |
| guard_name | varchar(255) NOT NULL |
| group | varchar(255) DEFAULT NULL |
| label | varchar(255) DEFAULT NULL |
| resource | varchar(255) DEFAULT NULL |
| action | varchar(255) DEFAULT NULL |
| source | varchar(255) NOT NULL DEFAULT 'custom' |
| is_custom | tinyint(1) NOT NULL DEFAULT '0' |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |

### 4. `role_has_permissions`

| Key | Type |
| --- | --- |
| permission_id | bigint unsigned NOT NULL |
| role_id | bigint unsigned NOT NULL |

Relasi (FK): `permission_id` → `permissions.id`, `role_id` → `roles.id`

### 5. `model_has_roles`

| Key | Type |
| --- | --- |
| role_id | bigint unsigned NOT NULL |
| model_type | varchar(255) NOT NULL |
| model_id | bigint unsigned NOT NULL |

Relasi (FK): `role_id` → `roles.id`

### 6. `model_has_permissions`

| Key | Type |
| --- | --- |
| permission_id | bigint unsigned NOT NULL |
| model_type | varchar(255) NOT NULL |
| model_id | bigint unsigned NOT NULL |

Relasi (FK): `permission_id` → `permissions.id`

### 7. `permission_scopes`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| subject_type | varchar(16) NOT NULL |
| subject_id | bigint unsigned NOT NULL |
| resource | varchar(100) NOT NULL |
| scope | tinyint unsigned NOT NULL DEFAULT '0' |
| created_at | datetime DEFAULT NULL |
| updated_at | datetime DEFAULT NULL |

### 8. `personal_access_tokens`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| tokenable_type | varchar(255) NOT NULL |
| tokenable_id | bigint unsigned NOT NULL |
| name | text NOT NULL |
| token | varchar(64) NOT NULL |
| abilities | text |
| last_used_at | timestamp NULL DEFAULT NULL |
| expires_at | timestamp NULL DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |

### 9. `password_reset_tokens`

| Key | Type |
| --- | --- |
| email | varchar(255) NOT NULL |
| token | varchar(255) NOT NULL |
| created_at | timestamp NULL DEFAULT NULL |

### 10. `sessions`

| Key | Type |
| --- | --- |
| id | varchar(255) NOT NULL |
| user_id | bigint unsigned DEFAULT NULL |
| ip_address | varchar(45) DEFAULT NULL |
| user_agent | text |
| payload | longtext NOT NULL |
| last_activity | int NOT NULL |

### 11. `cache`

| Key | Type |
| --- | --- |
| key | varchar(255) NOT NULL |
| value | mediumtext NOT NULL |
| expiration | bigint NOT NULL |

### 12. `cache_locks`

| Key | Type |
| --- | --- |
| key | varchar(255) NOT NULL |
| owner | varchar(255) NOT NULL |
| expiration | bigint NOT NULL |

### 13. `migrations`

| Key | Type |
| --- | --- |
| id | int unsigned NOT NULL AUTO_INCREMENT |
| migration | varchar(255) NOT NULL |
| batch | int NOT NULL |

### 14. `jobs`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| queue | varchar(255) NOT NULL |
| payload | longtext NOT NULL |
| attempts | smallint unsigned NOT NULL |
| reserved_at | int unsigned DEFAULT NULL |
| available_at | int unsigned NOT NULL |
| created_at | int unsigned NOT NULL |

### 15. `job_batches`

| Key | Type |
| --- | --- |
| id | varchar(255) NOT NULL |
| name | varchar(255) NOT NULL |
| total_jobs | int NOT NULL |
| pending_jobs | int NOT NULL |
| failed_jobs | int NOT NULL |
| failed_job_ids | longtext NOT NULL |
| options | mediumtext |
| cancelled_at | int DEFAULT NULL |
| created_at | int NOT NULL |
| finished_at | int DEFAULT NULL |

### 16. `failed_jobs`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | varchar(255) NOT NULL |
| connection | varchar(255) NOT NULL |
| queue | varchar(255) NOT NULL |
| payload | longtext NOT NULL |
| exception | longtext NOT NULL |
| failed_at | timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP |

### 17. `notifications`

| Key | Type |
| --- | --- |
| id | char(36) NOT NULL |
| type | varchar(255) NOT NULL |
| notifiable_type | varchar(255) NOT NULL |
| notifiable_id | bigint unsigned NOT NULL |
| data | text NOT NULL |
| read_at | timestamp NULL DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |

### 18. `push_subscriptions`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| subscribable_type | varchar(255) NOT NULL |
| subscribable_id | bigint unsigned NOT NULL |
| endpoint | varchar(500) NOT NULL |
| public_key | varchar(255) DEFAULT NULL |
| auth_token | varchar(255) DEFAULT NULL |
| content_encoding | varchar(255) DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |

### 19. `page_settings`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) NOT NULL |
| scope_type | varchar(255) NOT NULL DEFAULT 'instance' |
| scope_id | bigint unsigned DEFAULT NULL |
| effective_date | date DEFAULT NULL |
| end_date | date DEFAULT NULL |
| version | int unsigned NOT NULL DEFAULT '1' |
| page_key | varchar(150) NOT NULL |
| settings | longtext |
| updated_by | bigint unsigned DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |
| deleted_at | timestamp NULL DEFAULT NULL |

Relasi (FK): `updated_by` → `users.id`

### 20. `user_preferences`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| user_id | bigint unsigned NOT NULL |
| theme | enum('light','dark','system') NOT NULL DEFAULT 'system' |
| language | varchar(10) NOT NULL DEFAULT 'id' |
| date_format | varchar(20) NOT NULL DEFAULT 'd M Y' |
| time_format | varchar(20) NOT NULL DEFAULT 'H:i' |
| timezone | varchar(50) NOT NULL DEFAULT 'Asia/Jakarta' |
| notify_email | tinyint(1) NOT NULL DEFAULT '1' |
| notify_in_app | tinyint(1) NOT NULL DEFAULT '1' |
| notify_whatsapp | tinyint(1) NOT NULL DEFAULT '0' |
| default_dashboard | varchar(50) NOT NULL DEFAULT 'main' |
| dashboard_layout | longtext |
| updated_by | bigint unsigned DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |

Relasi (FK): `updated_by` → `users.id`, `user_id` → `users.id`

### 21. `audit_logs`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) DEFAULT NULL |
| context | enum('main','shadow') NOT NULL DEFAULT 'main' |
| user_id | bigint unsigned DEFAULT NULL |
| action | varchar(255) NOT NULL |
| module | varchar(255) DEFAULT NULL |
| model_type | varchar(255) NOT NULL |
| model_id | bigint unsigned NOT NULL |
| old_values | longtext |
| new_values | longtext |
| ip_address | varchar(45) DEFAULT NULL |
| user_agent | text |
| duration_ms | int DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |

Relasi (FK): `user_id` → `users.id`

### 22. `desktop_licenses`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) NOT NULL |
| license_key | varchar(64) NOT NULL |
| instance_name | varchar(255) DEFAULT NULL |
| activated_at | timestamp NULL DEFAULT NULL |
| licensed_until | date DEFAULT NULL |
| status | varchar(20) NOT NULL DEFAULT 'active' |
| last_sync_at | timestamp NULL DEFAULT NULL |
| last_sync_ip | varchar(255) DEFAULT NULL |
| token | varchar(255) DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |
| deleted_at | timestamp NULL DEFAULT NULL |

### 23. `instances`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) NOT NULL |
| code | varchar(255) NOT NULL |
| name | varchar(255) NOT NULL |
| branch_name | varchar(255) DEFAULT NULL |
| slug | varchar(255) NOT NULL |
| domain | varchar(255) DEFAULT NULL |
| database_name | varchar(255) DEFAULT NULL |
| is_active | tinyint(1) NOT NULL DEFAULT '1' |
| address | text |
| phone | varchar(255) DEFAULT NULL |
| email | varchar(255) DEFAULT NULL |
| password | varchar(255) DEFAULT NULL |
| settings | longtext |
| deleted_at | timestamp NULL DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |

### 24. `sync_module_timestamps`

| Key | Type |
| --- | --- |
| module_name | varchar(100) NOT NULL |
| last_modified_at | timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP |

---

## Modul Master Data & Pengaturan

### 1. `konstanta`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) NOT NULL |
| grup | varchar(50) NOT NULL COMMENT 'employment_status, change_reason, dst.' |
| kode | varchar(50) NOT NULL COMMENT 'Nilai yang ditulis ke tabel lain' |
| parent_kode | varchar(50) DEFAULT NULL |
| label | varchar(100) NOT NULL COMMENT 'Tulisan yang dilihat user' |
| urutan | int NOT NULL DEFAULT '0' COMMENT 'Urutan tampil di dropdown' |
| warna | varchar(20) DEFAULT NULL COMMENT 'Varian Badge.vue' |
| is_active | tinyint(1) NOT NULL DEFAULT '1' |
| created_by | int DEFAULT NULL |
| updated_by | int DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |

### 2. `system_settings`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) NOT NULL |
| scope_type | varchar(255) NOT NULL DEFAULT 'instance' |
| scope_id | bigint unsigned DEFAULT NULL |
| effective_date | date DEFAULT NULL |
| end_date | date DEFAULT NULL |
| version | int unsigned NOT NULL DEFAULT '1' |
| group | varchar(255) NOT NULL DEFAULT 'general' |
| key | varchar(255) NOT NULL |
| value | text |
| cut_off_date | int DEFAULT NULL |
| working_day_type | varchar(255) NOT NULL DEFAULT 'fixed' |
| fixed_working_day | int DEFAULT NULL |
| type | varchar(255) NOT NULL DEFAULT 'string' |
| description | varchar(255) DEFAULT NULL |
| created_by | bigint unsigned DEFAULT NULL |
| updated_by | bigint unsigned DEFAULT NULL |
| synced_at | timestamp NULL DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |
| deleted_at | timestamp NULL DEFAULT NULL |

Relasi (FK): `created_by` → `users.id`, `updated_by` → `users.id`

### 3. `salary_grades`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) NOT NULL |
| scope_type | varchar(255) NOT NULL DEFAULT 'instance' |
| scope_id | bigint unsigned DEFAULT NULL |
| effective_date | date DEFAULT NULL |
| end_date | date DEFAULT NULL |
| version | int unsigned NOT NULL DEFAULT '1' |
| name | varchar(255) NOT NULL |
| code | varchar(255) NOT NULL |
| min_salary | decimal(15,2) NOT NULL DEFAULT '0.00' |
| max_salary | decimal(15,2) NOT NULL DEFAULT '0.00' |
| description | text |
| is_active | tinyint(1) NOT NULL DEFAULT '1' |
| created_by | bigint unsigned DEFAULT NULL |
| updated_by | bigint unsigned DEFAULT NULL |
| synced_at | timestamp NULL DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |
| deleted_at | timestamp NULL DEFAULT NULL |

Relasi (FK): `created_by` → `users.id`, `updated_by` → `users.id`

### 4. `salary_grade_histories`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) NOT NULL |
| salary_grade_id | bigint unsigned NOT NULL |
| effective_date | date NOT NULL |
| min_salary | decimal(15,2) NOT NULL |
| max_salary | decimal(15,2) NOT NULL |
| reason | varchar(255) DEFAULT NULL |
| created_by | bigint unsigned DEFAULT NULL |
| synced_at | timestamp NULL DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |
| deleted_at | timestamp NULL DEFAULT NULL |

Relasi (FK): `created_by` → `users.id`, `salary_grade_id` → `salary_grades.id`

---

## Modul Organisasi

### 1. `companies`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) DEFAULT NULL |
| name | varchar(255) NOT NULL |
| logo_path | varchar(255) DEFAULT NULL |
| npwp | varchar(255) DEFAULT NULL |
| address | text |
| phone | varchar(255) DEFAULT NULL |
| email | varchar(255) DEFAULT NULL |
| website | varchar(255) DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |
| deleted_at | timestamp NULL DEFAULT NULL |

### 2. `branches`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) DEFAULT NULL |
| company_id | bigint unsigned NOT NULL |
| name | varchar(255) NOT NULL |
| code | varchar(255) DEFAULT NULL |
| address | text |
| phone | varchar(255) DEFAULT NULL |
| email | varchar(255) DEFAULT NULL |
| pic_name | varchar(255) DEFAULT NULL |
| hr_name | varchar(255) DEFAULT NULL |
| pic_ttd | varchar(255) DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |
| deleted_at | timestamp NULL DEFAULT NULL |

Relasi (FK): `company_id` → `companies.id`

### 3. `departments`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) NOT NULL |
| parent_id | bigint unsigned DEFAULT NULL |
| code | varchar(50) NOT NULL |
| name | varchar(200) NOT NULL |
| description | text |
| manager_id | bigint unsigned DEFAULT NULL |
| cost_center | varchar(50) DEFAULT NULL |
| created_by | int DEFAULT NULL |
| updated_by | int DEFAULT NULL |
| is_active | tinyint(1) NOT NULL DEFAULT '1' |
| level | int NOT NULL DEFAULT '0' |
| path | varchar(500) DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |
| deleted_at | timestamp NULL DEFAULT NULL |

Relasi (FK): `manager_id` → `users.id`, `parent_id` → `departments.id`

### 4. `positions`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) NOT NULL |
| department_id | bigint unsigned NOT NULL |
| code | varchar(50) NOT NULL |
| name | varchar(200) NOT NULL |
| description | text |
| job_grade | varchar(20) DEFAULT NULL |
| salary_grade_id | bigint unsigned DEFAULT NULL |
| reports_to_position_id | bigint unsigned DEFAULT NULL |
| is_managerial | tinyint(1) NOT NULL DEFAULT '0' |
| is_active | tinyint(1) NOT NULL DEFAULT '1' |
| max_incumbents | int NOT NULL DEFAULT '1' |
| requirements | text |
| created_by | int DEFAULT NULL |
| updated_by | int DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |
| deleted_at | timestamp NULL DEFAULT NULL |

Relasi (FK): `department_id` → `departments.id`, `reports_to_position_id` → `positions.id`

### 5. `work_bases`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) NOT NULL |
| branch_id | bigint unsigned DEFAULT NULL COMMENT 'Snapshot identitas instance; bukan dimensi payroll' |
| code | varchar(20) NOT NULL COMMENT 'Kode operasional immutable, mis. BASE-01' |
| name | varchar(255) NOT NULL |
| type | varchar(20) NOT NULL DEFAULT 'plant' |
| address | text |
| timezone | varchar(50) DEFAULT NULL |
| is_primary | tinyint(1) NOT NULL DEFAULT '0' |
| is_active | tinyint(1) NOT NULL DEFAULT '1' |
| sort_order | int NOT NULL DEFAULT '0' |
| created_by | bigint unsigned DEFAULT NULL |
| updated_by | bigint unsigned DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |
| deleted_at | timestamp NULL DEFAULT NULL |

Relasi (FK): `branch_id` → `branches.id`, `created_by` → `users.id`, `updated_by` → `users.id`

### 6. `work_base_points`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) NOT NULL |
| work_base_id | bigint unsigned NOT NULL |
| name | varchar(255) NOT NULL |
| latitude | decimal(10,7) DEFAULT NULL |
| longitude | decimal(10,7) DEFAULT NULL |
| radius_meters | int unsigned DEFAULT NULL |
| is_primary | tinyint(1) NOT NULL DEFAULT '0' |
| is_active | tinyint(1) NOT NULL DEFAULT '1' |
| created_by | bigint unsigned DEFAULT NULL |
| updated_by | bigint unsigned DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |
| deleted_at | timestamp NULL DEFAULT NULL |

Relasi (FK): `created_by` → `users.id`, `updated_by` → `users.id`, `work_base_id` → `work_bases.id`

---

## Modul Karyawan (Employee)

### 1. `employees`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| no_urut | int DEFAULT NULL |
| uuid | char(36) NOT NULL |
| user_id | bigint unsigned DEFAULT NULL |
| employee_code | varchar(255) NOT NULL COMMENT 'Kode Karyawan / NIP Internal' |
| nip | varchar(255) DEFAULT NULL COMMENT 'Nomor Induk Pegawai' |
| nik | varchar(16) DEFAULT NULL COMMENT 'NIK KTP' |
| name | varchar(200) NOT NULL |
| photo | varchar(255) DEFAULT NULL |
| is_active | tinyint(1) NOT NULL DEFAULT '1' COMMENT 'Status record/akun, bukan status kepegawaian' |
| synced_at | timestamp NULL DEFAULT NULL COMMENT 'Terakhir sync dari shadow app' |
| created_by | bigint unsigned DEFAULT NULL |
| updated_by | bigint unsigned DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |
| deleted_at | timestamp NULL DEFAULT NULL |

Relasi (FK): `created_by` → `users.id`, `updated_by` → `users.id`, `user_id` → `users.id`

### 2. `employee_profiles`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) NOT NULL |
| employee_id | bigint unsigned NOT NULL |
| gender | char(1) DEFAULT NULL |
| place_of_birth | varchar(100) DEFAULT NULL |
| date_of_birth | date DEFAULT NULL |
| religion | varchar(50) DEFAULT NULL |
| blood_type | varchar(5) DEFAULT NULL |
| marital_status | varchar(20) DEFAULT NULL |
| address | text |
| postal_code | varchar(20) DEFAULT NULL |
| phone | varchar(50) DEFAULT NULL |
| email | varchar(200) DEFAULT NULL |
| npwp | varchar(50) DEFAULT NULL |
| has_npwp | tinyint(1) NOT NULL DEFAULT '0' |
| ptkp | varchar(10) DEFAULT NULL |
| bpjs_ketenagakerjaan | varchar(50) DEFAULT NULL |
| bpjs_kesehatan | varchar(50) DEFAULT NULL |
| bank_name | varchar(100) DEFAULT NULL |
| bank_account_number | varchar(100) DEFAULT NULL |
| bank_account_name | varchar(200) DEFAULT NULL |
| bank_cabang | varchar(100) DEFAULT NULL |
| created_by | bigint unsigned DEFAULT NULL |
| updated_by | bigint unsigned DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |
| deleted_at | timestamp NULL DEFAULT NULL |

Relasi (FK): `created_by` → `users.id`, `employee_id` → `employees.id`, `updated_by` → `users.id`

### 3. `employee_families`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) NOT NULL |
| employee_id | bigint unsigned NOT NULL |
| relation | enum('spouse','child','parent','sibling','other') NOT NULL |
| name | varchar(200) NOT NULL |
| gender | enum('L','P') NOT NULL |
| nik | varchar(50) DEFAULT NULL |
| date_of_birth | date DEFAULT NULL |
| education | varchar(100) DEFAULT NULL |
| occupation | varchar(100) DEFAULT NULL |
| is_dependent | tinyint(1) NOT NULL DEFAULT '0' COMMENT 'Tanggungan PTKP' |
| is_emergency_contact | tinyint(1) NOT NULL DEFAULT '0' |
| emergency_phone | varchar(50) DEFAULT NULL |
| created_by | bigint unsigned DEFAULT NULL |
| updated_by | bigint unsigned DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |
| deleted_at | timestamp NULL DEFAULT NULL |

Relasi (FK): `created_by` → `users.id`, `employee_id` → `employees.id`, `updated_by` → `users.id`

### 4. `employee_documents`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) NOT NULL |
| employee_id | bigint unsigned NOT NULL |
| work_history_id | bigint unsigned DEFAULT NULL COMMENT 'Periode kerja pemilik dokumen ini' |
| document_type | enum('ktp','kk','npwp','bpjs','ijazah','transkrip','sertifikat','kontrak','sk','other') NOT NULL |
| document_number | varchar(100) DEFAULT NULL COMMENT 'No KTP, No NPWP, dll' |
| title | varchar(200) NOT NULL |
| description | text |
| file_path | varchar(255) NOT NULL |
| file_name | varchar(200) NOT NULL |
| file_size | varchar(50) DEFAULT NULL COMMENT 'Dalam bytes' |
| mime_type | varchar(100) DEFAULT NULL |
| issue_date | date DEFAULT NULL |
| expiry_date | date DEFAULT NULL |
| issued_by | varchar(200) DEFAULT NULL COMMENT 'Instansi penerbit' |
| verification_status | enum('pending','verified','rejected') NOT NULL DEFAULT 'pending' |
| verification_notes | text |
| verified_by | bigint unsigned DEFAULT NULL |
| verified_at | timestamp NULL DEFAULT NULL |
| created_by | bigint unsigned DEFAULT NULL |
| updated_by | bigint unsigned DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |
| deleted_at | timestamp NULL DEFAULT NULL |

Relasi (FK): `created_by` → `users.id`, `employee_id` → `employees.id`, `updated_by` → `users.id`, `verified_by` → `users.id`, `work_history_id` → `employee_work_histories.id`

### 5. `employee_work_histories`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) NOT NULL |
| employee_id | bigint unsigned NOT NULL |
| company_id | bigint unsigned DEFAULT NULL |
| work_base_id | bigint unsigned DEFAULT NULL |
| department_id | bigint unsigned DEFAULT NULL |
| position_id | bigint unsigned DEFAULT NULL |
| salary_grade_id | bigint unsigned DEFAULT NULL |
| employment_status | varchar(30) DEFAULT NULL |
| contract_type | varchar(50) DEFAULT NULL |
| payroll_cycle | varchar(20) DEFAULT NULL |
| start_date | date NOT NULL |
| end_date | date DEFAULT NULL COMMENT 'NULL = periode berjalan' |
| actual_end | date DEFAULT NULL |
| periode_aktif | tinyint(1) NOT NULL DEFAULT '0' |
| tenure_start_date | date DEFAULT NULL COMMENT 'Acuan masa kerja periode ini' |
| change_reason | varchar(40) DEFAULT NULL |
| notes | text |
| created_by | bigint unsigned DEFAULT NULL |
| updated_by | bigint unsigned DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |
| deleted_at | timestamp NULL DEFAULT NULL |

Relasi (FK): `company_id` → `companies.id`, `created_by` → `users.id`, `department_id` → `departments.id`, `employee_id` → `employees.id`, `position_id` → `positions.id`, `updated_by` → `users.id`, `work_base_id` → `work_bases.id`

### 6. `employee_position_histories`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) NOT NULL |
| employee_id | bigint unsigned NOT NULL |
| old_department_id | bigint unsigned DEFAULT NULL |
| old_position_id | bigint unsigned DEFAULT NULL |
| old_salary_grade_id | bigint unsigned DEFAULT NULL |
| old_salary | decimal(15,2) DEFAULT NULL |
| new_department_id | bigint unsigned DEFAULT NULL |
| new_position_id | bigint unsigned DEFAULT NULL |
| new_salary_grade_id | bigint unsigned DEFAULT NULL |
| new_salary | decimal(15,2) DEFAULT NULL |
| effective_date | date NOT NULL |
| change_reason | enum('initial','promotion','demotion','transfer','rotation','upgrade','restructuring') DEFAULT NULL |
| notes | text |
| document_path | varchar(255) DEFAULT NULL COMMENT 'SK Kenaikan Pangkat, dll' |
| created_by | bigint unsigned DEFAULT NULL |
| updated_by | bigint unsigned DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |
| deleted_at | timestamp NULL DEFAULT NULL |

Relasi (FK): `created_by` → `users.id`, `employee_id` → `employees.id`, `new_department_id` → `departments.id`, `new_position_id` → `positions.id`, `new_salary_grade_id` → `salary_grades.id`, `old_department_id` → `departments.id`, `old_position_id` → `positions.id`, `old_salary_grade_id` → `salary_grades.id`, `updated_by` → `users.id`

### 7. `employee_terminations`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) NOT NULL |
| employee_id | bigint unsigned NOT NULL |
| work_history_id | bigint unsigned DEFAULT NULL COMMENT 'Periode kerja yang ditutup' |
| termination_type | enum('resign','retirement','fired','contract_end','death','other') NOT NULL |
| termination_date | date NOT NULL |
| effective_date | date NOT NULL COMMENT 'Tanggal efektif keluar' |
| reason | text |
| settlement_amount | decimal(15,2) DEFAULT NULL COMMENT 'Uang pisah/kompensasi' |
| settlement_notes | text |
| is_eligible_for_rehire | tinyint(1) NOT NULL DEFAULT '0' |
| clearance_asset | tinyint(1) NOT NULL DEFAULT '0' COMMENT 'Pengembalian aset' |
| clearance_finance | tinyint(1) NOT NULL DEFAULT '0' COMMENT 'Keuangan bersih' |
| clearance_it | tinyint(1) NOT NULL DEFAULT '0' COMMENT 'Akun IT dinonaktifkan' |
| clearance_notes | text |
| approval_status | enum('pending','approved','rejected') NOT NULL DEFAULT 'pending' |
| approved_by | bigint unsigned DEFAULT NULL |
| approved_at | timestamp NULL DEFAULT NULL |
| approval_notes | text |
| document_path | varchar(255) DEFAULT NULL |
| created_by | bigint unsigned DEFAULT NULL |
| updated_by | bigint unsigned DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |
| deleted_at | timestamp NULL DEFAULT NULL |

Relasi (FK): `approved_by` → `users.id`, `created_by` → `users.id`, `employee_id` → `employees.id`, `updated_by` → `users.id`, `work_history_id` → `employee_work_histories.id`

### 8. `employee_contracts`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) NOT NULL |
| employee_id | bigint unsigned NOT NULL |
| work_history_id | bigint unsigned DEFAULT NULL COMMENT 'Periode kerja pemilik kontrak ini' |
| contract_number | varchar(100) NOT NULL |
| contract_type | varchar(50) NOT NULL |
| start_date | date NOT NULL |
| end_date | date DEFAULT NULL |
| duration_months | int DEFAULT NULL COMMENT 'Auto-calc dari start_date & end_date' |
| document_path | varchar(255) DEFAULT NULL |
| notes | text |
| version | int NOT NULL DEFAULT '1' |
| is_latest | tinyint(1) NOT NULL DEFAULT '1' COMMENT 'Flag kontrak terbaru karyawan' |
| status | varchar(255) DEFAULT NULL |
| expiry_notified_at | timestamp NULL DEFAULT NULL |
| created_by | bigint unsigned DEFAULT NULL |
| updated_by | bigint unsigned DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |
| deleted_at | timestamp NULL DEFAULT NULL |

Relasi (FK): `created_by` → `users.id`, `employee_id` → `employees.id`, `updated_by` → `users.id`, `work_history_id` → `employee_work_histories.id`

### 9. `employee_salaries`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) NOT NULL |
| employee_id | bigint unsigned NOT NULL |
| gaji_pokok | decimal(15,2) NOT NULL DEFAULT '0.00' |
| tunjangan | decimal(15,2) NOT NULL DEFAULT '0.00' |
| tunjangan_masa_kerja | decimal(15,2) NOT NULL DEFAULT '0.00' |
| tunjangan_lain | decimal(15,2) NOT NULL DEFAULT '0.00' |
| premi | decimal(15,2) NOT NULL DEFAULT '0.00' |
| insentif | decimal(15,2) NOT NULL DEFAULT '0.00' |
| extra_1 | decimal(15,2) NOT NULL DEFAULT '0.00' |
| extra_2 | decimal(15,2) NOT NULL DEFAULT '0.00' |
| effective_date | date NOT NULL COMMENT 'Berlaku mulai tanggal ini' |
| end_date | date DEFAULT NULL COMMENT 'Berlaku sampai tanggal ini' |
| change_type | varchar(30) DEFAULT NULL COMMENT 'konstanta: salary_change_type' |
| letter_number | varchar(255) DEFAULT NULL COMMENT 'Nomor SK/Surat (opsional)' |
| reason | text COMMENT 'Alasan perubahan (opsional)' |
| is_latest | tinyint(1) NOT NULL DEFAULT '0' COMMENT 'Record terbaru karyawan ini' |
| created_by | bigint unsigned DEFAULT NULL |
| updated_by | bigint unsigned DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |
| deleted_at | timestamp NULL DEFAULT NULL |

Relasi (FK): `created_by` → `users.id`, `employee_id` → `employees.id`, `updated_by` → `users.id`

### 10. `employee_salary_components`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) NOT NULL |
| employee_id | bigint unsigned NOT NULL |
| salary_component_id | bigint unsigned NOT NULL |
| pay_period_id | bigint unsigned NOT NULL |
| created_by | bigint unsigned DEFAULT NULL |
| updated_by | bigint unsigned DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |

Relasi (FK): `created_by` → `users.id`, `employee_id` → `employees.id`, `pay_period_id` → `pay_periods.id`, `salary_component_id` → `salary_components.id`, `updated_by` → `users.id`

### 11. `employee_period_members`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) NOT NULL |
| employee_id | bigint unsigned NOT NULL |
| pay_period_id | bigint unsigned NOT NULL |
| work_base_id | bigint unsigned DEFAULT NULL |
| created_by | bigint unsigned DEFAULT NULL |
| updated_by | bigint unsigned DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |

Relasi (FK): `created_by` → `users.id`, `employee_id` → `employees.id`, `pay_period_id` → `pay_periods.id`, `updated_by` → `users.id`, `work_base_id` → `work_bases.id`

### 12. `employee_compensations`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) NOT NULL |
| employee_contract_id | bigint unsigned NOT NULL COMMENT 'Satu kontrak = satu catatan kompensasi' |
| amount | decimal(15,2) DEFAULT NULL COMMENT 'Nominal kompensasi; dibekukan saat pembayaran (L1)' |
| potongan | decimal(15,2) DEFAULT NULL COMMENT 'Potongan atas kompensasi' |
| comp_group | varchar(255) DEFAULT NULL COMMENT 'Grup laporan ekspor/cetak massal (bekas employee_contracts.comp_group)' |
| paid_at | timestamp NULL DEFAULT NULL COMMENT 'NULL = belum dibayar (bekas employee_contracts.compensation_paid_at)' |
| notes | text COMMENT 'Catatan' |
| created_by | bigint unsigned DEFAULT NULL |
| updated_by | bigint unsigned DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |

Relasi (FK): `created_by` → `users.id`, `employee_contract_id` → `employee_contracts.id`, `updated_by` → `users.id`

### 13. `employee_blacklists`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) NOT NULL |
| employee_id | bigint unsigned NOT NULL |
| work_base_id | bigint unsigned DEFAULT NULL |
| work_history_id | bigint unsigned DEFAULT NULL |
| termination_id | bigint unsigned DEFAULT NULL |
| reason | varchar(50) NOT NULL |
| source | varchar(30) DEFAULT NULL |
| effective_date | date NOT NULL |
| until_date | date DEFAULT NULL |
| is_active | tinyint(1) NOT NULL DEFAULT '1' |
| decided_by | bigint unsigned DEFAULT NULL |
| notes | text |
| document_path | varchar(255) DEFAULT NULL |
| created_by | bigint unsigned DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |
| deleted_at | timestamp NULL DEFAULT NULL |

Relasi (FK): `created_by` → `users.id`, `decided_by` → `users.id`, `employee_id` → `employees.id`, `termination_id` → `employee_terminations.id`, `work_base_id` → `work_bases.id`, `work_history_id` → `employee_work_histories.id`

### 14. `employee_groups`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) NOT NULL |
| employee_id | bigint unsigned NOT NULL |
| work_base_id | bigint unsigned DEFAULT NULL |
| reference_code | varchar(255) NOT NULL COMMENT 'Relasi dinamis ke tabel lain misal shift/work_pattern atau employee_group_masters' |
| start_date | date DEFAULT NULL |
| end_date | date DEFAULT NULL |
| created_by | bigint unsigned DEFAULT NULL |
| updated_by | bigint unsigned DEFAULT NULL |
| synced_at | timestamp NULL DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |

Relasi (FK): `created_by` → `users.id`, `employee_id` → `employees.id`, `updated_by` → `users.id`, `work_base_id` → `work_bases.id`

### 15. `employee_group_masters`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) NOT NULL |
| work_base_id | bigint unsigned DEFAULT NULL COMMENT 'Pemilik kode; null = global / data legacy' |
| group_label | varchar(255) NOT NULL COMMENT 'Misal: Kelompok Pengelolaan Penggajian' |
| name | varchar(255) NOT NULL |
| code | varchar(255) NOT NULL COMMENT 'Unik per work_base_id' |
| description | varchar(255) DEFAULT NULL |
| work_pattern_id | bigint unsigned DEFAULT NULL COMMENT 'Pola kerja pemilik grup sistem; null = grup HR' |
| is_active | tinyint(1) NOT NULL DEFAULT '1' |
| created_by | bigint unsigned DEFAULT NULL |
| updated_by | bigint unsigned DEFAULT NULL |
| synced_at | timestamp NULL DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |
| deleted_at | timestamp NULL DEFAULT NULL |

Relasi (FK): `created_by` → `users.id`, `updated_by` → `users.id`, `work_base_id` → `work_bases.id`

### 16. `employee_group_members`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) NOT NULL |
| employee_id | bigint unsigned NOT NULL |
| employee_group_master_id | bigint unsigned NOT NULL |
| work_base_id | bigint unsigned DEFAULT NULL |
| start_date | date DEFAULT NULL |
| end_date | date DEFAULT NULL |
| created_by | bigint unsigned DEFAULT NULL |
| updated_by | bigint unsigned DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |
| deleted_at | timestamp NULL DEFAULT NULL |

Relasi (FK): `created_by` → `users.id`, `employee_group_master_id` → `employee_group_masters.id`, `employee_id` → `employees.id`, `updated_by` → `users.id`, `work_base_id` → `work_bases.id`

### 17. `employee_group_settings`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) NOT NULL |
| scope_type | varchar(255) NOT NULL DEFAULT 'instance' |
| scope_id | bigint unsigned DEFAULT NULL |
| effective_date | date DEFAULT NULL |
| end_date | date DEFAULT NULL |
| version | int unsigned NOT NULL DEFAULT '1' |
| tab_id | varchar(255) NOT NULL |
| tab_name | varchar(255) NOT NULL |
| group_label | varchar(255) DEFAULT NULL |
| icon | varchar(255) NOT NULL DEFAULT 'bx-folder' |
| filters | longtext |
| sort_order | int NOT NULL DEFAULT '0' |
| is_active | tinyint(1) NOT NULL DEFAULT '1' |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |
| deleted_at | timestamp NULL DEFAULT NULL |

### 18. `extra_employees`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) NOT NULL |
| nama | varchar(200) NOT NULL |
| kode | varchar(50) DEFAULT NULL |
| nik | varchar(30) DEFAULT NULL |
| nik_tku | varchar(50) DEFAULT NULL |
| account | varchar(50) DEFAULT NULL |
| status_ptkp | varchar(15) DEFAULT NULL |
| gender | varchar(1) DEFAULT NULL |
| komponen_gaji | longtext COMMENT 'JSON: gaji_pokok, premi, tj_mk, tunjangan, ttl_bpjs, ttl_pph, total_gaji, cashbon, total_terima' |
| created_by | bigint unsigned DEFAULT NULL |
| updated_by | bigint unsigned DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |

Relasi (FK): `created_by` → `users.id`, `updated_by` → `users.id`

### 19. `karyawan_titipan`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) NOT NULL |
| nama | varchar(200) NOT NULL |
| employee_code | varchar(50) DEFAULT NULL |
| start_date | date DEFAULT NULL |
| end_date | date DEFAULT NULL |
| status | enum('aktif','nonaktif') NOT NULL DEFAULT 'aktif' |
| component | longtext COMMENT 'Komponen data tambahan (JSON)' |
| created_by | bigint unsigned DEFAULT NULL |
| updated_by | bigint unsigned DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |
| deleted_at | timestamp NULL DEFAULT NULL |

Relasi (FK): `created_by` → `users.id`, `updated_by` → `users.id`

### 20. `karyawan_titipan_rosters`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) DEFAULT NULL |
| karyawan_titipan_id | bigint unsigned NOT NULL |
| date | date NOT NULL |
| status | enum('H','A','C','I','S','Off','-') NOT NULL DEFAULT 'H' |
| created_by | bigint unsigned DEFAULT NULL |
| updated_by | bigint unsigned DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |

Relasi (FK): `created_by` → `users.id`, `karyawan_titipan_id` → `karyawan_titipan.id`, `updated_by` → `users.id`

### 21. `employee_reserves`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) NOT NULL |
| pay_periode_id | bigint unsigned NOT NULL |
| employee_id | bigint unsigned NOT NULL |
| komponen | longtext NOT NULL COMMENT 'Rincian insentif: [{nama, nilai, keterangan}]' |
| created_by | bigint unsigned DEFAULT NULL |
| updated_by | bigint unsigned DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |
| deleted_at | timestamp NULL DEFAULT NULL |

Relasi (FK): `created_by` → `users.id`, `employee_id` → `employees.id`, `pay_periode_id` → `pay_periods.id`, `updated_by` → `users.id`

---

## Modul Jadwal (Schedule)

### 1. `sch_work_patterns`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) NOT NULL |
| code | varchar(255) NOT NULL |
| name | varchar(255) NOT NULL |
| description | text |
| employee_type | varchar(255) DEFAULT NULL |
| cut_off_date | int DEFAULT NULL |
| sun_overtime | tinyint(1) NOT NULL DEFAULT '0' |
| work_day | int NOT NULL DEFAULT '5' |
| sat_type | varchar(255) NOT NULL DEFAULT 'off' |
| is_half_day_all | tinyint(1) NOT NULL DEFAULT '0' |
| work_day_hours | int NOT NULL DEFAULT '8' |
| half_day_hours | int NOT NULL DEFAULT '4' |
| wd_rest_hours | int NOT NULL DEFAULT '1' |
| hd_rest_hours | int NOT NULL DEFAULT '0' |
| is_active | tinyint(1) NOT NULL DEFAULT '1' |
| created_by | bigint unsigned DEFAULT NULL |
| updated_by | bigint unsigned DEFAULT NULL |
| synced_at | timestamp NULL DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |
| deleted_at | timestamp NULL DEFAULT NULL |

Relasi (FK): `created_by` → `users.id`, `updated_by` → `users.id`

### 2. `sch_work_pattern_details`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) NOT NULL |
| work_pattern_id | bigint unsigned NOT NULL |
| shift_id | bigint unsigned DEFAULT NULL |
| name | varchar(255) DEFAULT NULL |
| cycle_day | int NOT NULL DEFAULT '7' |
| day_number | int NOT NULL |
| day_type | varchar(255) NOT NULL DEFAULT 'work_day' |
| is_workday | tinyint(1) NOT NULL DEFAULT '1' |
| is_half_day | tinyint(1) NOT NULL DEFAULT '0' |
| date_label | varchar(255) DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |

Relasi (FK): `shift_id` → `sch_shifts.id`, `work_pattern_id` → `sch_work_patterns.id`

### 3. `sch_work_pattern_types`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) NOT NULL |
| code | varchar(255) NOT NULL |
| name | varchar(255) NOT NULL |
| label | varchar(255) DEFAULT NULL |
| keterangan | varchar(255) DEFAULT NULL |
| created_by | bigint unsigned DEFAULT NULL |
| updated_by | bigint unsigned DEFAULT NULL |
| synced_at | timestamp NULL DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |
| deleted_at | timestamp NULL DEFAULT NULL |

### 4. `sch_shifts`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) NOT NULL |
| work_pattern_id | bigint unsigned DEFAULT NULL |
| code | varchar(255) NOT NULL |
| name | varchar(255) NOT NULL |
| external_code | varchar(255) DEFAULT NULL |
| work_hour_start | time DEFAULT NULL |
| work_hour_end | time DEFAULT NULL |
| shift_checkin_options | varchar(255) DEFAULT NULL |
| check_in_start | time DEFAULT NULL |
| check_in_end | time DEFAULT NULL |
| check_out_start | time DEFAULT NULL |
| check_out_end | time DEFAULT NULL |
| is_overnight | tinyint(1) NOT NULL DEFAULT '0' |
| check_out_overnight_start | time DEFAULT NULL |
| check_out_overnight_end | time DEFAULT NULL |
| tolerance_minutes | int NOT NULL DEFAULT '0' |
| min_work_hours | int DEFAULT NULL |
| has_overtime | tinyint(1) NOT NULL DEFAULT '0' |
| has_modifier | tinyint(1) NOT NULL DEFAULT '0' |
| is_weekend | tinyint(1) NOT NULL DEFAULT '0' |
| is_dayoff | tinyint(1) NOT NULL DEFAULT '0' |
| is_active | tinyint(1) NOT NULL DEFAULT '1' |
| metadata | longtext |
| created_by | bigint unsigned DEFAULT NULL |
| updated_by | bigint unsigned DEFAULT NULL |
| synced_at | timestamp NULL DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |
| deleted_at | timestamp NULL DEFAULT NULL |

Relasi (FK): `created_by` → `users.id`, `updated_by` → `users.id`, `work_pattern_id` → `sch_work_patterns.id`

### 5. `sch_working_calendars`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) NOT NULL |
| name | varchar(255) NOT NULL |
| year | int NOT NULL |
| description | text |
| weekend_days | longtext |
| is_active | tinyint(1) NOT NULL DEFAULT '1' |
| created_by | bigint unsigned DEFAULT NULL |
| updated_by | bigint unsigned DEFAULT NULL |
| synced_at | timestamp NULL DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |
| deleted_at | timestamp NULL DEFAULT NULL |

Relasi (FK): `created_by` → `users.id`, `updated_by` → `users.id`

### 6. `sch_holidays`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) NOT NULL |
| working_calendar_id | bigint unsigned DEFAULT NULL |
| date | date NOT NULL |
| name | varchar(255) DEFAULT NULL |
| description | varchar(255) DEFAULT NULL |
| type | varchar(255) NOT NULL DEFAULT 'nasional' |
| is_national_holiday | tinyint(1) NOT NULL DEFAULT '0' |
| is_company_holiday | tinyint(1) NOT NULL DEFAULT '0' |
| created_by | bigint unsigned DEFAULT NULL |
| updated_by | bigint unsigned DEFAULT NULL |
| synced_at | timestamp NULL DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |
| deleted_at | timestamp NULL DEFAULT NULL |

Relasi (FK): `created_by` → `users.id`, `updated_by` → `users.id`, `working_calendar_id` → `sch_working_calendars.id`

### 7. `sch_employee_shift_rosters`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) NOT NULL |
| employee_id | bigint unsigned NOT NULL |
| shift_id | bigint unsigned DEFAULT NULL |
| work_pattern_id | bigint unsigned DEFAULT NULL |
| date | date NOT NULL |
| shift_code | varchar(255) DEFAULT NULL |
| work_pattern_type | varchar(255) DEFAULT NULL |
| external_code | varchar(255) DEFAULT NULL |
| is_holiday | tinyint(1) NOT NULL DEFAULT '0' |
| is_sat | tinyint(1) NOT NULL DEFAULT '0' |
| is_sun | tinyint(1) NOT NULL DEFAULT '0' |
| is_half_day | tinyint(1) NOT NULL DEFAULT '0' |
| is_leave | tinyint(1) NOT NULL DEFAULT '0' |
| is_permit | tinyint(1) NOT NULL DEFAULT '0' |
| leave_id | bigint unsigned DEFAULT NULL |
| status | varchar(255) NOT NULL DEFAULT 'scheduled' |
| source | varchar(255) DEFAULT NULL |
| notes | text |
| metadata | longtext |
| created_by | bigint unsigned DEFAULT NULL |
| updated_by | bigint unsigned DEFAULT NULL |
| synced_at | timestamp NULL DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |
| deleted_at | timestamp NULL DEFAULT NULL |

Relasi (FK): `created_by` → `users.id`, `employee_id` → `employees.id`, `shift_id` → `sch_shifts.id`, `updated_by` → `users.id`, `work_pattern_id` → `sch_work_patterns.id`

---

## Modul Kasbon

### 1. `employee_kasbon`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) DEFAULT NULL |
| employee_id | bigint unsigned NOT NULL |
| pay_period_id | bigint unsigned NOT NULL |
| amount | decimal(15,2) NOT NULL DEFAULT '0.00' COMMENT 'Nominal potongan kasbon pada periode ini' |
| notes | text |
| created_by | bigint unsigned DEFAULT NULL |
| updated_by | bigint unsigned DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |
| deleted_at | timestamp NULL DEFAULT NULL |

Relasi (FK): `created_by` → `users.id`, `employee_id` → `employees.id`, `pay_period_id` → `pay_periods.id`, `updated_by` → `users.id`

### 2. `kasbon_requests`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) NOT NULL |
| employee_id | bigint unsigned NOT NULL |
| amount | decimal(15,2) NOT NULL COMMENT 'Nominal pengajuan kasbon' |
| tenor | int NOT NULL DEFAULT '1' COMMENT 'Jumlah bulan cicilan' |
| reason | text COMMENT 'Alasan pengajuan' |
| status | enum('pending','approved','rejected','disbursed','completed') NOT NULL DEFAULT 'pending' |
| approved_by | bigint unsigned DEFAULT NULL |
| approved_at | timestamp NULL DEFAULT NULL |
| disbursed_at | timestamp NULL DEFAULT NULL COMMENT 'Tanggal pencairan' |
| remaining_amount | decimal(15,2) NOT NULL DEFAULT '0.00' COMMENT 'Sisa yang belum dilunasi' |
| notes | text COMMENT 'Catatan internal' |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |
| deleted_at | timestamp NULL DEFAULT NULL |
| created_by | bigint unsigned DEFAULT NULL |
| updated_by | bigint unsigned DEFAULT NULL |

Relasi (FK): `approved_by` → `users.id`, `created_by` → `users.id`, `employee_id` → `employees.id`, `updated_by` → `users.id`

### 3. `kasbon_installments`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) DEFAULT NULL |
| kasbon_request_id | bigint unsigned NOT NULL |
| pay_period_id | bigint unsigned DEFAULT NULL |
| installment_number | int NOT NULL COMMENT 'Cicilan ke-1, 2, 3, ...' |
| amount | decimal(15,2) NOT NULL COMMENT 'Nominal cicilan' |
| status | enum('pending','paid') NOT NULL DEFAULT 'pending' |
| paid_at | timestamp NULL DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |

Relasi (FK): `kasbon_request_id` → `kasbon_requests.id`, `pay_period_id` → `pay_periods.id`

---

## Modul Cuti (Leave)

### 1. `leave_types`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) DEFAULT NULL |
| code | varchar(255) NOT NULL |
| name | varchar(255) NOT NULL |
| category | enum('leave','permit','sick','special') NOT NULL |
| balance_type | enum('decrement','increment','none') NOT NULL DEFAULT 'decrement' |
| is_paid | tinyint(1) NOT NULL DEFAULT '1' |
| affects_daily_worker | tinyint(1) NOT NULL DEFAULT '1' |
| affects_monthly_worker | tinyint(1) NOT NULL DEFAULT '1' |
| requires_attachment | tinyint(1) NOT NULL DEFAULT '0' |
| attachment_hint | varchar(255) DEFAULT NULL |
| day_count_basis | enum('working','calendar') NOT NULL DEFAULT 'working' |
| color_hex | varchar(7) DEFAULT NULL |
| is_active | tinyint(1) NOT NULL DEFAULT '1' |
| sort_order | int NOT NULL DEFAULT '0' |
| max_days | decimal(8,2) DEFAULT NULL COMMENT 'Plafon hari per periode cuti; null = tanpa plafon' |
| max_consecutive_days | decimal(8,2) DEFAULT NULL COMMENT 'Batas hari berurutan dalam satu pengajuan' |
| min_notice_days | int NOT NULL DEFAULT '0' |
| min_service_months | int NOT NULL DEFAULT '0' |
| applicable_gender | enum('all','male','female') NOT NULL DEFAULT 'all' |
| allow_half_day | tinyint(1) NOT NULL DEFAULT '0' |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |
| deleted_at | timestamp NULL DEFAULT NULL |
| created_by | bigint unsigned DEFAULT NULL |
| updated_by | bigint unsigned DEFAULT NULL |

Relasi (FK): `created_by` → `users.id`, `updated_by` → `users.id`

### 2. `leave_policies`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) NOT NULL |
| scope_type | varchar(255) NOT NULL DEFAULT 'instance' |
| scope_id | bigint unsigned DEFAULT NULL |
| effective_date | date DEFAULT NULL |
| end_date | date DEFAULT NULL |
| version | int unsigned NOT NULL DEFAULT '1' |
| leave_type_id | bigint unsigned NOT NULL |
| name | varchar(255) NOT NULL |
| description | text |
| max_carry_forward_days | int DEFAULT NULL |
| carry_forward_expiry_months | int DEFAULT NULL |
| encashment_enabled | tinyint(1) NOT NULL DEFAULT '0' |
| encashment_max_days | int DEFAULT NULL |
| allow_negative_balance | tinyint(1) NOT NULL DEFAULT '0' |
| is_active | tinyint(1) NOT NULL DEFAULT '1' |
| sort_order | int NOT NULL DEFAULT '0' |
| entitlement_days | decimal(8,2) NOT NULL DEFAULT '0.00' |
| accrual_method | enum('annual_full','prorata','monthly') NOT NULL DEFAULT 'annual_full' |
| accrual_days_per_month | decimal(5,2) DEFAULT NULL |
| min_service_months | int NOT NULL DEFAULT '0' |
| carry_forward_mode | enum('none','all','limited') NOT NULL DEFAULT 'none' |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |
| deleted_at | timestamp NULL DEFAULT NULL |
| created_by | bigint unsigned DEFAULT NULL |
| updated_by | bigint unsigned DEFAULT NULL |

Relasi (FK): `created_by` → `users.id`, `leave_type_id` → `leave_types.id`, `updated_by` → `users.id`

### 3. `leave_periods`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) NOT NULL |
| name | varchar(255) NOT NULL |
| start_date | date NOT NULL |
| end_date | date NOT NULL |
| is_carry_forward | tinyint(1) NOT NULL DEFAULT '0' |
| status | enum('active','recap','closed') NOT NULL DEFAULT 'active' |
| is_generated | tinyint(1) NOT NULL DEFAULT '0' |
| closed_at | timestamp NULL DEFAULT NULL |
| closed_by | bigint unsigned DEFAULT NULL |
| recap_notes | text |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |
| deleted_at | timestamp NULL DEFAULT NULL |
| created_by | bigint unsigned DEFAULT NULL |
| updated_by | bigint unsigned DEFAULT NULL |

Relasi (FK): `closed_by` → `users.id`, `created_by` → `users.id`, `updated_by` → `users.id`

### 4. `leave_requests`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) NOT NULL |
| employee_id | bigint unsigned NOT NULL |
| leave_type_id | bigint unsigned NOT NULL |
| leave_period_id | bigint unsigned DEFAULT NULL |
| start_date | date NOT NULL |
| end_date | date NOT NULL |
| tanggal_transaksi | date DEFAULT NULL |
| days_requested | decimal(8,2) NOT NULL DEFAULT '0.00' COMMENT 'Hari yang dipotong dari kuota (mengikuti day_count_basis)' |
| days_calendar | decimal(8,2) NOT NULL DEFAULT '0.00' COMMENT 'Panjang rentang tanggal' |
| days_working | decimal(8,2) NOT NULL DEFAULT '0.00' COMMENT 'Hari kerja di dalam rentang' |
| day_count_basis | varchar(10) NOT NULL DEFAULT 'working' |
| sisa_cuti | decimal(8,2) DEFAULT NULL COMMENT 'Saldo sesudah pengajuan ini disetujui — snapshot, bukan sumber kebenaran' |
| reason | text |
| note | longtext |
| document_number | varchar(255) DEFAULT NULL |
| status | enum('pending','approved','rejected','cancelled') NOT NULL DEFAULT 'pending' |
| approved_by | bigint unsigned DEFAULT NULL |
| approved_at | timestamp NULL DEFAULT NULL |
| rejection_reason | text |
| cancelled_by | bigint unsigned DEFAULT NULL |
| cancelled_at | timestamp NULL DEFAULT NULL |
| submitted_at | timestamp NULL DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |
| deleted_at | timestamp NULL DEFAULT NULL |
| created_by | bigint unsigned DEFAULT NULL |
| updated_by | bigint unsigned DEFAULT NULL |

Relasi (FK): `approved_by` → `users.id`, `cancelled_by` → `users.id`, `created_by` → `users.id`, `employee_id` → `employees.id`, `leave_period_id` → `leave_periods.id`, `leave_type_id` → `leave_types.id`, `updated_by` → `users.id`

### 5. `leave_request_days`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) NOT NULL |
| leave_request_id | bigint unsigned NOT NULL |
| employee_id | bigint unsigned NOT NULL |
| date | date NOT NULL |
| portion | decimal(3,2) NOT NULL DEFAULT '1.00' |
| is_working_day | tinyint(1) NOT NULL DEFAULT '1' |
| day_source | varchar(20) DEFAULT NULL |
| note | varchar(255) DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |
| created_by | bigint unsigned DEFAULT NULL |
| updated_by | bigint unsigned DEFAULT NULL |

Relasi (FK): `created_by` → `users.id`, `employee_id` → `employees.id`, `leave_request_id` → `leave_requests.id`, `updated_by` → `users.id`

### 6. `leave_documents`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) NOT NULL |
| leave_request_id | bigint unsigned NOT NULL |
| title | varchar(255) DEFAULT NULL |
| file_path | varchar(255) NOT NULL |
| file_name | varchar(255) DEFAULT NULL |
| file_size | varchar(20) DEFAULT NULL |
| mime_type | varchar(100) DEFAULT NULL |
| notes | text |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |
| deleted_at | timestamp NULL DEFAULT NULL |
| created_by | bigint unsigned DEFAULT NULL |
| updated_by | bigint unsigned DEFAULT NULL |

Relasi (FK): `created_by` → `users.id`, `leave_request_id` → `leave_requests.id`, `updated_by` → `users.id`

### 7. `leave_change_requests`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) DEFAULT NULL |
| leave_request_id | bigint unsigned NOT NULL |
| new_start_date | date NOT NULL |
| new_end_date | date NOT NULL |
| new_days_requested | decimal(8,2) NOT NULL DEFAULT '0.00' COMMENT 'Hari yang dipotong dari kuota setelah perubahan' |
| new_days_calendar | decimal(8,2) NOT NULL DEFAULT '0.00' |
| new_days_working | decimal(8,2) NOT NULL DEFAULT '0.00' |
| reason | text |
| status | enum('pending','approved','rejected','cancelled') NOT NULL DEFAULT 'pending' |
| rejection_reason | text |
| approved_by | bigint unsigned DEFAULT NULL |
| approved_at | timestamp NULL DEFAULT NULL |
| created_by | bigint unsigned DEFAULT NULL |
| updated_by | bigint unsigned DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |

Relasi (FK): `approved_by` → `users.id`, `created_by` → `users.id`, `leave_request_id` → `leave_requests.id`, `updated_by` → `users.id`

### 8. `employee_leaves`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) NOT NULL |
| employee_id | bigint unsigned NOT NULL |
| leave_type_id | bigint unsigned NOT NULL |
| leave_period_id | bigint unsigned NOT NULL |
| reference_id | bigint unsigned DEFAULT NULL |
| amount_after | decimal(8,2) DEFAULT NULL |
| effective_date | date DEFAULT NULL |
| expires_at | date DEFAULT NULL |
| transaction_type | enum('initial','accrual','carry_forward','usage','adjustment','expiry','encashment') NOT NULL |
| amount | decimal(8,2) NOT NULL COMMENT 'Bertanda: positif menambah saldo, negatif mengurangi' |
| idempotency_key | varchar(191) NOT NULL |
| reference_type | varchar(50) DEFAULT NULL |
| description | text |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |
| deleted_at | timestamp NULL DEFAULT NULL |
| created_by | bigint unsigned DEFAULT NULL |
| updated_by | bigint unsigned DEFAULT NULL |

Relasi (FK): `created_by` → `users.id`, `employee_id` → `employees.id`, `leave_period_id` → `leave_periods.id`, `leave_type_id` → `leave_types.id`, `updated_by` → `users.id`

---

## Modul Kehadiran (Attendance & Detect)

### 1. `att_prepares`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) DEFAULT NULL |
| employee_id | bigint unsigned NOT NULL |
| date | date NOT NULL |
| periode_start | date NOT NULL |
| periode_end | date NOT NULL |
| check_in | datetime DEFAULT NULL |
| check_out | datetime DEFAULT NULL |
| schedule_in | time DEFAULT NULL |
| schedule_out | time DEFAULT NULL |
| lm | int NOT NULL DEFAULT '0' COMMENT 'Raw overtime menit (minggu/holiday)' |
| lm_count | int NOT NULL DEFAULT '0' COMMENT 'LM setelah multiplier' |
| overtime | int NOT NULL DEFAULT '0' COMMENT 'Raw overtime menit (hari kerja)' |
| overtime_count | int NOT NULL DEFAULT '0' COMMENT 'Overtime setelah multiplier' |
| late_minutes | int NOT NULL DEFAULT '0' |
| hari_kerja | decimal(3,2) NOT NULL DEFAULT '1.00' |
| status | varchar(255) NOT NULL DEFAULT 'absent' COMMENT 'cuti, izin, sakit, absent, hadir, terlambat, libur, off' |
| review_status | varchar(255) NOT NULL DEFAULT 'cek' COMMENT 'cek, perhatian, lengkap' |
| is_locked | tinyint(1) NOT NULL DEFAULT '0' |
| locked_at | datetime DEFAULT NULL |
| locked_by | bigint unsigned DEFAULT NULL |
| notes | text |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |
| deleted_at | timestamp NULL DEFAULT NULL |

Relasi (FK): `employee_id` → `employees.id`, `locked_by` → `users.id`

### 2. `att_raw_logs`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) DEFAULT NULL |
| pin | varchar(50) DEFAULT NULL COMMENT 'PIN/NIP dari mesin fingerprint' |
| employee_code | varchar(50) DEFAULT NULL |
| employee_name | varchar(200) DEFAULT NULL |
| scan_datetime | datetime NOT NULL |
| scan_type | varchar(20) DEFAULT NULL |
| machine_sn | varchar(100) DEFAULT NULL |
| machine_name | varchar(100) DEFAULT NULL |
| verify_type | varchar(50) DEFAULT 'fingerprint' |
| is_processed | tinyint(1) NOT NULL DEFAULT '0' |
| processed_at | datetime DEFAULT NULL |
| processed_by | bigint unsigned DEFAULT NULL |
| import_batch | varchar(50) DEFAULT NULL |
| source_file | varchar(255) DEFAULT NULL |
| raw_data | longtext COMMENT 'Data mentah baris import (JSON)' |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |

### 3. `att_records`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) NOT NULL |
| employee_id | bigint unsigned NOT NULL |
| pay_period_id | bigint unsigned NOT NULL |
| segment | varchar(10) DEFAULT NULL COMMENT 'A/B/null — penanda split' |
| hari_kerja | int NOT NULL DEFAULT '0' |
| cuti | decimal(8,2) NOT NULL DEFAULT '0.00' |
| izin | decimal(8,2) NOT NULL DEFAULT '0.00' |
| sakit | decimal(8,2) NOT NULL DEFAULT '0.00' |
| absen | int NOT NULL DEFAULT '0' |
| deduct_day | decimal(8,2) NOT NULL DEFAULT '0.00' |
| late_minutes | int NOT NULL DEFAULT '0' |
| lm | int NOT NULL DEFAULT '0' |
| lm_count | int NOT NULL DEFAULT '0' |
| lembur | int NOT NULL DEFAULT '0' |
| lembur_count | int NOT NULL DEFAULT '0' |
| status | varchar(255) NOT NULL DEFAULT 'draft' |
| tanggal_transaksi | date DEFAULT NULL |
| config_snapshot | longtext |
| created_by | bigint unsigned DEFAULT NULL |
| updated_by | bigint unsigned DEFAULT NULL |
| synced_at | timestamp NULL DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |
| deleted_at | timestamp NULL DEFAULT NULL |

Relasi (FK): `created_by` → `users.id`, `employee_id` → `employees.id`, `pay_period_id` → `pay_periods.id`, `updated_by` → `users.id`

### 4. `att_manual_detect`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | varchar(36) NOT NULL |
| employee_id | bigint unsigned NOT NULL |
| date | date NOT NULL |
| roster_id | bigint unsigned DEFAULT NULL |
| work_pattern_id | bigint unsigned DEFAULT NULL |
| work_pattern_type | varchar(30) DEFAULT NULL |
| shift_id | bigint unsigned DEFAULT NULL |
| leave_id | bigint unsigned DEFAULT NULL |
| check_in | datetime DEFAULT NULL |
| check_out | datetime DEFAULT NULL |
| time_scan_result | longtext |
| review_status | varchar(20) NOT NULL DEFAULT 'perhatian' |
| status | varchar(20) DEFAULT NULL |
| hari_kerja | decimal(3,1) DEFAULT NULL |
| waktu_kerja | int DEFAULT NULL |
| overtime | int DEFAULT NULL |
| created_by | bigint unsigned DEFAULT NULL |
| updated_by | bigint unsigned DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |

### 5. `att_consecutive_days`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) NOT NULL |
| employee_id | bigint unsigned NOT NULL |
| start_date | date NOT NULL |
| end_date | date NOT NULL |
| total_days | smallint unsigned NOT NULL |
| type | varchar(20) NOT NULL |
| status | varchar(20) NOT NULL DEFAULT 'calculated' |
| notes | text |
| created_by | bigint unsigned DEFAULT NULL |
| updated_by | bigint unsigned DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |
| deleted_at | timestamp NULL DEFAULT NULL |

Relasi (FK): `employee_id` → `employees.id`

### 6. `att_detect_runs`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) NOT NULL |
| work_base_id | bigint unsigned NOT NULL |
| pay_period_id | bigint unsigned NOT NULL |
| start_date | date NOT NULL |
| end_date | date NOT NULL |
| status | varchar(20) NOT NULL DEFAULT 'queued' |
| mode | varchar(20) NOT NULL DEFAULT 'pattern' |
| phase | varchar(30) NOT NULL DEFAULT '' |
| processed | int NOT NULL DEFAULT '0' |
| total | int NOT NULL DEFAULT '0' |
| message | text |
| config_snapshot | longtext |
| input_watermark | longtext |
| data_warnings | longtext |
| summary | longtext |
| created_by | bigint unsigned DEFAULT NULL |
| created_at | timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP |
| updated_at | timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP |
| finished_at | timestamp NULL DEFAULT NULL |

### 7. `att_detect_sessions`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) NOT NULL |
| run_id | bigint unsigned NOT NULL |
| employee_id | bigint unsigned NOT NULL |
| employee_code | varchar(50) NOT NULL DEFAULT '' |
| work_date | date NOT NULL |
| seq | int NOT NULL DEFAULT '1' |
| in_time | datetime DEFAULT NULL |
| out_time | datetime DEFAULT NULL |
| duration_seconds | int NOT NULL DEFAULT '0' |
| status | varchar(20) NOT NULL |
| type | varchar(20) NOT NULL |
| confidence | decimal(5,4) NOT NULL DEFAULT '0.0000' |
| needs_audit | tinyint(1) NOT NULL DEFAULT '0' |
| audit_codes | longtext |
| evidence | longtext |
| in_log_ids | longtext |
| out_log_ids | longtext |
| tap_count | int NOT NULL DEFAULT '0' |
| created_at | timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP |

### 8. `att_detect_profiles`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| run_id | bigint unsigned NOT NULL |
| employee_id | bigint unsigned NOT NULL |
| computed_before | date NOT NULL |
| in_modes | longtext |
| out_modes | longtext |
| duration_pattern | longtext |
| samples | int NOT NULL DEFAULT '0' |
| from_population | tinyint(1) NOT NULL DEFAULT '0' |
| created_at | timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP |

### 9. `att_detect_anomalies`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| run_id | bigint unsigned NOT NULL |
| session_id | bigint unsigned NOT NULL |
| employee_id | bigint unsigned NOT NULL |
| work_date | date NOT NULL |
| code | varchar(40) NOT NULL |
| severity | varchar(10) NOT NULL DEFAULT 'warning' |
| message | varchar(255) NOT NULL DEFAULT '' |
| created_at | timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP |

### 10. `attendance_jobs`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) NOT NULL |
| type | varchar(50) NOT NULL |
| work_base_id | bigint unsigned NOT NULL |
| period_id | bigint unsigned DEFAULT NULL |
| start_date | date NOT NULL |
| end_date | date NOT NULL |
| status | varchar(20) NOT NULL DEFAULT 'queued' |
| processed | int NOT NULL DEFAULT '0' |
| total | int NOT NULL DEFAULT '0' |
| message | text |
| created_by | bigint unsigned DEFAULT NULL |
| created_at | timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP |
| updated_at | timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP |
| finished_at | timestamp NULL DEFAULT NULL |

### 11. `attendance_configs`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) NOT NULL |
| scope_type | varchar(255) NOT NULL DEFAULT 'instance' |
| scope_id | bigint unsigned DEFAULT NULL |
| effective_date | date DEFAULT NULL |
| end_date | date DEFAULT NULL |
| version | int unsigned NOT NULL DEFAULT '1' |
| page | varchar(50) NOT NULL COMMENT 'Slug halaman: manual-sync, sync-kehadiran, import, recap, consecutive, dll' |
| config | longtext COMMENT 'Pengaturan spesifik per halaman' |
| updated_by | bigint unsigned DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |

Relasi (FK): `updated_by` → `users.id`

### 12. `attendance_calculator_configs`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) NOT NULL |
| scope_type | varchar(255) NOT NULL DEFAULT 'instance' |
| scope_id | bigint unsigned DEFAULT NULL |
| effective_date | date DEFAULT NULL |
| end_date | date DEFAULT NULL |
| version | int unsigned NOT NULL DEFAULT '1' |
| name | varchar(100) NOT NULL |
| work_pattern_id | bigint unsigned DEFAULT NULL |
| normal_work_minutes | int NOT NULL DEFAULT '480' COMMENT 'Jam normal weekday (menit)' |
| saturday_work_minutes | int NOT NULL DEFAULT '360' COMMENT 'Jam normal Sabtu (menit)' |
| holiday_max_minutes | int NOT NULL DEFAULT '480' COMMENT 'Max OT holiday/Minggu' |
| shift_saturday_flat | int NOT NULL DEFAULT '120' COMMENT 'Flat OT SHIFT Sabtu' |
| late_deducts_overtime | tinyint(1) NOT NULL DEFAULT '0' COMMENT 'Telat mengurangi lembur?' |
| late_tolerance | int NOT NULL DEFAULT '0' COMMENT 'Toleransi telat (menit)' |
| lm_rest_deduction | int NOT NULL DEFAULT '60' COMMENT 'Potongan istirahat LM' |
| rounding_interval | int NOT NULL DEFAULT '30' COMMENT 'Interval pembulatan (menit)' |
| rounding_threshold | int NOT NULL DEFAULT '5' COMMENT 'Threshold pembulatan' |
| hourly_divisor | int NOT NULL DEFAULT '173' COMMENT 'Pembagi upah/jam' |
| is_active | tinyint(1) NOT NULL DEFAULT '1' |
| description | text |
| created_by | bigint unsigned DEFAULT NULL |
| updated_by | bigint unsigned DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |

Relasi (FK): `created_by` → `users.id`, `updated_by` → `users.id`, `work_pattern_id` → `sch_work_patterns.id`

### 13. `attendance_autologs`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) DEFAULT NULL |
| company_id | bigint unsigned DEFAULT NULL |
| branch_id | bigint unsigned DEFAULT NULL |
| employee_id | bigint unsigned NOT NULL |
| employee_shift_roster_id | bigint unsigned DEFAULT NULL |
| date | date NOT NULL |
| check_in | timestamp NULL DEFAULT NULL |
| check_out | timestamp NULL DEFAULT NULL |
| actual_in | timestamp NULL DEFAULT NULL |
| actual_out | timestamp NULL DEFAULT NULL |
| check_in_log_id | bigint unsigned DEFAULT NULL |
| check_out_log_id | bigint unsigned DEFAULT NULL |
| import_batch | varchar(255) DEFAULT NULL |
| status | varchar(255) NOT NULL DEFAULT 'pending' |
| late_duration | int NOT NULL DEFAULT '0' |
| early_leave_duration | int NOT NULL DEFAULT '0' |
| lembur | int NOT NULL DEFAULT '0' |
| lembur_calc | decimal(5,2) DEFAULT NULL |
| lm | int NOT NULL DEFAULT '0' |
| lm_calc | decimal(5,2) DEFAULT NULL |
| izin_duration | int NOT NULL DEFAULT '0' |
| sakit_duration | int NOT NULL DEFAULT '0' |
| holiday_overtime | int NOT NULL DEFAULT '0' |
| deduct_attendance | int NOT NULL DEFAULT '0' |
| is_holiday | tinyint(1) NOT NULL DEFAULT '0' |
| is_sat | tinyint(1) NOT NULL DEFAULT '0' |
| is_sun | tinyint(1) NOT NULL DEFAULT '0' |
| is_half_day | tinyint(1) NOT NULL DEFAULT '0' |
| is_leave | tinyint(1) NOT NULL DEFAULT '0' |
| deduct_day | int DEFAULT NULL |
| leave_id | bigint unsigned DEFAULT NULL |
| is_manual_edit | tinyint(1) NOT NULL DEFAULT '0' |
| last_edited_at | timestamp NULL DEFAULT NULL |
| last_edited_by | bigint unsigned DEFAULT NULL |
| is_locked | tinyint(1) NOT NULL DEFAULT '0' |
| locked_at | timestamp NULL DEFAULT NULL |
| locked_by | bigint unsigned DEFAULT NULL |
| notes | text |
| metadata | longtext |
| scan_count | int NOT NULL DEFAULT '0' |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |
| deleted_at | timestamp NULL DEFAULT NULL |

Relasi (FK): `employee_id` → `employees.id`, `last_edited_by` → `users.id`, `locked_by` → `users.id`

### 14. `overtime_rules`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) NOT NULL |
| code | varchar(255) NOT NULL |
| name | varchar(255) NOT NULL |
| is_active | tinyint(1) NOT NULL DEFAULT '1' |
| is_holiday | tinyint(1) NOT NULL DEFAULT '0' |
| is_saturday | tinyint(1) NOT NULL DEFAULT '0' |
| work_pattern_id | bigint unsigned DEFAULT NULL |
| description | varchar(255) DEFAULT NULL |
| created_by | bigint unsigned DEFAULT NULL |
| updated_by | bigint unsigned DEFAULT NULL |
| synced_at | timestamp NULL DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |
| deleted_at | timestamp NULL DEFAULT NULL |

Relasi (FK): `created_by` → `users.id`, `updated_by` → `users.id`

### 15. `overtime_rule_details`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) NOT NULL |
| overtime_rule_id | bigint unsigned NOT NULL |
| hour | int NOT NULL |
| multiplier | decimal(8,2) NOT NULL |
| created_by | bigint unsigned DEFAULT NULL |
| updated_by | bigint unsigned DEFAULT NULL |
| synced_at | timestamp NULL DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |

Relasi (FK): `created_by` → `users.id`, `overtime_rule_id` → `overtime_rules.id`, `updated_by` → `users.id`

### 16. `employee_overtime`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) NOT NULL |
| autolog_id | bigint unsigned DEFAULT NULL |
| employee_id | bigint unsigned NOT NULL |
| pay_periode_id | bigint unsigned DEFAULT NULL |
| date | date NOT NULL |
| lembur | decimal(8,2) NOT NULL DEFAULT '0.00' COMMENT 'Total jam lembur' |
| lembur_hitung | decimal(12,2) NOT NULL DEFAULT '0.00' COMMENT 'Nilai perhitungan lembur' |
| um_code | varchar(255) DEFAULT NULL COMMENT 'Kode uang makan' |
| nominal | decimal(12,2) NOT NULL DEFAULT '0.00' COMMENT 'Nominal uang makan' |
| insentif | decimal(12,2) NOT NULL DEFAULT '0.00' COMMENT 'Nilai insentif' |
| komponen | longtext COMMENT 'Rincian komponen lembur: [{nama, nilai, keterangan}]' |
| created_by | bigint unsigned DEFAULT NULL |
| updated_by | bigint unsigned DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |
| deleted_at | timestamp NULL DEFAULT NULL |

Relasi (FK): `autolog_id` → `attendance_autologs.id`, `created_by` → `users.id`, `employee_id` → `employees.id`, `pay_periode_id` → `pay_periods.id`, `updated_by` → `users.id`

### 17. `supervisor_att_snapshot`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) NOT NULL |
| employee_id | bigint unsigned NOT NULL |
| pay_period_id | bigint unsigned NOT NULL |
| segment | varchar(10) DEFAULT NULL COMMENT 'A/B/null — penanda split' |
| hari_kerja | int NOT NULL DEFAULT '0' |
| cuti | decimal(8,2) NOT NULL DEFAULT '0.00' |
| izin | decimal(8,2) NOT NULL DEFAULT '0.00' |
| sakit | decimal(8,2) NOT NULL DEFAULT '0.00' |
| absen | int NOT NULL DEFAULT '0' |
| deduct_day | decimal(8,2) NOT NULL DEFAULT '0.00' |
| late_minutes | int NOT NULL DEFAULT '0' |
| lm | decimal(8,2) NOT NULL DEFAULT '0.00' |
| lm_count | decimal(8,2) NOT NULL DEFAULT '0.00' |
| lembur | decimal(8,2) NOT NULL DEFAULT '0.00' |
| lembur_count | decimal(8,2) NOT NULL DEFAULT '0.00' |
| status | varchar(255) NOT NULL DEFAULT 'draft' |
| created_by | bigint unsigned DEFAULT NULL |
| updated_by | bigint unsigned DEFAULT NULL |
| synced_at | timestamp NULL DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |
| deleted_at | timestamp NULL DEFAULT NULL |

Relasi (FK): `created_by` → `users.id`, `employee_id` → `employees.id`, `pay_period_id` → `pay_periods.id`, `updated_by` → `users.id`

### 18. `supervisor_attendances`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) DEFAULT NULL |
| company_id | bigint unsigned NOT NULL |
| branch_id | bigint unsigned NOT NULL |
| employee_id | bigint unsigned NOT NULL |
| employee_shift_roster_id | bigint unsigned DEFAULT NULL |
| date | date NOT NULL |
| check_in | datetime DEFAULT NULL |
| check_out | datetime DEFAULT NULL |
| check_in_log_id | bigint unsigned DEFAULT NULL |
| check_out_log_id | bigint unsigned DEFAULT NULL |
| import_batch | varchar(255) DEFAULT NULL |
| status | varchar(255) NOT NULL DEFAULT 'pending' |
| late_duration | int NOT NULL DEFAULT '0' |
| early_leave_duration | int NOT NULL DEFAULT '0' |
| lembur | int NOT NULL DEFAULT '0' |
| lembur_calc | decimal(8,2) DEFAULT NULL |
| lm | int NOT NULL DEFAULT '0' |
| lm_calc | decimal(8,2) DEFAULT NULL |
| deduct_attendance | int NOT NULL DEFAULT '0' |
| actual_in | time DEFAULT NULL |
| actual_out | time DEFAULT NULL |
| is_half_day | tinyint(1) NOT NULL DEFAULT '0' |
| holiday_overtime | int NOT NULL DEFAULT '0' |
| is_sun | tinyint(1) NOT NULL DEFAULT '0' |
| is_sat | tinyint(1) NOT NULL DEFAULT '0' |
| is_holiday | tinyint(1) NOT NULL DEFAULT '0' |
| is_manual_edit | tinyint(1) NOT NULL DEFAULT '0' |
| last_edited_at | datetime DEFAULT NULL |
| last_edited_by | bigint unsigned DEFAULT NULL |
| is_locked | tinyint(1) NOT NULL DEFAULT '0' |
| locked_at | datetime DEFAULT NULL |
| locked_by | bigint unsigned DEFAULT NULL |
| notes | text |
| metadata | longtext |
| scan_count | int NOT NULL DEFAULT '0' |
| is_leave | tinyint(1) NOT NULL DEFAULT '0' |
| leave_id | bigint unsigned DEFAULT NULL |
| deduct_day | int DEFAULT NULL |
| izin_duration | int NOT NULL DEFAULT '0' |
| sakit_duration | int NOT NULL DEFAULT '0' |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |
| deleted_at | timestamp NULL DEFAULT NULL |

Relasi (FK): `branch_id` → `branches.id`, `company_id` → `companies.id`, `employee_id` → `employees.id`

### 19. `supervisor_breakdowns`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) NOT NULL |
| pay_period_id | bigint unsigned NOT NULL |
| employee_id | bigint unsigned NOT NULL |
| pay_record_id | bigint unsigned DEFAULT NULL |
| segment | varchar(10) DEFAULT NULL COMMENT 'A/B/null — penanda split periode' |
| section | varchar(10) DEFAULT NULL COMMENT 'A/B — hasil mapping group karyawan' |
| group_codes | longtext COMMENT 'Reference code group karyawan (cache)' |
| employee_code | varchar(50) DEFAULT NULL |
| employee_name | varchar(255) DEFAULT NULL |
| gender | varchar(1) DEFAULT NULL |
| department_name | varchar(255) DEFAULT NULL |
| position_name | varchar(255) DEFAULT NULL |
| join_date | date DEFAULT NULL |
| bank_name | varchar(255) DEFAULT NULL |
| bank_account_number | varchar(50) DEFAULT NULL |
| bank_account_name | varchar(255) DEFAULT NULL |
| gaji_pokok | decimal(15,2) NOT NULL DEFAULT '0.00' |
| premi | decimal(15,2) NOT NULL DEFAULT '0.00' |
| tj_masa_kerja | decimal(15,2) NOT NULL DEFAULT '0.00' |
| tunjangan | decimal(15,2) NOT NULL DEFAULT '0.00' |
| hari_kerja | int NOT NULL DEFAULT '0' |
| deduct_day | decimal(8,2) NOT NULL DEFAULT '0.00' |
| lm | decimal(8,2) NOT NULL DEFAULT '0.00' COMMENT 'Lembur Minggu/Holiday (menit)' |
| lm_count | decimal(8,2) NOT NULL DEFAULT '0.00' |
| lembur_count | decimal(8,2) NOT NULL DEFAULT '0.00' COMMENT 'Lembur biasa (menit)' |
| gaji | decimal(15,2) NOT NULL DEFAULT '0.00' |
| upah_lembur | decimal(15,2) NOT NULL DEFAULT '0.00' |
| premi_hadir | decimal(15,2) NOT NULL DEFAULT '0.00' |
| revisi | decimal(15,2) NOT NULL DEFAULT '0.00' |
| gaji_kotor | decimal(15,2) NOT NULL DEFAULT '0.00' |
| bpjs_tk | decimal(15,2) NOT NULL DEFAULT '0.00' |
| bpjs_ks | decimal(15,2) NOT NULL DEFAULT '0.00' |
| bpjs_pen | decimal(15,2) NOT NULL DEFAULT '0.00' |
| pph | decimal(15,2) NOT NULL DEFAULT '0.00' |
| cashbon | decimal(15,2) NOT NULL DEFAULT '0.00' |
| pot_kehadiran | decimal(15,2) NOT NULL DEFAULT '0.00' |
| pblt | decimal(15,2) NOT NULL DEFAULT '0.00' |
| gaji_bersih | decimal(15,2) NOT NULL DEFAULT '0.00' |
| status | varchar(255) NOT NULL DEFAULT 'draft' COMMENT 'draft/synced/locked' |
| notes | text |
| created_by | bigint unsigned DEFAULT NULL |
| updated_by | bigint unsigned DEFAULT NULL |
| synced_at | timestamp NULL DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |
| deleted_at | timestamp NULL DEFAULT NULL |

Relasi (FK): `created_by` → `users.id`, `employee_id` → `employees.id`, `pay_period_id` → `pay_periods.id`, `pay_record_id` → `pay_records.id`, `updated_by` → `users.id`

### 20. `supervisor_employee_groups`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) NOT NULL |
| employee_id | bigint unsigned NOT NULL |
| group_name | varchar(255) NOT NULL |
| group_code | varchar(255) NOT NULL |
| group_component | longtext |
| period_start | date DEFAULT NULL |
| period_end | date DEFAULT NULL |
| notes | text |
| created_by | bigint unsigned DEFAULT NULL |
| updated_by | bigint unsigned DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |
| deleted_at | timestamp NULL DEFAULT NULL |

Relasi (FK): `employee_id` → `employees.id`

### 21. `supervisor_payrolls`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) NOT NULL |
| pay_period_id | bigint unsigned NOT NULL |
| employee_id | bigint unsigned NOT NULL |
| att_record_id | bigint unsigned DEFAULT NULL |
| segment | varchar(10) DEFAULT NULL COMMENT 'A/B/null — penanda split' |
| gaji_pokok | decimal(15,2) NOT NULL DEFAULT '0.00' |
| premi | decimal(15,2) NOT NULL DEFAULT '0.00' |
| tj_masa_kerja | decimal(15,2) NOT NULL DEFAULT '0.00' |
| tunjangan | decimal(15,2) NOT NULL DEFAULT '0.00' |
| hari_kerja | int NOT NULL DEFAULT '0' |
| deduct_day | decimal(8,2) NOT NULL DEFAULT '0.00' |
| lm | int NOT NULL DEFAULT '0' COMMENT 'display only' |
| lm_count | int NOT NULL DEFAULT '0' |
| lembur_count | int NOT NULL DEFAULT '0' |
| gaji | decimal(15,2) NOT NULL DEFAULT '0.00' |
| upah_lembur | decimal(15,2) NOT NULL DEFAULT '0.00' |
| premi_hadir | decimal(15,2) NOT NULL DEFAULT '0.00' |
| revisi | decimal(15,2) NOT NULL DEFAULT '0.00' |
| gaji_kotor | decimal(15,2) NOT NULL DEFAULT '0.00' |
| bpjs_tk | decimal(15,2) NOT NULL DEFAULT '0.00' |
| bpjs_ks | decimal(15,2) NOT NULL DEFAULT '0.00' |
| bpjs_pen | decimal(15,2) NOT NULL DEFAULT '0.00' |
| pph | decimal(15,2) NOT NULL DEFAULT '0.00' |
| cashbon | decimal(15,2) NOT NULL DEFAULT '0.00' |
| pot_kehadiran | decimal(15,2) NOT NULL DEFAULT '0.00' |
| pblt | decimal(15,2) NOT NULL DEFAULT '0.00' |
| gaji_bersih | decimal(15,2) NOT NULL DEFAULT '0.00' |
| status | varchar(255) NOT NULL DEFAULT 'draft' |
| notes | text |
| created_by | bigint unsigned DEFAULT NULL |
| updated_by | bigint unsigned DEFAULT NULL |
| synced_at | timestamp NULL DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |
| deleted_at | timestamp NULL DEFAULT NULL |

Relasi (FK): `att_record_id` → `att_records.id`, `created_by` → `users.id`, `employee_id` → `employees.id`, `pay_period_id` → `pay_periods.id`, `updated_by` → `users.id`

---

## Modul Payroll

### 1. `pay_periods`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) NOT NULL |
| name | varchar(255) NOT NULL |
| period_year | smallint NOT NULL |
| period_month | tinyint NOT NULL |
| status | enum('active','inactive') NOT NULL DEFAULT 'active' |
| start_date | date DEFAULT NULL |
| end_date | date DEFAULT NULL |
| tanggal_penggajian | date DEFAULT NULL |
| is_split | tinyint(1) NOT NULL DEFAULT '0' |
| system_setting_id | bigint unsigned DEFAULT NULL |
| created_by | bigint unsigned DEFAULT NULL |
| updated_by | bigint unsigned DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |
| deleted_at | timestamp NULL DEFAULT NULL |

Relasi (FK): `created_by` → `users.id`, `system_setting_id` → `system_settings.id`, `updated_by` → `users.id`

### 2. `pay_records`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) NOT NULL |
| pay_period_id | bigint unsigned NOT NULL |
| employee_id | bigint unsigned NOT NULL |
| att_record_id | bigint unsigned DEFAULT NULL |
| segment | varchar(10) DEFAULT NULL COMMENT 'A/B/null — penanda split' |
| gaji_pokok | decimal(15,2) NOT NULL DEFAULT '0.00' |
| premi | decimal(15,2) NOT NULL DEFAULT '0.00' |
| insentif | decimal(15,2) NOT NULL DEFAULT '0.00' |
| tj_masa_kerja | decimal(15,2) NOT NULL DEFAULT '0.00' |
| tunjangan | decimal(15,2) NOT NULL DEFAULT '0.00' |
| hari_kerja | int NOT NULL DEFAULT '0' |
| deduct_day | decimal(8,2) NOT NULL DEFAULT '0.00' |
| lm | int NOT NULL DEFAULT '0' COMMENT 'display only' |
| lm_count | int NOT NULL DEFAULT '0' |
| lembur_count | int NOT NULL DEFAULT '0' |
| gaji | decimal(15,2) NOT NULL DEFAULT '0.00' |
| upah_lembur | decimal(15,2) NOT NULL DEFAULT '0.00' |
| premi_hadir | decimal(15,2) NOT NULL DEFAULT '0.00' |
| revisi | decimal(15,2) NOT NULL DEFAULT '0.00' |
| gaji_kotor | decimal(15,2) NOT NULL DEFAULT '0.00' |
| bpjs_tk | decimal(15,2) NOT NULL DEFAULT '0.00' |
| bpjs_ks | decimal(15,2) NOT NULL DEFAULT '0.00' |
| bpjs_pen | decimal(15,2) NOT NULL DEFAULT '0.00' |
| pph | decimal(15,2) NOT NULL DEFAULT '0.00' |
| cashbon | decimal(15,2) NOT NULL DEFAULT '0.00' |
| pot_kehadiran | decimal(15,2) NOT NULL DEFAULT '0.00' |
| pblt | decimal(15,2) NOT NULL DEFAULT '0.00' |
| potongan_lain | decimal(15,2) NOT NULL DEFAULT '0.00' |
| gaji_bersih | decimal(15,2) NOT NULL DEFAULT '0.00' |
| status | varchar(255) NOT NULL DEFAULT 'draft' |
| notes | text |
| config_snapshot | longtext |
| locked_at | timestamp NULL DEFAULT NULL |
| paid_at | timestamp NULL DEFAULT NULL |
| created_by | bigint unsigned DEFAULT NULL |
| updated_by | bigint unsigned DEFAULT NULL |
| synced_at | timestamp NULL DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |
| deleted_at | timestamp NULL DEFAULT NULL |

Relasi (FK): `att_record_id` → `att_records.id`, `created_by` → `users.id`, `employee_id` → `employees.id`, `pay_period_id` → `pay_periods.id`, `updated_by` → `users.id`

### 3. `payroll_configs`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) NOT NULL |
| scope_type | varchar(255) NOT NULL DEFAULT 'instance' |
| scope_id | bigint unsigned DEFAULT NULL |
| effective_date | date DEFAULT NULL |
| end_date | date DEFAULT NULL |
| version | int unsigned NOT NULL DEFAULT '1' |
| config_type | varchar(50) NOT NULL COMMENT 'Slug unik: gaji_karyawan, thr, dll' |
| config | longtext COMMENT 'Pengaturan spesifik per tipe' |
| updated_by | bigint unsigned DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |

Relasi (FK): `updated_by` → `users.id`

### 4. `salary_components`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) NOT NULL |
| scope_type | varchar(255) NOT NULL DEFAULT 'instance' |
| scope_id | bigint unsigned DEFAULT NULL |
| effective_date | date DEFAULT NULL |
| end_date | date DEFAULT NULL |
| version | int unsigned NOT NULL DEFAULT '1' |
| code | varchar(255) NOT NULL |
| name | varchar(255) NOT NULL |
| type | enum('allowance','deduction') NOT NULL |
| is_taxable | tinyint(1) NOT NULL DEFAULT '1' |
| is_active | tinyint(1) NOT NULL DEFAULT '1' |
| is_default | tinyint(1) NOT NULL DEFAULT '0' |
| template | varchar(20) NOT NULL DEFAULT 'nominal' |
| konfigurasi | longtext |
| urutan | smallint unsigned NOT NULL DEFAULT '0' |
| description | varchar(255) DEFAULT NULL |
| created_by | bigint unsigned DEFAULT NULL |
| updated_by | bigint unsigned DEFAULT NULL |
| synced_at | timestamp NULL DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |
| deleted_at | timestamp NULL DEFAULT NULL |

Relasi (FK): `created_by` → `users.id`, `updated_by` → `users.id`

### 5. `thr_configs`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) NOT NULL |
| scope_type | varchar(255) NOT NULL DEFAULT 'instance' |
| scope_id | bigint unsigned DEFAULT NULL |
| effective_date | date DEFAULT NULL |
| end_date | date DEFAULT NULL |
| version | int unsigned NOT NULL DEFAULT '1' |
| min_months | int NOT NULL |
| max_months | int DEFAULT NULL |
| is_prorated | tinyint(1) NOT NULL DEFAULT '0' |
| percentage | decimal(5,2) NOT NULL DEFAULT '100.00' |
| is_active | tinyint(1) NOT NULL DEFAULT '1' |
| created_by | bigint unsigned DEFAULT NULL |
| updated_by | bigint unsigned DEFAULT NULL |
| synced_at | timestamp NULL DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |
| deleted_at | timestamp NULL DEFAULT NULL |

Relasi (FK): `created_by` → `users.id`, `updated_by` → `users.id`

### 6. `employee_thr`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) DEFAULT NULL |
| employee_id | bigint unsigned NOT NULL |
| thr_year | smallint NOT NULL |
| thr_month | varchar(20) DEFAULT NULL COMMENT 'Bulan pencairan, e.g. Mei' |
| gaji_pokok | decimal(15,2) NOT NULL DEFAULT '0.00' |
| premi | decimal(15,2) NOT NULL DEFAULT '0.00' |
| tunjangan_masa_kerja | decimal(15,2) NOT NULL DEFAULT '0.00' |
| join_date | date DEFAULT NULL |
| reference_date | date DEFAULT NULL COMMENT 'Tanggal referensi hitung THR (biasanya H-1 lebaran)' |
| total_bulan | int NOT NULL DEFAULT '0' COMMENT 'Total bulan kerja' |
| sisa_hari | int NOT NULL DEFAULT '0' COMMENT 'Sisa hari dalam bulan yang belum genap' |
| lama_bekerja | varchar(100) DEFAULT NULL COMMENT 'Label: "2 tahun 3 bulan"' |
| thr_amount | decimal(15,2) NOT NULL DEFAULT '0.00' COMMENT 'THR sebelum pembulatan' |
| pembulatan | decimal(15,2) NOT NULL DEFAULT '0.00' |
| total_thr | decimal(15,2) NOT NULL DEFAULT '0.00' COMMENT 'THR setelah pembulatan' |
| total_terima | decimal(15,2) NOT NULL DEFAULT '0.00' COMMENT 'Total yang diterima karyawan' |
| no_account | varchar(50) DEFAULT NULL COMMENT 'Nomor rekening tujuan' |
| status | enum('draft','approved','paid') NOT NULL DEFAULT 'draft' |
| catatan | text |
| created_by | bigint unsigned DEFAULT NULL |
| updated_by | bigint unsigned DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |
| deleted_at | timestamp NULL DEFAULT NULL |

Relasi (FK): `created_by` → `users.id`, `employee_id` → `employees.id`, `updated_by` → `users.id`

---

## Modul BPJS

### 1. `bpjs_configs`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) NOT NULL |
| scope_type | varchar(255) NOT NULL DEFAULT 'instance' |
| scope_id | bigint unsigned DEFAULT NULL |
| end_date | date DEFAULT NULL |
| version | int unsigned NOT NULL DEFAULT '1' |
| effective_date | date NOT NULL |
| is_active | tinyint(1) NOT NULL DEFAULT '1' |
| jht_employer | decimal(5,2) NOT NULL DEFAULT '3.70' |
| jht_employee | decimal(5,2) NOT NULL DEFAULT '2.00' |
| jkk | decimal(5,2) NOT NULL DEFAULT '0.24' |
| jkm | decimal(5,2) NOT NULL DEFAULT '0.30' |
| jp_employer | decimal(5,2) NOT NULL DEFAULT '2.00' |
| jp_employee | decimal(5,2) NOT NULL DEFAULT '1.00' |
| kesehatan_employer | decimal(5,2) NOT NULL DEFAULT '4.00' |
| kesehatan_employee | decimal(5,2) NOT NULL DEFAULT '1.00' |
| max_wage_cap | decimal(15,2) NOT NULL DEFAULT '12000000.00' |
| description | varchar(255) DEFAULT NULL |
| created_by | bigint unsigned DEFAULT NULL |
| updated_by | bigint unsigned DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |
| deleted_at | timestamp NULL DEFAULT NULL |

Relasi (FK): `created_by` → `users.id`, `updated_by` → `users.id`

### 2. `employee_bpjs`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) DEFAULT NULL |
| employee_id | bigint unsigned NOT NULL |
| pay_period_id | bigint unsigned DEFAULT NULL |
| bpjs_ketenagakerjaan_no | varchar(50) DEFAULT NULL |
| bpjs_kesehatan_no | varchar(50) DEFAULT NULL |
| has_bpjs_tk | tinyint(1) NOT NULL DEFAULT '1' COMMENT 'Ikut BPJS Ketenagakerjaan' |
| has_bpjs_ks | tinyint(1) NOT NULL DEFAULT '1' COMMENT 'Ikut BPJS Kesehatan' |
| has_bpjs_pen | tinyint(1) NOT NULL DEFAULT '1' COMMENT 'Ikut BPJS Pensiun' |
| bpjs_base_type | enum('gaji_pokok','umk','custom') NOT NULL DEFAULT 'gaji_pokok' |
| bpjs_base_salary | decimal(15,2) NOT NULL DEFAULT '0.00' |
| tj_masa_kerja | decimal(15,2) NOT NULL DEFAULT '0.00' |
| tunjangan | decimal(15,2) NOT NULL DEFAULT '0.00' |
| employer_jht | decimal(15,2) NOT NULL DEFAULT '0.00' |
| employer_jkk | decimal(15,2) NOT NULL DEFAULT '0.00' |
| employer_jkm | decimal(15,2) NOT NULL DEFAULT '0.00' |
| employer_kesehatan | decimal(15,2) NOT NULL DEFAULT '0.00' |
| employer_jp | decimal(15,2) NOT NULL DEFAULT '0.00' |
| employee_jht | decimal(15,2) NOT NULL DEFAULT '0.00' |
| employee_kesehatan | decimal(15,2) NOT NULL DEFAULT '0.00' |
| employee_jp | decimal(15,2) NOT NULL DEFAULT '0.00' |
| status_ketenagakerjaan | enum('active','inactive','suspended') NOT NULL DEFAULT 'active' |
| status_kesehatan | enum('active','inactive','suspended') NOT NULL DEFAULT 'active' |
| date_joined_ketenagakerjaan | date DEFAULT NULL |
| date_joined_kesehatan | date DEFAULT NULL |
| date_left_ketenagakerjaan | date DEFAULT NULL |
| date_left_kesehatan | date DEFAULT NULL |
| bpjs_kesehatan_class | enum('Kelas I','Kelas II','Kelas III') DEFAULT NULL |
| kesehatan_dependents | int NOT NULL DEFAULT '0' COMMENT 'Jml tanggungan (+1% per org)' |
| faskes_tingkat_1 | varchar(100) DEFAULT NULL |
| faskes_tingkat_1_code | varchar(20) DEFAULT NULL |
| last_generated_at | timestamp NULL DEFAULT NULL |
| notes | text |
| created_by | bigint unsigned NOT NULL |
| updated_by | bigint unsigned DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |
| deleted_at | timestamp NULL DEFAULT NULL |

Relasi (FK): `created_by` → `users.id`, `employee_id` → `employees.id`, `pay_period_id` → `pay_periods.id`, `updated_by` → `users.id`

---

## Modul Non-Karyawan

### 1. `non_employees`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) NOT NULL |
| code | varchar(30) NOT NULL |
| name | varchar(200) NOT NULL |
| category | enum('freelance','intern','komisaris') NOT NULL |
| calc_method | enum('bukan_pegawai','ter_bulanan','ter_harian','bebas') NOT NULL DEFAULT 'bukan_pegawai' |
| nik | varchar(16) DEFAULT NULL |
| npwp | varchar(50) DEFAULT NULL |
| has_npwp | tinyint(1) NOT NULL DEFAULT '0' |
| ptkp_status | varchar(10) DEFAULT NULL |
| gender | char(1) DEFAULT NULL |
| work_base_id | bigint unsigned DEFAULT NULL |
| position_title | varchar(150) DEFAULT NULL |
| contract_start | date DEFAULT NULL |
| contract_end | date DEFAULT NULL |
| bank_name | varchar(100) DEFAULT NULL |
| bank_account_number | varchar(100) DEFAULT NULL |
| bank_account_name | varchar(200) DEFAULT NULL |
| email | varchar(200) DEFAULT NULL |
| phone | varchar(50) DEFAULT NULL |
| address | text |
| is_active | tinyint(1) NOT NULL DEFAULT '1' |
| notes | text |
| created_by | bigint unsigned DEFAULT NULL |
| updated_by | bigint unsigned DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |
| deleted_at | timestamp NULL DEFAULT NULL |

### 2. `non_employee_incomes`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) NOT NULL |
| non_employee_id | bigint unsigned NOT NULL |
| pay_period_id | bigint unsigned NOT NULL |
| work_base_id | bigint unsigned DEFAULT NULL |
| period_year | smallint NOT NULL |
| period_month | tinyint NOT NULL |
| category | enum('freelance','intern','komisaris') NOT NULL |
| calc_method | enum('bukan_pegawai','ter_bulanan','ter_harian','bebas') NOT NULL |
| pph_config_id | bigint unsigned DEFAULT NULL |
| npwp | varchar(50) DEFAULT NULL |
| has_npwp | tinyint(1) NOT NULL DEFAULT '0' |
| ptkp_status | varchar(10) DEFAULT NULL |
| honorarium | decimal(15,2) NOT NULL DEFAULT '0.00' |
| tunjangan | decimal(15,2) NOT NULL DEFAULT '0.00' |
| lain_lain | decimal(15,2) NOT NULL DEFAULT '0.00' |
| gross_income | decimal(15,2) NOT NULL DEFAULT '0.00' |
| hari_kerja | smallint NOT NULL DEFAULT '0' |
| dpp_percent | decimal(5,2) NOT NULL DEFAULT '0.00' |
| dpp | decimal(15,2) NOT NULL DEFAULT '0.00' |
| ter_category | varchar(2) DEFAULT NULL |
| tax_rate | decimal(8,4) NOT NULL DEFAULT '0.0000' |
| pph_amount | decimal(15,2) NOT NULL DEFAULT '0.00' |
| is_dtp | tinyint(1) NOT NULL DEFAULT '0' |
| pph_deducted | decimal(15,2) NOT NULL DEFAULT '0.00' |
| net_income | decimal(15,2) NOT NULL DEFAULT '0.00' |
| payment_date | date DEFAULT NULL |
| reference_no | varchar(100) DEFAULT NULL |
| notes | text |
| created_by | bigint unsigned DEFAULT NULL |
| updated_by | bigint unsigned DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |
| deleted_at | timestamp NULL DEFAULT NULL |

---

## Modul PPh 21

### 1. `pph_configs`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) NOT NULL |
| scope_type | varchar(255) NOT NULL DEFAULT 'instance' |
| scope_id | bigint unsigned DEFAULT NULL |
| end_date | date DEFAULT NULL |
| version | int unsigned NOT NULL DEFAULT '1' |
| effective_date | date NOT NULL |
| is_active | tinyint(1) NOT NULL DEFAULT '1' |
| calculation_method | enum('ter','progressive') NOT NULL DEFAULT 'ter' |
| pph_method | enum('gross','gross_up','net') NOT NULL DEFAULT 'gross' |
| non_npwp_penalty | tinyint(1) NOT NULL DEFAULT '1' |
| non_npwp_multiplier | decimal(5,2) NOT NULL DEFAULT '1.20' |
| nik_as_npwp | tinyint(1) NOT NULL DEFAULT '1' COMMENT 'Jika ON, NIK otomatis dianggap NPWP (semua karyawan wajib pajak)' |
| is_dtp | tinyint(1) NOT NULL DEFAULT '0' COMMENT 'Jika ON, PPh 21 Ditanggung Pemerintah secara global' |
| description | text |
| created_by | bigint unsigned DEFAULT NULL |
| updated_by | bigint unsigned DEFAULT NULL |
| synced_at | timestamp NULL DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |
| deleted_at | timestamp NULL DEFAULT NULL |

Relasi (FK): `created_by` → `users.id`, `updated_by` → `users.id`

### 2. `ptkp_rates`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| pph_config_id | bigint unsigned NOT NULL |
| status_code | varchar(10) NOT NULL |
| status_name | varchar(255) NOT NULL |
| value | decimal(15,2) NOT NULL |
| sort_order | int NOT NULL DEFAULT '0' |
| is_active | tinyint(1) NOT NULL DEFAULT '1' |
| created_by | bigint unsigned DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |

Relasi (FK): `created_by` → `users.id`, `pph_config_id` → `pph_configs.id`

### 3. `ter_rates`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| pph_config_id | bigint unsigned NOT NULL |
| category | enum('A','B','C') NOT NULL |
| min_income | decimal(15,2) NOT NULL |
| max_income | decimal(15,2) DEFAULT NULL |
| rate | decimal(5,2) NOT NULL |
| description | varchar(255) DEFAULT NULL |
| sort_order | int NOT NULL DEFAULT '0' |
| created_by | bigint unsigned DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |

Relasi (FK): `created_by` → `users.id`, `pph_config_id` → `pph_configs.id`

### 4. `progressive_rates`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| pph_config_id | bigint unsigned NOT NULL |
| min_income | decimal(15,2) NOT NULL |
| max_income | decimal(15,2) DEFAULT NULL |
| rate | decimal(5,2) NOT NULL |
| description | varchar(255) DEFAULT NULL |
| sort_order | int NOT NULL DEFAULT '0' |
| created_by | bigint unsigned DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |

Relasi (FK): `created_by` → `users.id`, `pph_config_id` → `pph_configs.id`

### 5. `employee_pph`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) NOT NULL |
| employee_id | bigint unsigned NOT NULL |
| pay_period_id | bigint unsigned NOT NULL |
| pph_config_id | bigint unsigned DEFAULT NULL |
| work_base_id | bigint unsigned DEFAULT NULL |
| pay_record_id | bigint unsigned DEFAULT NULL |
| source_salary_id | bigint unsigned DEFAULT NULL |
| source_bpjs_id | bigint unsigned DEFAULT NULL |
| npwp | varchar(50) DEFAULT NULL COMMENT 'NPWP format lama 15 digit' |
| nik | varchar(16) DEFAULT NULL COMMENT 'NIK 16 digit (= NPWP)' |
| has_npwp | tinyint(1) NOT NULL DEFAULT '0' |
| ptkp_status | varchar(10) DEFAULT NULL COMMENT 'Contoh: TK/0' |
| gaji_pokok | decimal(15,2) NOT NULL DEFAULT '0.00' |
| tunjangan | decimal(15,2) NOT NULL DEFAULT '0.00' |
| premi | decimal(15,2) NOT NULL DEFAULT '0.00' COMMENT 'Premi / bonus tetap per periode' |
| lembur_bonus_thr | decimal(15,2) NOT NULL DEFAULT '0.00' |
| bpjs_jkk_perusahaan | decimal(15,2) NOT NULL DEFAULT '0.00' |
| bpjs_jkm_perusahaan | decimal(15,2) NOT NULL DEFAULT '0.00' |
| bpjs_kes_perusahaan | decimal(15,2) NOT NULL DEFAULT '0.00' |
| gross_income | decimal(15,2) NOT NULL DEFAULT '0.00' COMMENT 'Total Penghasilan Bruto PPh 21' |
| biaya_jabatan | decimal(15,2) NOT NULL DEFAULT '0.00' |
| bpjs_jht_karyawan | decimal(15,2) NOT NULL DEFAULT '0.00' |
| bpjs_jp_karyawan | decimal(15,2) NOT NULL DEFAULT '0.00' |
| bpjs_kes_karyawan | decimal(15,2) NOT NULL DEFAULT '0.00' COMMENT 'BPJS Kesehatan porsi karyawan' |
| total_pengurang | decimal(15,2) NOT NULL DEFAULT '0.00' |
| calculation_method | varchar(20) NOT NULL DEFAULT 'ter' COMMENT 'ter / progressive' |
| pph_method | varchar(20) NOT NULL DEFAULT 'gross' COMMENT 'gross / gross_up / net' |
| netto_income | decimal(15,2) NOT NULL DEFAULT '0.00' COMMENT 'Penghasilan Netto Sebulan' |
| annualized_income | decimal(15,2) NOT NULL DEFAULT '0.00' COMMENT 'Penghasilan Netto Disetahunkan' |
| pkp | decimal(15,2) NOT NULL DEFAULT '0.00' COMMENT 'Penghasilan Kena Pajak' |
| pph_rate | decimal(15,4) NOT NULL DEFAULT '0.0000' COMMENT 'Persentase tarif (misal 0.25 untuk TER 0.25%)' |
| pph_amount | decimal(15,2) NOT NULL DEFAULT '0.00' COMMENT 'Pajak yang seharusnya dibayar/dilaporkan' |
| pph_deducted | decimal(15,2) NOT NULL DEFAULT '0.00' COMMENT 'Pajak yang dipotong dari slip gaji' |
| is_dtp | tinyint(1) NOT NULL DEFAULT '0' COMMENT 'Ditanggung Pemerintah' |
| is_december_calc | tinyint(1) NOT NULL DEFAULT '0' COMMENT 'Apakah ini perhitungan akhir tahun' |
| pph_paid_until_nov | decimal(15,2) NOT NULL DEFAULT '0.00' COMMENT 'PPh yang sudah disetor Jan-Nov' |
| created_by | bigint unsigned DEFAULT NULL |
| updated_by | bigint unsigned DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |

Relasi (FK): `created_by` → `users.id`, `employee_id` → `employees.id`, `pay_period_id` → `pay_periods.id`, `pay_record_id` → `pay_records.id`, `pph_config_id` → `pph_configs.id`, `source_bpjs_id` → `employee_bpjs.id`, `source_salary_id` → `employee_salaries.id`, `updated_by` → `users.id`, `work_base_id` → `work_bases.id`

---

## Modul Laporan (Report)

### 1. `report_configs`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) NOT NULL |
| scope_type | varchar(255) NOT NULL DEFAULT 'instance' |
| scope_id | bigint unsigned DEFAULT NULL |
| effective_date | date DEFAULT NULL |
| end_date | date DEFAULT NULL |
| version | int unsigned NOT NULL DEFAULT '1' |
| report_type | varchar(50) NOT NULL COMMENT 'Slug unik per laporan: lembur_uang_makan, absensi, bpjs, dll' |
| employee_groups | longtext COMMENT 'Array reference_code group karyawan yg ditampilkan' |
| config | longtext COMMENT 'Pengaturan spesifik per laporan (rate, bracket, toleransi, dll)' |
| updated_by | bigint unsigned DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |
| deleted_at | timestamp NULL DEFAULT NULL |

Relasi (FK): `updated_by` → `users.id`

---

## Modul Commissioning

### 1. `commissioning_templates`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) NOT NULL |
| code | varchar(50) NOT NULL |
| version | int NOT NULL |
| title | varchar(200) NOT NULL |
| source_doc | varchar(255) NOT NULL DEFAULT '' |
| checksum | char(64) NOT NULL |
| is_active | tinyint(1) NOT NULL DEFAULT '1' |
| created_by | bigint unsigned DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |

### 2. `commissioning_template_sections`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| template_id | bigint unsigned NOT NULL |
| no | int NOT NULL |
| title | varchar(200) NOT NULL |
| sort_order | int NOT NULL DEFAULT '0' |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |

### 3. `commissioning_template_items`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| template_id | bigint unsigned NOT NULL |
| section_id | bigint unsigned NOT NULL |
| page_no | varchar(20) NOT NULL DEFAULT '' |
| page_title | varchar(200) NOT NULL DEFAULT '' |
| process_text | text NOT NULL |
| is_backfill | tinyint(1) NOT NULL DEFAULT '0' |
| sort_order | int NOT NULL DEFAULT '0' |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |

### 4. `commissioning_sessions`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) NOT NULL |
| template_id | bigint unsigned NOT NULL |
| template_code | varchar(50) NOT NULL DEFAULT '' |
| template_version | int NOT NULL DEFAULT '0' |
| title | varchar(200) NOT NULL |
| app_version | varchar(100) NOT NULL DEFAULT '' |
| company_name | varchar(200) NOT NULL DEFAULT '' |
| branch_name | varchar(200) NOT NULL DEFAULT '' |
| status | varchar(30) NOT NULL DEFAULT 'in_progress' |
| notes | text |
| lock_version | int NOT NULL DEFAULT '1' |
| snapshot_hash | char(64) NOT NULL DEFAULT '' |
| started_at | timestamp NULL DEFAULT NULL |
| ready_at | timestamp NULL DEFAULT NULL |
| completed_at | timestamp NULL DEFAULT NULL |
| cancelled_at | timestamp NULL DEFAULT NULL |
| reopen_count | int NOT NULL DEFAULT '0' |
| last_reopened_by | bigint unsigned DEFAULT NULL |
| last_reopened_at | timestamp NULL DEFAULT NULL |
| reopen_reason | text |
| created_by | bigint unsigned DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |

### 5. `commissioning_session_sections`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| session_id | bigint unsigned NOT NULL |
| no | int NOT NULL |
| title | varchar(200) NOT NULL |
| sort_order | int NOT NULL DEFAULT '0' |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |

### 6. `commissioning_session_items`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| session_id | bigint unsigned NOT NULL |
| section_id | bigint unsigned NOT NULL |
| template_item_id | bigint unsigned NOT NULL |
| page_no | varchar(20) NOT NULL DEFAULT '' |
| page_title | varchar(200) NOT NULL DEFAULT '' |
| process_text | text NOT NULL |
| is_backfill | tinyint(1) NOT NULL DEFAULT '0' |
| sort_order | int NOT NULL DEFAULT '0' |
| dev_status | varchar(10) NOT NULL DEFAULT 'pending' |
| dev_note | text |
| dev_checked_by | bigint unsigned DEFAULT NULL |
| dev_checked_at | timestamp NULL DEFAULT NULL |
| hr_status | varchar(10) NOT NULL DEFAULT 'pending' |
| hr_note | text |
| hr_checked_by | bigint unsigned DEFAULT NULL |
| hr_checked_at | timestamp NULL DEFAULT NULL |
| priority | varchar(2) DEFAULT NULL |
| pic | varchar(100) DEFAULT NULL |
| target_date | date DEFAULT NULL |
| lock_version | int NOT NULL DEFAULT '1' |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |

### 7. `commissioning_findings`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) NOT NULL |
| session_id | bigint unsigned NOT NULL |
| session_item_id | bigint unsigned NOT NULL |
| code | varchar(20) NOT NULL |
| priority | varchar(2) NOT NULL DEFAULT 'P2' |
| symptom | text NOT NULL |
| expectation | text |
| pic | varchar(100) DEFAULT NULL |
| target_date | date DEFAULT NULL |
| status | varchar(20) NOT NULL DEFAULT 'open' |
| created_by | bigint unsigned DEFAULT NULL |
| created_at | timestamp NULL DEFAULT NULL |
| fixed_by | bigint unsigned DEFAULT NULL |
| fixed_at | timestamp NULL DEFAULT NULL |
| verified_by | bigint unsigned DEFAULT NULL |
| verified_at | timestamp NULL DEFAULT NULL |
| notes | text |
| updated_at | timestamp NULL DEFAULT NULL |

### 8. `commissioning_signatures`

| Key | Type |
| --- | --- |
| id | bigint unsigned NOT NULL AUTO_INCREMENT |
| uuid | char(36) NOT NULL |
| session_id | bigint unsigned NOT NULL |
| party | varchar(10) NOT NULL |
| signer_user_id | bigint unsigned NOT NULL |
| signer_name | varchar(200) NOT NULL |
| signer_role | varchar(100) NOT NULL DEFAULT '' |
| method | varchar(10) NOT NULL |
| image_blob | mediumblob NOT NULL |
| image_mime | varchar(30) NOT NULL DEFAULT 'image/png' |
| image_sha256 | char(64) NOT NULL |
| snapshot_hash | char(64) NOT NULL |
| signed_at | timestamp NULL DEFAULT NULL |
| ip_address | varchar(45) DEFAULT NULL |
| user_agent | varchar(255) DEFAULT NULL |
| revoked_at | timestamp NULL DEFAULT NULL |
| revoked_by | bigint unsigned DEFAULT NULL |
| revoke_reason | text |
| created_at | timestamp NULL DEFAULT NULL |
| updated_at | timestamp NULL DEFAULT NULL |

---

## Catatan Tabel Lama / Tidak Direferensikan

Tabel berikut masih ada di skema (`internal/provision/sql/schema.sql`) tetapi tidak
direferensikan oleh kode Go di `internal/` maupun `cmd/` (hasil pencarian `grep`):

- `kasbon_requests`, `kasbon_installments` — skema kasbon lama (modul kini memakai `employee_kasbon`).
- `supervisor_att_snapshot`, `supervisor_attendances`, `supervisor_breakdowns`,
  `supervisor_employee_groups`, `supervisor_payrolls` — tabel modul supervisor lama.
- `attendance_autologs`, `desktop_licenses`, `employee_blacklists`,
  `employee_position_histories`, `salary_grade_histories`, `sync_module_timestamps`.

Tabel framework/Laravel lama yang dipertahankan: `cache`, `cache_locks`, `migrations`,
`jobs`, `job_batches`, `failed_jobs`, `password_reset_tokens`, `sessions`.
