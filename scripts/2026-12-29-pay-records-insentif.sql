-- Tambah kolom insentif pada pay_records dan isi dari
-- employee_period_members.manual_insentif.
ALTER TABLE `pay_records`
  ADD COLUMN `insentif` decimal(15,2) NOT NULL DEFAULT '0.00' AFTER `premi`;

UPDATE `pay_records` pr
SET pr.insentif = COALESCE((
  SELECT m.manual_insentif
  FROM `employee_period_members` m
  WHERE m.employee_id = pr.employee_id
    AND m.pay_period_id = pr.pay_period_id
  ORDER BY m.id
  LIMIT 1
), 0.00);
