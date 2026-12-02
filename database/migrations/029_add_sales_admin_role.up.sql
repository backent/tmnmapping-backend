-- Sales admin role (2026-11-11): admin for everything quotation-related, short of
-- approving. See docs/SALES_ADMIN_ROLE.md.
ALTER TABLE users DROP CONSTRAINT IF EXISTS users_role_check;
ALTER TABLE users ADD CONSTRAINT users_role_check
    CHECK (role IN ('admin', 'sales', 'sales_admin', 'head_of_sales', 'head_of_business_control', 'ceo'));
