-- Approval track per quotation (2026-11-15).
--
-- A quotation owned (as the brand's PIC) by someone with the sales or sales_admin
-- role goes through Head of Sales, Business Control or the CEO by discount ('sales').
-- Any other owner skips Head of Sales: Business Control below 70%, the CEO from 70%
-- ('executive'). The track is fixed at submit, with the approver, so a later role
-- change does not redraw a quotation's approval history.

ALTER TABLE quotations
    ADD COLUMN IF NOT EXISTS approval_track VARCHAR(20);

-- Everything submitted before this was routed the sales way. Drafts stay NULL: their
-- track follows the owner until they are submitted.
UPDATE quotations SET approval_track = 'sales' WHERE status <> 'draft' AND approval_track IS NULL;

ALTER TABLE quotations
    ADD CONSTRAINT quotations_approval_track_check
    CHECK (approval_track IS NULL OR approval_track IN ('sales', 'executive'));
