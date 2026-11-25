-- Add the work-day portion column to attendance prepare rows.
-- Allowed values: 1.00 (full day), 0.75, 0.50 (half day).
-- Run manually against hris_go (and the production database) because the Go
-- app has no automatic migration runner.

ALTER TABLE att_prepares
  ADD COLUMN hari_kerja DECIMAL(3,2) NOT NULL DEFAULT 1.00 AFTER late_minutes;
