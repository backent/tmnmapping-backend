-- Mapping user role (2026-12-01): runs the mapping application -- map, dashboard,
-- buildings, POIs, building restrictions, saved polygons, master data, sales
-- packages -- without the quotation side or user administration. See models/role.go.
--
-- It exists for the accounts that predate the quotation release. Migration 015 turned
-- every legacy 'user' into 'admin' so that nobody lost access; mapping user is the
-- role that keeps exactly the access those accounts had, and they are moved onto it
-- per account after deploy (docs/PRODUCTION_MIGRATION_REHEARSAL.md), not here: which
-- accounts stay admin is a decision about people, not schema.
ALTER TABLE users DROP CONSTRAINT IF EXISTS users_role_check;
ALTER TABLE users ADD CONSTRAINT users_role_check
    CHECK (role IN ('admin', 'sales', 'sales_admin', 'head_of_sales', 'head_of_business_control', 'ceo', 'freelance', 'mapping_user'));
