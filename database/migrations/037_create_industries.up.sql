-- Industries become a master list (2026-11-27).
--
-- customers.industry was free text, so the same industry could be typed several ways
-- ("F&B", "Food & Beverage", "food & beverage "). It is now chosen from `industries`,
-- which admin and sales admin maintain, and a customer points at one by id.

CREATE TABLE IF NOT EXISTS industries (
    id BIGSERIAL PRIMARY KEY,
    name VARCHAR(100) NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'active',
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT industries_status_check CHECK (status IN ('active', 'inactive')),
    CONSTRAINT industries_name_not_blank CHECK (btrim(name) <> '')
);

-- One industry per name, whatever its case. The application trims a name and collapses
-- its inner spaces before saving, so this is the whole comparison.
CREATE UNIQUE INDEX IF NOT EXISTS unique_industries_name_ci ON industries (lower(name));

-- Carry the free text over: one industry per distinct value, ignoring case and extra
-- spaces. Where a value was typed several ways, the spelling most customers used wins.
INSERT INTO industries (name)
SELECT DISTINCT ON (lower(spelling)) spelling
FROM (
    SELECT regexp_replace(btrim(industry), '\s+', ' ', 'g') AS spelling, COUNT(*) AS uses
    FROM customers
    WHERE industry IS NOT NULL AND btrim(industry) <> ''
    GROUP BY 1
) typed
ORDER BY lower(spelling), uses DESC, spelling;

ALTER TABLE customers
    ADD COLUMN IF NOT EXISTS industry_id BIGINT REFERENCES industries(id) ON DELETE RESTRICT;

UPDATE customers c
SET industry_id = i.id
FROM industries i
WHERE lower(i.name) = lower(regexp_replace(btrim(c.industry), '\s+', ' ', 'g'));

CREATE INDEX IF NOT EXISTS idx_customers_industry ON customers(industry_id);

ALTER TABLE customers DROP COLUMN IF EXISTS industry;
