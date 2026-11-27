-- Back to free text: each brand's category is its industry's name. Industries this
-- migration added stay on the list; customers may have picked them since.
ALTER TABLE brands ADD COLUMN IF NOT EXISTS category VARCHAR(100);

UPDATE brands b
SET category = i.name
FROM industries i
WHERE i.id = b.industry_id;

DROP INDEX IF EXISTS idx_brands_industry;
ALTER TABLE brands DROP COLUMN IF EXISTS industry_id;
