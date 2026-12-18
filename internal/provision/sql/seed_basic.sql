-- Pengaturan dasar untuk instance/perusahaan baru.
-- Nilai mengikuti default aplikasi (system_settings.go) dan tipe pola kerja
-- standar sistem. UUID dan timestamp diisi oleh MySQL.

SET NAMES utf8mb4;

INSERT INTO system_settings
  (uuid, scope_type, version, `group`, `key`, value, type, created_by, updated_by, created_at, updated_at)
VALUES
  (UUID(), 'instance', 1, 'general', 'timezone', 'Asia/Jakarta', 'string', 1, 1, NOW(), NOW()),
  (UUID(), 'instance', 1, 'general', 'date_format', 'DD/MM/YYYY', 'string', 1, 1, NOW(), NOW()),
  (UUID(), 'instance', 1, 'general', 'language', 'id', 'string', 1, 1, NOW(), NOW()),
  (UUID(), 'instance', 1, 'general', 'currency', 'IDR', 'string', 1, 1, NOW(), NOW()),
  (UUID(), 'instance', 1, 'employee', 'contract_type', 'permanent', 'string', 1, 1, NOW(), NOW()),
  (UUID(), 'instance', 1, 'employee', 'probation_period', '3', 'integer', 1, 1, NOW(), NOW()),
  (UUID(), 'instance', 1, 'employee', 'notice_period', '30', 'integer', 1, 1, NOW(), NOW());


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

INSERT INTO `sch_work_pattern_types` (`id`, `uuid`, `code`, `name`, `label`, `keterangan`, `created_by`, `updated_by`, `synced_at`, `created_at`, `updated_at`, `deleted_at`) VALUES (1,'691e7b9c-a115-4466-a147-06710e419b4e','FIXED','FIXED','FIXED','Tipe pola kerja FIXED',NULL,NULL,NULL,'2026-10-10 04:05:22','2026-10-10 04:05:22',NULL),(2,'4405b5c6-471e-4d5c-bfde-92dcd48551ef','FLEX-SHIFT','FLEX-SHIFT','FLEX-SHIFT','Tipe pola kerja FLEX-SHIFT',NULL,NULL,NULL,'2026-10-10 04:05:22','2026-10-10 04:05:22',NULL),(3,'3882c1ca-006c-413f-b10e-d5ac894040e5','SHIFT','SHIFT','SHIFT','Tipe pola kerja SHIFT',NULL,NULL,NULL,'2026-10-10 04:05:22','2026-10-10 04:05:22',NULL),(4,'da6ec838-9336-4dee-951c-0751ed5e67e4','LONGSHIFT','LONGSHIFT','LONGSHIFT','Tipe pola kerja LONGSHIFT',NULL,NULL,NULL,'2026-10-10 04:05:22','2026-10-10 04:05:22',NULL),(5,'aaa59d25-f527-412f-8f4f-43b354927d9e','SPLIT','SPLIT','SPLIT','Tipe pola kerja SPLIT',NULL,NULL,NULL,'2026-10-10 04:05:22','2026-10-10 04:05:22',NULL),(6,'5a04532e-c344-4386-9e5f-bcb57a2e0ee8','FLEXI','FLEXI','FLEXI','Tipe pola kerja FLEXI',NULL,NULL,NULL,'2026-10-10 04:05:22','2026-10-10 04:05:22',NULL),(7,'10dc9192-b233-44e3-a3b9-48a5d0b3f626','HOURLY','HOURLY','HOURLY','Tipe pola kerja HOURLY',NULL,NULL,NULL,'2026-10-10 04:05:22','2026-10-10 04:05:22',NULL),(8,'4b9152e8-cf57-4eee-bb75-be1cc61cacff','ON_CAL','ON_CAL','ON_CAL','Tipe pola kerja ON_CAL',NULL,NULL,NULL,'2026-10-10 04:05:22','2026-10-10 04:05:22',NULL),(9,'b527d283-c990-463b-9c4d-6b32aabaebdd','SEASONAL','SEASONAL','SEASONAL','Tipe pola kerja SEASONAL',NULL,NULL,NULL,'2026-10-10 04:05:22','2026-10-10 04:05:22',NULL);
/*!40103 SET TIME_ZONE=@OLD_TIME_ZONE */;

/*!40101 SET SQL_MODE=@OLD_SQL_MODE */;
/*!40014 SET FOREIGN_KEY_CHECKS=@OLD_FOREIGN_KEY_CHECKS */;
/*!40014 SET UNIQUE_CHECKS=@OLD_UNIQUE_CHECKS */;
/*!40101 SET CHARACTER_SET_CLIENT=@OLD_CHARACTER_SET_CLIENT */;
/*!40101 SET CHARACTER_SET_RESULTS=@OLD_CHARACTER_SET_RESULTS */;
/*!40101 SET COLLATION_CONNECTION=@OLD_COLLATION_CONNECTION */;
/*!40111 SET SQL_NOTES=@OLD_SQL_NOTES */;

