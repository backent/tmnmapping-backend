-- Sales admins become sales: the closest role that keeps them signed in and quoting.
UPDATE users SET role = 'sales' WHERE role = 'sales_admin';

ALTER TABLE users DROP CONSTRAINT IF EXISTS users_role_check;
ALTER TABLE users ADD CONSTRAINT users_role_check
    CHECK (role IN ('admin', 'sales', 'head_of_sales', 'head_of_business_control', 'ceo'));
