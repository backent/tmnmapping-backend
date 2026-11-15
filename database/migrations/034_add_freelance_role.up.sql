-- Freelance role (2026-11-15): a seller with no access to the app. The account signs
-- in like any other but holds no permission; a sales admin or admin enters their
-- quotations on their behalf.
ALTER TABLE users DROP CONSTRAINT IF EXISTS users_role_check;
ALTER TABLE users ADD CONSTRAINT users_role_check
    CHECK (role IN ('admin', 'sales', 'sales_admin', 'head_of_sales', 'head_of_business_control', 'ceo', 'freelance'));
