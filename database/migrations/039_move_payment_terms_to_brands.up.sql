-- Terms Of Payment belong to the brand, not the customer (2026-11-27).
--
-- A brand may carry its own terms, one per line. NULL means the template wording.
-- A new quotation starts from its brand's terms; each quotation still keeps its own
-- copy (quotations.payment_terms), so nothing already raised changes.
ALTER TABLE brands ADD COLUMN IF NOT EXISTS payment_terms TEXT;

-- A customer's own terms go to every one of its brands that has none yet.
UPDATE brands b
SET payment_terms = c.payment_terms
FROM customers c
WHERE c.id = b.customer_id
  AND c.payment_terms IS NOT NULL
  AND b.payment_terms IS NULL;

-- Customers no longer carry terms.
ALTER TABLE customers DROP COLUMN IF EXISTS payment_terms;
