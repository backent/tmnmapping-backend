-- Who changed a building price or a sales package, when, from what to what, and
-- whether it came from the form or a spreadsheet upload (2026-11-26).
--
-- Until now both tables kept only updated_at, so nobody could tell who repriced a
-- building or whether an import did it. Same shape as building_changes (migration
-- 025), deliberately: one row per changed FIELD, written by the application in the
-- same transaction as the change, and the history outlives the row it describes.
--
-- change_id is new here. Every row written by ONE save shares it, so a form save that
-- touches three fields reads back as one history entry with three lines rather than
-- three unrelated rows. An upload additionally shares batch_id, which names the file.
-- History before this migration cannot be recovered.

-- One row per applied spreadsheet upload, so an import's history can say which file
-- it came from. A preview (dry run) writes nothing here.
CREATE TABLE IF NOT EXISTS import_batches (
    id UUID PRIMARY KEY,
    kind VARCHAR(40) NOT NULL,
    file_name VARCHAR(255),

    actor_user_id BIGINT,
    -- The role AT THE TIME. Roles change; the audit trail should not change with them.
    actor_role VARCHAR(40),

    row_count INTEGER NOT NULL DEFAULT 0,
    created_count INTEGER NOT NULL DEFAULT 0,
    updated_count INTEGER NOT NULL DEFAULT 0,
    unchanged_count INTEGER NOT NULL DEFAULT 0,

    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,

    FOREIGN KEY (actor_user_id) REFERENCES users(id) ON DELETE SET NULL,
    CONSTRAINT import_batches_kind_check CHECK (
        kind IN ('building_prices', 'sales_packages'))
);

CREATE INDEX IF NOT EXISTS idx_import_batches_created ON import_batches(created_at DESC);

-- A building has one weekly price, so one row per price change.
CREATE TABLE IF NOT EXISTS building_price_changes (
    id BIGSERIAL PRIMARY KEY,

    -- Points at the BUILDING, not the building_prices row: a price is deleted and
    -- set again under a new id, and its history must stay in one place. SET NULL so
    -- the record survives the building itself being deleted.
    building_id BIGINT,
    -- Denormalised so the history stays readable afterwards.
    iris_code VARCHAR(100),
    building_name VARCHAR(255) NOT NULL,

    actor_user_id BIGINT,
    actor_role VARCHAR(40),

    action VARCHAR(20) NOT NULL,
    source VARCHAR(20) NOT NULL,

    change_id UUID NOT NULL,
    batch_id UUID,

    -- Null on creation (no old price) and on deletion (no new price).
    old_price BIGINT,
    new_price BIGINT,

    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,

    FOREIGN KEY (building_id) REFERENCES buildings(id) ON DELETE SET NULL,
    FOREIGN KEY (actor_user_id) REFERENCES users(id) ON DELETE SET NULL,
    FOREIGN KEY (batch_id) REFERENCES import_batches(id),
    CONSTRAINT building_price_changes_action_check CHECK (
        action IN ('created', 'updated', 'deleted')),
    CONSTRAINT building_price_changes_source_check CHECK (
        source IN ('form', 'import')),
    -- An import writes under a batch; nothing else does.
    CONSTRAINT building_price_changes_batch_matches_source CHECK (
        (source = 'import' AND batch_id IS NOT NULL) OR
        (source <> 'import' AND batch_id IS NULL))
);

CREATE INDEX IF NOT EXISTS idx_building_price_changes_building ON building_price_changes(building_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_building_price_changes_change ON building_price_changes(change_id);
CREATE INDEX IF NOT EXISTS idx_building_price_changes_batch ON building_price_changes(batch_id);
CREATE INDEX IF NOT EXISTS idx_building_price_changes_actor ON building_price_changes(actor_user_id, created_at DESC);

-- One row per changed package field. The building list is one field, `buildings`,
-- whose old_value / new_value hold the REMOVED and ADDED buildings as a JSON array
-- of IRIS codes (the building name where it has none), not the whole list twice.
CREATE TABLE IF NOT EXISTS sales_package_changes (
    id BIGSERIAL PRIMARY KEY,

    -- SET NULL, never CASCADE: the record of a deleted package must not go with it.
    sales_package_id BIGINT,
    package_code VARCHAR(50),
    package_name VARCHAR(255) NOT NULL,

    actor_user_id BIGINT,
    actor_role VARCHAR(40),

    action VARCHAR(20) NOT NULL,
    source VARCHAR(20) NOT NULL,

    change_id UUID NOT NULL,
    batch_id UUID,

    field VARCHAR(64),
    old_value TEXT,
    new_value TEXT,

    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,

    FOREIGN KEY (sales_package_id) REFERENCES sales_packages(id) ON DELETE SET NULL,
    FOREIGN KEY (actor_user_id) REFERENCES users(id) ON DELETE SET NULL,
    FOREIGN KEY (batch_id) REFERENCES import_batches(id),
    CONSTRAINT sales_package_changes_action_check CHECK (
        action IN ('created', 'updated', 'deleted')),
    CONSTRAINT sales_package_changes_source_check CHECK (
        source IN ('form', 'import')),
    CONSTRAINT sales_package_changes_update_has_field CHECK (
        action <> 'updated' OR field IS NOT NULL),
    CONSTRAINT sales_package_changes_batch_matches_source CHECK (
        (source = 'import' AND batch_id IS NOT NULL) OR
        (source <> 'import' AND batch_id IS NULL))
);

CREATE INDEX IF NOT EXISTS idx_sales_package_changes_package ON sales_package_changes(sales_package_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_sales_package_changes_code ON sales_package_changes(package_code, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_sales_package_changes_change ON sales_package_changes(change_id);
CREATE INDEX IF NOT EXISTS idx_sales_package_changes_batch ON sales_package_changes(batch_id);
CREATE INDEX IF NOT EXISTS idx_sales_package_changes_actor ON sales_package_changes(actor_user_id, created_at DESC);
