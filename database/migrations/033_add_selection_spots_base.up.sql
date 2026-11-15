-- Spot bases 60 and 90 (2026-11-15).
--
-- A price now buys 15 seconds at 60 OR 90 spots a day for a week (both at the base
-- rate; it was 180). A higher frequency is a multiple of the base the seller picked,
-- and 180 can be 60 × 3 or 90 × 2, so each selection stores the base it is priced on.

ALTER TABLE quotation_selections
    ADD COLUMN IF NOT EXISTS spots_base INTEGER;

-- Already priced (pending or approved): keep the old base, so the multiplier still
-- reads as it was priced. Those are not repriced.
UPDATE quotation_selections s
SET spots_base = 180
FROM quotations q
WHERE q.id = s.quotation_id AND q.status NOT IN ('draft', 'returned') AND s.spots_base IS NULL;

-- Drafts and returned quotations are repriced on (re)submit under the new bases.
-- 90 wins where both reach the value, so 180 becomes 90 × 2.
UPDATE quotation_selections
SET spots_base = CASE
    WHEN spots % 90 = 0 AND spots / 90 BETWEEN 1 AND 5 THEN 90
    WHEN spots % 60 = 0 AND spots / 60 BETWEEN 1 AND 5 THEN 60
    ELSE 90
END
WHERE spots_base IS NULL;

ALTER TABLE quotation_selections
    ALTER COLUMN spots_base SET NOT NULL,
    ADD CONSTRAINT quotation_selections_spots_base_check CHECK (spots_base IN (60, 90, 180));
