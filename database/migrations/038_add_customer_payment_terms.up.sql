-- Terms of payment per customer (2026-11-27).
--
-- The down payment depends on the customer, so each customer may carry its own
-- "Terms Of Payment" wording, one term per line. A new quotation for that customer
-- starts from it and may still be changed on that one quotation; the quotation keeps
-- its own copy (quotations.payment_terms, migration 030), so changing a customer later
-- never rewrites a quotation already raised.
--
-- NULL means the customer uses the template wording.
ALTER TABLE customers ADD COLUMN IF NOT EXISTS payment_terms TEXT;
