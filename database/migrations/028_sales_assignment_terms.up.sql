-- Sales assignments become terms that run out (2026-11-09).
--
-- A PIC holds a brand for 3 months from the registration date; every approved
-- quotation the PIC owns for that brand restarts the 3 months. A daily job marks a
-- term that ran out as 'expired', and an expired row is frozen as history: it cannot
-- be edited or deleted. Giving the brand to someone, even the same PIC again, means
-- creating a new assignment.

-- 1. 'expired' is a status, and when it happened is recorded.
ALTER TABLE sales_assignments DROP CONSTRAINT IF EXISTS sales_assignments_status_check;
ALTER TABLE sales_assignments ADD CONSTRAINT sales_assignments_status_check
    CHECK (status IN ('active', 'inactive', 'expired'));
ALTER TABLE sales_assignments ADD COLUMN IF NOT EXISTS expired_at TIMESTAMP;

-- 2. One live assignment per customer+brand, any number of expired ones behind it.
ALTER TABLE sales_assignments DROP CONSTRAINT IF EXISTS unique_sales_assignment;
CREATE UNIQUE INDEX IF NOT EXISTS unique_live_sales_assignment
    ON sales_assignments (customer_id, brand_id) WHERE status <> 'expired';

-- 3. Every term has both dates. Existing rows run 3 months from their registration
--    date (or the day they were entered, when none was given), whatever expiry they
--    had before. Postgres clamps to the month's end (30 Nov + 3 months = 28 Feb), the
--    same as the application.
UPDATE sales_assignments SET registration_date = created_at::date WHERE registration_date IS NULL;
UPDATE sales_assignments SET expiry_date = (registration_date + INTERVAL '3 months')::date;
ALTER TABLE sales_assignments ALTER COLUMN registration_date SET NOT NULL;
ALTER TABLE sales_assignments ALTER COLUMN expiry_date SET NOT NULL;

-- 4. Terms that already ran out expire now, on the WIB calendar. The daily job keeps
--    this true from here on.
UPDATE sales_assignments
SET status = 'expired', expired_at = CURRENT_TIMESTAMP, updated_at = CURRENT_TIMESTAMP
WHERE status <> 'expired'
  AND expiry_date < (CURRENT_TIMESTAMP AT TIME ZONE 'Asia/Jakarta')::date;

CREATE INDEX IF NOT EXISTS idx_sales_assignments_expiry
    ON sales_assignments (expiry_date) WHERE status <> 'expired';
