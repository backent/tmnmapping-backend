ALTER TABLE quotation_selections DROP CONSTRAINT IF EXISTS quotation_selections_spots_base_check;
ALTER TABLE quotation_selections DROP COLUMN IF EXISTS spots_base;
