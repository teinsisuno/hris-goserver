ALTER TABLE `employee_period_members`
  ADD COLUMN `groups` json DEFAULT NULL AFTER `work_base_id`,
  ADD COLUMN `salary_snapshot` json DEFAULT NULL AFTER `groups`,
  ADD COLUMN `manual_insentif` decimal(15,2) NOT NULL DEFAULT '0.00' AFTER `salary_snapshot`,
  ADD COLUMN `pot_bank` decimal(15,2) NOT NULL DEFAULT '0.00' AFTER `manual_insentif`,
  ADD COLUMN `revisi` decimal(15,2) NOT NULL DEFAULT '0.00' AFTER `pot_bank`;
