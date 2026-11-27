-- Going back to one selection per side would have to throw lines away, which would
-- silently change what a quotation sold. Refuse instead; whoever rolls back decides
-- which lines to remove first.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM quotation_selections WHERE position > 0) THEN
        RAISE EXCEPTION 'quotations hold more than one line per side; remove the extra lines (position > 0) before rolling back migration 036';
    END IF;
END $$;

ALTER TABLE quotation_selections DROP CONSTRAINT IF EXISTS quotation_selections_position_check;
ALTER TABLE quotation_selections DROP CONSTRAINT IF EXISTS unique_quotation_selection_line;
ALTER TABLE quotation_selections
    ADD CONSTRAINT unique_quotation_selection_kind UNIQUE (quotation_id, kind);
ALTER TABLE quotation_selections DROP COLUMN IF EXISTS position;
