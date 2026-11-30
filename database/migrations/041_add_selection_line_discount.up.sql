-- A discount on every Placement line (2026-11-30).
--
-- A quotation used to carry one customer discount, applied to the Placement total.
-- Each Placement line (one package, or a group of buildings) now carries its own
-- discount, so Package A can go at 20% and Package B at 80% on one quotation.
--
-- Each line keeps what its discount works out to, so the printed document reads
-- straight from the line:
--   discount_amount = round(gross_price × discount / 100)
--   net_price       = gross_price − discount_amount
-- A Bonus line is free: it is stored at 100%, all of its gross discounted, nett 0.
--
-- quotations.discount stays the figure that routes approval, but it is now the
-- discount across the whole deal, Bonus included (decided with the user 2026-11-30):
--   (total gross − total nett) / total gross
-- Quotations submitted before keep the discount they were routed on.
--
-- Existing lines take their quotation's discount, so no total changes.

ALTER TABLE quotation_selections
    ADD COLUMN IF NOT EXISTS discount NUMERIC(5,2) NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS discount_amount NUMERIC(18,0) NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS net_price NUMERIC(18,0) NOT NULL DEFAULT 0;

UPDATE quotation_selections s
SET discount = q.discount,
    discount_amount = ROUND(s.gross_price * q.discount / 100),
    net_price = s.gross_price - ROUND(s.gross_price * q.discount / 100)
FROM quotations q
WHERE q.id = s.quotation_id AND s.kind = 'placement';

UPDATE quotation_selections
SET discount = 100, discount_amount = gross_price, net_price = 0
WHERE kind = 'bonus';

ALTER TABLE quotation_selections
    ADD CONSTRAINT quotation_selections_discount_range CHECK (discount >= 0 AND discount <= 100),
    ADD CONSTRAINT quotation_selections_net_check CHECK (
        discount_amount >= 0 AND net_price >= 0 AND discount_amount + net_price = gross_price);
