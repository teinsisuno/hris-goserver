
/*!40101 SET @OLD_CHARACTER_SET_CLIENT=@@CHARACTER_SET_CLIENT */;
/*!40101 SET @OLD_CHARACTER_SET_RESULTS=@@CHARACTER_SET_RESULTS */;
/*!40101 SET @OLD_COLLATION_CONNECTION=@@COLLATION_CONNECTION */;
/*!50503 SET NAMES utf8mb4 */;
/*!40103 SET @OLD_TIME_ZONE=@@TIME_ZONE */;
/*!40103 SET TIME_ZONE='+00:00' */;
/*!40014 SET @OLD_UNIQUE_CHECKS=@@UNIQUE_CHECKS, UNIQUE_CHECKS=0 */;
/*!40014 SET @OLD_FOREIGN_KEY_CHECKS=@@FOREIGN_KEY_CHECKS, FOREIGN_KEY_CHECKS=0 */;
/*!40101 SET @OLD_SQL_MODE=@@SQL_MODE, SQL_MODE='NO_AUTO_VALUE_ON_ZERO' */;
/*!40111 SET @OLD_SQL_NOTES=@@SQL_NOTES, SQL_NOTES=0 */;
DROP TABLE IF EXISTS `att_consecutive_days`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `att_consecutive_days` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `employee_id` bigint unsigned NOT NULL,
  `start_date` date NOT NULL,
  `end_date` date NOT NULL,
  `total_days` smallint unsigned NOT NULL,
  `type` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'calculated',
  `notes` text COLLATE utf8mb4_unicode_ci,
  `created_by` bigint unsigned DEFAULT NULL,
  `updated_by` bigint unsigned DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `deleted_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `att_consecutive_days_uuid_unique` (`uuid`),
  KEY `att_consecutive_days_employee_id_start_date_index` (`employee_id`,`start_date`),
  KEY `att_consecutive_days_type_start_date_index` (`type`,`start_date`),
  CONSTRAINT `att_consecutive_days_employee_id_foreign` FOREIGN KEY (`employee_id`) REFERENCES `employees` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `att_detect_anomalies`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `att_detect_anomalies` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `run_id` bigint unsigned NOT NULL,
  `session_id` bigint unsigned NOT NULL,
  `employee_id` bigint unsigned NOT NULL,
  `work_date` date NOT NULL,
  `code` varchar(40) COLLATE utf8mb4_general_ci NOT NULL,
  `severity` varchar(10) COLLATE utf8mb4_general_ci NOT NULL DEFAULT 'warning',
  `message` varchar(255) COLLATE utf8mb4_general_ci NOT NULL DEFAULT '',
  `created_at` timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  KEY `idx_detect_anom_run` (`run_id`,`code`),
  KEY `idx_detect_anom_session` (`session_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `att_detect_profiles`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `att_detect_profiles` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `run_id` bigint unsigned NOT NULL,
  `employee_id` bigint unsigned NOT NULL,
  `computed_before` date NOT NULL,
  `in_modes` longtext CHARACTER SET utf8mb4 COLLATE utf8mb4_bin,
  `out_modes` longtext CHARACTER SET utf8mb4 COLLATE utf8mb4_bin,
  `duration_pattern` longtext CHARACTER SET utf8mb4 COLLATE utf8mb4_bin,
  `samples` int NOT NULL DEFAULT '0',
  `from_population` tinyint(1) NOT NULL DEFAULT '0',
  `created_at` timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_detect_profile` (`run_id`,`employee_id`),
  CONSTRAINT `att_detect_profiles_chk_1` CHECK (json_valid(`in_modes`)),
  CONSTRAINT `att_detect_profiles_chk_2` CHECK (json_valid(`out_modes`)),
  CONSTRAINT `att_detect_profiles_chk_3` CHECK (json_valid(`duration_pattern`))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `att_detect_runs`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `att_detect_runs` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_general_ci NOT NULL,
  `work_base_id` bigint unsigned NOT NULL,
  `pay_period_id` bigint unsigned NOT NULL,
  `start_date` date NOT NULL,
  `end_date` date NOT NULL,
  `status` varchar(20) COLLATE utf8mb4_general_ci NOT NULL DEFAULT 'queued',
  `mode` varchar(20) COLLATE utf8mb4_general_ci NOT NULL DEFAULT 'pattern',
  `phase` varchar(30) COLLATE utf8mb4_general_ci NOT NULL DEFAULT '',
  `processed` int NOT NULL DEFAULT '0',
  `total` int NOT NULL DEFAULT '0',
  `message` text COLLATE utf8mb4_general_ci,
  `config_snapshot` longtext CHARACTER SET utf8mb4 COLLATE utf8mb4_bin,
  `input_watermark` longtext CHARACTER SET utf8mb4 COLLATE utf8mb4_bin,
  `data_warnings` longtext CHARACTER SET utf8mb4 COLLATE utf8mb4_bin,
  `summary` longtext CHARACTER SET utf8mb4 COLLATE utf8mb4_bin,
  `created_by` bigint unsigned DEFAULT NULL,
  `created_at` timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  `finished_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uuid` (`uuid`),
  KEY `idx_detect_runs_scope` (`work_base_id`,`pay_period_id`,`status`),
  KEY `idx_detect_runs_created` (`created_at`),
  CONSTRAINT `att_detect_runs_chk_1` CHECK (json_valid(`config_snapshot`)),
  CONSTRAINT `att_detect_runs_chk_2` CHECK (json_valid(`input_watermark`)),
  CONSTRAINT `att_detect_runs_chk_3` CHECK (json_valid(`data_warnings`)),
  CONSTRAINT `att_detect_runs_chk_4` CHECK (json_valid(`summary`))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `att_detect_sessions`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `att_detect_sessions` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_general_ci NOT NULL,
  `run_id` bigint unsigned NOT NULL,
  `employee_id` bigint unsigned NOT NULL,
  `employee_code` varchar(50) COLLATE utf8mb4_general_ci NOT NULL DEFAULT '',
  `work_date` date NOT NULL,
  `seq` int NOT NULL DEFAULT '1',
  `in_time` datetime DEFAULT NULL,
  `out_time` datetime DEFAULT NULL,
  `duration_seconds` int NOT NULL DEFAULT '0',
  `status` varchar(20) COLLATE utf8mb4_general_ci NOT NULL,
  `type` varchar(20) COLLATE utf8mb4_general_ci NOT NULL,
  `confidence` decimal(5,4) NOT NULL DEFAULT '0.0000',
  `needs_audit` tinyint(1) NOT NULL DEFAULT '0',
  `audit_codes` longtext CHARACTER SET utf8mb4 COLLATE utf8mb4_bin,
  `evidence` longtext CHARACTER SET utf8mb4 COLLATE utf8mb4_bin,
  `in_log_ids` longtext CHARACTER SET utf8mb4 COLLATE utf8mb4_bin,
  `out_log_ids` longtext CHARACTER SET utf8mb4 COLLATE utf8mb4_bin,
  `tap_count` int NOT NULL DEFAULT '0',
  `created_at` timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uuid` (`uuid`),
  UNIQUE KEY `uk_detect_session` (`run_id`,`employee_id`,`work_date`,`seq`),
  KEY `idx_detect_sessions_date` (`run_id`,`work_date`),
  KEY `idx_detect_sessions_emp` (`run_id`,`employee_id`),
  CONSTRAINT `att_detect_sessions_chk_1` CHECK (json_valid(`audit_codes`)),
  CONSTRAINT `att_detect_sessions_chk_2` CHECK (json_valid(`evidence`)),
  CONSTRAINT `att_detect_sessions_chk_3` CHECK (json_valid(`in_log_ids`)),
  CONSTRAINT `att_detect_sessions_chk_4` CHECK (json_valid(`out_log_ids`))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `att_manual_detect`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `att_manual_detect` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` varchar(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `employee_id` bigint unsigned NOT NULL,
  `date` date NOT NULL,
  `roster_id` bigint unsigned DEFAULT NULL,
  `work_pattern_id` bigint unsigned DEFAULT NULL,
  `work_pattern_type` varchar(30) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `shift_id` bigint unsigned DEFAULT NULL,
  `leave_id` bigint unsigned DEFAULT NULL,
  `check_in` datetime DEFAULT NULL,
  `check_out` datetime DEFAULT NULL,
  `time_scan_result` longtext CHARACTER SET utf8mb4 COLLATE utf8mb4_bin,
  `review_status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'perhatian',
  `status` varchar(20) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `hari_kerja` decimal(3,1) DEFAULT NULL,
  `waktu_kerja` int DEFAULT NULL,
  `overtime` int DEFAULT NULL,
  `created_by` bigint unsigned DEFAULT NULL,
  `updated_by` bigint unsigned DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uq_att_md_employee_date` (`employee_id`,`date`),
  UNIQUE KEY `att_manual_detect_uuid_unique` (`uuid`),
  KEY `idx_att_md_roster` (`roster_id`),
  KEY `idx_att_md_status` (`review_status`),
  KEY `idx_att_md_leave` (`leave_id`),
  CONSTRAINT `att_manual_detect_chk_1` CHECK (json_valid(`time_scan_result`))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `att_prepares`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `att_prepares` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `employee_id` bigint unsigned NOT NULL,
  `date` date NOT NULL,
  `periode_start` date NOT NULL,
  `periode_end` date NOT NULL,
  `check_in` datetime DEFAULT NULL,
  `check_out` datetime DEFAULT NULL,
  `schedule_in` time DEFAULT NULL,
  `schedule_out` time DEFAULT NULL,
  `lm` int NOT NULL DEFAULT '0' COMMENT 'Raw overtime menit (minggu/holiday)',
  `lm_count` int NOT NULL DEFAULT '0' COMMENT 'LM setelah multiplier',
  `overtime` int NOT NULL DEFAULT '0' COMMENT 'Raw overtime menit (hari kerja)',
  `overtime_count` int NOT NULL DEFAULT '0' COMMENT 'Overtime setelah multiplier',
  `late_minutes` int NOT NULL DEFAULT '0',
  `hari_kerja` decimal(3,2) NOT NULL DEFAULT '1.00',
  `status` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'absent' COMMENT 'cuti, izin, sakit, absent, hadir, terlambat, libur, off',
  `review_status` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'cek' COMMENT 'cek, perhatian, lengkap',
  `is_locked` tinyint(1) NOT NULL DEFAULT '0',
  `locked_at` datetime DEFAULT NULL,
  `locked_by` bigint unsigned DEFAULT NULL,
  `notes` text COLLATE utf8mb4_unicode_ci,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `deleted_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `att_prepares_employee_date_unique` (`employee_id`,`date`),
  UNIQUE KEY `att_prepares_uuid_unique` (`uuid`),
  KEY `att_prepares_locked_by_foreign` (`locked_by`),
  KEY `att_prepares_date_index` (`date`),
  KEY `att_prepares_periode_start_index` (`periode_start`),
  KEY `att_prepares_periode_end_index` (`periode_end`),
  KEY `att_prepares_status_index` (`status`),
  KEY `att_prepares_review_status_index` (`review_status`),
  KEY `att_prepares_is_locked_index` (`is_locked`),
  CONSTRAINT `att_prepares_employee_id_foreign` FOREIGN KEY (`employee_id`) REFERENCES `employees` (`id`) ON DELETE CASCADE,
  CONSTRAINT `att_prepares_locked_by_foreign` FOREIGN KEY (`locked_by`) REFERENCES `users` (`id`) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `att_raw_logs`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `att_raw_logs` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `pin` varchar(50) COLLATE utf8mb4_unicode_ci DEFAULT NULL COMMENT 'PIN/NIP dari mesin fingerprint',
  `employee_code` varchar(50) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `employee_name` varchar(200) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `scan_datetime` datetime NOT NULL,
  `scan_type` varchar(20) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `machine_sn` varchar(100) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `machine_name` varchar(100) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `verify_type` varchar(50) COLLATE utf8mb4_unicode_ci DEFAULT 'fingerprint',
  `is_processed` tinyint(1) NOT NULL DEFAULT '0',
  `processed_at` datetime DEFAULT NULL,
  `processed_by` bigint unsigned DEFAULT NULL,
  `import_batch` varchar(50) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `source_file` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `raw_data` longtext CHARACTER SET utf8mb4 COLLATE utf8mb4_bin COMMENT 'Data mentah baris import (JSON)',
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `att_raw_logs_uuid_unique` (`uuid`),
  KEY `att_raw_logs_employee_code_index` (`employee_code`),
  KEY `att_raw_logs_scan_datetime_index` (`scan_datetime`),
  KEY `att_raw_logs_is_processed_index` (`is_processed`),
  KEY `att_raw_logs_import_batch_index` (`import_batch`),
  CONSTRAINT `att_raw_logs_chk_1` CHECK (json_valid(`raw_data`))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `att_records`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `att_records` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `employee_id` bigint unsigned NOT NULL,
  `pay_period_id` bigint unsigned NOT NULL,
  `segment` varchar(10) COLLATE utf8mb4_unicode_ci DEFAULT NULL COMMENT 'A/B/null — penanda split',
  `hari_kerja` decimal(5,2) NOT NULL DEFAULT '0.00',
  `cuti` decimal(8,2) NOT NULL DEFAULT '0.00',
  `izin` decimal(8,2) NOT NULL DEFAULT '0.00',
  `sakit` decimal(8,2) NOT NULL DEFAULT '0.00',
  `absen` int NOT NULL DEFAULT '0',
  `deduct_day` decimal(8,2) NOT NULL DEFAULT '0.00',
  `late_minutes` int NOT NULL DEFAULT '0',
  `lm` int NOT NULL DEFAULT '0',
  `lm_count` int NOT NULL DEFAULT '0',
  `lembur` int NOT NULL DEFAULT '0',
  `lembur_count` int NOT NULL DEFAULT '0',
  `status` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'draft',
  `tanggal_transaksi` date DEFAULT NULL,
  `config_snapshot` longtext CHARACTER SET utf8mb4 COLLATE utf8mb4_bin,
  `created_by` bigint unsigned DEFAULT NULL,
  `updated_by` bigint unsigned DEFAULT NULL,
  `synced_at` timestamp NULL DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `deleted_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `att_records_uuid_unique` (`uuid`),
  UNIQUE KEY `att_records_employee_id_pay_period_id_segment_unique` (`employee_id`,`pay_period_id`,`segment`),
  KEY `att_records_pay_period_id_foreign` (`pay_period_id`),
  KEY `att_records_created_by_foreign` (`created_by`),
  KEY `att_records_updated_by_foreign` (`updated_by`),
  KEY `att_records_tanggal_transaksi_index` (`tanggal_transaksi`),
  CONSTRAINT `att_records_created_by_foreign` FOREIGN KEY (`created_by`) REFERENCES `users` (`id`) ON DELETE SET NULL,
  CONSTRAINT `att_records_employee_id_foreign` FOREIGN KEY (`employee_id`) REFERENCES `employees` (`id`) ON DELETE CASCADE,
  CONSTRAINT `att_records_pay_period_id_foreign` FOREIGN KEY (`pay_period_id`) REFERENCES `pay_periods` (`id`) ON DELETE CASCADE,
  CONSTRAINT `att_records_updated_by_foreign` FOREIGN KEY (`updated_by`) REFERENCES `users` (`id`) ON DELETE SET NULL,
  CONSTRAINT `att_records_chk_1` CHECK (json_valid(`config_snapshot`))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `attendance_autologs`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `attendance_autologs` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `company_id` bigint unsigned DEFAULT NULL,
  `branch_id` bigint unsigned DEFAULT NULL,
  `employee_id` bigint unsigned NOT NULL,
  `employee_shift_roster_id` bigint unsigned DEFAULT NULL,
  `date` date NOT NULL,
  `check_in` timestamp NULL DEFAULT NULL,
  `check_out` timestamp NULL DEFAULT NULL,
  `actual_in` timestamp NULL DEFAULT NULL,
  `actual_out` timestamp NULL DEFAULT NULL,
  `check_in_log_id` bigint unsigned DEFAULT NULL,
  `check_out_log_id` bigint unsigned DEFAULT NULL,
  `import_batch` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `status` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'pending',
  `late_duration` int NOT NULL DEFAULT '0',
  `early_leave_duration` int NOT NULL DEFAULT '0',
  `lembur` int NOT NULL DEFAULT '0',
  `lembur_calc` decimal(5,2) DEFAULT NULL,
  `lm` int NOT NULL DEFAULT '0',
  `lm_calc` decimal(5,2) DEFAULT NULL,
  `izin_duration` int NOT NULL DEFAULT '0',
  `sakit_duration` int NOT NULL DEFAULT '0',
  `holiday_overtime` int NOT NULL DEFAULT '0',
  `deduct_attendance` int NOT NULL DEFAULT '0',
  `is_holiday` tinyint(1) NOT NULL DEFAULT '0',
  `is_sat` tinyint(1) NOT NULL DEFAULT '0',
  `is_sun` tinyint(1) NOT NULL DEFAULT '0',
  `is_half_day` tinyint(1) NOT NULL DEFAULT '0',
  `is_leave` tinyint(1) NOT NULL DEFAULT '0',
  `deduct_day` int DEFAULT NULL,
  `leave_id` bigint unsigned DEFAULT NULL,
  `is_manual_edit` tinyint(1) NOT NULL DEFAULT '0',
  `last_edited_at` timestamp NULL DEFAULT NULL,
  `last_edited_by` bigint unsigned DEFAULT NULL,
  `is_locked` tinyint(1) NOT NULL DEFAULT '0',
  `locked_at` timestamp NULL DEFAULT NULL,
  `locked_by` bigint unsigned DEFAULT NULL,
  `notes` text COLLATE utf8mb4_unicode_ci,
  `metadata` longtext CHARACTER SET utf8mb4 COLLATE utf8mb4_bin,
  `scan_count` int NOT NULL DEFAULT '0',
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `deleted_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `attendance_autologs_employee_date_unique` (`employee_id`,`date`),
  UNIQUE KEY `attendance_autologs_uuid_unique` (`uuid`),
  KEY `attendance_autologs_last_edited_by_foreign` (`last_edited_by`),
  KEY `attendance_autologs_locked_by_foreign` (`locked_by`),
  KEY `attendance_autologs_company_id_branch_id_date_index` (`company_id`,`branch_id`,`date`),
  KEY `attendance_autologs_employee_id_status_index` (`employee_id`,`status`),
  KEY `attendance_autologs_date_index` (`date`),
  KEY `attendance_autologs_is_locked_index` (`is_locked`),
  KEY `attendance_autologs_import_batch_index` (`import_batch`),
  CONSTRAINT `attendance_autologs_employee_id_foreign` FOREIGN KEY (`employee_id`) REFERENCES `employees` (`id`) ON DELETE CASCADE,
  CONSTRAINT `attendance_autologs_last_edited_by_foreign` FOREIGN KEY (`last_edited_by`) REFERENCES `users` (`id`) ON DELETE SET NULL,
  CONSTRAINT `attendance_autologs_locked_by_foreign` FOREIGN KEY (`locked_by`) REFERENCES `users` (`id`) ON DELETE SET NULL,
  CONSTRAINT `attendance_autologs_chk_1` CHECK (json_valid(`metadata`))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `attendance_calculator_configs`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `attendance_calculator_configs` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `scope_type` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'instance',
  `scope_id` bigint unsigned DEFAULT NULL,
  `effective_date` date DEFAULT NULL,
  `end_date` date DEFAULT NULL,
  `version` int unsigned NOT NULL DEFAULT '1',
  `name` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL,
  `work_pattern_id` bigint unsigned DEFAULT NULL,
  `normal_work_minutes` int NOT NULL DEFAULT '480' COMMENT 'Jam normal weekday (menit)',
  `saturday_work_minutes` int NOT NULL DEFAULT '360' COMMENT 'Jam normal Sabtu (menit)',
  `holiday_max_minutes` int NOT NULL DEFAULT '480' COMMENT 'Max OT holiday/Minggu',
  `shift_saturday_flat` int NOT NULL DEFAULT '120' COMMENT 'Flat OT SHIFT Sabtu',
  `late_deducts_overtime` tinyint(1) NOT NULL DEFAULT '0' COMMENT 'Telat mengurangi lembur?',
  `late_tolerance` int NOT NULL DEFAULT '0' COMMENT 'Toleransi telat (menit)',
  `lm_rest_deduction` int NOT NULL DEFAULT '60' COMMENT 'Potongan istirahat LM',
  `rounding_interval` int NOT NULL DEFAULT '30' COMMENT 'Interval pembulatan (menit)',
  `rounding_threshold` int NOT NULL DEFAULT '5' COMMENT 'Threshold pembulatan',
  `hourly_divisor` int NOT NULL DEFAULT '173' COMMENT 'Pembagi upah/jam',
  `is_active` tinyint(1) NOT NULL DEFAULT '1',
  `description` text COLLATE utf8mb4_unicode_ci,
  `created_by` bigint unsigned DEFAULT NULL,
  `updated_by` bigint unsigned DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `attendance_calculator_configs_uuid_unique` (`uuid`),
  KEY `attendance_calculator_configs_work_pattern_id_foreign` (`work_pattern_id`),
  KEY `attendance_calculator_configs_created_by_foreign` (`created_by`),
  KEY `attendance_calculator_configs_updated_by_foreign` (`updated_by`),
  KEY `attendance_calculator_configs_is_active_index` (`is_active`),
  CONSTRAINT `attendance_calculator_configs_created_by_foreign` FOREIGN KEY (`created_by`) REFERENCES `users` (`id`) ON DELETE SET NULL,
  CONSTRAINT `attendance_calculator_configs_updated_by_foreign` FOREIGN KEY (`updated_by`) REFERENCES `users` (`id`) ON DELETE SET NULL,
  CONSTRAINT `attendance_calculator_configs_work_pattern_id_foreign` FOREIGN KEY (`work_pattern_id`) REFERENCES `sch_work_patterns` (`id`) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `attendance_configs`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `attendance_configs` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `scope_type` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'instance',
  `scope_id` bigint unsigned DEFAULT NULL,
  `effective_date` date DEFAULT NULL,
  `end_date` date DEFAULT NULL,
  `version` int unsigned NOT NULL DEFAULT '1',
  `page` varchar(50) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT 'Slug halaman: manual-sync, sync-kehadiran, import, recap, consecutive, dll',
  `config` longtext CHARACTER SET utf8mb4 COLLATE utf8mb4_bin COMMENT 'Pengaturan spesifik per halaman',
  `updated_by` bigint unsigned DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `attendance_configs_uuid_unique` (`uuid`),
  UNIQUE KEY `attendance_configs_page_unique` (`page`),
  KEY `attendance_configs_updated_by_foreign` (`updated_by`),
  CONSTRAINT `attendance_configs_updated_by_foreign` FOREIGN KEY (`updated_by`) REFERENCES `users` (`id`) ON DELETE SET NULL,
  CONSTRAINT `attendance_configs_chk_1` CHECK (json_valid(`config`))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `attendance_jobs`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `attendance_jobs` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `type` varchar(50) COLLATE utf8mb4_unicode_ci NOT NULL,
  `work_base_id` bigint unsigned NOT NULL,
  `period_id` bigint unsigned DEFAULT NULL,
  `start_date` date NOT NULL,
  `end_date` date NOT NULL,
  `status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'queued',
  `processed` int NOT NULL DEFAULT '0',
  `total` int NOT NULL DEFAULT '0',
  `message` text COLLATE utf8mb4_unicode_ci,
  `created_by` bigint unsigned DEFAULT NULL,
  `created_at` timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  `finished_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uuid` (`uuid`),
  KEY `idx_jobs_scope` (`type`,`work_base_id`,`start_date`,`end_date`,`status`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `audit_logs`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `audit_logs` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `context` enum('main','shadow') COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'main',
  `user_id` bigint unsigned DEFAULT NULL,
  `action` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `module` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `model_type` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `model_id` bigint unsigned NOT NULL,
  `old_values` longtext CHARACTER SET utf8mb4 COLLATE utf8mb4_bin,
  `new_values` longtext CHARACTER SET utf8mb4 COLLATE utf8mb4_bin,
  `ip_address` varchar(45) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `user_agent` text COLLATE utf8mb4_unicode_ci,
  `duration_ms` int DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `audit_logs_uuid_unique` (`uuid`),
  KEY `audit_logs_user_id_foreign` (`user_id`),
  KEY `audit_logs_model_type_model_id_index` (`model_type`,`model_id`),
  KEY `audit_logs_context_index` (`context`),
  CONSTRAINT `audit_logs_user_id_foreign` FOREIGN KEY (`user_id`) REFERENCES `users` (`id`) ON DELETE SET NULL,
  CONSTRAINT `audit_logs_chk_1` CHECK (json_valid(`old_values`)),
  CONSTRAINT `audit_logs_chk_2` CHECK (json_valid(`new_values`))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `bpjs_configs`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `bpjs_configs` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `scope_type` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'instance',
  `scope_id` bigint unsigned DEFAULT NULL,
  `end_date` date DEFAULT NULL,
  `version` int unsigned NOT NULL DEFAULT '1',
  `effective_date` date NOT NULL,
  `is_active` tinyint(1) NOT NULL DEFAULT '1',
  `jht_employer` decimal(5,2) NOT NULL DEFAULT '3.70',
  `jht_employee` decimal(5,2) NOT NULL DEFAULT '2.00',
  `jkk` decimal(5,2) NOT NULL DEFAULT '0.24',
  `jkm` decimal(5,2) NOT NULL DEFAULT '0.30',
  `jp_employer` decimal(5,2) NOT NULL DEFAULT '2.00',
  `jp_employee` decimal(5,2) NOT NULL DEFAULT '1.00',
  `kesehatan_employer` decimal(5,2) NOT NULL DEFAULT '4.00',
  `kesehatan_employee` decimal(5,2) NOT NULL DEFAULT '1.00',
  `max_wage_cap` decimal(15,2) NOT NULL DEFAULT '12000000.00',
  `description` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `created_by` bigint unsigned DEFAULT NULL,
  `updated_by` bigint unsigned DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `deleted_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `bpjs_configs_uuid_unique` (`uuid`),
  KEY `bpjs_configs_created_by_foreign` (`created_by`),
  KEY `bpjs_configs_updated_by_foreign` (`updated_by`),
  KEY `bpjs_configs_effective_date_is_active_index` (`effective_date`,`is_active`),
  CONSTRAINT `bpjs_configs_created_by_foreign` FOREIGN KEY (`created_by`) REFERENCES `users` (`id`),
  CONSTRAINT `bpjs_configs_updated_by_foreign` FOREIGN KEY (`updated_by`) REFERENCES `users` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `branches`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `branches` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `company_id` bigint unsigned NOT NULL,
  `name` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `code` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `address` text COLLATE utf8mb4_unicode_ci,
  `phone` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `email` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `pic_name` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `hr_name` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `pic_ttd` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `deleted_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `branches_uuid_unique` (`uuid`),
  KEY `branches_company_id_foreign` (`company_id`),
  CONSTRAINT `branches_company_id_foreign` FOREIGN KEY (`company_id`) REFERENCES `companies` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `cache`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `cache` (
  `key` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `value` mediumtext COLLATE utf8mb4_unicode_ci NOT NULL,
  `expiration` bigint NOT NULL,
  PRIMARY KEY (`key`),
  KEY `cache_expiration_index` (`expiration`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `cache_locks`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `cache_locks` (
  `key` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `expiration` bigint NOT NULL,
  PRIMARY KEY (`key`),
  KEY `cache_locks_expiration_index` (`expiration`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `commissioning_findings`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `commissioning_findings` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `session_id` bigint unsigned NOT NULL,
  `session_item_id` bigint unsigned NOT NULL,
  `code` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `priority` varchar(2) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'P2',
  `symptom` text COLLATE utf8mb4_unicode_ci NOT NULL,
  `expectation` text COLLATE utf8mb4_unicode_ci,
  `pic` varchar(100) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `target_date` date DEFAULT NULL,
  `status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'open',
  `created_by` bigint unsigned DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `fixed_by` bigint unsigned DEFAULT NULL,
  `fixed_at` timestamp NULL DEFAULT NULL,
  `verified_by` bigint unsigned DEFAULT NULL,
  `verified_at` timestamp NULL DEFAULT NULL,
  `notes` text COLLATE utf8mb4_unicode_ci,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uq_commissioning_findings_uuid` (`uuid`),
  UNIQUE KEY `uq_commissioning_findings_code` (`session_id`,`code`),
  KEY `idx_commissioning_findings_session` (`session_id`,`status`),
  KEY `idx_commissioning_findings_item` (`session_item_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `commissioning_session_items`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `commissioning_session_items` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `session_id` bigint unsigned NOT NULL,
  `section_id` bigint unsigned NOT NULL,
  `template_item_id` bigint unsigned NOT NULL,
  `page_no` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `page_title` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `process_text` text COLLATE utf8mb4_unicode_ci NOT NULL,
  `is_backfill` tinyint(1) NOT NULL DEFAULT '0',
  `sort_order` int NOT NULL DEFAULT '0',
  `dev_status` varchar(10) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'pending',
  `dev_note` text COLLATE utf8mb4_unicode_ci,
  `dev_checked_by` bigint unsigned DEFAULT NULL,
  `dev_checked_at` timestamp NULL DEFAULT NULL,
  `hr_status` varchar(10) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'pending',
  `hr_note` text COLLATE utf8mb4_unicode_ci,
  `hr_checked_by` bigint unsigned DEFAULT NULL,
  `hr_checked_at` timestamp NULL DEFAULT NULL,
  `priority` varchar(2) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `pic` varchar(100) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `target_date` date DEFAULT NULL,
  `lock_version` int NOT NULL DEFAULT '1',
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uq_commissioning_session_items_template` (`session_id`,`template_item_id`),
  KEY `idx_commissioning_session_items_session` (`session_id`,`section_id`,`sort_order`),
  KEY `idx_commissioning_session_items_dev` (`session_id`,`dev_status`),
  KEY `idx_commissioning_session_items_hr` (`session_id`,`hr_status`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `commissioning_session_sections`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `commissioning_session_sections` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `session_id` bigint unsigned NOT NULL,
  `no` int NOT NULL,
  `title` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL,
  `sort_order` int NOT NULL DEFAULT '0',
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_commissioning_session_sections_session` (`session_id`,`sort_order`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `commissioning_sessions`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `commissioning_sessions` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `template_id` bigint unsigned NOT NULL,
  `template_code` varchar(50) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `template_version` int NOT NULL DEFAULT '0',
  `title` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL,
  `app_version` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `company_name` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `branch_name` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `status` varchar(30) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'in_progress',
  `notes` text COLLATE utf8mb4_unicode_ci,
  `lock_version` int NOT NULL DEFAULT '1',
  `snapshot_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `started_at` timestamp NULL DEFAULT NULL,
  `ready_at` timestamp NULL DEFAULT NULL,
  `completed_at` timestamp NULL DEFAULT NULL,
  `cancelled_at` timestamp NULL DEFAULT NULL,
  `reopen_count` int NOT NULL DEFAULT '0',
  `last_reopened_by` bigint unsigned DEFAULT NULL,
  `last_reopened_at` timestamp NULL DEFAULT NULL,
  `reopen_reason` text COLLATE utf8mb4_unicode_ci,
  `created_by` bigint unsigned DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uq_commissioning_sessions_uuid` (`uuid`),
  KEY `idx_commissioning_sessions_status` (`status`),
  KEY `idx_commissioning_sessions_created` (`created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `commissioning_signatures`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `commissioning_signatures` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `session_id` bigint unsigned NOT NULL,
  `party` varchar(10) COLLATE utf8mb4_unicode_ci NOT NULL,
  `signer_user_id` bigint unsigned NOT NULL,
  `signer_name` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL,
  `signer_role` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `method` varchar(10) COLLATE utf8mb4_unicode_ci NOT NULL,
  `image_blob` mediumblob NOT NULL,
  `image_mime` varchar(30) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'image/png',
  `image_sha256` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `snapshot_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `signed_at` timestamp NULL DEFAULT NULL,
  `ip_address` varchar(45) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `user_agent` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `revoked_at` timestamp NULL DEFAULT NULL,
  `revoked_by` bigint unsigned DEFAULT NULL,
  `revoke_reason` text COLLATE utf8mb4_unicode_ci,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uq_commissioning_signatures_uuid` (`uuid`),
  KEY `idx_commissioning_signatures_session` (`session_id`,`party`,`revoked_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `commissioning_template_items`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `commissioning_template_items` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `template_id` bigint unsigned NOT NULL,
  `section_id` bigint unsigned NOT NULL,
  `page_no` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `page_title` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `process_text` text COLLATE utf8mb4_unicode_ci NOT NULL,
  `is_backfill` tinyint(1) NOT NULL DEFAULT '0',
  `sort_order` int NOT NULL DEFAULT '0',
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_commissioning_template_items_template` (`template_id`,`sort_order`),
  KEY `idx_commissioning_template_items_section` (`section_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `commissioning_template_sections`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `commissioning_template_sections` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `template_id` bigint unsigned NOT NULL,
  `no` int NOT NULL,
  `title` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL,
  `sort_order` int NOT NULL DEFAULT '0',
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_commissioning_template_sections_template` (`template_id`,`sort_order`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `commissioning_templates`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `commissioning_templates` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `code` varchar(50) COLLATE utf8mb4_unicode_ci NOT NULL,
  `version` int NOT NULL,
  `title` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL,
  `source_doc` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `checksum` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `is_active` tinyint(1) NOT NULL DEFAULT '1',
  `created_by` bigint unsigned DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uq_commissioning_templates_uuid` (`uuid`),
  UNIQUE KEY `uq_commissioning_templates_code_version` (`code`,`version`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `companies`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `companies` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `name` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `logo_path` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `npwp` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `address` text COLLATE utf8mb4_unicode_ci,
  `phone` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `email` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `website` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `deleted_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `companies_uuid_unique` (`uuid`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `departments`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `departments` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `parent_id` bigint unsigned DEFAULT NULL,
  `code` varchar(50) COLLATE utf8mb4_unicode_ci NOT NULL,
  `name` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL,
  `description` text COLLATE utf8mb4_unicode_ci,
  `manager_id` bigint unsigned DEFAULT NULL,
  `cost_center` varchar(50) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `created_by` int DEFAULT NULL,
  `updated_by` int DEFAULT NULL,
  `is_active` tinyint(1) NOT NULL DEFAULT '1',
  `level` int NOT NULL DEFAULT '0',
  `path` varchar(500) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `deleted_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `departments_uuid_unique` (`uuid`),
  UNIQUE KEY `departments_code_unique` (`code`),
  KEY `departments_manager_id_foreign` (`manager_id`),
  KEY `departments_is_active_index` (`is_active`),
  KEY `departments_parent_id_index` (`parent_id`),
  KEY `departments_path_index` (`path`),
  CONSTRAINT `departments_manager_id_foreign` FOREIGN KEY (`manager_id`) REFERENCES `users` (`id`),
  CONSTRAINT `departments_parent_id_foreign` FOREIGN KEY (`parent_id`) REFERENCES `departments` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `desktop_licenses`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `desktop_licenses` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `license_key` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `instance_name` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `activated_at` timestamp NULL DEFAULT NULL,
  `licensed_until` date DEFAULT NULL,
  `status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'active',
  `last_sync_at` timestamp NULL DEFAULT NULL,
  `last_sync_ip` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `token` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `deleted_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `desktop_licenses_uuid_unique` (`uuid`),
  UNIQUE KEY `desktop_licenses_license_key_unique` (`license_key`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `employee_blacklists`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `employee_blacklists` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `employee_id` bigint unsigned NOT NULL,
  `work_base_id` bigint unsigned DEFAULT NULL,
  `work_history_id` bigint unsigned DEFAULT NULL,
  `termination_id` bigint unsigned DEFAULT NULL,
  `reason` varchar(50) COLLATE utf8mb4_unicode_ci NOT NULL,
  `source` varchar(30) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `effective_date` date NOT NULL,
  `until_date` date DEFAULT NULL,
  `is_active` tinyint(1) NOT NULL DEFAULT '1',
  `decided_by` bigint unsigned DEFAULT NULL,
  `notes` text COLLATE utf8mb4_unicode_ci,
  `document_path` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `created_by` bigint unsigned DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `deleted_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `employee_blacklists_uuid_unique` (`uuid`),
  KEY `employee_blacklists_work_history_id_foreign` (`work_history_id`),
  KEY `employee_blacklists_termination_id_foreign` (`termination_id`),
  KEY `employee_blacklists_decided_by_foreign` (`decided_by`),
  KEY `employee_blacklists_created_by_foreign` (`created_by`),
  KEY `employee_blacklists_employee_id_is_active_until_date_index` (`employee_id`,`is_active`,`until_date`),
  KEY `employee_blacklists_work_base_id_is_active_index` (`work_base_id`,`is_active`),
  CONSTRAINT `employee_blacklists_created_by_foreign` FOREIGN KEY (`created_by`) REFERENCES `users` (`id`) ON DELETE SET NULL,
  CONSTRAINT `employee_blacklists_decided_by_foreign` FOREIGN KEY (`decided_by`) REFERENCES `users` (`id`) ON DELETE SET NULL,
  CONSTRAINT `employee_blacklists_employee_id_foreign` FOREIGN KEY (`employee_id`) REFERENCES `employees` (`id`) ON DELETE CASCADE,
  CONSTRAINT `employee_blacklists_termination_id_foreign` FOREIGN KEY (`termination_id`) REFERENCES `employee_terminations` (`id`) ON DELETE SET NULL,
  CONSTRAINT `employee_blacklists_work_base_id_foreign` FOREIGN KEY (`work_base_id`) REFERENCES `work_bases` (`id`) ON DELETE SET NULL,
  CONSTRAINT `employee_blacklists_work_history_id_foreign` FOREIGN KEY (`work_history_id`) REFERENCES `employee_work_histories` (`id`) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `employee_bpjs`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `employee_bpjs` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `employee_id` bigint unsigned NOT NULL,
  `pay_period_id` bigint unsigned DEFAULT NULL,
  `bpjs_ketenagakerjaan_no` varchar(50) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `bpjs_kesehatan_no` varchar(50) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `has_bpjs_tk` tinyint(1) NOT NULL DEFAULT '1' COMMENT 'Ikut BPJS Ketenagakerjaan',
  `has_bpjs_ks` tinyint(1) NOT NULL DEFAULT '1' COMMENT 'Ikut BPJS Kesehatan',
  `has_bpjs_pen` tinyint(1) NOT NULL DEFAULT '1' COMMENT 'Ikut BPJS Pensiun',
  `bpjs_base_type` enum('gaji_pokok','umk','custom') COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'gaji_pokok',
  `bpjs_base_salary` decimal(15,2) NOT NULL DEFAULT '0.00',
  `tj_masa_kerja` decimal(15,2) NOT NULL DEFAULT '0.00',
  `tunjangan` decimal(15,2) NOT NULL DEFAULT '0.00',
  `employer_jht` decimal(15,2) NOT NULL DEFAULT '0.00',
  `employer_jkk` decimal(15,2) NOT NULL DEFAULT '0.00',
  `employer_jkm` decimal(15,2) NOT NULL DEFAULT '0.00',
  `employer_kesehatan` decimal(15,2) NOT NULL DEFAULT '0.00',
  `employer_jp` decimal(15,2) NOT NULL DEFAULT '0.00',
  `employee_jht` decimal(15,2) NOT NULL DEFAULT '0.00',
  `employee_kesehatan` decimal(15,2) NOT NULL DEFAULT '0.00',
  `employee_jp` decimal(15,2) NOT NULL DEFAULT '0.00',
  `status_ketenagakerjaan` enum('active','inactive','suspended') COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'active',
  `status_kesehatan` enum('active','inactive','suspended') COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'active',
  `date_joined_ketenagakerjaan` date DEFAULT NULL,
  `date_joined_kesehatan` date DEFAULT NULL,
  `date_left_ketenagakerjaan` date DEFAULT NULL,
  `date_left_kesehatan` date DEFAULT NULL,
  `bpjs_kesehatan_class` enum('Kelas I','Kelas II','Kelas III') COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `kesehatan_dependents` int NOT NULL DEFAULT '0' COMMENT 'Jml tanggungan (+1% per org)',
  `faskes_tingkat_1` varchar(100) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `faskes_tingkat_1_code` varchar(20) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `last_generated_at` timestamp NULL DEFAULT NULL,
  `notes` text COLLATE utf8mb4_unicode_ci,
  `created_by` bigint unsigned NOT NULL,
  `updated_by` bigint unsigned DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `deleted_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `employee_bpjs_period_unique` (`employee_id`,`pay_period_id`),
  UNIQUE KEY `employee_bpjs_uuid_unique` (`uuid`),
  KEY `employee_bpjs_pay_period_id_foreign` (`pay_period_id`),
  KEY `employee_bpjs_created_by_foreign` (`created_by`),
  KEY `employee_bpjs_updated_by_foreign` (`updated_by`),
  KEY `employee_bpjs_bpjs_ketenagakerjaan_no_index` (`bpjs_ketenagakerjaan_no`),
  KEY `employee_bpjs_bpjs_kesehatan_no_index` (`bpjs_kesehatan_no`),
  KEY `employee_bpjs_status_ketenagakerjaan_index` (`status_ketenagakerjaan`),
  KEY `employee_bpjs_status_kesehatan_index` (`status_kesehatan`),
  CONSTRAINT `employee_bpjs_created_by_foreign` FOREIGN KEY (`created_by`) REFERENCES `users` (`id`),
  CONSTRAINT `employee_bpjs_employee_id_foreign` FOREIGN KEY (`employee_id`) REFERENCES `employees` (`id`) ON DELETE CASCADE,
  CONSTRAINT `employee_bpjs_pay_period_id_foreign` FOREIGN KEY (`pay_period_id`) REFERENCES `pay_periods` (`id`) ON DELETE SET NULL,
  CONSTRAINT `employee_bpjs_updated_by_foreign` FOREIGN KEY (`updated_by`) REFERENCES `users` (`id`) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `employee_compensations`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `employee_compensations` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `employee_contract_id` bigint unsigned NOT NULL COMMENT 'Satu kontrak = satu catatan kompensasi',
  `amount` decimal(15,2) DEFAULT NULL COMMENT 'Nominal kompensasi; dibekukan saat pembayaran (L1)',
  `potongan` decimal(15,2) DEFAULT NULL COMMENT 'Potongan atas kompensasi',
  `comp_group` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL COMMENT 'Grup laporan ekspor/cetak massal (bekas employee_contracts.comp_group)',
  `paid_at` timestamp NULL DEFAULT NULL COMMENT 'NULL = belum dibayar (bekas employee_contracts.compensation_paid_at)',
  `notes` text COLLATE utf8mb4_unicode_ci COMMENT 'Catatan',
  `created_by` bigint unsigned DEFAULT NULL,
  `updated_by` bigint unsigned DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `employee_compensations_uuid_unique` (`uuid`),
  UNIQUE KEY `employee_compensations_employee_contract_id_unique` (`employee_contract_id`),
  KEY `employee_compensations_created_by_foreign` (`created_by`),
  KEY `employee_compensations_updated_by_foreign` (`updated_by`),
  KEY `employee_compensations_paid_at_index` (`paid_at`),
  KEY `employee_compensations_comp_group_index` (`comp_group`),
  CONSTRAINT `employee_compensations_created_by_foreign` FOREIGN KEY (`created_by`) REFERENCES `users` (`id`) ON DELETE SET NULL,
  CONSTRAINT `employee_compensations_employee_contract_id_foreign` FOREIGN KEY (`employee_contract_id`) REFERENCES `employee_contracts` (`id`) ON DELETE CASCADE,
  CONSTRAINT `employee_compensations_updated_by_foreign` FOREIGN KEY (`updated_by`) REFERENCES `users` (`id`) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `employee_contracts`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `employee_contracts` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `employee_id` bigint unsigned NOT NULL,
  `work_history_id` bigint unsigned DEFAULT NULL COMMENT 'Periode kerja pemilik kontrak ini',
  `contract_number` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL,
  `contract_type` varchar(50) COLLATE utf8mb4_unicode_ci NOT NULL,
  `start_date` date NOT NULL,
  `end_date` date DEFAULT NULL,
  `duration_months` int DEFAULT NULL COMMENT 'Auto-calc dari start_date & end_date',
  `document_path` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `notes` text COLLATE utf8mb4_unicode_ci,
  `version` int NOT NULL DEFAULT '1',
  `is_latest` tinyint(1) NOT NULL DEFAULT '1' COMMENT 'Flag kontrak terbaru karyawan',
  `status` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `expiry_notified_at` timestamp NULL DEFAULT NULL,
  `created_by` bigint unsigned DEFAULT NULL,
  `updated_by` bigint unsigned DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `deleted_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `employee_contracts_uuid_unique` (`uuid`),
  UNIQUE KEY `employee_contracts_contract_number_unique` (`contract_number`),
  KEY `employee_contracts_created_by_foreign` (`created_by`),
  KEY `employee_contracts_updated_by_foreign` (`updated_by`),
  KEY `employee_contracts_employee_id_status_is_latest_index` (`employee_id`,`status`,`is_latest`),
  KEY `employee_contracts_work_history_id_index` (`work_history_id`),
  KEY `employee_contracts_start_date_end_date_index` (`start_date`,`end_date`),
  KEY `employee_contracts_contract_type_index` (`contract_type`),
  KEY `employee_contracts_expiry_notified_at_index` (`expiry_notified_at`),
  CONSTRAINT `employee_contracts_created_by_foreign` FOREIGN KEY (`created_by`) REFERENCES `users` (`id`) ON DELETE SET NULL,
  CONSTRAINT `employee_contracts_employee_id_foreign` FOREIGN KEY (`employee_id`) REFERENCES `employees` (`id`) ON DELETE CASCADE,
  CONSTRAINT `employee_contracts_updated_by_foreign` FOREIGN KEY (`updated_by`) REFERENCES `users` (`id`) ON DELETE SET NULL,
  CONSTRAINT `employee_contracts_work_history_id_foreign` FOREIGN KEY (`work_history_id`) REFERENCES `employee_work_histories` (`id`) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `employee_documents`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `employee_documents` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `employee_id` bigint unsigned NOT NULL,
  `work_history_id` bigint unsigned DEFAULT NULL COMMENT 'Periode kerja pemilik dokumen ini',
  `document_type` enum('ktp','kk','npwp','bpjs','ijazah','transkrip','sertifikat','kontrak','sk','other') COLLATE utf8mb4_unicode_ci NOT NULL,
  `document_number` varchar(100) COLLATE utf8mb4_unicode_ci DEFAULT NULL COMMENT 'No KTP, No NPWP, dll',
  `title` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL,
  `description` text COLLATE utf8mb4_unicode_ci,
  `file_path` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `file_name` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL,
  `file_size` varchar(50) COLLATE utf8mb4_unicode_ci DEFAULT NULL COMMENT 'Dalam bytes',
  `mime_type` varchar(100) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `issue_date` date DEFAULT NULL,
  `expiry_date` date DEFAULT NULL,
  `issued_by` varchar(200) COLLATE utf8mb4_unicode_ci DEFAULT NULL COMMENT 'Instansi penerbit',
  `verification_status` enum('pending','verified','rejected') COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'pending',
  `verification_notes` text COLLATE utf8mb4_unicode_ci,
  `verified_by` bigint unsigned DEFAULT NULL,
  `verified_at` timestamp NULL DEFAULT NULL,
  `created_by` bigint unsigned DEFAULT NULL,
  `updated_by` bigint unsigned DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `deleted_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `employee_documents_uuid_unique` (`uuid`),
  KEY `employee_documents_verified_by_foreign` (`verified_by`),
  KEY `employee_documents_created_by_foreign` (`created_by`),
  KEY `employee_documents_updated_by_foreign` (`updated_by`),
  KEY `employee_documents_employee_id_document_type_index` (`employee_id`,`document_type`),
  KEY `employee_documents_work_history_id_index` (`work_history_id`),
  KEY `employee_documents_expiry_date_verification_status_index` (`expiry_date`,`verification_status`),
  CONSTRAINT `employee_documents_created_by_foreign` FOREIGN KEY (`created_by`) REFERENCES `users` (`id`) ON DELETE SET NULL,
  CONSTRAINT `employee_documents_employee_id_foreign` FOREIGN KEY (`employee_id`) REFERENCES `employees` (`id`) ON DELETE CASCADE,
  CONSTRAINT `employee_documents_updated_by_foreign` FOREIGN KEY (`updated_by`) REFERENCES `users` (`id`) ON DELETE SET NULL,
  CONSTRAINT `employee_documents_verified_by_foreign` FOREIGN KEY (`verified_by`) REFERENCES `users` (`id`) ON DELETE SET NULL,
  CONSTRAINT `employee_documents_work_history_id_foreign` FOREIGN KEY (`work_history_id`) REFERENCES `employee_work_histories` (`id`) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `employee_families`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `employee_families` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `employee_id` bigint unsigned NOT NULL,
  `relation` enum('spouse','child','parent','sibling','other') COLLATE utf8mb4_unicode_ci NOT NULL,
  `name` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL,
  `gender` enum('L','P') COLLATE utf8mb4_unicode_ci NOT NULL,
  `nik` varchar(50) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `date_of_birth` date DEFAULT NULL,
  `education` varchar(100) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `occupation` varchar(100) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `is_dependent` tinyint(1) NOT NULL DEFAULT '0' COMMENT 'Tanggungan PTKP',
  `is_emergency_contact` tinyint(1) NOT NULL DEFAULT '0',
  `emergency_phone` varchar(50) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `created_by` bigint unsigned DEFAULT NULL,
  `updated_by` bigint unsigned DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `deleted_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `employee_families_uuid_unique` (`uuid`),
  KEY `employee_families_created_by_foreign` (`created_by`),
  KEY `employee_families_updated_by_foreign` (`updated_by`),
  KEY `employee_families_employee_id_relation_index` (`employee_id`,`relation`),
  KEY `employee_families_is_dependent_index` (`is_dependent`),
  CONSTRAINT `employee_families_created_by_foreign` FOREIGN KEY (`created_by`) REFERENCES `users` (`id`) ON DELETE SET NULL,
  CONSTRAINT `employee_families_employee_id_foreign` FOREIGN KEY (`employee_id`) REFERENCES `employees` (`id`) ON DELETE CASCADE,
  CONSTRAINT `employee_families_updated_by_foreign` FOREIGN KEY (`updated_by`) REFERENCES `users` (`id`) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `employee_group_masters`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `employee_group_masters` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `work_base_id` bigint unsigned DEFAULT NULL COMMENT 'Pemilik kode; null = global / data legacy',
  `group_label` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT 'Misal: Kelompok Pengelolaan Penggajian',
  `name` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `code` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT 'Unik per work_base_id',
  `description` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `work_pattern_id` bigint unsigned DEFAULT NULL COMMENT 'Pola kerja pemilik grup sistem; null = grup HR',
  `is_active` tinyint(1) NOT NULL DEFAULT '1',
  `created_by` bigint unsigned DEFAULT NULL,
  `updated_by` bigint unsigned DEFAULT NULL,
  `synced_at` timestamp NULL DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `deleted_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `employee_group_masters_uuid_unique` (`uuid`),
  UNIQUE KEY `egm_base_code_unique` (`work_base_id`,`code`),
  UNIQUE KEY `egm_base_pattern_unique` (`work_base_id`,`work_pattern_id`),
  KEY `employee_group_masters_created_by_foreign` (`created_by`),
  KEY `employee_group_masters_updated_by_foreign` (`updated_by`),
  KEY `employee_group_masters_work_base_id_is_active_index` (`work_base_id`,`is_active`),
  CONSTRAINT `employee_group_masters_created_by_foreign` FOREIGN KEY (`created_by`) REFERENCES `users` (`id`),
  CONSTRAINT `employee_group_masters_updated_by_foreign` FOREIGN KEY (`updated_by`) REFERENCES `users` (`id`),
  CONSTRAINT `employee_group_masters_work_base_id_foreign` FOREIGN KEY (`work_base_id`) REFERENCES `work_bases` (`id`) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `employee_group_members`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `employee_group_members` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `employee_id` bigint unsigned NOT NULL,
  `employee_group_master_id` bigint unsigned NOT NULL,
  `work_base_id` bigint unsigned DEFAULT NULL,
  `start_date` date DEFAULT NULL,
  `end_date` date DEFAULT NULL,
  `created_by` bigint unsigned DEFAULT NULL,
  `updated_by` bigint unsigned DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `deleted_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `employee_group_members_uuid_unique` (`uuid`),
  UNIQUE KEY `egm_employee_group_start_unique` (`employee_id`,`employee_group_master_id`,`start_date`),
  KEY `employee_group_members_employee_group_master_id_foreign` (`employee_group_master_id`),
  KEY `employee_group_members_created_by_foreign` (`created_by`),
  KEY `employee_group_members_updated_by_foreign` (`updated_by`),
  KEY `employee_group_members_employee_id_start_date_index` (`employee_id`,`start_date`),
  KEY `egm_base_group_idx` (`work_base_id`,`employee_group_master_id`),
  CONSTRAINT `employee_group_members_created_by_foreign` FOREIGN KEY (`created_by`) REFERENCES `users` (`id`) ON DELETE SET NULL,
  CONSTRAINT `employee_group_members_employee_group_master_id_foreign` FOREIGN KEY (`employee_group_master_id`) REFERENCES `employee_group_masters` (`id`) ON DELETE CASCADE,
  CONSTRAINT `employee_group_members_employee_id_foreign` FOREIGN KEY (`employee_id`) REFERENCES `employees` (`id`) ON DELETE CASCADE,
  CONSTRAINT `employee_group_members_updated_by_foreign` FOREIGN KEY (`updated_by`) REFERENCES `users` (`id`) ON DELETE SET NULL,
  CONSTRAINT `employee_group_members_work_base_id_foreign` FOREIGN KEY (`work_base_id`) REFERENCES `work_bases` (`id`) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `employee_group_settings`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `employee_group_settings` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `scope_type` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'instance',
  `scope_id` bigint unsigned DEFAULT NULL,
  `effective_date` date DEFAULT NULL,
  `end_date` date DEFAULT NULL,
  `version` int unsigned NOT NULL DEFAULT '1',
  `tab_id` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `tab_name` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `group_label` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `icon` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'bx-folder',
  `filters` longtext CHARACTER SET utf8mb4 COLLATE utf8mb4_bin,
  `sort_order` int NOT NULL DEFAULT '0',
  `is_active` tinyint(1) NOT NULL DEFAULT '1',
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `deleted_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `employee_group_settings_uuid_unique` (`uuid`),
  UNIQUE KEY `employee_group_settings_tab_id_unique` (`tab_id`),
  CONSTRAINT `employee_group_settings_chk_1` CHECK (json_valid(`filters`))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `employee_groups`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `employee_groups` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `employee_id` bigint unsigned NOT NULL,
  `work_base_id` bigint unsigned DEFAULT NULL,
  `reference_code` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT 'Relasi dinamis ke tabel lain misal shift/work_pattern atau employee_group_masters',
  `start_date` date DEFAULT NULL,
  `end_date` date DEFAULT NULL,
  `created_by` bigint unsigned DEFAULT NULL,
  `updated_by` bigint unsigned DEFAULT NULL,
  `synced_at` timestamp NULL DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `employee_groups_employee_id_reference_code_unique` (`employee_id`,`reference_code`),
  UNIQUE KEY `employee_groups_uuid_unique` (`uuid`),
  KEY `employee_groups_created_by_foreign` (`created_by`),
  KEY `employee_groups_updated_by_foreign` (`updated_by`),
  KEY `employee_groups_work_base_id_employee_id_index` (`work_base_id`,`employee_id`),
  KEY `employee_groups_reference_code_index` (`reference_code`),
  CONSTRAINT `employee_groups_created_by_foreign` FOREIGN KEY (`created_by`) REFERENCES `users` (`id`),
  CONSTRAINT `employee_groups_employee_id_foreign` FOREIGN KEY (`employee_id`) REFERENCES `employees` (`id`) ON DELETE CASCADE,
  CONSTRAINT `employee_groups_updated_by_foreign` FOREIGN KEY (`updated_by`) REFERENCES `users` (`id`),
  CONSTRAINT `employee_groups_work_base_id_foreign` FOREIGN KEY (`work_base_id`) REFERENCES `work_bases` (`id`) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `employee_kasbon`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `employee_kasbon` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `employee_id` bigint unsigned NOT NULL,
  `pay_period_id` bigint unsigned NOT NULL,
  `amount` decimal(15,2) NOT NULL DEFAULT '0.00' COMMENT 'Nominal potongan kasbon pada periode ini',
  `notes` text COLLATE utf8mb4_unicode_ci,
  `created_by` bigint unsigned DEFAULT NULL,
  `updated_by` bigint unsigned DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `deleted_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `employee_kasbon_period_unique` (`employee_id`,`pay_period_id`),
  UNIQUE KEY `employee_kasbon_uuid_unique` (`uuid`),
  KEY `employee_kasbon_created_by_foreign` (`created_by`),
  KEY `employee_kasbon_updated_by_foreign` (`updated_by`),
  KEY `employee_kasbon_pay_period_id_index` (`pay_period_id`),
  CONSTRAINT `employee_kasbon_created_by_foreign` FOREIGN KEY (`created_by`) REFERENCES `users` (`id`) ON DELETE SET NULL,
  CONSTRAINT `employee_kasbon_employee_id_foreign` FOREIGN KEY (`employee_id`) REFERENCES `employees` (`id`) ON DELETE CASCADE,
  CONSTRAINT `employee_kasbon_pay_period_id_foreign` FOREIGN KEY (`pay_period_id`) REFERENCES `pay_periods` (`id`) ON DELETE CASCADE,
  CONSTRAINT `employee_kasbon_updated_by_foreign` FOREIGN KEY (`updated_by`) REFERENCES `users` (`id`) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `employee_leaves`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `employee_leaves` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `employee_id` bigint unsigned NOT NULL,
  `leave_type_id` bigint unsigned NOT NULL,
  `leave_period_id` bigint unsigned NOT NULL,
  `reference_id` bigint unsigned DEFAULT NULL,
  `amount_after` decimal(8,2) DEFAULT NULL,
  `effective_date` date DEFAULT NULL,
  `expires_at` date DEFAULT NULL,
  `transaction_type` enum('initial','accrual','carry_forward','usage','adjustment','expiry','encashment') COLLATE utf8mb4_unicode_ci NOT NULL,
  `amount` decimal(8,2) NOT NULL COMMENT 'Bertanda: positif menambah saldo, negatif mengurangi',
  `idempotency_key` varchar(191) COLLATE utf8mb4_unicode_ci NOT NULL,
  `reference_type` varchar(50) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `description` text COLLATE utf8mb4_unicode_ci,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `deleted_at` timestamp NULL DEFAULT NULL,
  `created_by` bigint unsigned DEFAULT NULL,
  `updated_by` bigint unsigned DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `employee_leaves_uuid_unique` (`uuid`),
  UNIQUE KEY `employee_leaves_idempotency_key_unique` (`idempotency_key`),
  KEY `employee_leaves_leave_type_id_foreign` (`leave_type_id`),
  KEY `employee_leaves_leave_period_id_foreign` (`leave_period_id`),
  KEY `employee_leaves_created_by_foreign` (`created_by`),
  KEY `employee_leaves_updated_by_foreign` (`updated_by`),
  KEY `ix_employee_leaves_employee` (`employee_id`),
  KEY `ix_ledger_balance` (`employee_id`,`leave_type_id`,`leave_period_id`),
  KEY `ix_ledger_reference` (`reference_type`,`reference_id`),
  KEY `ix_ledger_effective_date` (`effective_date`),
  CONSTRAINT `employee_leaves_created_by_foreign` FOREIGN KEY (`created_by`) REFERENCES `users` (`id`),
  CONSTRAINT `employee_leaves_employee_id_foreign` FOREIGN KEY (`employee_id`) REFERENCES `employees` (`id`),
  CONSTRAINT `employee_leaves_leave_period_id_foreign` FOREIGN KEY (`leave_period_id`) REFERENCES `leave_periods` (`id`),
  CONSTRAINT `employee_leaves_leave_type_id_foreign` FOREIGN KEY (`leave_type_id`) REFERENCES `leave_types` (`id`),
  CONSTRAINT `employee_leaves_updated_by_foreign` FOREIGN KEY (`updated_by`) REFERENCES `users` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `employee_overtime`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `employee_overtime` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `autolog_id` bigint unsigned DEFAULT NULL,
  `employee_id` bigint unsigned NOT NULL,
  `pay_periode_id` bigint unsigned DEFAULT NULL,
  `date` date NOT NULL,
  `lembur` decimal(8,2) NOT NULL DEFAULT '0.00' COMMENT 'Total jam lembur',
  `lembur_hitung` decimal(12,2) NOT NULL DEFAULT '0.00' COMMENT 'Nilai perhitungan lembur',
  `um_code` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL COMMENT 'Kode uang makan',
  `nominal` decimal(12,2) NOT NULL DEFAULT '0.00' COMMENT 'Nominal uang makan',
  `insentif` decimal(12,2) NOT NULL DEFAULT '0.00' COMMENT 'Nilai insentif',
  `komponen` longtext CHARACTER SET utf8mb4 COLLATE utf8mb4_bin COMMENT 'Rincian komponen lembur: [{nama, nilai, keterangan}]',
  `created_by` bigint unsigned DEFAULT NULL,
  `updated_by` bigint unsigned DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `deleted_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `employee_overtime_uuid_unique` (`uuid`),
  UNIQUE KEY `emp_overtime_emp_period_date_unique` (`employee_id`,`pay_periode_id`,`date`),
  KEY `employee_overtime_created_by_foreign` (`created_by`),
  KEY `employee_overtime_updated_by_foreign` (`updated_by`),
  KEY `employee_overtime_pay_periode_id_employee_id_index` (`pay_periode_id`,`employee_id`),
  KEY `employee_overtime_autolog_id_index` (`autolog_id`),
  CONSTRAINT `employee_overtime_autolog_id_foreign` FOREIGN KEY (`autolog_id`) REFERENCES `attendance_autologs` (`id`) ON DELETE CASCADE,
  CONSTRAINT `employee_overtime_created_by_foreign` FOREIGN KEY (`created_by`) REFERENCES `users` (`id`) ON DELETE SET NULL,
  CONSTRAINT `employee_overtime_employee_id_foreign` FOREIGN KEY (`employee_id`) REFERENCES `employees` (`id`) ON DELETE CASCADE,
  CONSTRAINT `employee_overtime_pay_periode_id_foreign` FOREIGN KEY (`pay_periode_id`) REFERENCES `pay_periods` (`id`) ON DELETE SET NULL,
  CONSTRAINT `employee_overtime_updated_by_foreign` FOREIGN KEY (`updated_by`) REFERENCES `users` (`id`) ON DELETE SET NULL,
  CONSTRAINT `employee_overtime_chk_1` CHECK (json_valid(`komponen`))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `employee_period_members`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `employee_period_members` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `employee_id` bigint unsigned NOT NULL,
  `pay_period_id` bigint unsigned NOT NULL,
  `work_base_id` bigint unsigned DEFAULT NULL,
  `groups` json DEFAULT NULL,
  `salary_snapshot` json DEFAULT NULL,
  `manual_insentif` decimal(15,2) NOT NULL DEFAULT '0.00',
  `pot_bank` decimal(15,2) NOT NULL DEFAULT '0.00',
  `revisi` decimal(15,2) NOT NULL DEFAULT '0.00',
  `created_by` bigint unsigned DEFAULT NULL,
  `updated_by` bigint unsigned DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `employee_period_members_uuid_unique` (`uuid`),
  UNIQUE KEY `epm_employee_period_base_unique` (`employee_id`,`pay_period_id`,`work_base_id`),
  KEY `employee_period_members_work_base_id_foreign` (`work_base_id`),
  KEY `employee_period_members_created_by_foreign` (`created_by`),
  KEY `employee_period_members_updated_by_foreign` (`updated_by`),
  KEY `epm_period_workbase_index` (`pay_period_id`,`work_base_id`),
  CONSTRAINT `employee_period_members_created_by_foreign` FOREIGN KEY (`created_by`) REFERENCES `users` (`id`) ON DELETE SET NULL,
  CONSTRAINT `employee_period_members_employee_id_foreign` FOREIGN KEY (`employee_id`) REFERENCES `employees` (`id`) ON DELETE CASCADE,
  CONSTRAINT `employee_period_members_pay_period_id_foreign` FOREIGN KEY (`pay_period_id`) REFERENCES `pay_periods` (`id`) ON DELETE CASCADE,
  CONSTRAINT `employee_period_members_updated_by_foreign` FOREIGN KEY (`updated_by`) REFERENCES `users` (`id`) ON DELETE SET NULL,
  CONSTRAINT `employee_period_members_work_base_id_foreign` FOREIGN KEY (`work_base_id`) REFERENCES `work_bases` (`id`) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `employee_position_histories`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `employee_position_histories` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `employee_id` bigint unsigned NOT NULL,
  `old_department_id` bigint unsigned DEFAULT NULL,
  `old_position_id` bigint unsigned DEFAULT NULL,
  `old_salary_grade_id` bigint unsigned DEFAULT NULL,
  `old_salary` decimal(15,2) DEFAULT NULL,
  `new_department_id` bigint unsigned DEFAULT NULL,
  `new_position_id` bigint unsigned DEFAULT NULL,
  `new_salary_grade_id` bigint unsigned DEFAULT NULL,
  `new_salary` decimal(15,2) DEFAULT NULL,
  `effective_date` date NOT NULL,
  `change_reason` enum('initial','promotion','demotion','transfer','rotation','upgrade','restructuring') COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `notes` text COLLATE utf8mb4_unicode_ci,
  `document_path` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL COMMENT 'SK Kenaikan Pangkat, dll',
  `created_by` bigint unsigned DEFAULT NULL,
  `updated_by` bigint unsigned DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `deleted_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `employee_position_histories_uuid_unique` (`uuid`),
  KEY `employee_position_histories_old_department_id_foreign` (`old_department_id`),
  KEY `employee_position_histories_old_position_id_foreign` (`old_position_id`),
  KEY `employee_position_histories_old_salary_grade_id_foreign` (`old_salary_grade_id`),
  KEY `employee_position_histories_new_department_id_foreign` (`new_department_id`),
  KEY `employee_position_histories_new_position_id_foreign` (`new_position_id`),
  KEY `employee_position_histories_new_salary_grade_id_foreign` (`new_salary_grade_id`),
  KEY `employee_position_histories_created_by_foreign` (`created_by`),
  KEY `employee_position_histories_updated_by_foreign` (`updated_by`),
  KEY `employee_position_histories_employee_id_effective_date_index` (`employee_id`,`effective_date`),
  KEY `employee_position_histories_change_reason_index` (`change_reason`),
  CONSTRAINT `employee_position_histories_created_by_foreign` FOREIGN KEY (`created_by`) REFERENCES `users` (`id`) ON DELETE SET NULL,
  CONSTRAINT `employee_position_histories_employee_id_foreign` FOREIGN KEY (`employee_id`) REFERENCES `employees` (`id`) ON DELETE CASCADE,
  CONSTRAINT `employee_position_histories_new_department_id_foreign` FOREIGN KEY (`new_department_id`) REFERENCES `departments` (`id`) ON DELETE SET NULL,
  CONSTRAINT `employee_position_histories_new_position_id_foreign` FOREIGN KEY (`new_position_id`) REFERENCES `positions` (`id`) ON DELETE SET NULL,
  CONSTRAINT `employee_position_histories_new_salary_grade_id_foreign` FOREIGN KEY (`new_salary_grade_id`) REFERENCES `salary_grades` (`id`) ON DELETE SET NULL,
  CONSTRAINT `employee_position_histories_old_department_id_foreign` FOREIGN KEY (`old_department_id`) REFERENCES `departments` (`id`) ON DELETE SET NULL,
  CONSTRAINT `employee_position_histories_old_position_id_foreign` FOREIGN KEY (`old_position_id`) REFERENCES `positions` (`id`) ON DELETE SET NULL,
  CONSTRAINT `employee_position_histories_old_salary_grade_id_foreign` FOREIGN KEY (`old_salary_grade_id`) REFERENCES `salary_grades` (`id`) ON DELETE SET NULL,
  CONSTRAINT `employee_position_histories_updated_by_foreign` FOREIGN KEY (`updated_by`) REFERENCES `users` (`id`) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `employee_pph`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `employee_pph` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `employee_id` bigint unsigned NOT NULL,
  `pay_period_id` bigint unsigned NOT NULL,
  `pph_config_id` bigint unsigned DEFAULT NULL,
  `work_base_id` bigint unsigned DEFAULT NULL,
  `pay_record_id` bigint unsigned DEFAULT NULL,
  `source_salary_id` bigint unsigned DEFAULT NULL,
  `source_bpjs_id` bigint unsigned DEFAULT NULL,
  `npwp` varchar(50) COLLATE utf8mb4_unicode_ci DEFAULT NULL COMMENT 'NPWP format lama 15 digit',
  `nik` varchar(16) COLLATE utf8mb4_unicode_ci DEFAULT NULL COMMENT 'NIK 16 digit (= NPWP)',
  `has_npwp` tinyint(1) NOT NULL DEFAULT '0',
  `ptkp_status` varchar(10) COLLATE utf8mb4_unicode_ci DEFAULT NULL COMMENT 'Contoh: TK/0',
  `gaji_pokok` decimal(15,2) NOT NULL DEFAULT '0.00',
  `tunjangan` decimal(15,2) NOT NULL DEFAULT '0.00',
  `premi` decimal(15,2) NOT NULL DEFAULT '0.00' COMMENT 'Premi / bonus tetap per periode',
  `lembur_bonus_thr` decimal(15,2) NOT NULL DEFAULT '0.00',
  `bpjs_jkk_perusahaan` decimal(15,2) NOT NULL DEFAULT '0.00',
  `bpjs_jkm_perusahaan` decimal(15,2) NOT NULL DEFAULT '0.00',
  `bpjs_kes_perusahaan` decimal(15,2) NOT NULL DEFAULT '0.00',
  `gross_income` decimal(15,2) NOT NULL DEFAULT '0.00' COMMENT 'Total Penghasilan Bruto PPh 21',
  `biaya_jabatan` decimal(15,2) NOT NULL DEFAULT '0.00',
  `bpjs_jht_karyawan` decimal(15,2) NOT NULL DEFAULT '0.00',
  `bpjs_jp_karyawan` decimal(15,2) NOT NULL DEFAULT '0.00',
  `bpjs_kes_karyawan` decimal(15,2) NOT NULL DEFAULT '0.00' COMMENT 'BPJS Kesehatan porsi karyawan',
  `total_pengurang` decimal(15,2) NOT NULL DEFAULT '0.00',
  `calculation_method` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'ter' COMMENT 'ter / progressive',
  `pph_method` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'gross' COMMENT 'gross / gross_up / net',
  `netto_income` decimal(15,2) NOT NULL DEFAULT '0.00' COMMENT 'Penghasilan Netto Sebulan',
  `annualized_income` decimal(15,2) NOT NULL DEFAULT '0.00' COMMENT 'Penghasilan Netto Disetahunkan',
  `pkp` decimal(15,2) NOT NULL DEFAULT '0.00' COMMENT 'Penghasilan Kena Pajak',
  `pph_rate` decimal(15,4) NOT NULL DEFAULT '0.0000' COMMENT 'Persentase tarif (misal 0.25 untuk TER 0.25%)',
  `pph_amount` decimal(15,2) NOT NULL DEFAULT '0.00' COMMENT 'Pajak yang seharusnya dibayar/dilaporkan',
  `pph_deducted` decimal(15,2) NOT NULL DEFAULT '0.00' COMMENT 'Pajak yang dipotong dari slip gaji',
  `is_dtp` tinyint(1) NOT NULL DEFAULT '0' COMMENT 'Ditanggung Pemerintah',
  `is_december_calc` tinyint(1) NOT NULL DEFAULT '0' COMMENT 'Apakah ini perhitungan akhir tahun',
  `pph_paid_until_nov` decimal(15,2) NOT NULL DEFAULT '0.00' COMMENT 'PPh yang sudah disetor Jan-Nov',
  `created_by` bigint unsigned DEFAULT NULL,
  `updated_by` bigint unsigned DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uq_employee_pph_period` (`employee_id`,`pay_period_id`),
  UNIQUE KEY `employee_pph_uuid_unique` (`uuid`),
  KEY `employee_pph_pay_record_id_foreign` (`pay_record_id`),
  KEY `employee_pph_created_by_foreign` (`created_by`),
  KEY `employee_pph_updated_by_foreign` (`updated_by`),
  KEY `employee_pph_pay_period_id_is_december_calc_index` (`pay_period_id`,`is_december_calc`),
  KEY `employee_pph_source_salary_id_index` (`source_salary_id`),
  KEY `employee_pph_source_bpjs_id_index` (`source_bpjs_id`),
  KEY `employee_pph_is_december_calc_index` (`is_december_calc`),
  KEY `employee_pph_work_base_id_foreign` (`work_base_id`),
  KEY `employee_pph_pph_config_id_foreign` (`pph_config_id`),
  KEY `employee_pph_pay_period_id_work_base_id_index` (`pay_period_id`,`work_base_id`),
  CONSTRAINT `employee_pph_created_by_foreign` FOREIGN KEY (`created_by`) REFERENCES `users` (`id`) ON DELETE SET NULL,
  CONSTRAINT `employee_pph_employee_id_foreign` FOREIGN KEY (`employee_id`) REFERENCES `employees` (`id`) ON DELETE CASCADE,
  CONSTRAINT `employee_pph_pay_period_id_foreign` FOREIGN KEY (`pay_period_id`) REFERENCES `pay_periods` (`id`) ON DELETE CASCADE,
  CONSTRAINT `employee_pph_pay_record_id_foreign` FOREIGN KEY (`pay_record_id`) REFERENCES `pay_records` (`id`) ON DELETE SET NULL,
  CONSTRAINT `employee_pph_pph_config_id_foreign` FOREIGN KEY (`pph_config_id`) REFERENCES `pph_configs` (`id`) ON DELETE SET NULL,
  CONSTRAINT `employee_pph_source_bpjs_id_foreign` FOREIGN KEY (`source_bpjs_id`) REFERENCES `employee_bpjs` (`id`) ON DELETE SET NULL,
  CONSTRAINT `employee_pph_source_salary_id_foreign` FOREIGN KEY (`source_salary_id`) REFERENCES `employee_salaries` (`id`) ON DELETE SET NULL,
  CONSTRAINT `employee_pph_updated_by_foreign` FOREIGN KEY (`updated_by`) REFERENCES `users` (`id`) ON DELETE SET NULL,
  CONSTRAINT `employee_pph_work_base_id_foreign` FOREIGN KEY (`work_base_id`) REFERENCES `work_bases` (`id`) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `employee_profiles`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `employee_profiles` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `employee_id` bigint unsigned NOT NULL,
  `gender` char(1) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `place_of_birth` varchar(100) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `date_of_birth` date DEFAULT NULL,
  `religion` varchar(50) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `blood_type` varchar(5) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `marital_status` varchar(20) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `address` text COLLATE utf8mb4_unicode_ci,
  `postal_code` varchar(20) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `phone` varchar(50) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `email` varchar(200) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `npwp` varchar(50) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `has_npwp` tinyint(1) NOT NULL DEFAULT '0',
  `ptkp` varchar(10) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `bpjs_ketenagakerjaan` varchar(50) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `bpjs_kesehatan` varchar(50) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `bank_name` varchar(100) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `bank_account_number` varchar(100) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `bank_account_name` varchar(200) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `bank_cabang` varchar(100) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `created_by` bigint unsigned DEFAULT NULL,
  `updated_by` bigint unsigned DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `deleted_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `employee_profiles_uuid_unique` (`uuid`),
  UNIQUE KEY `employee_profiles_employee_id_unique` (`employee_id`),
  KEY `employee_profiles_created_by_foreign` (`created_by`),
  KEY `employee_profiles_updated_by_foreign` (`updated_by`),
  KEY `employee_profiles_npwp_index` (`npwp`),
  KEY `employee_profiles_email_index` (`email`),
  CONSTRAINT `employee_profiles_created_by_foreign` FOREIGN KEY (`created_by`) REFERENCES `users` (`id`) ON DELETE SET NULL,
  CONSTRAINT `employee_profiles_employee_id_foreign` FOREIGN KEY (`employee_id`) REFERENCES `employees` (`id`) ON DELETE CASCADE,
  CONSTRAINT `employee_profiles_updated_by_foreign` FOREIGN KEY (`updated_by`) REFERENCES `users` (`id`) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `employee_reserves`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `employee_reserves` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `pay_periode_id` bigint unsigned NOT NULL,
  `employee_id` bigint unsigned NOT NULL,
  `komponen` longtext CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL COMMENT 'Rincian insentif: [{nama, nilai, keterangan}]',
  `created_by` bigint unsigned DEFAULT NULL,
  `updated_by` bigint unsigned DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `deleted_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `employee_reserves_uuid_unique` (`uuid`),
  KEY `employee_reserves_employee_id_foreign` (`employee_id`),
  KEY `employee_reserves_created_by_foreign` (`created_by`),
  KEY `employee_reserves_updated_by_foreign` (`updated_by`),
  KEY `employee_reserves_pay_periode_id_employee_id_index` (`pay_periode_id`,`employee_id`),
  CONSTRAINT `employee_reserves_created_by_foreign` FOREIGN KEY (`created_by`) REFERENCES `users` (`id`) ON DELETE SET NULL,
  CONSTRAINT `employee_reserves_employee_id_foreign` FOREIGN KEY (`employee_id`) REFERENCES `employees` (`id`) ON DELETE CASCADE,
  CONSTRAINT `employee_reserves_pay_periode_id_foreign` FOREIGN KEY (`pay_periode_id`) REFERENCES `pay_periods` (`id`) ON DELETE CASCADE,
  CONSTRAINT `employee_reserves_updated_by_foreign` FOREIGN KEY (`updated_by`) REFERENCES `users` (`id`) ON DELETE SET NULL,
  CONSTRAINT `employee_reserves_chk_1` CHECK (json_valid(`komponen`))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `employee_salaries`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `employee_salaries` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `employee_id` bigint unsigned NOT NULL,
  `gaji_pokok` decimal(15,2) NOT NULL DEFAULT '0.00',
  `tunjangan` decimal(15,2) NOT NULL DEFAULT '0.00',
  `tunjangan_masa_kerja` decimal(15,2) NOT NULL DEFAULT '0.00',
  `tunjangan_lain` decimal(15,2) NOT NULL DEFAULT '0.00',
  `premi` decimal(15,2) NOT NULL DEFAULT '0.00',
  `insentif` decimal(15,2) NOT NULL DEFAULT '0.00',
  `extra_1` decimal(15,2) NOT NULL DEFAULT '0.00',
  `extra_2` decimal(15,2) NOT NULL DEFAULT '0.00',
  `effective_date` date NOT NULL COMMENT 'Berlaku mulai tanggal ini',
  `end_date` date DEFAULT NULL COMMENT 'Berlaku sampai tanggal ini',
  `change_type` varchar(30) COLLATE utf8mb4_unicode_ci DEFAULT NULL COMMENT 'konstanta: salary_change_type',
  `letter_number` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL COMMENT 'Nomor SK/Surat (opsional)',
  `reason` text COLLATE utf8mb4_unicode_ci COMMENT 'Alasan perubahan (opsional)',
  `is_latest` tinyint(1) NOT NULL DEFAULT '0' COMMENT 'Record terbaru karyawan ini',
  `created_by` bigint unsigned DEFAULT NULL,
  `updated_by` bigint unsigned DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `deleted_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `employee_salaries_uuid_unique` (`uuid`),
  KEY `employee_salaries_created_by_foreign` (`created_by`),
  KEY `employee_salaries_updated_by_foreign` (`updated_by`),
  KEY `employee_salaries_employee_id_effective_date_index` (`employee_id`,`effective_date`),
  KEY `employee_salaries_employee_id_is_latest_index` (`employee_id`,`is_latest`),
  KEY `employee_salaries_effective_date_index` (`effective_date`),
  CONSTRAINT `employee_salaries_created_by_foreign` FOREIGN KEY (`created_by`) REFERENCES `users` (`id`) ON DELETE SET NULL,
  CONSTRAINT `employee_salaries_employee_id_foreign` FOREIGN KEY (`employee_id`) REFERENCES `employees` (`id`) ON DELETE CASCADE,
  CONSTRAINT `employee_salaries_updated_by_foreign` FOREIGN KEY (`updated_by`) REFERENCES `users` (`id`) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `employee_salary_components`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `employee_salary_components` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `employee_id` bigint unsigned NOT NULL,
  `salary_component_id` bigint unsigned NOT NULL,
  `pay_period_id` bigint unsigned NOT NULL,
  `created_by` bigint unsigned DEFAULT NULL,
  `updated_by` bigint unsigned DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `esc_employee_component_period_unique` (`employee_id`,`salary_component_id`,`pay_period_id`),
  UNIQUE KEY `employee_salary_components_uuid_unique` (`uuid`),
  KEY `employee_salary_components_salary_component_id_foreign` (`salary_component_id`),
  KEY `employee_salary_components_created_by_foreign` (`created_by`),
  KEY `employee_salary_components_updated_by_foreign` (`updated_by`),
  KEY `esc_period_component_index` (`pay_period_id`,`salary_component_id`),
  KEY `esc_employee_period_index` (`employee_id`,`pay_period_id`),
  CONSTRAINT `employee_salary_components_created_by_foreign` FOREIGN KEY (`created_by`) REFERENCES `users` (`id`) ON DELETE SET NULL,
  CONSTRAINT `employee_salary_components_employee_id_foreign` FOREIGN KEY (`employee_id`) REFERENCES `employees` (`id`) ON DELETE CASCADE,
  CONSTRAINT `employee_salary_components_pay_period_id_foreign` FOREIGN KEY (`pay_period_id`) REFERENCES `pay_periods` (`id`) ON DELETE CASCADE,
  CONSTRAINT `employee_salary_components_salary_component_id_foreign` FOREIGN KEY (`salary_component_id`) REFERENCES `salary_components` (`id`),
  CONSTRAINT `employee_salary_components_updated_by_foreign` FOREIGN KEY (`updated_by`) REFERENCES `users` (`id`) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `employee_terminations`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `employee_terminations` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `employee_id` bigint unsigned NOT NULL,
  `work_history_id` bigint unsigned DEFAULT NULL COMMENT 'Periode kerja yang ditutup',
  `termination_type` enum('resign','retirement','fired','contract_end','death','other') COLLATE utf8mb4_unicode_ci NOT NULL,
  `termination_date` date NOT NULL,
  `effective_date` date NOT NULL COMMENT 'Tanggal efektif keluar',
  `reason` text COLLATE utf8mb4_unicode_ci,
  `settlement_amount` decimal(15,2) DEFAULT NULL COMMENT 'Uang pisah/kompensasi',
  `settlement_notes` text COLLATE utf8mb4_unicode_ci,
  `is_eligible_for_rehire` tinyint(1) NOT NULL DEFAULT '0',
  `clearance_asset` tinyint(1) NOT NULL DEFAULT '0' COMMENT 'Pengembalian aset',
  `clearance_finance` tinyint(1) NOT NULL DEFAULT '0' COMMENT 'Keuangan bersih',
  `clearance_it` tinyint(1) NOT NULL DEFAULT '0' COMMENT 'Akun IT dinonaktifkan',
  `clearance_notes` text COLLATE utf8mb4_unicode_ci,
  `approval_status` enum('pending','approved','rejected') COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'pending',
  `approved_by` bigint unsigned DEFAULT NULL,
  `approved_at` timestamp NULL DEFAULT NULL,
  `approval_notes` text COLLATE utf8mb4_unicode_ci,
  `document_path` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `created_by` bigint unsigned DEFAULT NULL,
  `updated_by` bigint unsigned DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `deleted_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `employee_terminations_uuid_unique` (`uuid`),
  KEY `employee_terminations_approved_by_foreign` (`approved_by`),
  KEY `employee_terminations_created_by_foreign` (`created_by`),
  KEY `employee_terminations_updated_by_foreign` (`updated_by`),
  KEY `employee_terminations_employee_id_termination_date_index` (`employee_id`,`termination_date`),
  KEY `employee_terminations_work_history_id_index` (`work_history_id`),
  KEY `employee_terminations_termination_type_approval_status_index` (`termination_type`,`approval_status`),
  CONSTRAINT `employee_terminations_approved_by_foreign` FOREIGN KEY (`approved_by`) REFERENCES `users` (`id`) ON DELETE SET NULL,
  CONSTRAINT `employee_terminations_created_by_foreign` FOREIGN KEY (`created_by`) REFERENCES `users` (`id`) ON DELETE SET NULL,
  CONSTRAINT `employee_terminations_employee_id_foreign` FOREIGN KEY (`employee_id`) REFERENCES `employees` (`id`) ON DELETE CASCADE,
  CONSTRAINT `employee_terminations_updated_by_foreign` FOREIGN KEY (`updated_by`) REFERENCES `users` (`id`) ON DELETE SET NULL,
  CONSTRAINT `employee_terminations_work_history_id_foreign` FOREIGN KEY (`work_history_id`) REFERENCES `employee_work_histories` (`id`) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `employee_thr`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `employee_thr` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `employee_id` bigint unsigned NOT NULL,
  `thr_year` smallint NOT NULL,
  `thr_month` varchar(20) COLLATE utf8mb4_unicode_ci DEFAULT NULL COMMENT 'Bulan pencairan, e.g. Mei',
  `gaji_pokok` decimal(15,2) NOT NULL DEFAULT '0.00',
  `premi` decimal(15,2) NOT NULL DEFAULT '0.00',
  `tunjangan_masa_kerja` decimal(15,2) NOT NULL DEFAULT '0.00',
  `join_date` date DEFAULT NULL,
  `reference_date` date DEFAULT NULL COMMENT 'Tanggal referensi hitung THR (biasanya H-1 lebaran)',
  `total_bulan` int NOT NULL DEFAULT '0' COMMENT 'Total bulan kerja',
  `sisa_hari` int NOT NULL DEFAULT '0' COMMENT 'Sisa hari dalam bulan yang belum genap',
  `lama_bekerja` varchar(100) COLLATE utf8mb4_unicode_ci DEFAULT NULL COMMENT 'Label: "2 tahun 3 bulan"',
  `thr_amount` decimal(15,2) NOT NULL DEFAULT '0.00' COMMENT 'THR sebelum pembulatan',
  `pembulatan` decimal(15,2) NOT NULL DEFAULT '0.00',
  `total_thr` decimal(15,2) NOT NULL DEFAULT '0.00' COMMENT 'THR setelah pembulatan',
  `total_terima` decimal(15,2) NOT NULL DEFAULT '0.00' COMMENT 'Total yang diterima karyawan',
  `no_account` varchar(50) COLLATE utf8mb4_unicode_ci DEFAULT NULL COMMENT 'Nomor rekening tujuan',
  `status` enum('draft','approved','paid') COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'draft',
  `catatan` text COLLATE utf8mb4_unicode_ci,
  `created_by` bigint unsigned DEFAULT NULL,
  `updated_by` bigint unsigned DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `deleted_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `unique_employee_thr_year` (`employee_id`,`thr_year`),
  UNIQUE KEY `employee_thr_uuid_unique` (`uuid`),
  KEY `employee_thr_created_by_foreign` (`created_by`),
  KEY `employee_thr_updated_by_foreign` (`updated_by`),
  KEY `employee_thr_thr_year_index` (`thr_year`),
  KEY `employee_thr_status_index` (`status`),
  CONSTRAINT `employee_thr_created_by_foreign` FOREIGN KEY (`created_by`) REFERENCES `users` (`id`) ON DELETE SET NULL,
  CONSTRAINT `employee_thr_employee_id_foreign` FOREIGN KEY (`employee_id`) REFERENCES `employees` (`id`) ON DELETE CASCADE,
  CONSTRAINT `employee_thr_updated_by_foreign` FOREIGN KEY (`updated_by`) REFERENCES `users` (`id`) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `employee_work_histories`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `employee_work_histories` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `employee_id` bigint unsigned NOT NULL,
  `company_id` bigint unsigned DEFAULT NULL,
  `work_base_id` bigint unsigned DEFAULT NULL,
  `department_id` bigint unsigned DEFAULT NULL,
  `position_id` bigint unsigned DEFAULT NULL,
  `salary_grade_id` bigint unsigned DEFAULT NULL,
  `employment_status` varchar(30) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `contract_type` varchar(50) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `payroll_cycle` varchar(20) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `start_date` date NOT NULL,
  `end_date` date DEFAULT NULL COMMENT 'NULL = periode berjalan',
  `actual_end` date DEFAULT NULL,
  `periode_aktif` tinyint(1) NOT NULL DEFAULT '0',
  `tenure_start_date` date DEFAULT NULL COMMENT 'Acuan masa kerja periode ini',
  `change_reason` varchar(40) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `notes` text COLLATE utf8mb4_unicode_ci,
  `created_by` bigint unsigned DEFAULT NULL,
  `updated_by` bigint unsigned DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `deleted_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `employee_work_histories_uuid_unique` (`uuid`),
  KEY `employee_work_histories_position_id_foreign` (`position_id`),
  KEY `employee_work_histories_created_by_foreign` (`created_by`),
  KEY `employee_work_histories_updated_by_foreign` (`updated_by`),
  KEY `employee_work_histories_employee_id_start_date_index` (`employee_id`,`start_date`),
  KEY `employee_work_histories_employee_id_end_date_index` (`employee_id`,`end_date`),
  KEY `employee_work_histories_work_base_id_start_date_index` (`work_base_id`,`start_date`),
  KEY `employee_work_histories_department_id_start_date_index` (`department_id`,`start_date`),
  KEY `employee_work_histories_company_id_start_date_index` (`company_id`,`start_date`),
  KEY `employee_work_histories_employee_id_tenure_start_date_index` (`employee_id`,`tenure_start_date`),
  CONSTRAINT `employee_work_histories_company_id_foreign` FOREIGN KEY (`company_id`) REFERENCES `companies` (`id`) ON DELETE SET NULL,
  CONSTRAINT `employee_work_histories_created_by_foreign` FOREIGN KEY (`created_by`) REFERENCES `users` (`id`) ON DELETE SET NULL,
  CONSTRAINT `employee_work_histories_department_id_foreign` FOREIGN KEY (`department_id`) REFERENCES `departments` (`id`) ON DELETE SET NULL,
  CONSTRAINT `employee_work_histories_employee_id_foreign` FOREIGN KEY (`employee_id`) REFERENCES `employees` (`id`) ON DELETE CASCADE,
  CONSTRAINT `employee_work_histories_position_id_foreign` FOREIGN KEY (`position_id`) REFERENCES `positions` (`id`) ON DELETE SET NULL,
  CONSTRAINT `employee_work_histories_updated_by_foreign` FOREIGN KEY (`updated_by`) REFERENCES `users` (`id`) ON DELETE SET NULL,
  CONSTRAINT `employee_work_histories_work_base_id_foreign` FOREIGN KEY (`work_base_id`) REFERENCES `work_bases` (`id`) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `employees`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `employees` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `no_urut` int DEFAULT NULL,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `user_id` bigint unsigned DEFAULT NULL,
  `employee_code` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT 'Kode Karyawan / NIP Internal',
  `nip` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL COMMENT 'Nomor Induk Pegawai',
  `nik` varchar(16) COLLATE utf8mb4_unicode_ci DEFAULT NULL COMMENT 'NIK KTP',
  `name` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL,
  `photo` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `is_active` tinyint(1) NOT NULL DEFAULT '1' COMMENT 'Status record/akun, bukan status kepegawaian',
  `synced_at` timestamp NULL DEFAULT NULL COMMENT 'Terakhir sync dari shadow app',
  `created_by` bigint unsigned DEFAULT NULL,
  `updated_by` bigint unsigned DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `deleted_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `employees_uuid_unique` (`uuid`),
  UNIQUE KEY `employees_employee_code_unique` (`employee_code`),
  UNIQUE KEY `employees_nip_unique` (`nip`),
  UNIQUE KEY `employees_nik_unique` (`nik`),
  KEY `employees_user_id_foreign` (`user_id`),
  KEY `employees_created_by_foreign` (`created_by`),
  KEY `employees_updated_by_foreign` (`updated_by`),
  KEY `employees_is_active_index` (`is_active`),
  KEY `employees_name_index` (`name`),
  CONSTRAINT `employees_created_by_foreign` FOREIGN KEY (`created_by`) REFERENCES `users` (`id`) ON DELETE SET NULL,
  CONSTRAINT `employees_updated_by_foreign` FOREIGN KEY (`updated_by`) REFERENCES `users` (`id`) ON DELETE SET NULL,
  CONSTRAINT `employees_user_id_foreign` FOREIGN KEY (`user_id`) REFERENCES `users` (`id`) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `extra_employees`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `extra_employees` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `nama` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL,
  `kode` varchar(50) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `nik` varchar(30) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `nik_tku` varchar(50) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `account` varchar(50) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `status_ptkp` varchar(15) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `gender` varchar(1) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `komponen_gaji` longtext CHARACTER SET utf8mb4 COLLATE utf8mb4_bin COMMENT 'JSON: gaji_pokok, premi, tj_mk, tunjangan, ttl_bpjs, ttl_pph, total_gaji, cashbon, total_terima',
  `created_by` bigint unsigned DEFAULT NULL,
  `updated_by` bigint unsigned DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `extra_employees_uuid_unique` (`uuid`),
  UNIQUE KEY `extra_employees_kode_unique` (`kode`),
  KEY `extra_employees_created_by_foreign` (`created_by`),
  KEY `extra_employees_updated_by_foreign` (`updated_by`),
  CONSTRAINT `extra_employees_created_by_foreign` FOREIGN KEY (`created_by`) REFERENCES `users` (`id`) ON DELETE SET NULL,
  CONSTRAINT `extra_employees_updated_by_foreign` FOREIGN KEY (`updated_by`) REFERENCES `users` (`id`) ON DELETE SET NULL,
  CONSTRAINT `extra_employees_chk_1` CHECK (json_valid(`komponen_gaji`))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `failed_jobs`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `failed_jobs` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `connection` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `queue` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `payload` longtext COLLATE utf8mb4_unicode_ci NOT NULL,
  `exception` longtext COLLATE utf8mb4_unicode_ci NOT NULL,
  `failed_at` timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `failed_jobs_uuid_unique` (`uuid`),
  KEY `failed_jobs_connection_queue_failed_at_index` (`connection`,`queue`,`failed_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `instances`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `instances` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `code` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `name` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `branch_name` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `slug` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `domain` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `database_name` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `is_active` tinyint(1) NOT NULL DEFAULT '1',
  `address` text COLLATE utf8mb4_unicode_ci,
  `phone` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `email` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `password` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `settings` longtext CHARACTER SET utf8mb4 COLLATE utf8mb4_bin,
  `deleted_at` timestamp NULL DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `instances_uuid_unique` (`uuid`),
  UNIQUE KEY `instances_code_unique` (`code`),
  UNIQUE KEY `instances_slug_unique` (`slug`),
  CONSTRAINT `instances_chk_1` CHECK (json_valid(`settings`))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `job_batches`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `job_batches` (
  `id` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `name` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `total_jobs` int NOT NULL,
  `pending_jobs` int NOT NULL,
  `failed_jobs` int NOT NULL,
  `failed_job_ids` longtext COLLATE utf8mb4_unicode_ci NOT NULL,
  `options` mediumtext COLLATE utf8mb4_unicode_ci,
  `cancelled_at` int DEFAULT NULL,
  `created_at` int NOT NULL,
  `finished_at` int DEFAULT NULL,
  PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `jobs`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `jobs` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `queue` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `payload` longtext COLLATE utf8mb4_unicode_ci NOT NULL,
  `attempts` smallint unsigned NOT NULL,
  `reserved_at` int unsigned DEFAULT NULL,
  `available_at` int unsigned NOT NULL,
  `created_at` int unsigned NOT NULL,
  PRIMARY KEY (`id`),
  KEY `jobs_queue_index` (`queue`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `karyawan_titipan`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `karyawan_titipan` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `nama` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL,
  `employee_code` varchar(50) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `start_date` date DEFAULT NULL,
  `end_date` date DEFAULT NULL,
  `status` enum('aktif','nonaktif') COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'aktif',
  `component` longtext CHARACTER SET utf8mb4 COLLATE utf8mb4_bin COMMENT 'Komponen data tambahan (JSON)',
  `created_by` bigint unsigned DEFAULT NULL,
  `updated_by` bigint unsigned DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `deleted_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `karyawan_titipan_uuid_unique` (`uuid`),
  UNIQUE KEY `karyawan_titipan_employee_code_unique` (`employee_code`),
  KEY `karyawan_titipan_created_by_foreign` (`created_by`),
  KEY `karyawan_titipan_updated_by_foreign` (`updated_by`),
  KEY `karyawan_titipan_status_index` (`status`),
  KEY `karyawan_titipan_start_date_end_date_index` (`start_date`,`end_date`),
  CONSTRAINT `karyawan_titipan_created_by_foreign` FOREIGN KEY (`created_by`) REFERENCES `users` (`id`) ON DELETE SET NULL,
  CONSTRAINT `karyawan_titipan_updated_by_foreign` FOREIGN KEY (`updated_by`) REFERENCES `users` (`id`) ON DELETE SET NULL,
  CONSTRAINT `karyawan_titipan_chk_1` CHECK (json_valid(`component`))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `karyawan_titipan_rosters`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `karyawan_titipan_rosters` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `karyawan_titipan_id` bigint unsigned NOT NULL,
  `date` date NOT NULL,
  `status` enum('H','A','C','I','S','Off','-') COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'H',
  `created_by` bigint unsigned DEFAULT NULL,
  `updated_by` bigint unsigned DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `kt_roster_unique` (`karyawan_titipan_id`,`date`),
  UNIQUE KEY `karyawan_titipan_rosters_uuid_unique` (`uuid`),
  KEY `karyawan_titipan_rosters_created_by_foreign` (`created_by`),
  KEY `karyawan_titipan_rosters_updated_by_foreign` (`updated_by`),
  KEY `karyawan_titipan_rosters_date_index` (`date`),
  KEY `karyawan_titipan_rosters_karyawan_titipan_id_date_index` (`karyawan_titipan_id`,`date`),
  CONSTRAINT `karyawan_titipan_rosters_created_by_foreign` FOREIGN KEY (`created_by`) REFERENCES `users` (`id`) ON DELETE SET NULL,
  CONSTRAINT `karyawan_titipan_rosters_karyawan_titipan_id_foreign` FOREIGN KEY (`karyawan_titipan_id`) REFERENCES `karyawan_titipan` (`id`) ON DELETE CASCADE,
  CONSTRAINT `karyawan_titipan_rosters_updated_by_foreign` FOREIGN KEY (`updated_by`) REFERENCES `users` (`id`) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `kasbon_installments`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `kasbon_installments` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `kasbon_request_id` bigint unsigned NOT NULL,
  `pay_period_id` bigint unsigned DEFAULT NULL,
  `installment_number` int NOT NULL COMMENT 'Cicilan ke-1, 2, 3, ...',
  `amount` decimal(15,2) NOT NULL COMMENT 'Nominal cicilan',
  `status` enum('pending','paid') COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'pending',
  `paid_at` timestamp NULL DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `kasbon_installments_uuid_unique` (`uuid`),
  KEY `kasbon_installments_kasbon_request_id_foreign` (`kasbon_request_id`),
  KEY `kasbon_installments_pay_period_id_foreign` (`pay_period_id`),
  CONSTRAINT `kasbon_installments_kasbon_request_id_foreign` FOREIGN KEY (`kasbon_request_id`) REFERENCES `kasbon_requests` (`id`) ON DELETE CASCADE,
  CONSTRAINT `kasbon_installments_pay_period_id_foreign` FOREIGN KEY (`pay_period_id`) REFERENCES `pay_periods` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `kasbon_requests`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `kasbon_requests` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `employee_id` bigint unsigned NOT NULL,
  `amount` decimal(15,2) NOT NULL COMMENT 'Nominal pengajuan kasbon',
  `tenor` int NOT NULL DEFAULT '1' COMMENT 'Jumlah bulan cicilan',
  `reason` text COLLATE utf8mb4_unicode_ci COMMENT 'Alasan pengajuan',
  `status` enum('pending','approved','rejected','disbursed','completed') COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'pending',
  `approved_by` bigint unsigned DEFAULT NULL,
  `approved_at` timestamp NULL DEFAULT NULL,
  `disbursed_at` timestamp NULL DEFAULT NULL COMMENT 'Tanggal pencairan',
  `remaining_amount` decimal(15,2) NOT NULL DEFAULT '0.00' COMMENT 'Sisa yang belum dilunasi',
  `notes` text COLLATE utf8mb4_unicode_ci COMMENT 'Catatan internal',
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `deleted_at` timestamp NULL DEFAULT NULL,
  `created_by` bigint unsigned DEFAULT NULL,
  `updated_by` bigint unsigned DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `kasbon_requests_uuid_unique` (`uuid`),
  KEY `kasbon_requests_employee_id_foreign` (`employee_id`),
  KEY `kasbon_requests_approved_by_foreign` (`approved_by`),
  KEY `kasbon_requests_created_by_foreign` (`created_by`),
  KEY `kasbon_requests_updated_by_foreign` (`updated_by`),
  CONSTRAINT `kasbon_requests_approved_by_foreign` FOREIGN KEY (`approved_by`) REFERENCES `users` (`id`),
  CONSTRAINT `kasbon_requests_created_by_foreign` FOREIGN KEY (`created_by`) REFERENCES `users` (`id`),
  CONSTRAINT `kasbon_requests_employee_id_foreign` FOREIGN KEY (`employee_id`) REFERENCES `employees` (`id`),
  CONSTRAINT `kasbon_requests_updated_by_foreign` FOREIGN KEY (`updated_by`) REFERENCES `users` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `konstanta`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `konstanta` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `grup` varchar(50) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT 'employment_status, change_reason, dst.',
  `kode` varchar(50) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT 'Nilai yang ditulis ke tabel lain',
  `parent_kode` varchar(50) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `label` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT 'Tulisan yang dilihat user',
  `urutan` int NOT NULL DEFAULT '0' COMMENT 'Urutan tampil di dropdown',
  `warna` varchar(20) COLLATE utf8mb4_unicode_ci DEFAULT NULL COMMENT 'Varian Badge.vue',
  `is_active` tinyint(1) NOT NULL DEFAULT '1',
  `created_by` int DEFAULT NULL,
  `updated_by` int DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `konstanta_grup_kode_unique` (`grup`,`kode`),
  UNIQUE KEY `konstanta_uuid_unique` (`uuid`),
  KEY `konstanta_grup_urutan_index` (`grup`,`urutan`),
  KEY `konstanta_grup_parent_kode_index` (`grup`,`parent_kode`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `leave_change_requests`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `leave_change_requests` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `leave_request_id` bigint unsigned NOT NULL,
  `new_start_date` date NOT NULL,
  `new_end_date` date NOT NULL,
  `new_days_requested` decimal(8,2) NOT NULL DEFAULT '0.00' COMMENT 'Hari yang dipotong dari kuota setelah perubahan',
  `new_days_calendar` decimal(8,2) NOT NULL DEFAULT '0.00',
  `new_days_working` decimal(8,2) NOT NULL DEFAULT '0.00',
  `reason` text COLLATE utf8mb4_unicode_ci,
  `status` enum('pending','approved','rejected','cancelled') COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'pending',
  `rejection_reason` text COLLATE utf8mb4_unicode_ci,
  `approved_by` bigint unsigned DEFAULT NULL,
  `approved_at` timestamp NULL DEFAULT NULL,
  `created_by` bigint unsigned DEFAULT NULL,
  `updated_by` bigint unsigned DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `leave_change_requests_uuid_unique` (`uuid`),
  KEY `leave_change_requests_leave_request_id_foreign` (`leave_request_id`),
  KEY `leave_change_requests_approved_by_foreign` (`approved_by`),
  KEY `leave_change_requests_created_by_foreign` (`created_by`),
  KEY `leave_change_requests_updated_by_foreign` (`updated_by`),
  CONSTRAINT `leave_change_requests_approved_by_foreign` FOREIGN KEY (`approved_by`) REFERENCES `users` (`id`) ON DELETE SET NULL,
  CONSTRAINT `leave_change_requests_created_by_foreign` FOREIGN KEY (`created_by`) REFERENCES `users` (`id`) ON DELETE SET NULL,
  CONSTRAINT `leave_change_requests_leave_request_id_foreign` FOREIGN KEY (`leave_request_id`) REFERENCES `leave_requests` (`id`) ON DELETE CASCADE,
  CONSTRAINT `leave_change_requests_updated_by_foreign` FOREIGN KEY (`updated_by`) REFERENCES `users` (`id`) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `leave_documents`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `leave_documents` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `leave_request_id` bigint unsigned NOT NULL,
  `title` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `file_path` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `file_name` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `file_size` varchar(20) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `mime_type` varchar(100) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `notes` text COLLATE utf8mb4_unicode_ci,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `deleted_at` timestamp NULL DEFAULT NULL,
  `created_by` bigint unsigned DEFAULT NULL,
  `updated_by` bigint unsigned DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `leave_documents_uuid_unique` (`uuid`),
  KEY `leave_documents_leave_request_id_foreign` (`leave_request_id`),
  KEY `leave_documents_created_by_foreign` (`created_by`),
  KEY `leave_documents_updated_by_foreign` (`updated_by`),
  CONSTRAINT `leave_documents_created_by_foreign` FOREIGN KEY (`created_by`) REFERENCES `users` (`id`),
  CONSTRAINT `leave_documents_leave_request_id_foreign` FOREIGN KEY (`leave_request_id`) REFERENCES `leave_requests` (`id`) ON DELETE CASCADE,
  CONSTRAINT `leave_documents_updated_by_foreign` FOREIGN KEY (`updated_by`) REFERENCES `users` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `leave_periods`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `leave_periods` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `name` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `start_date` date NOT NULL,
  `end_date` date NOT NULL,
  `is_carry_forward` tinyint(1) NOT NULL DEFAULT '0',
  `status` enum('active','recap','closed') COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'active',
  `is_generated` tinyint(1) NOT NULL DEFAULT '0',
  `closed_at` timestamp NULL DEFAULT NULL,
  `closed_by` bigint unsigned DEFAULT NULL,
  `recap_notes` text COLLATE utf8mb4_unicode_ci,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `deleted_at` timestamp NULL DEFAULT NULL,
  `created_by` bigint unsigned DEFAULT NULL,
  `updated_by` bigint unsigned DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `leave_periods_uuid_unique` (`uuid`),
  KEY `leave_periods_created_by_foreign` (`created_by`),
  KEY `leave_periods_updated_by_foreign` (`updated_by`),
  KEY `ix_leave_periods_status_start` (`status`,`start_date`),
  KEY `leave_periods_closed_by_foreign` (`closed_by`),
  CONSTRAINT `leave_periods_closed_by_foreign` FOREIGN KEY (`closed_by`) REFERENCES `users` (`id`),
  CONSTRAINT `leave_periods_created_by_foreign` FOREIGN KEY (`created_by`) REFERENCES `users` (`id`),
  CONSTRAINT `leave_periods_updated_by_foreign` FOREIGN KEY (`updated_by`) REFERENCES `users` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `leave_policies`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `leave_policies` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `scope_type` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'instance',
  `scope_id` bigint unsigned DEFAULT NULL,
  `effective_date` date DEFAULT NULL,
  `end_date` date DEFAULT NULL,
  `version` int unsigned NOT NULL DEFAULT '1',
  `leave_type_id` bigint unsigned NOT NULL,
  `name` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `description` text COLLATE utf8mb4_unicode_ci,
  `max_carry_forward_days` int DEFAULT NULL,
  `carry_forward_expiry_months` int DEFAULT NULL,
  `encashment_enabled` tinyint(1) NOT NULL DEFAULT '0',
  `encashment_max_days` int DEFAULT NULL,
  `allow_negative_balance` tinyint(1) NOT NULL DEFAULT '0',
  `is_active` tinyint(1) NOT NULL DEFAULT '1',
  `sort_order` int NOT NULL DEFAULT '0',
  `entitlement_days` decimal(8,2) NOT NULL DEFAULT '0.00',
  `accrual_method` enum('annual_full','prorata','monthly') COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'annual_full',
  `accrual_days_per_month` decimal(5,2) DEFAULT NULL,
  `min_service_months` int NOT NULL DEFAULT '0',
  `carry_forward_mode` enum('none','all','limited') COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'none',
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `deleted_at` timestamp NULL DEFAULT NULL,
  `created_by` bigint unsigned DEFAULT NULL,
  `updated_by` bigint unsigned DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `leave_policies_uuid_unique` (`uuid`),
  KEY `leave_policies_leave_type_id_foreign` (`leave_type_id`),
  KEY `leave_policies_created_by_foreign` (`created_by`),
  KEY `leave_policies_updated_by_foreign` (`updated_by`),
  CONSTRAINT `leave_policies_created_by_foreign` FOREIGN KEY (`created_by`) REFERENCES `users` (`id`),
  CONSTRAINT `leave_policies_leave_type_id_foreign` FOREIGN KEY (`leave_type_id`) REFERENCES `leave_types` (`id`) ON DELETE CASCADE,
  CONSTRAINT `leave_policies_updated_by_foreign` FOREIGN KEY (`updated_by`) REFERENCES `users` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `leave_request_days`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `leave_request_days` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `leave_request_id` bigint unsigned NOT NULL,
  `employee_id` bigint unsigned NOT NULL,
  `date` date NOT NULL,
  `portion` decimal(3,2) NOT NULL DEFAULT '1.00',
  `is_working_day` tinyint(1) NOT NULL DEFAULT '1',
  `day_source` varchar(20) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `note` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `created_by` bigint unsigned DEFAULT NULL,
  `updated_by` bigint unsigned DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uq_leave_day_employee_date` (`employee_id`,`date`),
  UNIQUE KEY `leave_request_days_uuid_unique` (`uuid`),
  KEY `leave_request_days_created_by_foreign` (`created_by`),
  KEY `leave_request_days_updated_by_foreign` (`updated_by`),
  KEY `leave_request_days_leave_request_id_date_index` (`leave_request_id`,`date`),
  CONSTRAINT `leave_request_days_created_by_foreign` FOREIGN KEY (`created_by`) REFERENCES `users` (`id`),
  CONSTRAINT `leave_request_days_employee_id_foreign` FOREIGN KEY (`employee_id`) REFERENCES `employees` (`id`),
  CONSTRAINT `leave_request_days_leave_request_id_foreign` FOREIGN KEY (`leave_request_id`) REFERENCES `leave_requests` (`id`) ON DELETE CASCADE,
  CONSTRAINT `leave_request_days_updated_by_foreign` FOREIGN KEY (`updated_by`) REFERENCES `users` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `leave_requests`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `leave_requests` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `employee_id` bigint unsigned NOT NULL,
  `leave_type_id` bigint unsigned NOT NULL,
  `leave_period_id` bigint unsigned DEFAULT NULL,
  `start_date` date NOT NULL,
  `end_date` date NOT NULL,
  `tanggal_transaksi` date DEFAULT NULL,
  `days_requested` decimal(8,2) NOT NULL DEFAULT '0.00' COMMENT 'Hari yang dipotong dari kuota (mengikuti day_count_basis)',
  `days_calendar` decimal(8,2) NOT NULL DEFAULT '0.00' COMMENT 'Panjang rentang tanggal',
  `days_working` decimal(8,2) NOT NULL DEFAULT '0.00' COMMENT 'Hari kerja di dalam rentang',
  `day_count_basis` varchar(10) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'working',
  `sisa_cuti` decimal(8,2) DEFAULT NULL COMMENT 'Saldo sesudah pengajuan ini disetujui — snapshot, bukan sumber kebenaran',
  `reason` text COLLATE utf8mb4_unicode_ci,
  `note` longtext CHARACTER SET utf8mb4 COLLATE utf8mb4_bin,
  `document_number` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `status` enum('pending','approved','rejected','cancelled') COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'pending',
  `approved_by` bigint unsigned DEFAULT NULL,
  `approved_at` timestamp NULL DEFAULT NULL,
  `rejection_reason` text COLLATE utf8mb4_unicode_ci,
  `cancelled_by` bigint unsigned DEFAULT NULL,
  `cancelled_at` timestamp NULL DEFAULT NULL,
  `submitted_at` timestamp NULL DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `deleted_at` timestamp NULL DEFAULT NULL,
  `created_by` bigint unsigned DEFAULT NULL,
  `updated_by` bigint unsigned DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `leave_requests_uuid_unique` (`uuid`),
  KEY `leave_requests_leave_type_id_foreign` (`leave_type_id`),
  KEY `leave_requests_approved_by_foreign` (`approved_by`),
  KEY `leave_requests_created_by_foreign` (`created_by`),
  KEY `leave_requests_updated_by_foreign` (`updated_by`),
  KEY `leave_requests_tanggal_transaksi_index` (`tanggal_transaksi`),
  KEY `ix_leave_requests_period_status` (`leave_period_id`,`status`),
  KEY `ix_leave_requests_employee_status` (`employee_id`,`status`),
  KEY `leave_requests_cancelled_by_foreign` (`cancelled_by`),
  CONSTRAINT `leave_requests_approved_by_foreign` FOREIGN KEY (`approved_by`) REFERENCES `users` (`id`),
  CONSTRAINT `leave_requests_cancelled_by_foreign` FOREIGN KEY (`cancelled_by`) REFERENCES `users` (`id`),
  CONSTRAINT `leave_requests_created_by_foreign` FOREIGN KEY (`created_by`) REFERENCES `users` (`id`),
  CONSTRAINT `leave_requests_employee_id_foreign` FOREIGN KEY (`employee_id`) REFERENCES `employees` (`id`),
  CONSTRAINT `leave_requests_leave_period_id_foreign` FOREIGN KEY (`leave_period_id`) REFERENCES `leave_periods` (`id`),
  CONSTRAINT `leave_requests_leave_type_id_foreign` FOREIGN KEY (`leave_type_id`) REFERENCES `leave_types` (`id`),
  CONSTRAINT `leave_requests_updated_by_foreign` FOREIGN KEY (`updated_by`) REFERENCES `users` (`id`),
  CONSTRAINT `leave_requests_chk_1` CHECK (json_valid(`note`))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `leave_types`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `leave_types` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `code` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `name` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `category` enum('leave','permit','sick','special') COLLATE utf8mb4_unicode_ci NOT NULL,
  `balance_type` enum('decrement','increment','none') COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'decrement',
  `is_paid` tinyint(1) NOT NULL DEFAULT '1',
  `affects_daily_worker` tinyint(1) NOT NULL DEFAULT '1',
  `affects_monthly_worker` tinyint(1) NOT NULL DEFAULT '1',
  `requires_attachment` tinyint(1) NOT NULL DEFAULT '0',
  `attachment_hint` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `day_count_basis` enum('working','calendar') COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'working',
  `color_hex` varchar(7) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `is_active` tinyint(1) NOT NULL DEFAULT '1',
  `sort_order` int NOT NULL DEFAULT '0',
  `max_days` decimal(8,2) DEFAULT NULL COMMENT 'Plafon hari per periode cuti; null = tanpa plafon',
  `max_consecutive_days` decimal(8,2) DEFAULT NULL COMMENT 'Batas hari berurutan dalam satu pengajuan',
  `min_notice_days` int NOT NULL DEFAULT '0',
  `min_service_months` int NOT NULL DEFAULT '0',
  `applicable_gender` enum('all','male','female') COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'all',
  `allow_half_day` tinyint(1) NOT NULL DEFAULT '0',
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `deleted_at` timestamp NULL DEFAULT NULL,
  `created_by` bigint unsigned DEFAULT NULL,
  `updated_by` bigint unsigned DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `leave_types_code_unique` (`code`),
  UNIQUE KEY `leave_types_uuid_unique` (`uuid`),
  KEY `leave_types_created_by_foreign` (`created_by`),
  KEY `leave_types_updated_by_foreign` (`updated_by`),
  CONSTRAINT `leave_types_created_by_foreign` FOREIGN KEY (`created_by`) REFERENCES `users` (`id`),
  CONSTRAINT `leave_types_updated_by_foreign` FOREIGN KEY (`updated_by`) REFERENCES `users` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `migrations`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `migrations` (
  `id` int unsigned NOT NULL AUTO_INCREMENT,
  `migration` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `batch` int NOT NULL,
  PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `model_has_permissions`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `model_has_permissions` (
  `permission_id` bigint unsigned NOT NULL,
  `model_type` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `model_id` bigint unsigned NOT NULL,
  PRIMARY KEY (`permission_id`,`model_id`,`model_type`),
  KEY `model_has_permissions_model_id_model_type_index` (`model_id`,`model_type`),
  CONSTRAINT `model_has_permissions_permission_id_foreign` FOREIGN KEY (`permission_id`) REFERENCES `permissions` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `model_has_roles`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `model_has_roles` (
  `role_id` bigint unsigned NOT NULL,
  `model_type` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `model_id` bigint unsigned NOT NULL,
  PRIMARY KEY (`role_id`,`model_id`,`model_type`),
  KEY `model_has_roles_model_id_model_type_index` (`model_id`,`model_type`),
  CONSTRAINT `model_has_roles_role_id_foreign` FOREIGN KEY (`role_id`) REFERENCES `roles` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `non_employee_incomes`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `non_employee_incomes` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `non_employee_id` bigint unsigned NOT NULL,
  `pay_period_id` bigint unsigned NOT NULL,
  `work_base_id` bigint unsigned DEFAULT NULL,
  `period_year` smallint NOT NULL,
  `period_month` tinyint NOT NULL,
  `category` enum('freelance','intern','komisaris') COLLATE utf8mb4_unicode_ci NOT NULL,
  `calc_method` enum('bukan_pegawai','ter_bulanan','ter_harian','bebas') COLLATE utf8mb4_unicode_ci NOT NULL,
  `pph_config_id` bigint unsigned DEFAULT NULL,
  `npwp` varchar(50) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `has_npwp` tinyint(1) NOT NULL DEFAULT '0',
  `ptkp_status` varchar(10) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `honorarium` decimal(15,2) NOT NULL DEFAULT '0.00',
  `tunjangan` decimal(15,2) NOT NULL DEFAULT '0.00',
  `lain_lain` decimal(15,2) NOT NULL DEFAULT '0.00',
  `gross_income` decimal(15,2) NOT NULL DEFAULT '0.00',
  `hari_kerja` smallint NOT NULL DEFAULT '0',
  `dpp_percent` decimal(5,2) NOT NULL DEFAULT '0.00',
  `dpp` decimal(15,2) NOT NULL DEFAULT '0.00',
  `ter_category` varchar(2) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `tax_rate` decimal(8,4) NOT NULL DEFAULT '0.0000',
  `pph_amount` decimal(15,2) NOT NULL DEFAULT '0.00',
  `is_dtp` tinyint(1) NOT NULL DEFAULT '0',
  `pph_deducted` decimal(15,2) NOT NULL DEFAULT '0.00',
  `net_income` decimal(15,2) NOT NULL DEFAULT '0.00',
  `payment_date` date DEFAULT NULL,
  `reference_no` varchar(100) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `notes` text COLLATE utf8mb4_unicode_ci,
  `created_by` bigint unsigned DEFAULT NULL,
  `updated_by` bigint unsigned DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `deleted_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uq_non_employee_incomes_uuid` (`uuid`),
  KEY `idx_nei_masa` (`period_year`,`period_month`,`work_base_id`),
  KEY `idx_nei_period` (`pay_period_id`,`work_base_id`),
  KEY `idx_nei_employee` (`non_employee_id`,`period_year`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `non_employees`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `non_employees` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `code` varchar(30) COLLATE utf8mb4_unicode_ci NOT NULL,
  `name` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL,
  `category` enum('freelance','intern','komisaris') COLLATE utf8mb4_unicode_ci NOT NULL,
  `calc_method` enum('bukan_pegawai','ter_bulanan','ter_harian','bebas') COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'bukan_pegawai',
  `nik` varchar(16) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `npwp` varchar(50) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `has_npwp` tinyint(1) NOT NULL DEFAULT '0',
  `ptkp_status` varchar(10) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `gender` char(1) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `work_base_id` bigint unsigned DEFAULT NULL,
  `position_title` varchar(150) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `contract_start` date DEFAULT NULL,
  `contract_end` date DEFAULT NULL,
  `bank_name` varchar(100) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `bank_account_number` varchar(100) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `bank_account_name` varchar(200) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `email` varchar(200) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `phone` varchar(50) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `address` text COLLATE utf8mb4_unicode_ci,
  `is_active` tinyint(1) NOT NULL DEFAULT '1',
  `notes` text COLLATE utf8mb4_unicode_ci,
  `created_by` bigint unsigned DEFAULT NULL,
  `updated_by` bigint unsigned DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `deleted_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uq_non_employees_uuid` (`uuid`),
  UNIQUE KEY `uq_non_employees_code` (`code`),
  KEY `idx_non_employees_work_base` (`work_base_id`),
  KEY `idx_non_employees_category` (`category`),
  KEY `idx_non_employees_nik` (`nik`),
  KEY `idx_non_employees_npwp` (`npwp`),
  KEY `idx_non_employees_active` (`is_active`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `notifications`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `notifications` (
  `id` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `type` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `notifiable_type` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `notifiable_id` bigint unsigned NOT NULL,
  `data` text COLLATE utf8mb4_unicode_ci NOT NULL,
  `read_at` timestamp NULL DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  KEY `notifications_notifiable_type_notifiable_id_index` (`notifiable_type`,`notifiable_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `overtime_rule_details`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `overtime_rule_details` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `overtime_rule_id` bigint unsigned NOT NULL,
  `hour` int NOT NULL,
  `multiplier` decimal(8,2) NOT NULL,
  `created_by` bigint unsigned DEFAULT NULL,
  `updated_by` bigint unsigned DEFAULT NULL,
  `synced_at` timestamp NULL DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `overtime_rule_details_uuid_unique` (`uuid`),
  KEY `overtime_rule_details_overtime_rule_id_foreign` (`overtime_rule_id`),
  KEY `overtime_rule_details_created_by_foreign` (`created_by`),
  KEY `overtime_rule_details_updated_by_foreign` (`updated_by`),
  CONSTRAINT `overtime_rule_details_created_by_foreign` FOREIGN KEY (`created_by`) REFERENCES `users` (`id`),
  CONSTRAINT `overtime_rule_details_overtime_rule_id_foreign` FOREIGN KEY (`overtime_rule_id`) REFERENCES `overtime_rules` (`id`) ON DELETE CASCADE,
  CONSTRAINT `overtime_rule_details_updated_by_foreign` FOREIGN KEY (`updated_by`) REFERENCES `users` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `overtime_rules`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `overtime_rules` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `code` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `name` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `is_active` tinyint(1) NOT NULL DEFAULT '1',
  `is_holiday` tinyint(1) NOT NULL DEFAULT '0',
  `is_saturday` tinyint(1) NOT NULL DEFAULT '0',
  `work_pattern_id` bigint unsigned DEFAULT NULL,
  `description` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `created_by` bigint unsigned DEFAULT NULL,
  `updated_by` bigint unsigned DEFAULT NULL,
  `synced_at` timestamp NULL DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `deleted_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `overtime_rules_uuid_unique` (`uuid`),
  UNIQUE KEY `overtime_rules_code_unique` (`code`),
  KEY `overtime_rules_created_by_foreign` (`created_by`),
  KEY `overtime_rules_updated_by_foreign` (`updated_by`),
  CONSTRAINT `overtime_rules_created_by_foreign` FOREIGN KEY (`created_by`) REFERENCES `users` (`id`),
  CONSTRAINT `overtime_rules_updated_by_foreign` FOREIGN KEY (`updated_by`) REFERENCES `users` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `page_settings`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `page_settings` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `scope_type` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'instance',
  `scope_id` bigint unsigned DEFAULT NULL,
  `effective_date` date DEFAULT NULL,
  `end_date` date DEFAULT NULL,
  `version` int unsigned NOT NULL DEFAULT '1',
  `page_key` varchar(150) COLLATE utf8mb4_unicode_ci NOT NULL,
  `settings` longtext CHARACTER SET utf8mb4 COLLATE utf8mb4_bin,
  `updated_by` bigint unsigned DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `deleted_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `page_settings_uuid_unique` (`uuid`),
  UNIQUE KEY `page_settings_page_key_unique` (`page_key`),
  KEY `page_settings_updated_by_foreign` (`updated_by`),
  CONSTRAINT `page_settings_updated_by_foreign` FOREIGN KEY (`updated_by`) REFERENCES `users` (`id`) ON DELETE SET NULL,
  CONSTRAINT `page_settings_chk_1` CHECK (json_valid(`settings`))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `password_reset_tokens`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `password_reset_tokens` (
  `email` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `token` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`email`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `pay_periods`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `pay_periods` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `name` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `period_year` smallint NOT NULL,
  `period_month` tinyint NOT NULL,
  `status` enum('active','inactive') COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'active',
  `start_date` date DEFAULT NULL,
  `end_date` date DEFAULT NULL,
  `tanggal_penggajian` date DEFAULT NULL,
  `is_split` tinyint(1) NOT NULL DEFAULT '0',
  `system_setting_id` bigint unsigned DEFAULT NULL,
  `created_by` bigint unsigned DEFAULT NULL,
  `updated_by` bigint unsigned DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `deleted_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `pay_periods_period_year_period_month_unique` (`period_year`,`period_month`),
  UNIQUE KEY `pay_periods_uuid_unique` (`uuid`),
  KEY `pay_periods_system_setting_id_foreign` (`system_setting_id`),
  KEY `pay_periods_created_by_foreign` (`created_by`),
  KEY `pay_periods_updated_by_foreign` (`updated_by`),
  KEY `pay_periods_status_index` (`status`),
  CONSTRAINT `pay_periods_created_by_foreign` FOREIGN KEY (`created_by`) REFERENCES `users` (`id`) ON DELETE SET NULL,
  CONSTRAINT `pay_periods_system_setting_id_foreign` FOREIGN KEY (`system_setting_id`) REFERENCES `system_settings` (`id`) ON DELETE SET NULL,
  CONSTRAINT `pay_periods_updated_by_foreign` FOREIGN KEY (`updated_by`) REFERENCES `users` (`id`) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `pay_records`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `pay_records` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `pay_period_id` bigint unsigned NOT NULL,
  `employee_id` bigint unsigned NOT NULL,
  `att_record_id` bigint unsigned DEFAULT NULL,
  `segment` varchar(10) COLLATE utf8mb4_unicode_ci DEFAULT NULL COMMENT 'A/B/null — penanda split',
  `gaji_pokok` decimal(15,2) NOT NULL DEFAULT '0.00',
  `premi` decimal(15,2) NOT NULL DEFAULT '0.00',
  `insentif` decimal(15,2) NOT NULL DEFAULT '0.00',
  `tj_masa_kerja` decimal(15,2) NOT NULL DEFAULT '0.00',
  `tunjangan` decimal(15,2) NOT NULL DEFAULT '0.00',
  `hari_kerja` int NOT NULL DEFAULT '0',
  `deduct_day` decimal(8,2) NOT NULL DEFAULT '0.00',
  `lm` int NOT NULL DEFAULT '0' COMMENT 'display only',
  `lm_count` int NOT NULL DEFAULT '0',
  `lembur_count` int NOT NULL DEFAULT '0',
  `gaji` decimal(15,2) NOT NULL DEFAULT '0.00',
  `upah_lembur` decimal(15,2) NOT NULL DEFAULT '0.00',
  `premi_hadir` decimal(15,2) NOT NULL DEFAULT '0.00',
  `revisi` decimal(15,2) NOT NULL DEFAULT '0.00',
  `gaji_kotor` decimal(15,2) NOT NULL DEFAULT '0.00',
  `bpjs_tk` decimal(15,2) NOT NULL DEFAULT '0.00',
  `bpjs_ks` decimal(15,2) NOT NULL DEFAULT '0.00',
  `bpjs_pen` decimal(15,2) NOT NULL DEFAULT '0.00',
  `pph` decimal(15,2) NOT NULL DEFAULT '0.00',
  `cashbon` decimal(15,2) NOT NULL DEFAULT '0.00',
  `pot_kehadiran` decimal(15,2) NOT NULL DEFAULT '0.00',
  `pblt` decimal(15,2) NOT NULL DEFAULT '0.00',
  `potongan_lain` decimal(15,2) NOT NULL DEFAULT '0.00',
  `gaji_bersih` decimal(15,2) NOT NULL DEFAULT '0.00',
  `status` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'draft',
  `notes` text COLLATE utf8mb4_unicode_ci,
  `config_snapshot` longtext CHARACTER SET utf8mb4 COLLATE utf8mb4_bin,
  `locked_at` timestamp NULL DEFAULT NULL,
  `paid_at` timestamp NULL DEFAULT NULL,
  `created_by` bigint unsigned DEFAULT NULL,
  `updated_by` bigint unsigned DEFAULT NULL,
  `synced_at` timestamp NULL DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `deleted_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `pay_records_uuid_unique` (`uuid`),
  UNIQUE KEY `pay_records_unique` (`employee_id`,`pay_period_id`,`segment`),
  KEY `pay_records_pay_period_id_foreign` (`pay_period_id`),
  KEY `pay_records_att_record_id_foreign` (`att_record_id`),
  KEY `pay_records_created_by_foreign` (`created_by`),
  KEY `pay_records_updated_by_foreign` (`updated_by`),
  CONSTRAINT `pay_records_att_record_id_foreign` FOREIGN KEY (`att_record_id`) REFERENCES `att_records` (`id`) ON DELETE SET NULL,
  CONSTRAINT `pay_records_created_by_foreign` FOREIGN KEY (`created_by`) REFERENCES `users` (`id`) ON DELETE SET NULL,
  CONSTRAINT `pay_records_employee_id_foreign` FOREIGN KEY (`employee_id`) REFERENCES `employees` (`id`) ON DELETE CASCADE,
  CONSTRAINT `pay_records_pay_period_id_foreign` FOREIGN KEY (`pay_period_id`) REFERENCES `pay_periods` (`id`) ON DELETE CASCADE,
  CONSTRAINT `pay_records_updated_by_foreign` FOREIGN KEY (`updated_by`) REFERENCES `users` (`id`) ON DELETE SET NULL,
  CONSTRAINT `pay_records_chk_1` CHECK (json_valid(`config_snapshot`))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `payroll_configs`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `payroll_configs` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `scope_type` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'instance',
  `scope_id` bigint unsigned DEFAULT NULL,
  `effective_date` date DEFAULT NULL,
  `end_date` date DEFAULT NULL,
  `version` int unsigned NOT NULL DEFAULT '1',
  `config_type` varchar(50) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT 'Slug unik: gaji_karyawan, thr, dll',
  `config` longtext CHARACTER SET utf8mb4 COLLATE utf8mb4_bin COMMENT 'Pengaturan spesifik per tipe',
  `updated_by` bigint unsigned DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `payroll_configs_uuid_unique` (`uuid`),
  UNIQUE KEY `payroll_configs_config_type_unique` (`config_type`),
  KEY `payroll_configs_updated_by_foreign` (`updated_by`),
  CONSTRAINT `payroll_configs_updated_by_foreign` FOREIGN KEY (`updated_by`) REFERENCES `users` (`id`) ON DELETE SET NULL,
  CONSTRAINT `payroll_configs_chk_1` CHECK (json_valid(`config`))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `permission_scopes`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `permission_scopes` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `subject_type` varchar(16) COLLATE utf8mb4_unicode_ci NOT NULL,
  `subject_id` bigint unsigned NOT NULL,
  `resource` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL,
  `scope` tinyint unsigned NOT NULL DEFAULT '0',
  `created_at` datetime DEFAULT NULL,
  `updated_at` datetime DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `permission_scopes_subject_resource_unique` (`subject_type`,`subject_id`,`resource`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `permissions`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `permissions` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `name` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `guard_name` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `group` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `label` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `resource` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `action` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `source` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'custom',
  `is_custom` tinyint(1) NOT NULL DEFAULT '0',
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `permissions_name_guard_name_unique` (`name`,`guard_name`),
  KEY `permissions_group_index` (`group`),
  KEY `permissions_resource_index` (`resource`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `personal_access_tokens`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `personal_access_tokens` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `tokenable_type` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `tokenable_id` bigint unsigned NOT NULL,
  `name` text COLLATE utf8mb4_unicode_ci NOT NULL,
  `token` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `abilities` text COLLATE utf8mb4_unicode_ci,
  `last_used_at` timestamp NULL DEFAULT NULL,
  `expires_at` timestamp NULL DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `personal_access_tokens_token_unique` (`token`),
  KEY `personal_access_tokens_tokenable_type_tokenable_id_index` (`tokenable_type`,`tokenable_id`),
  KEY `personal_access_tokens_expires_at_index` (`expires_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `positions`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `positions` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `department_id` bigint unsigned NOT NULL,
  `code` varchar(50) COLLATE utf8mb4_unicode_ci NOT NULL,
  `name` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL,
  `description` text COLLATE utf8mb4_unicode_ci,
  `job_grade` varchar(20) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `salary_grade_id` bigint unsigned DEFAULT NULL,
  `reports_to_position_id` bigint unsigned DEFAULT NULL,
  `is_managerial` tinyint(1) NOT NULL DEFAULT '0',
  `is_active` tinyint(1) NOT NULL DEFAULT '1',
  `max_incumbents` int NOT NULL DEFAULT '1',
  `requirements` text COLLATE utf8mb4_unicode_ci,
  `created_by` int DEFAULT NULL,
  `updated_by` int DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `deleted_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `positions_uuid_unique` (`uuid`),
  UNIQUE KEY `positions_code_unique` (`code`),
  KEY `positions_department_id_is_active_index` (`department_id`,`is_active`),
  KEY `positions_reports_to_position_id_index` (`reports_to_position_id`),
  CONSTRAINT `positions_department_id_foreign` FOREIGN KEY (`department_id`) REFERENCES `departments` (`id`),
  CONSTRAINT `positions_reports_to_position_id_foreign` FOREIGN KEY (`reports_to_position_id`) REFERENCES `positions` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `pph_configs`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `pph_configs` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `scope_type` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'instance',
  `scope_id` bigint unsigned DEFAULT NULL,
  `end_date` date DEFAULT NULL,
  `version` int unsigned NOT NULL DEFAULT '1',
  `effective_date` date NOT NULL,
  `is_active` tinyint(1) NOT NULL DEFAULT '1',
  `calculation_method` enum('ter','progressive') COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'ter',
  `pph_method` enum('gross','gross_up','net') COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'gross',
  `non_npwp_penalty` tinyint(1) NOT NULL DEFAULT '1',
  `non_npwp_multiplier` decimal(5,2) NOT NULL DEFAULT '1.20',
  `nik_as_npwp` tinyint(1) NOT NULL DEFAULT '1' COMMENT 'Jika ON, NIK otomatis dianggap NPWP (semua karyawan wajib pajak)',
  `is_dtp` tinyint(1) NOT NULL DEFAULT '0' COMMENT 'Jika ON, PPh 21 Ditanggung Pemerintah secara global',
  `description` text COLLATE utf8mb4_unicode_ci,
  `created_by` bigint unsigned DEFAULT NULL,
  `updated_by` bigint unsigned DEFAULT NULL,
  `synced_at` timestamp NULL DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `deleted_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `pph_configs_uuid_unique` (`uuid`),
  KEY `pph_configs_created_by_foreign` (`created_by`),
  KEY `pph_configs_updated_by_foreign` (`updated_by`),
  CONSTRAINT `pph_configs_created_by_foreign` FOREIGN KEY (`created_by`) REFERENCES `users` (`id`),
  CONSTRAINT `pph_configs_updated_by_foreign` FOREIGN KEY (`updated_by`) REFERENCES `users` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `progressive_rates`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `progressive_rates` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `pph_config_id` bigint unsigned NOT NULL,
  `min_income` decimal(15,2) NOT NULL,
  `max_income` decimal(15,2) DEFAULT NULL,
  `rate` decimal(5,2) NOT NULL,
  `description` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `sort_order` int NOT NULL DEFAULT '0',
  `created_by` bigint unsigned DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  KEY `progressive_rates_created_by_foreign` (`created_by`),
  KEY `progressive_rates_pph_config_id_min_income_index` (`pph_config_id`,`min_income`),
  CONSTRAINT `progressive_rates_created_by_foreign` FOREIGN KEY (`created_by`) REFERENCES `users` (`id`),
  CONSTRAINT `progressive_rates_pph_config_id_foreign` FOREIGN KEY (`pph_config_id`) REFERENCES `pph_configs` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `ptkp_rates`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `ptkp_rates` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `pph_config_id` bigint unsigned NOT NULL,
  `status_code` varchar(10) COLLATE utf8mb4_unicode_ci NOT NULL,
  `status_name` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `value` decimal(15,2) NOT NULL,
  `sort_order` int NOT NULL DEFAULT '0',
  `is_active` tinyint(1) NOT NULL DEFAULT '1',
  `created_by` bigint unsigned DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `ptkp_rates_pph_config_id_status_code_unique` (`pph_config_id`,`status_code`),
  KEY `ptkp_rates_created_by_foreign` (`created_by`),
  CONSTRAINT `ptkp_rates_created_by_foreign` FOREIGN KEY (`created_by`) REFERENCES `users` (`id`),
  CONSTRAINT `ptkp_rates_pph_config_id_foreign` FOREIGN KEY (`pph_config_id`) REFERENCES `pph_configs` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `push_subscriptions`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `push_subscriptions` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `subscribable_type` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `subscribable_id` bigint unsigned NOT NULL,
  `endpoint` varchar(500) COLLATE utf8mb4_unicode_ci NOT NULL,
  `public_key` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `auth_token` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `content_encoding` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `push_subscriptions_endpoint_unique` (`endpoint`),
  KEY `push_subscriptions_subscribable_morph_idx` (`subscribable_type`,`subscribable_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `report_configs`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `report_configs` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `scope_type` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'instance',
  `scope_id` bigint unsigned DEFAULT NULL,
  `effective_date` date DEFAULT NULL,
  `end_date` date DEFAULT NULL,
  `version` int unsigned NOT NULL DEFAULT '1',
  `report_type` varchar(50) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT 'Slug unik per laporan: lembur_uang_makan, absensi, bpjs, dll',
  `employee_groups` longtext CHARACTER SET utf8mb4 COLLATE utf8mb4_bin COMMENT 'Array reference_code group karyawan yg ditampilkan',
  `config` longtext CHARACTER SET utf8mb4 COLLATE utf8mb4_bin COMMENT 'Pengaturan spesifik per laporan (rate, bracket, toleransi, dll)',
  `updated_by` bigint unsigned DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `deleted_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `report_configs_uuid_unique` (`uuid`),
  UNIQUE KEY `report_configs_report_type_unique` (`report_type`),
  KEY `report_configs_updated_by_foreign` (`updated_by`),
  CONSTRAINT `report_configs_updated_by_foreign` FOREIGN KEY (`updated_by`) REFERENCES `users` (`id`) ON DELETE SET NULL,
  CONSTRAINT `report_configs_chk_1` CHECK (json_valid(`employee_groups`)),
  CONSTRAINT `report_configs_chk_2` CHECK (json_valid(`config`))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `role_has_permissions`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `role_has_permissions` (
  `permission_id` bigint unsigned NOT NULL,
  `role_id` bigint unsigned NOT NULL,
  PRIMARY KEY (`permission_id`,`role_id`),
  KEY `role_has_permissions_role_id_foreign` (`role_id`),
  CONSTRAINT `role_has_permissions_permission_id_foreign` FOREIGN KEY (`permission_id`) REFERENCES `permissions` (`id`) ON DELETE CASCADE,
  CONSTRAINT `role_has_permissions_role_id_foreign` FOREIGN KEY (`role_id`) REFERENCES `roles` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `roles`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `roles` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `name` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `guard_name` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `roles_name_guard_name_unique` (`name`,`guard_name`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `salary_components`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `salary_components` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `scope_type` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'instance',
  `scope_id` bigint unsigned DEFAULT NULL,
  `effective_date` date DEFAULT NULL,
  `end_date` date DEFAULT NULL,
  `version` int unsigned NOT NULL DEFAULT '1',
  `code` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `name` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `type` enum('allowance','deduction') COLLATE utf8mb4_unicode_ci NOT NULL,
  `is_taxable` tinyint(1) NOT NULL DEFAULT '1',
  `is_active` tinyint(1) NOT NULL DEFAULT '1',
  `is_default` tinyint(1) NOT NULL DEFAULT '0',
  `template` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'nominal',
  `konfigurasi` longtext CHARACTER SET utf8mb4 COLLATE utf8mb4_bin,
  `urutan` smallint unsigned NOT NULL DEFAULT '0',
  `description` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `created_by` bigint unsigned DEFAULT NULL,
  `updated_by` bigint unsigned DEFAULT NULL,
  `synced_at` timestamp NULL DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `deleted_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `salary_components_uuid_unique` (`uuid`),
  UNIQUE KEY `salary_components_code_unique` (`code`),
  KEY `salary_components_created_by_foreign` (`created_by`),
  KEY `salary_components_updated_by_foreign` (`updated_by`),
  KEY `salary_components_is_active_urutan_index` (`is_active`,`urutan`),
  KEY `salary_components_template_index` (`template`),
  CONSTRAINT `salary_components_created_by_foreign` FOREIGN KEY (`created_by`) REFERENCES `users` (`id`),
  CONSTRAINT `salary_components_updated_by_foreign` FOREIGN KEY (`updated_by`) REFERENCES `users` (`id`),
  CONSTRAINT `salary_components_chk_1` CHECK (json_valid(`konfigurasi`))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `salary_grade_histories`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `salary_grade_histories` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `salary_grade_id` bigint unsigned NOT NULL,
  `effective_date` date NOT NULL,
  `min_salary` decimal(15,2) NOT NULL,
  `max_salary` decimal(15,2) NOT NULL,
  `reason` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `created_by` bigint unsigned DEFAULT NULL,
  `synced_at` timestamp NULL DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `deleted_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `salary_grade_histories_uuid_unique` (`uuid`),
  KEY `salary_grade_histories_salary_grade_id_foreign` (`salary_grade_id`),
  KEY `salary_grade_histories_created_by_foreign` (`created_by`),
  CONSTRAINT `salary_grade_histories_created_by_foreign` FOREIGN KEY (`created_by`) REFERENCES `users` (`id`),
  CONSTRAINT `salary_grade_histories_salary_grade_id_foreign` FOREIGN KEY (`salary_grade_id`) REFERENCES `salary_grades` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `salary_grades`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `salary_grades` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `scope_type` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'instance',
  `scope_id` bigint unsigned DEFAULT NULL,
  `effective_date` date DEFAULT NULL,
  `end_date` date DEFAULT NULL,
  `version` int unsigned NOT NULL DEFAULT '1',
  `name` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `code` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `min_salary` decimal(15,2) NOT NULL DEFAULT '0.00',
  `max_salary` decimal(15,2) NOT NULL DEFAULT '0.00',
  `description` text COLLATE utf8mb4_unicode_ci,
  `is_active` tinyint(1) NOT NULL DEFAULT '1',
  `created_by` bigint unsigned DEFAULT NULL,
  `updated_by` bigint unsigned DEFAULT NULL,
  `synced_at` timestamp NULL DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `deleted_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `salary_grades_uuid_unique` (`uuid`),
  UNIQUE KEY `salary_grades_code_unique` (`code`),
  KEY `salary_grades_created_by_foreign` (`created_by`),
  KEY `salary_grades_updated_by_foreign` (`updated_by`),
  CONSTRAINT `salary_grades_created_by_foreign` FOREIGN KEY (`created_by`) REFERENCES `users` (`id`),
  CONSTRAINT `salary_grades_updated_by_foreign` FOREIGN KEY (`updated_by`) REFERENCES `users` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `sch_employee_shift_rosters`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `sch_employee_shift_rosters` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `employee_id` bigint unsigned NOT NULL,
  `shift_id` bigint unsigned DEFAULT NULL,
  `work_pattern_id` bigint unsigned DEFAULT NULL,
  `date` date NOT NULL,
  `shift_code` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `work_pattern_type` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `external_code` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `is_holiday` tinyint(1) NOT NULL DEFAULT '0',
  `is_sat` tinyint(1) NOT NULL DEFAULT '0',
  `is_sun` tinyint(1) NOT NULL DEFAULT '0',
  `is_half_day` tinyint(1) NOT NULL DEFAULT '0',
  `is_leave` tinyint(1) NOT NULL DEFAULT '0',
  `is_permit` tinyint(1) NOT NULL DEFAULT '0',
  `leave_id` bigint unsigned DEFAULT NULL,
  `status` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'scheduled',
  `source` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `notes` text COLLATE utf8mb4_unicode_ci,
  `metadata` longtext CHARACTER SET utf8mb4 COLLATE utf8mb4_bin,
  `created_by` bigint unsigned DEFAULT NULL,
  `updated_by` bigint unsigned DEFAULT NULL,
  `synced_at` timestamp NULL DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `deleted_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `sch_employee_shift_rosters_uuid_unique` (`uuid`),
  KEY `sch_employee_shift_rosters_shift_id_foreign` (`shift_id`),
  KEY `sch_employee_shift_rosters_work_pattern_id_foreign` (`work_pattern_id`),
  KEY `sch_employee_shift_rosters_created_by_foreign` (`created_by`),
  KEY `sch_employee_shift_rosters_updated_by_foreign` (`updated_by`),
  KEY `sch_employee_shift_rosters_employee_id_date_index` (`employee_id`,`date`),
  KEY `sch_employee_shift_rosters_date_index` (`date`),
  UNIQUE KEY `sch_employee_shift_rosters_unique` (`employee_id`,`date`),
  CONSTRAINT `sch_employee_shift_rosters_created_by_foreign` FOREIGN KEY (`created_by`) REFERENCES `users` (`id`) ON DELETE SET NULL,
  CONSTRAINT `sch_employee_shift_rosters_employee_id_foreign` FOREIGN KEY (`employee_id`) REFERENCES `employees` (`id`) ON DELETE CASCADE,
  CONSTRAINT `sch_employee_shift_rosters_shift_id_foreign` FOREIGN KEY (`shift_id`) REFERENCES `sch_shifts` (`id`) ON DELETE SET NULL,
  CONSTRAINT `sch_employee_shift_rosters_updated_by_foreign` FOREIGN KEY (`updated_by`) REFERENCES `users` (`id`) ON DELETE SET NULL,
  CONSTRAINT `sch_employee_shift_rosters_work_pattern_id_foreign` FOREIGN KEY (`work_pattern_id`) REFERENCES `sch_work_patterns` (`id`) ON DELETE SET NULL,
  CONSTRAINT `sch_employee_shift_rosters_chk_1` CHECK (json_valid(`metadata`))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `sch_holidays`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `sch_holidays` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `working_calendar_id` bigint unsigned DEFAULT NULL,
  `date` date NOT NULL,
  `name` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `description` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `type` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'nasional',
  `is_national_holiday` tinyint(1) NOT NULL DEFAULT '0',
  `is_company_holiday` tinyint(1) NOT NULL DEFAULT '0',
  `created_by` bigint unsigned DEFAULT NULL,
  `updated_by` bigint unsigned DEFAULT NULL,
  `synced_at` timestamp NULL DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `deleted_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `sch_holidays_uuid_unique` (`uuid`),
  KEY `sch_holidays_working_calendar_id_foreign` (`working_calendar_id`),
  KEY `sch_holidays_created_by_foreign` (`created_by`),
  KEY `sch_holidays_updated_by_foreign` (`updated_by`),
  KEY `sch_holidays_date_index` (`date`),
  CONSTRAINT `sch_holidays_created_by_foreign` FOREIGN KEY (`created_by`) REFERENCES `users` (`id`) ON DELETE SET NULL,
  CONSTRAINT `sch_holidays_updated_by_foreign` FOREIGN KEY (`updated_by`) REFERENCES `users` (`id`) ON DELETE SET NULL,
  CONSTRAINT `sch_holidays_working_calendar_id_foreign` FOREIGN KEY (`working_calendar_id`) REFERENCES `sch_working_calendars` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `sch_shifts`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `sch_shifts` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `work_pattern_id` bigint unsigned DEFAULT NULL,
  `code` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `name` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `external_code` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `work_hour_start` time DEFAULT NULL,
  `work_hour_end` time DEFAULT NULL,
  `shift_checkin_options` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `check_in_start` time DEFAULT NULL,
  `check_in_end` time DEFAULT NULL,
  `check_out_start` time DEFAULT NULL,
  `check_out_end` time DEFAULT NULL,
  `is_overnight` tinyint(1) NOT NULL DEFAULT '0',
  `check_out_overnight_start` time DEFAULT NULL,
  `check_out_overnight_end` time DEFAULT NULL,
  `tolerance_minutes` int NOT NULL DEFAULT '0',
  `min_work_hours` int DEFAULT NULL,
  `has_overtime` tinyint(1) NOT NULL DEFAULT '0',
  `has_modifier` tinyint(1) NOT NULL DEFAULT '0',
  `is_weekend` tinyint(1) NOT NULL DEFAULT '0',
  `is_dayoff` tinyint(1) NOT NULL DEFAULT '0',
  `is_active` tinyint(1) NOT NULL DEFAULT '1',
  `metadata` longtext CHARACTER SET utf8mb4 COLLATE utf8mb4_bin,
  `created_by` bigint unsigned DEFAULT NULL,
  `updated_by` bigint unsigned DEFAULT NULL,
  `synced_at` timestamp NULL DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `deleted_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `sch_shifts_uuid_unique` (`uuid`),
  UNIQUE KEY `sch_shifts_code_unique` (`code`),
  KEY `sch_shifts_work_pattern_id_foreign` (`work_pattern_id`),
  KEY `sch_shifts_created_by_foreign` (`created_by`),
  KEY `sch_shifts_updated_by_foreign` (`updated_by`),
  KEY `sch_shifts_code_index` (`code`),
  CONSTRAINT `sch_shifts_created_by_foreign` FOREIGN KEY (`created_by`) REFERENCES `users` (`id`) ON DELETE SET NULL,
  CONSTRAINT `sch_shifts_updated_by_foreign` FOREIGN KEY (`updated_by`) REFERENCES `users` (`id`) ON DELETE SET NULL,
  CONSTRAINT `sch_shifts_work_pattern_id_foreign` FOREIGN KEY (`work_pattern_id`) REFERENCES `sch_work_patterns` (`id`) ON DELETE SET NULL,
  CONSTRAINT `sch_shifts_chk_1` CHECK (json_valid(`metadata`))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `sch_work_pattern_details`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `sch_work_pattern_details` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `work_pattern_id` bigint unsigned NOT NULL,
  `shift_id` bigint unsigned DEFAULT NULL,
  `name` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `cycle_day` int NOT NULL DEFAULT '7',
  `day_number` int NOT NULL,
  `day_type` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'work_day',
  `is_workday` tinyint(1) NOT NULL DEFAULT '1',
  `is_half_day` tinyint(1) NOT NULL DEFAULT '0',
  `date_label` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `sch_work_pattern_details_uuid_unique` (`uuid`),
  KEY `sch_work_pattern_details_shift_id_foreign` (`shift_id`),
  KEY `sch_work_pattern_details_work_pattern_id_day_number_index` (`work_pattern_id`,`day_number`),
  CONSTRAINT `sch_work_pattern_details_shift_id_foreign` FOREIGN KEY (`shift_id`) REFERENCES `sch_shifts` (`id`) ON DELETE SET NULL,
  CONSTRAINT `sch_work_pattern_details_work_pattern_id_foreign` FOREIGN KEY (`work_pattern_id`) REFERENCES `sch_work_patterns` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `sch_work_pattern_types`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `sch_work_pattern_types` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `code` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `name` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `label` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `keterangan` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `created_by` bigint unsigned DEFAULT NULL,
  `updated_by` bigint unsigned DEFAULT NULL,
  `synced_at` timestamp NULL DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `deleted_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `sch_work_pattern_types_uuid_unique` (`uuid`),
  UNIQUE KEY `sch_work_pattern_types_code_unique` (`code`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `sch_work_patterns`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `sch_work_patterns` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `code` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `name` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `description` text COLLATE utf8mb4_unicode_ci,
  `employee_type` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `cut_off_date` int DEFAULT NULL,
  `sun_overtime` tinyint(1) NOT NULL DEFAULT '0',
  `work_day` int NOT NULL DEFAULT '5',
  `sat_type` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'off',
  `is_half_day_all` tinyint(1) NOT NULL DEFAULT '0',
  `work_day_hours` int NOT NULL DEFAULT '8',
  `half_day_hours` int NOT NULL DEFAULT '4',
  `wd_rest_hours` int NOT NULL DEFAULT '1',
  `hd_rest_hours` int NOT NULL DEFAULT '0',
  `is_active` tinyint(1) NOT NULL DEFAULT '1',
  `created_by` bigint unsigned DEFAULT NULL,
  `updated_by` bigint unsigned DEFAULT NULL,
  `synced_at` timestamp NULL DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `deleted_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `sch_work_patterns_uuid_unique` (`uuid`),
  UNIQUE KEY `sch_work_patterns_code_unique` (`code`),
  KEY `sch_work_patterns_created_by_foreign` (`created_by`),
  KEY `sch_work_patterns_updated_by_foreign` (`updated_by`),
  KEY `sch_work_patterns_code_index` (`code`),
  CONSTRAINT `sch_work_patterns_created_by_foreign` FOREIGN KEY (`created_by`) REFERENCES `users` (`id`) ON DELETE SET NULL,
  CONSTRAINT `sch_work_patterns_updated_by_foreign` FOREIGN KEY (`updated_by`) REFERENCES `users` (`id`) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `sch_working_calendars`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `sch_working_calendars` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `name` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `year` int NOT NULL,
  `description` text COLLATE utf8mb4_unicode_ci,
  `weekend_days` longtext CHARACTER SET utf8mb4 COLLATE utf8mb4_bin,
  `is_active` tinyint(1) NOT NULL DEFAULT '1',
  `created_by` bigint unsigned DEFAULT NULL,
  `updated_by` bigint unsigned DEFAULT NULL,
  `synced_at` timestamp NULL DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `deleted_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `sch_working_calendars_uuid_unique` (`uuid`),
  KEY `sch_working_calendars_created_by_foreign` (`created_by`),
  KEY `sch_working_calendars_updated_by_foreign` (`updated_by`),
  KEY `sch_working_calendars_year_index` (`year`),
  CONSTRAINT `sch_working_calendars_created_by_foreign` FOREIGN KEY (`created_by`) REFERENCES `users` (`id`) ON DELETE SET NULL,
  CONSTRAINT `sch_working_calendars_updated_by_foreign` FOREIGN KEY (`updated_by`) REFERENCES `users` (`id`) ON DELETE SET NULL,
  CONSTRAINT `sch_working_calendars_chk_1` CHECK (json_valid(`weekend_days`))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `sessions`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `sessions` (
  `id` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `user_id` bigint unsigned DEFAULT NULL,
  `ip_address` varchar(45) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `user_agent` text COLLATE utf8mb4_unicode_ci,
  `payload` longtext COLLATE utf8mb4_unicode_ci NOT NULL,
  `last_activity` int NOT NULL,
  PRIMARY KEY (`id`),
  KEY `sessions_user_id_index` (`user_id`),
  KEY `sessions_last_activity_index` (`last_activity`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `supervisor_attendances`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `supervisor_attendances` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `company_id` bigint unsigned NOT NULL,
  `branch_id` bigint unsigned NOT NULL,
  `employee_id` bigint unsigned NOT NULL,
  `employee_shift_roster_id` bigint unsigned DEFAULT NULL,
  `date` date NOT NULL,
  `check_in` datetime DEFAULT NULL,
  `check_out` datetime DEFAULT NULL,
  `check_in_log_id` bigint unsigned DEFAULT NULL,
  `check_out_log_id` bigint unsigned DEFAULT NULL,
  `import_batch` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `status` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'pending',
  `late_duration` int NOT NULL DEFAULT '0',
  `early_leave_duration` int NOT NULL DEFAULT '0',
  `lembur` int NOT NULL DEFAULT '0',
  `lembur_calc` decimal(8,2) DEFAULT NULL,
  `lm` int NOT NULL DEFAULT '0',
  `lm_calc` decimal(8,2) DEFAULT NULL,
  `deduct_attendance` int NOT NULL DEFAULT '0',
  `actual_in` time DEFAULT NULL,
  `actual_out` time DEFAULT NULL,
  `is_half_day` tinyint(1) NOT NULL DEFAULT '0',
  `holiday_overtime` int NOT NULL DEFAULT '0',
  `is_sun` tinyint(1) NOT NULL DEFAULT '0',
  `is_sat` tinyint(1) NOT NULL DEFAULT '0',
  `is_holiday` tinyint(1) NOT NULL DEFAULT '0',
  `is_manual_edit` tinyint(1) NOT NULL DEFAULT '0',
  `last_edited_at` datetime DEFAULT NULL,
  `last_edited_by` bigint unsigned DEFAULT NULL,
  `is_locked` tinyint(1) NOT NULL DEFAULT '0',
  `locked_at` datetime DEFAULT NULL,
  `locked_by` bigint unsigned DEFAULT NULL,
  `notes` text COLLATE utf8mb4_unicode_ci,
  `metadata` longtext CHARACTER SET utf8mb4 COLLATE utf8mb4_bin,
  `scan_count` int NOT NULL DEFAULT '0',
  `is_leave` tinyint(1) NOT NULL DEFAULT '0',
  `leave_id` bigint unsigned DEFAULT NULL,
  `deduct_day` int DEFAULT NULL,
  `izin_duration` int NOT NULL DEFAULT '0',
  `sakit_duration` int NOT NULL DEFAULT '0',
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `deleted_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `supervisor_attendances_uuid_unique` (`uuid`),
  KEY `supervisor_attendances_company_id_foreign` (`company_id`),
  KEY `supervisor_attendances_branch_id_foreign` (`branch_id`),
  KEY `supervisor_attendances_employee_id_foreign` (`employee_id`),
  CONSTRAINT `supervisor_attendances_branch_id_foreign` FOREIGN KEY (`branch_id`) REFERENCES `branches` (`id`) ON DELETE CASCADE,
  CONSTRAINT `supervisor_attendances_company_id_foreign` FOREIGN KEY (`company_id`) REFERENCES `companies` (`id`) ON DELETE CASCADE,
  CONSTRAINT `supervisor_attendances_employee_id_foreign` FOREIGN KEY (`employee_id`) REFERENCES `employees` (`id`) ON DELETE CASCADE,
  CONSTRAINT `supervisor_attendances_chk_1` CHECK (json_valid(`metadata`))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `supervisor_breakdowns`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `supervisor_breakdowns` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `pay_period_id` bigint unsigned NOT NULL,
  `employee_id` bigint unsigned NOT NULL,
  `pay_record_id` bigint unsigned DEFAULT NULL,
  `segment` varchar(10) COLLATE utf8mb4_unicode_ci DEFAULT NULL COMMENT 'A/B/null — penanda split periode',
  `section` varchar(10) COLLATE utf8mb4_unicode_ci DEFAULT NULL COMMENT 'A/B — hasil mapping group karyawan',
  `group_codes` longtext CHARACTER SET utf8mb4 COLLATE utf8mb4_bin COMMENT 'Reference code group karyawan (cache)',
  `employee_code` varchar(50) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `employee_name` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `gender` varchar(1) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `department_name` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `position_name` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `join_date` date DEFAULT NULL,
  `bank_name` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `bank_account_number` varchar(50) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `bank_account_name` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `gaji_pokok` decimal(15,2) NOT NULL DEFAULT '0.00',
  `premi` decimal(15,2) NOT NULL DEFAULT '0.00',
  `tj_masa_kerja` decimal(15,2) NOT NULL DEFAULT '0.00',
  `tunjangan` decimal(15,2) NOT NULL DEFAULT '0.00',
  `hari_kerja` int NOT NULL DEFAULT '0',
  `deduct_day` decimal(8,2) NOT NULL DEFAULT '0.00',
  `lm` decimal(8,2) NOT NULL DEFAULT '0.00' COMMENT 'Lembur Minggu/Holiday (menit)',
  `lm_count` decimal(8,2) NOT NULL DEFAULT '0.00',
  `lembur_count` decimal(8,2) NOT NULL DEFAULT '0.00' COMMENT 'Lembur biasa (menit)',
  `gaji` decimal(15,2) NOT NULL DEFAULT '0.00',
  `upah_lembur` decimal(15,2) NOT NULL DEFAULT '0.00',
  `premi_hadir` decimal(15,2) NOT NULL DEFAULT '0.00',
  `revisi` decimal(15,2) NOT NULL DEFAULT '0.00',
  `gaji_kotor` decimal(15,2) NOT NULL DEFAULT '0.00',
  `bpjs_tk` decimal(15,2) NOT NULL DEFAULT '0.00',
  `bpjs_ks` decimal(15,2) NOT NULL DEFAULT '0.00',
  `bpjs_pen` decimal(15,2) NOT NULL DEFAULT '0.00',
  `pph` decimal(15,2) NOT NULL DEFAULT '0.00',
  `cashbon` decimal(15,2) NOT NULL DEFAULT '0.00',
  `pot_kehadiran` decimal(15,2) NOT NULL DEFAULT '0.00',
  `pblt` decimal(15,2) NOT NULL DEFAULT '0.00',
  `gaji_bersih` decimal(15,2) NOT NULL DEFAULT '0.00',
  `status` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'draft' COMMENT 'draft/synced/locked',
  `notes` text COLLATE utf8mb4_unicode_ci,
  `created_by` bigint unsigned DEFAULT NULL,
  `updated_by` bigint unsigned DEFAULT NULL,
  `synced_at` timestamp NULL DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `deleted_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `supervisor_breakdowns_uuid_unique` (`uuid`),
  UNIQUE KEY `sup_bdowns_unique` (`employee_id`,`pay_period_id`,`segment`),
  KEY `supervisor_breakdowns_pay_record_id_foreign` (`pay_record_id`),
  KEY `supervisor_breakdowns_created_by_foreign` (`created_by`),
  KEY `supervisor_breakdowns_updated_by_foreign` (`updated_by`),
  KEY `supervisor_breakdowns_pay_period_id_index` (`pay_period_id`),
  KEY `supervisor_breakdowns_employee_id_index` (`employee_id`),
  KEY `supervisor_breakdowns_section_index` (`section`),
  KEY `supervisor_breakdowns_status_index` (`status`),
  CONSTRAINT `supervisor_breakdowns_created_by_foreign` FOREIGN KEY (`created_by`) REFERENCES `users` (`id`) ON DELETE SET NULL,
  CONSTRAINT `supervisor_breakdowns_employee_id_foreign` FOREIGN KEY (`employee_id`) REFERENCES `employees` (`id`) ON DELETE CASCADE,
  CONSTRAINT `supervisor_breakdowns_pay_period_id_foreign` FOREIGN KEY (`pay_period_id`) REFERENCES `pay_periods` (`id`) ON DELETE CASCADE,
  CONSTRAINT `supervisor_breakdowns_pay_record_id_foreign` FOREIGN KEY (`pay_record_id`) REFERENCES `pay_records` (`id`) ON DELETE SET NULL,
  CONSTRAINT `supervisor_breakdowns_updated_by_foreign` FOREIGN KEY (`updated_by`) REFERENCES `users` (`id`) ON DELETE SET NULL,
  CONSTRAINT `supervisor_breakdowns_chk_1` CHECK (json_valid(`group_codes`))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `supervisor_employee_groups`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `supervisor_employee_groups` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `employee_id` bigint unsigned NOT NULL,
  `group_name` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `group_code` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `group_component` longtext CHARACTER SET utf8mb4 COLLATE utf8mb4_bin,
  `period_start` date DEFAULT NULL,
  `period_end` date DEFAULT NULL,
  `notes` text COLLATE utf8mb4_unicode_ci,
  `created_by` bigint unsigned DEFAULT NULL,
  `updated_by` bigint unsigned DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `deleted_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `supervisor_employee_groups_uuid_unique` (`uuid`),
  UNIQUE KEY `uix_emp_group_period` (`employee_id`,`group_code`,`period_start`,`period_end`),
  KEY `supervisor_employee_groups_period_start_period_end_index` (`period_start`,`period_end`),
  KEY `supervisor_employee_groups_group_code_index` (`group_code`),
  CONSTRAINT `supervisor_employee_groups_employee_id_foreign` FOREIGN KEY (`employee_id`) REFERENCES `employees` (`id`) ON DELETE CASCADE,
  CONSTRAINT `supervisor_employee_groups_chk_1` CHECK (json_valid(`group_component`))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `supervisor_payrolls`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `supervisor_payrolls` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `pay_period_id` bigint unsigned NOT NULL,
  `employee_id` bigint unsigned NOT NULL,
  `att_record_id` bigint unsigned DEFAULT NULL,
  `segment` varchar(10) COLLATE utf8mb4_unicode_ci DEFAULT NULL COMMENT 'A/B/null — penanda split',
  `gaji_pokok` decimal(15,2) NOT NULL DEFAULT '0.00',
  `premi` decimal(15,2) NOT NULL DEFAULT '0.00',
  `tj_masa_kerja` decimal(15,2) NOT NULL DEFAULT '0.00',
  `tunjangan` decimal(15,2) NOT NULL DEFAULT '0.00',
  `hari_kerja` int NOT NULL DEFAULT '0',
  `deduct_day` decimal(8,2) NOT NULL DEFAULT '0.00',
  `lm` int NOT NULL DEFAULT '0' COMMENT 'display only',
  `lm_count` int NOT NULL DEFAULT '0',
  `lembur_count` int NOT NULL DEFAULT '0',
  `gaji` decimal(15,2) NOT NULL DEFAULT '0.00',
  `upah_lembur` decimal(15,2) NOT NULL DEFAULT '0.00',
  `premi_hadir` decimal(15,2) NOT NULL DEFAULT '0.00',
  `revisi` decimal(15,2) NOT NULL DEFAULT '0.00',
  `gaji_kotor` decimal(15,2) NOT NULL DEFAULT '0.00',
  `bpjs_tk` decimal(15,2) NOT NULL DEFAULT '0.00',
  `bpjs_ks` decimal(15,2) NOT NULL DEFAULT '0.00',
  `bpjs_pen` decimal(15,2) NOT NULL DEFAULT '0.00',
  `pph` decimal(15,2) NOT NULL DEFAULT '0.00',
  `cashbon` decimal(15,2) NOT NULL DEFAULT '0.00',
  `pot_kehadiran` decimal(15,2) NOT NULL DEFAULT '0.00',
  `pblt` decimal(15,2) NOT NULL DEFAULT '0.00',
  `gaji_bersih` decimal(15,2) NOT NULL DEFAULT '0.00',
  `status` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'draft',
  `notes` text COLLATE utf8mb4_unicode_ci,
  `created_by` bigint unsigned DEFAULT NULL,
  `updated_by` bigint unsigned DEFAULT NULL,
  `synced_at` timestamp NULL DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `deleted_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `supervisor_payrolls_uuid_unique` (`uuid`),
  UNIQUE KEY `sup_payrolls_unique` (`employee_id`,`pay_period_id`,`segment`),
  KEY `supervisor_payrolls_pay_period_id_foreign` (`pay_period_id`),
  KEY `supervisor_payrolls_att_record_id_foreign` (`att_record_id`),
  KEY `supervisor_payrolls_created_by_foreign` (`created_by`),
  KEY `supervisor_payrolls_updated_by_foreign` (`updated_by`),
  CONSTRAINT `supervisor_payrolls_att_record_id_foreign` FOREIGN KEY (`att_record_id`) REFERENCES `att_records` (`id`) ON DELETE SET NULL,
  CONSTRAINT `supervisor_payrolls_created_by_foreign` FOREIGN KEY (`created_by`) REFERENCES `users` (`id`) ON DELETE SET NULL,
  CONSTRAINT `supervisor_payrolls_employee_id_foreign` FOREIGN KEY (`employee_id`) REFERENCES `employees` (`id`) ON DELETE CASCADE,
  CONSTRAINT `supervisor_payrolls_pay_period_id_foreign` FOREIGN KEY (`pay_period_id`) REFERENCES `pay_periods` (`id`) ON DELETE CASCADE,
  CONSTRAINT `supervisor_payrolls_updated_by_foreign` FOREIGN KEY (`updated_by`) REFERENCES `users` (`id`) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `sync_module_timestamps`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `sync_module_timestamps` (
  `module_name` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL,
  `last_modified_at` timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`module_name`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `system_settings`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `system_settings` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `scope_type` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'instance',
  `scope_id` bigint unsigned DEFAULT NULL,
  `effective_date` date DEFAULT NULL,
  `end_date` date DEFAULT NULL,
  `version` int unsigned NOT NULL DEFAULT '1',
  `group` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'general',
  `key` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `value` text COLLATE utf8mb4_unicode_ci,
  `cut_off_date` int DEFAULT NULL,
  `working_day_type` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'fixed',
  `fixed_working_day` int DEFAULT NULL,
  `type` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'string',
  `description` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `created_by` bigint unsigned DEFAULT NULL,
  `updated_by` bigint unsigned DEFAULT NULL,
  `synced_at` timestamp NULL DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `deleted_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `system_settings_uuid_unique` (`uuid`),
  UNIQUE KEY `system_settings_key_unique` (`key`),
  KEY `system_settings_created_by_foreign` (`created_by`),
  KEY `system_settings_updated_by_foreign` (`updated_by`),
  CONSTRAINT `system_settings_created_by_foreign` FOREIGN KEY (`created_by`) REFERENCES `users` (`id`),
  CONSTRAINT `system_settings_updated_by_foreign` FOREIGN KEY (`updated_by`) REFERENCES `users` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `ter_rates`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `ter_rates` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `pph_config_id` bigint unsigned NOT NULL,
  `category` enum('A','B','C') COLLATE utf8mb4_unicode_ci NOT NULL,
  `min_income` decimal(15,2) NOT NULL,
  `max_income` decimal(15,2) DEFAULT NULL,
  `rate` decimal(5,2) NOT NULL,
  `description` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `sort_order` int NOT NULL DEFAULT '0',
  `created_by` bigint unsigned DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  KEY `ter_rates_created_by_foreign` (`created_by`),
  KEY `ter_rates_pph_config_id_category_index` (`pph_config_id`,`category`),
  KEY `ter_rates_pph_config_id_min_income_max_income_index` (`pph_config_id`,`min_income`,`max_income`),
  CONSTRAINT `ter_rates_created_by_foreign` FOREIGN KEY (`created_by`) REFERENCES `users` (`id`),
  CONSTRAINT `ter_rates_pph_config_id_foreign` FOREIGN KEY (`pph_config_id`) REFERENCES `pph_configs` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `thr_configs`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `thr_configs` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `scope_type` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'instance',
  `scope_id` bigint unsigned DEFAULT NULL,
  `effective_date` date DEFAULT NULL,
  `end_date` date DEFAULT NULL,
  `version` int unsigned NOT NULL DEFAULT '1',
  `min_months` int NOT NULL,
  `max_months` int DEFAULT NULL,
  `is_prorated` tinyint(1) NOT NULL DEFAULT '0',
  `percentage` decimal(5,2) NOT NULL DEFAULT '100.00',
  `is_active` tinyint(1) NOT NULL DEFAULT '1',
  `created_by` bigint unsigned DEFAULT NULL,
  `updated_by` bigint unsigned DEFAULT NULL,
  `synced_at` timestamp NULL DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `deleted_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `thr_configs_uuid_unique` (`uuid`),
  KEY `thr_configs_created_by_foreign` (`created_by`),
  KEY `thr_configs_updated_by_foreign` (`updated_by`),
  CONSTRAINT `thr_configs_created_by_foreign` FOREIGN KEY (`created_by`) REFERENCES `users` (`id`),
  CONSTRAINT `thr_configs_updated_by_foreign` FOREIGN KEY (`updated_by`) REFERENCES `users` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `user_preferences`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `user_preferences` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `user_id` bigint unsigned NOT NULL,
  `theme` enum('light','dark','system') COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'system',
  `language` varchar(10) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'id',
  `date_format` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'd M Y',
  `time_format` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'H:i',
  `timezone` varchar(50) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'Asia/Jakarta',
  `notify_email` tinyint(1) NOT NULL DEFAULT '1',
  `notify_in_app` tinyint(1) NOT NULL DEFAULT '1',
  `notify_whatsapp` tinyint(1) NOT NULL DEFAULT '0',
  `default_dashboard` varchar(50) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'main',
  `dashboard_layout` longtext CHARACTER SET utf8mb4 COLLATE utf8mb4_bin,
  `updated_by` bigint unsigned DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `user_preferences_user_id_unique` (`user_id`),
  KEY `user_preferences_updated_by_foreign` (`updated_by`),
  KEY `user_preferences_user_id_updated_at_index` (`user_id`,`updated_at`),
  CONSTRAINT `user_preferences_updated_by_foreign` FOREIGN KEY (`updated_by`) REFERENCES `users` (`id`),
  CONSTRAINT `user_preferences_user_id_foreign` FOREIGN KEY (`user_id`) REFERENCES `users` (`id`) ON DELETE CASCADE,
  CONSTRAINT `user_preferences_chk_1` CHECK (json_valid(`dashboard_layout`))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `users`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `users` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `name` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `email` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `email_verified_at` timestamp NULL DEFAULT NULL,
  `password` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `remember_token` varchar(100) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `employee_number` varchar(50) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `phone` varchar(50) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `is_active` tinyint(1) NOT NULL DEFAULT '1',
  `last_login_at` timestamp NULL DEFAULT NULL,
  `last_login_ip` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `deleted_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `users_email_unique` (`email`),
  UNIQUE KEY `users_uuid_unique` (`uuid`),
  UNIQUE KEY `users_employee_number_unique` (`employee_number`),
  KEY `users_is_active_index` (`is_active`),
  KEY `users_email_index` (`email`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `work_base_points`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `work_base_points` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `work_base_id` bigint unsigned NOT NULL,
  `name` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `latitude` decimal(10,7) DEFAULT NULL,
  `longitude` decimal(10,7) DEFAULT NULL,
  `radius_meters` int unsigned DEFAULT NULL,
  `is_primary` tinyint(1) NOT NULL DEFAULT '0',
  `is_active` tinyint(1) NOT NULL DEFAULT '1',
  `created_by` bigint unsigned DEFAULT NULL,
  `updated_by` bigint unsigned DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `deleted_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `work_base_points_uuid_unique` (`uuid`),
  KEY `work_base_points_created_by_foreign` (`created_by`),
  KEY `work_base_points_updated_by_foreign` (`updated_by`),
  KEY `work_base_points_work_base_id_is_active_index` (`work_base_id`,`is_active`),
  CONSTRAINT `work_base_points_created_by_foreign` FOREIGN KEY (`created_by`) REFERENCES `users` (`id`) ON DELETE SET NULL,
  CONSTRAINT `work_base_points_updated_by_foreign` FOREIGN KEY (`updated_by`) REFERENCES `users` (`id`) ON DELETE SET NULL,
  CONSTRAINT `work_base_points_work_base_id_foreign` FOREIGN KEY (`work_base_id`) REFERENCES `work_bases` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `work_bases`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `work_bases` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `branch_id` bigint unsigned DEFAULT NULL COMMENT 'Snapshot identitas instance; bukan dimensi payroll',
  `code` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT 'Kode operasional immutable, mis. BASE-01',
  `name` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `type` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'plant',
  `address` text COLLATE utf8mb4_unicode_ci,
  `timezone` varchar(50) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `is_primary` tinyint(1) NOT NULL DEFAULT '0',
  `is_active` tinyint(1) NOT NULL DEFAULT '1',
  `sort_order` int NOT NULL DEFAULT '0',
  `created_by` bigint unsigned DEFAULT NULL,
  `updated_by` bigint unsigned DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `deleted_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `work_bases_uuid_unique` (`uuid`),
  UNIQUE KEY `work_bases_branch_id_code_unique` (`branch_id`,`code`),
  KEY `work_bases_created_by_foreign` (`created_by`),
  KEY `work_bases_updated_by_foreign` (`updated_by`),
  KEY `work_bases_is_active_sort_order_index` (`is_active`,`sort_order`),
  CONSTRAINT `work_bases_branch_id_foreign` FOREIGN KEY (`branch_id`) REFERENCES `branches` (`id`) ON DELETE SET NULL,
  CONSTRAINT `work_bases_created_by_foreign` FOREIGN KEY (`created_by`) REFERENCES `users` (`id`) ON DELETE SET NULL,
  CONSTRAINT `work_bases_updated_by_foreign` FOREIGN KEY (`updated_by`) REFERENCES `users` (`id`) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
/*!40103 SET TIME_ZONE=@OLD_TIME_ZONE */;

/*!40101 SET SQL_MODE=@OLD_SQL_MODE */;
/*!40014 SET FOREIGN_KEY_CHECKS=@OLD_FOREIGN_KEY_CHECKS */;
/*!40014 SET UNIQUE_CHECKS=@OLD_UNIQUE_CHECKS */;
/*!40101 SET CHARACTER_SET_CLIENT=@OLD_CHARACTER_SET_CLIENT */;
/*!40101 SET CHARACTER_SET_RESULTS=@OLD_CHARACTER_SET_RESULTS */;
/*!40101 SET COLLATION_CONNECTION=@OLD_COLLATION_CONNECTION */;
/*!40111 SET SQL_NOTES=@OLD_SQL_NOTES */;

DROP TABLE IF EXISTS `spv_att_snapshoot`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `spv_att_snapshoot` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `work_base_id` bigint unsigned NOT NULL,
  `pay_period_id` bigint unsigned NOT NULL,
  `employee_id` bigint unsigned NOT NULL,
  `employee_code` varchar(50) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `name` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `date` date NOT NULL,
  `roster_id` bigint unsigned DEFAULT NULL,
  `check_in` datetime DEFAULT NULL,
  `check_out` datetime DEFAULT NULL,
  `actual_in` datetime DEFAULT NULL,
  `actual_out` datetime DEFAULT NULL,
  `status` varchar(30) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'pending',
  `late_duration` int NOT NULL DEFAULT '0',
  `early_leave_duration` int NOT NULL DEFAULT '0',
  `lembur` int NOT NULL DEFAULT '0',
  `lembur_calc` decimal(8,2) NOT NULL DEFAULT '0.00',
  `lm` int NOT NULL DEFAULT '0',
  `lm_calc` decimal(8,2) NOT NULL DEFAULT '0.00',
  `holiday_overtime` int NOT NULL DEFAULT '0',
  `deduct_attendance` int NOT NULL DEFAULT '0',
  `deduct_day` decimal(8,2) DEFAULT NULL,
  `izin_duration` int NOT NULL DEFAULT '0',
  `sakit_duration` int NOT NULL DEFAULT '0',
  `is_leave` tinyint(1) NOT NULL DEFAULT '0',
  `leave_id` bigint unsigned DEFAULT NULL,
  `is_half_day` tinyint(1) NOT NULL DEFAULT '0',
  `is_sat` tinyint(1) NOT NULL DEFAULT '0',
  `is_sun` tinyint(1) NOT NULL DEFAULT '0',
  `is_holiday` tinyint(1) NOT NULL DEFAULT '0',
  `scan_count` int NOT NULL DEFAULT '0',
  `notes` text COLLATE utf8mb4_unicode_ci,
  `metadata` longtext COLLATE utf8mb4_unicode_ci,
  `data_source` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'core',
  `is_hr_modified` tinyint(1) NOT NULL DEFAULT '0',
  `hr_modified_by` bigint unsigned DEFAULT NULL,
  `hr_modified_at` datetime DEFAULT NULL,
  `created_by` bigint unsigned DEFAULT NULL,
  `updated_by` bigint unsigned DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `deleted_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uq_spv_att_snapshoot_uuid` (`uuid`),
  UNIQUE KEY `uq_spv_att_snapshoot_employee_date` (`work_base_id`,`employee_id`,`date`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `spv_audit_logs`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `spv_audit_logs` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `work_base_id` bigint unsigned NOT NULL,
  `pay_period_id` bigint unsigned DEFAULT NULL,
  `batch_id` char(36) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `actor_user_id` bigint unsigned DEFAULT NULL,
  `actor_name` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `actor_display` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `actor_is_superadmin` tinyint(1) NOT NULL DEFAULT '0',
  `action` varchar(30) COLLATE utf8mb4_unicode_ci NOT NULL,
  `table_name` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL,
  `record_id` bigint unsigned DEFAULT NULL,
  `record_uuid` char(36) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `source` varchar(30) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'manual',
  `old_values` longtext COLLATE utf8mb4_unicode_ci,
  `new_values` longtext COLLATE utf8mb4_unicode_ci,
  `notes` text COLLATE utf8mb4_unicode_ci,
  `ip_address` varchar(45) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `user_agent` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uq_spv_audit_logs_uuid` (`uuid`),
  KEY `idx_spv_audit_logs_work_base_created` (`work_base_id`,`created_at`),
  KEY `idx_spv_audit_logs_record` (`table_name`,`record_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `spv_employee`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `spv_employee` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `work_base_id` bigint unsigned NOT NULL,
  `pay_period_id` bigint unsigned NOT NULL,
  `employee_id` bigint unsigned NOT NULL,
  `employee_code` varchar(50) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `nip` varchar(50) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `name` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `gender` varchar(1) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `department_id` bigint unsigned DEFAULT NULL,
  `department_name` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `position_id` bigint unsigned DEFAULT NULL,
  `position_name` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `join_date` date DEFAULT NULL,
  `employment_status` varchar(50) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `contract_status` varchar(50) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `bank_name` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `bank_account_number` varchar(50) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `bank_account_name` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `npwp` varchar(50) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `ptkp` varchar(10) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `group_code` varchar(100) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `group_name` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `group_component` longtext COLLATE utf8mb4_unicode_ci,
  `gaji_pokok` decimal(15,2) NOT NULL DEFAULT '0.00',
  `premi` decimal(15,2) NOT NULL DEFAULT '0.00',
  `tj_masa_kerja` decimal(15,2) NOT NULL DEFAULT '0.00',
  `tunjangan` decimal(15,2) NOT NULL DEFAULT '0.00',
  `is_hr_modified` tinyint(1) NOT NULL DEFAULT '0',
  `hr_modified_by` bigint unsigned DEFAULT NULL,
  `hr_modified_at` datetime DEFAULT NULL,
  `created_by` bigint unsigned DEFAULT NULL,
  `updated_by` bigint unsigned DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `deleted_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uq_spv_employee_uuid` (`uuid`),
  UNIQUE KEY `uq_spv_employee_period` (`work_base_id`,`pay_period_id`,`employee_id`),
  KEY `idx_spv_employee_employee` (`employee_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `spv_employee_contract`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `spv_employee_contract` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `work_base_id` bigint unsigned NOT NULL,
  `pay_period_id` bigint unsigned DEFAULT NULL,
  `employee_id` bigint unsigned NOT NULL,
  `employee_code` varchar(50) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `name` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `source_contract_id` bigint unsigned DEFAULT NULL,
  `contract_number` varchar(100) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `contract_type` varchar(50) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `contract_status` varchar(50) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `start_date` date DEFAULT NULL,
  `end_date` date DEFAULT NULL,
  `is_latest` tinyint(1) NOT NULL DEFAULT '0',
  `notes` text COLLATE utf8mb4_unicode_ci,
  `is_hr_modified` tinyint(1) NOT NULL DEFAULT '0',
  `hr_modified_by` bigint unsigned DEFAULT NULL,
  `hr_modified_at` datetime DEFAULT NULL,
  `created_by` bigint unsigned DEFAULT NULL,
  `updated_by` bigint unsigned DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `deleted_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uq_spv_employee_contract_uuid` (`uuid`),
  UNIQUE KEY `uq_spv_employee_contract_source` (`work_base_id`,`source_contract_id`),
  KEY `idx_spv_employee_contract_employee` (`work_base_id`,`employee_id`,`start_date`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `spv_leave_request`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `spv_leave_request` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `work_base_id` bigint unsigned NOT NULL,
  `leave_period_id` bigint unsigned DEFAULT NULL,
  `employee_id` bigint unsigned NOT NULL,
  `employee_code` varchar(50) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `name` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `leave_type_id` bigint unsigned DEFAULT NULL,
  `leave_type_code` varchar(50) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `leave_type_name` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `start_date` date DEFAULT NULL,
  `end_date` date DEFAULT NULL,
  `days_requested` decimal(8,2) NOT NULL DEFAULT '0.00',
  `sisa_cuti` decimal(8,2) DEFAULT NULL,
  `saldo_rekap` decimal(8,2) DEFAULT NULL,
  `reason` text COLLATE utf8mb4_unicode_ci,
  `note` longtext COLLATE utf8mb4_unicode_ci,
  `status` varchar(30) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'pending',
  `approved_by` bigint unsigned DEFAULT NULL,
  `approved_at` datetime DEFAULT NULL,
  `rejection_reason` text COLLATE utf8mb4_unicode_ci,
  `source_id` bigint unsigned DEFAULT NULL,
  `is_hr_modified` tinyint(1) NOT NULL DEFAULT '0',
  `hr_modified_by` bigint unsigned DEFAULT NULL,
  `hr_modified_at` datetime DEFAULT NULL,
  `created_by` bigint unsigned DEFAULT NULL,
  `updated_by` bigint unsigned DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `deleted_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uq_spv_leave_request_uuid` (`uuid`),
  KEY `idx_spv_leave_request_employee` (`work_base_id`,`employee_id`,`start_date`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `spv_payroll_snapshoot`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `spv_payroll_snapshoot` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `work_base_id` bigint unsigned NOT NULL,
  `pay_period_id` bigint unsigned NOT NULL,
  `employee_id` bigint unsigned NOT NULL,
  `segment` varchar(10) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `section` varchar(10) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `group_codes` longtext COLLATE utf8mb4_unicode_ci,
  `employee_code` varchar(50) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `employee_name` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `gender` varchar(1) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `department_name` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `position_name` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `join_date` date DEFAULT NULL,
  `bank_name` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `bank_account_number` varchar(50) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `bank_account_name` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `gaji_pokok` decimal(15,2) NOT NULL DEFAULT '0.00',
  `premi` decimal(15,2) NOT NULL DEFAULT '0.00',
  `tj_masa_kerja` decimal(15,2) NOT NULL DEFAULT '0.00',
  `tunjangan` decimal(15,2) NOT NULL DEFAULT '0.00',
  `hari_kerja` decimal(8,2) NOT NULL DEFAULT '0.00',
  `deduct_day` decimal(8,2) NOT NULL DEFAULT '0.00',
  `lm` decimal(10,2) NOT NULL DEFAULT '0.00',
  `lm_count` decimal(10,2) NOT NULL DEFAULT '0.00',
  `lembur_count` decimal(10,2) NOT NULL DEFAULT '0.00',
  `gaji` decimal(15,2) NOT NULL DEFAULT '0.00',
  `upah_lembur` decimal(15,2) NOT NULL DEFAULT '0.00',
  `premi_hadir` decimal(15,2) NOT NULL DEFAULT '0.00',
  `revisi` decimal(15,2) NOT NULL DEFAULT '0.00',
  `gaji_kotor` decimal(15,2) NOT NULL DEFAULT '0.00',
  `bpjs_tk` decimal(15,2) NOT NULL DEFAULT '0.00',
  `bpjs_ks` decimal(15,2) NOT NULL DEFAULT '0.00',
  `bpjs_pen` decimal(15,2) NOT NULL DEFAULT '0.00',
  `pph` decimal(15,2) NOT NULL DEFAULT '0.00',
  `cashbon` decimal(15,2) NOT NULL DEFAULT '0.00',
  `pot_kehadiran` decimal(15,2) NOT NULL DEFAULT '0.00',
  `pblt` decimal(15,2) NOT NULL DEFAULT '0.00',
  `gaji_bersih` decimal(15,2) NOT NULL DEFAULT '0.00',
  `status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'draft',
  `notes` text COLLATE utf8mb4_unicode_ci,
  `is_hr_modified` tinyint(1) NOT NULL DEFAULT '0',
  `hr_modified_by` bigint unsigned DEFAULT NULL,
  `hr_modified_at` datetime DEFAULT NULL,
  `created_by` bigint unsigned DEFAULT NULL,
  `updated_by` bigint unsigned DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `deleted_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uq_spv_payroll_snapshoot_uuid` (`uuid`),
  UNIQUE KEY `uq_spv_payroll_snapshoot_period_employee` (`work_base_id`,`pay_period_id`,`employee_id`,`segment`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `spv_schedule_roster`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `spv_schedule_roster` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `work_base_id` bigint unsigned NOT NULL,
  `pay_period_id` bigint unsigned NOT NULL,
  `employee_id` bigint unsigned NOT NULL,
  `employee_code` varchar(50) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `name` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `date` date NOT NULL,
  `work_pattern_id` bigint unsigned DEFAULT NULL,
  `work_pattern_code` varchar(50) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `shift_id` bigint unsigned DEFAULT NULL,
  `shift_code` varchar(50) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `external_code` varchar(20) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `original_shift_code` varchar(50) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `original_work_hour_start` time DEFAULT NULL,
  `original_work_hour_end` time DEFAULT NULL,
  `work_hour_start` time DEFAULT NULL,
  `work_hour_end` time DEFAULT NULL,
  `is_remapped` tinyint(1) NOT NULL DEFAULT '0',
  `is_sun` tinyint(1) NOT NULL DEFAULT '0',
  `is_sat` tinyint(1) NOT NULL DEFAULT '0',
  `is_holiday` tinyint(1) NOT NULL DEFAULT '0',
  `is_half_day` tinyint(1) NOT NULL DEFAULT '0',
  `source` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'core',
  `notes` text COLLATE utf8mb4_unicode_ci,
  `is_hr_modified` tinyint(1) NOT NULL DEFAULT '0',
  `hr_modified_by` bigint unsigned DEFAULT NULL,
  `hr_modified_at` datetime DEFAULT NULL,
  `created_by` bigint unsigned DEFAULT NULL,
  `updated_by` bigint unsigned DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `deleted_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uq_spv_schedule_roster_uuid` (`uuid`),
  UNIQUE KEY `uq_spv_schedule_roster_employee_date` (`work_base_id`,`employee_id`,`date`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `spv_wp_shift`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `spv_wp_shift` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `uuid` char(36) COLLATE utf8mb4_unicode_ci NOT NULL,
  `work_base_id` bigint unsigned NOT NULL,
  `record_type` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `source_id` bigint unsigned DEFAULT NULL,
  `code` varchar(50) COLLATE utf8mb4_unicode_ci NOT NULL,
  `name` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `work_pattern_type` varchar(50) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `external_code` varchar(20) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `work_hour_start` time DEFAULT NULL,
  `work_hour_end` time DEFAULT NULL,
  `break_start` time DEFAULT NULL,
  `break_end` time DEFAULT NULL,
  `details` longtext COLLATE utf8mb4_unicode_ci,
  `is_active` tinyint(1) NOT NULL DEFAULT '1',
  `is_hr_modified` tinyint(1) NOT NULL DEFAULT '0',
  `hr_modified_by` bigint unsigned DEFAULT NULL,
  `hr_modified_at` datetime DEFAULT NULL,
  `created_by` bigint unsigned DEFAULT NULL,
  `updated_by` bigint unsigned DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `deleted_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uq_spv_wp_shift_uuid` (`uuid`),
  UNIQUE KEY `uq_spv_wp_shift_code` (`work_base_id`,`record_type`,`code`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
