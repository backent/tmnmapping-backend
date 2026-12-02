-- Freelancers become sales: the closest role that keeps their quotations owned.
UPDATE users SET role = 'sales' WHERE role = 'freelance';

ALTER TABLE users DROP CONSTRAINT IF EXISTS users_role_check;
ALTER TABLE users ADD CONSTRAINT users_role_check
    CHECK (role IN ('admin', 'sales', 'sales_admin', 'head_of_sales', 'head_of_business_control', 'ceo'));
