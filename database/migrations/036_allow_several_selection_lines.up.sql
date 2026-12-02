-- Several lines per side (2026-11-27).
--
-- A quotation used to hold at most one selection per side (Placement, Bonus), so a
-- package side held exactly one package. Each side is now a list of lines: every line
-- is one package, or a group of buildings, with its own TVC duration, spots and weeks.
-- A line keeps the shape a selection always had, so no data moves: every existing
-- quotation becomes one line per side, at position 0.
--
-- The side's gross is the sum of its lines, and the customer discount still applies to
-- the Placement total, so the stored totals and approval routing do not change.

ALTER TABLE quotation_selections
    ADD COLUMN IF NOT EXISTS position INTEGER NOT NULL DEFAULT 0;

ALTER TABLE quotation_selections
    DROP CONSTRAINT IF EXISTS unique_quotation_selection_kind;

ALTER TABLE quotation_selections
    ADD CONSTRAINT unique_quotation_selection_line UNIQUE (quotation_id, kind, position),
    ADD CONSTRAINT quotation_selections_position_check CHECK (position >= 0);
