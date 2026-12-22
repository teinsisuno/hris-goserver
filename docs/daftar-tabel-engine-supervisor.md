# Daftar Tabel dan Kolom — Engine Supervisor

Bagian **engine Supervisor** dari `docs/daftar-tabel-dan-kolom.md`. Sumber: `internal/provision/sql/schema.sql`.
Menurut `docs/catatanku.md:11-12` dan `docs/rencana_pengerjaan_upgrade_v2.md`, engine Supervisor
belum dibangun sampai gate G-CORE; tabel Supervisor yang sudah ada di skema saat ini hanya 5 tabel
warisan `supervisor_*` (0 baris, tidak direferensikan kode Go).

- Tabel Supervisor di skema saat ini: **5**
- Total kolom: **164**
- Tabel engine Core: lihat `docs/daftar-tabel-engine-core.md` (113 tabel).

---

## Tabel Supervisor yang Ada di Skema

### 1. `supervisor_att_snapshot`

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

### 2. `supervisor_attendances`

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

### 3. `supervisor_breakdowns`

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

### 4. `supervisor_employee_groups`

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

### 5. `supervisor_payrolls`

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

## Rencana Tabel Supervisor Baru (belum ada di skema)

Usulan WP-12 di `docs/rencana_pengerjaan_upgrade_v2.md:469-498`; belum dibuat di
`internal/provision/sql/schema.sql` dan belum ada di `dbpolicy`:

| Tabel | Isi | Kunci |
| --- | --- | --- |
| `sup_employees` | snapshot identitas & penempatan | `employee_id`, `batch_id` |
| `sup_work_histories` | snapshot riwayat kerja | `work_history_id` |
| `sup_attendance` | snapshot/rekap absensi | `employee_id`, `date` |
| `sup_payroll_breakdowns` | hasil perhitungan audit | `employee_id`, `pay_period_id` |
| `sup_payroll_periods` | periode audit | `pay_period_id` |
| `sup_configs` | konfigurasi audit | `key`, `version` |
| `sup_batches` | batch, watermark, status | `id`, `started_at` |
| `sup_reconciliations` | hasil rekonsiliasi | `batch_id`, `employee_id` |
| `sup_audit_logs` | jejak aksi Supervisor | `id` |

Aturan: database sama dengan Core, tanpa DSN/pool kedua, tanpa FK ke tabel Core,
kolom `batch_id` + `source_updated_at` + `checksum`, migrasi SQL bernomor.

---

## Tabel Core yang Boleh Dibaca Supervisor

Supervisor boleh **membaca** tabel Core (read-only lewat read service/snapshot;
lihat `docs/rencana_pengerjaan_upgrade_v2.md:143,231,506-517`), tetapi tidak boleh
menulisnya. Semua 113 tabel di `docs/daftar-tabel-engine-core.md` adalah milik
engine Core.
