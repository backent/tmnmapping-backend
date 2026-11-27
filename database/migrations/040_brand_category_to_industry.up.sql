-- A brand's category becomes an industry from the industry list (2026-11-27).
--
-- brands.category was free text, the problem customers.industry had before migration
-- 037. A brand now picks from the same `industries` list as its customer, by id.

-- Carry the free text over. A category that is already an industry (ignoring case and
-- extra spaces) links to it; any other becomes a new industry, spelled the way most
-- brands typed it.
INSERT INTO industries (name)
SELECT DISTINCT ON (lower(spelling)) spelling
FROM (
    SELECT regexp_replace(btrim(category), '\s+', ' ', 'g') AS spelling, COUNT(*) AS uses
    FROM brands
    WHERE category IS NOT NULL AND btrim(category) <> ''
    GROUP BY 1
) typed
WHERE NOT EXISTS (SELECT 1 FROM industries i WHERE lower(i.name) = lower(typed.spelling))
ORDER BY lower(spelling), uses DESC, spelling;

ALTER TABLE brands
    ADD COLUMN IF NOT EXISTS industry_id BIGINT REFERENCES industries(id) ON DELETE RESTRICT;

UPDATE brands b
SET industry_id = i.id
FROM industries i
WHERE lower(i.name) = lower(regexp_replace(btrim(b.category), '\s+', ' ', 'g'));

CREATE INDEX IF NOT EXISTS idx_brands_industry ON brands(industry_id);

ALTER TABLE brands DROP COLUMN IF EXISTS category;
