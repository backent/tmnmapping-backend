-- Going back to one discount per quotation would have to drop the discount of some
-- Placement lines, which would silently reprice what a quotation sold. Refuse
-- instead; whoever rolls back gives those lines one discount first.
DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM quotation_selections
        WHERE kind = 'placement'
        GROUP BY quotation_id
        HAVING COUNT(DISTINCT discount) > 1
    ) THEN
        RAISE EXCEPTION 'some quotations give their placement lines different discounts; give each quotation one discount before rolling back migration 041';
    END IF;
END $$;

-- A quotation still being edited goes back to its lines' discount, the one the old
-- code applies to the Placement total. A submitted one keeps the discount it was
-- routed on.
UPDATE quotations q
SET discount = s.discount
FROM quotation_selections s
WHERE s.quotation_id = q.id AND s.kind = 'placement' AND s.position = 0
  AND q.status IN ('draft', 'returned');

ALTER TABLE quotation_selections DROP CONSTRAINT IF EXISTS quotation_selections_net_check;
ALTER TABLE quotation_selections DROP CONSTRAINT IF EXISTS quotation_selections_discount_range;
ALTER TABLE quotation_selections
    DROP COLUMN IF EXISTS net_price,
    DROP COLUMN IF EXISTS discount_amount,
    DROP COLUMN IF EXISTS discount;
