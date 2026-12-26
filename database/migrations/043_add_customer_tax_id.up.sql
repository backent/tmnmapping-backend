-- A customer's Tax ID (NPWP), printed on its quotations under the company name
-- (2026-12-23). Optional: NULL means none on record, and the document leaves the
-- line out. Free text, so both the 15-digit and the 16-digit NPWP fit, with or
-- without punctuation.
ALTER TABLE customers ADD COLUMN IF NOT EXISTS tax_id VARCHAR(50);
