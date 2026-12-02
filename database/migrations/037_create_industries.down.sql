-- Back to free text: each customer gets its industry's name.
ALTER TABLE customers ADD COLUMN IF NOT EXISTS industry VARCHAR(100);

UPDATE customers c
SET industry = i.name
FROM industries i
WHERE i.id = c.industry_id;

DROP INDEX IF EXISTS idx_customers_industry;
ALTER TABLE customers DROP COLUMN IF EXISTS industry_id;
DROP TABLE IF EXISTS industries;
