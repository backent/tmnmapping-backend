-- Puts the terms back on customers (2026-11-27). A customer takes the terms most of
-- its brands hold; a customer whose brands have none goes back to the template.
ALTER TABLE customers ADD COLUMN IF NOT EXISTS payment_terms TEXT;

UPDATE customers c
SET payment_terms = picked.payment_terms
FROM (
    SELECT DISTINCT ON (customer_id) customer_id, payment_terms
    FROM brands
    WHERE payment_terms IS NOT NULL
    GROUP BY customer_id, payment_terms
    ORDER BY customer_id, count(*) DESC, payment_terms
) picked
WHERE picked.customer_id = c.id;

ALTER TABLE brands DROP COLUMN IF EXISTS payment_terms;
