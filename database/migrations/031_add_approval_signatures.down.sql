ALTER TABLE quotations
    DROP COLUMN IF EXISTS approved_signature_id,
    DROP COLUMN IF EXISTS approved_by_job_title,
    DROP COLUMN IF EXISTS approved_by_name,
    DROP COLUMN IF EXISTS approved_by_user_id;

ALTER TABLE users
    DROP COLUMN IF EXISTS signature_id,
    DROP COLUMN IF EXISTS job_title;

DROP TABLE IF EXISTS user_signatures;
