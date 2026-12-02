-- Approval signatures (2026-11-12).
--
-- An approved quotation prints its approver's signature, name and job title under
-- "Approved by:". Each user keeps a current signature; the approval copies it onto
-- the quotation, so the printed document never changes when the approver later
-- replaces their signature, changes title or leaves.

-- Every upload is a new row and rows are never updated or deleted: a quotation
-- approved with a signature keeps pointing at exactly that image. Stored in the
-- database rather than on disk so it needs no volume and is backed up with the data.
CREATE TABLE IF NOT EXISTS user_signatures (
    id BIGSERIAL PRIMARY KEY,
    -- The signer. SET NULL so deleting a user keeps the signatures their approvals print.
    user_id BIGINT REFERENCES users(id) ON DELETE SET NULL,
    content BYTEA NOT NULL,
    content_type VARCHAR(40) NOT NULL,
    width INTEGER NOT NULL,
    height INTEGER NOT NULL,
    -- Who uploaded it: the signer, or an admin on their behalf.
    uploaded_by_user_id BIGINT REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_user_signatures_user ON user_signatures(user_id);

ALTER TABLE users
    ADD COLUMN IF NOT EXISTS job_title VARCHAR(100),
    -- The current signature. Removing it only clears this pointer.
    ADD COLUMN IF NOT EXISTS signature_id BIGINT REFERENCES user_signatures(id) ON DELETE SET NULL;

-- The approval as signed, copied at approve time. Quotations approved before this
-- migration have none of it and print the empty signature line, as before.
ALTER TABLE quotations
    ADD COLUMN IF NOT EXISTS approved_by_user_id BIGINT REFERENCES users(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS approved_by_name VARCHAR(50),
    ADD COLUMN IF NOT EXISTS approved_by_job_title VARCHAR(100),
    ADD COLUMN IF NOT EXISTS approved_signature_id BIGINT REFERENCES user_signatures(id) ON DELETE RESTRICT;
