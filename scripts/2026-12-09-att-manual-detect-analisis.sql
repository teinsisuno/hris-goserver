ALTER TABLE att_manual_detect
  CHANGE COLUMN status review_status VARCHAR(20) NOT NULL DEFAULT 'perhatian';

UPDATE att_manual_detect
SET review_status = 'perhatian'
WHERE review_status = 'draft';

ALTER TABLE att_manual_detect
  ADD COLUMN status VARCHAR(20) NULL AFTER review_status,
  ADD COLUMN hari_kerja DECIMAL(3,1) NULL AFTER status,
  ADD COLUMN waktu_kerja INT NULL AFTER hari_kerja,
  ADD COLUMN overtime INT NULL AFTER waktu_kerja;
