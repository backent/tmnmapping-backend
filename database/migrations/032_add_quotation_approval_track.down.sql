ALTER TABLE quotations DROP CONSTRAINT IF EXISTS quotations_approval_track_check;
ALTER TABLE quotations DROP COLUMN IF EXISTS approval_track;
