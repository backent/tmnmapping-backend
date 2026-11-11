-- Terms of payment per quotation (2026-11-11). The down payment depends on the
-- customer, so the seller may change the default on each quotation. Existing rows
-- keep the 2026 template wording they were raised under; the column is then
-- required, so every quotation prints the terms stored on it.
ALTER TABLE quotations ADD COLUMN IF NOT EXISTS payment_terms TEXT;

UPDATE quotations
SET payment_terms = E'50% Down Payment before campaign start (The invoice need to be pay within 30 days after received the invoice)\n50% Final Payment after campaign end'
WHERE payment_terms IS NULL;

ALTER TABLE quotations ALTER COLUMN payment_terms SET NOT NULL;
