-- Quotation settings kept by admins (2026-12-23). First the master Terms &
-- Conditions: what a quotation starts from when its brand has none of its own.
-- Admin and sales admin edit it; it starts as the 2026 template wording.
CREATE TABLE IF NOT EXISTS quotation_settings (
    key                VARCHAR(64) PRIMARY KEY,
    value              TEXT NOT NULL,
    updated_at         TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_by_user_id BIGINT REFERENCES users(id) ON DELETE SET NULL
);

INSERT INTO quotation_settings (key, value)
VALUES ('terms_conditions', E'This quotation is having legal force and binding effect on client and TMN\nAdvertising Tax included\nMedia Plan will be sent after Quotation Signed\nAdvertiser must send Purchase Order as confirmation 7 working days before campaign start\nAdvertiser must provide contents in accordance with the requirements set out in TMN - Content Standardization Guideline\nContents for any advertisements must adhere to TMN’s technical specifications and be delivered to TMN on Monday one week before placement date\nBuilding List & Summary Media Performance Attached in Separated Document\nDue to external and technical factors, there is a possibility the screens will be error maximun error recorded internally is 5% from total screen\nCancelation Policies : 50% of the total amount stated in Signed Quotation will be charged if cancellation is made before PO. 100% of the total amount stated in Signed Quotation will be charged if cancellation is made after PO\nIn order to support the implementation of cooperation based on this quotation, each Party is permitted to use the names, logos, promotional materials of all kinds of intellectual property rights of the other Party. Including and limited if there is a promo code and talent project, will be attached in separated document.')
ON CONFLICT (key) DO NOTHING;
