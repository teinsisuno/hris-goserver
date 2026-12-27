-- Resume Kehadiran kini menghitung HK dari att_prepares.hari_kerja (bisa pecahan
-- 0,5 / 0,75), jadi snapshot att_records.hari_kerja perlu menampung desimal.
ALTER TABLE `att_records`
  MODIFY COLUMN `hari_kerja` DECIMAL(5,2) NOT NULL DEFAULT '0.00';
