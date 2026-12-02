-- Mapping users become admin: what migration 015 made of the same accounts, and the
-- only remaining role that keeps their write access to the mapping data.
UPDATE users SET role = 'admin' WHERE role = 'mapping_user';

ALTER TABLE users DROP CONSTRAINT IF EXISTS users_role_check;
ALTER TABLE users ADD CONSTRAINT users_role_check
    CHECK (role IN ('admin', 'sales', 'sales_admin', 'head_of_sales', 'head_of_business_control', 'ceo', 'freelance'));
