-- Lossy: the old schema allowed one row per customer+brand, so expired history that
-- has a newer row for the same pair is deleted. Expired rows with no newer row go back
-- to 'inactive'. Expiry dates written by 028 stay as they are.

DROP INDEX IF EXISTS idx_sales_assignments_expiry;

DELETE FROM sales_assignments old
WHERE old.status = 'expired'
  AND EXISTS (
      SELECT 1 FROM sales_assignments other
      WHERE other.customer_id = old.customer_id
        AND other.brand_id = old.brand_id
        AND other.id <> old.id
        AND (other.status <> 'expired' OR other.id > old.id)
  );

UPDATE sales_assignments SET status = 'inactive' WHERE status = 'expired';

DROP INDEX IF EXISTS unique_live_sales_assignment;
ALTER TABLE sales_assignments ADD CONSTRAINT unique_sales_assignment UNIQUE (customer_id, brand_id);

ALTER TABLE sales_assignments ALTER COLUMN registration_date DROP NOT NULL;
ALTER TABLE sales_assignments ALTER COLUMN expiry_date DROP NOT NULL;
ALTER TABLE sales_assignments DROP COLUMN IF EXISTS expired_at;

ALTER TABLE sales_assignments DROP CONSTRAINT IF EXISTS sales_assignments_status_check;
ALTER TABLE sales_assignments ADD CONSTRAINT sales_assignments_status_check
    CHECK (status IN ('active', 'inactive'));
