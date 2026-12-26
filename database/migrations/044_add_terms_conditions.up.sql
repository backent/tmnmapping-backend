-- Terms & Conditions per brand and per quotation (2026-12-23), the way Terms Of
-- Payment work (migrations 030, 039).
--
-- A brand may carry its own clauses, one per line; NULL means the template wording.
-- A new quotation starts from its brand's clauses and keeps its own copy, so editing
-- a brand never rewrites a quotation already raised. Existing quotations keep the
-- 2026 template wording they were raised under; the column is then required, so
-- every quotation prints the clauses stored on it.
ALTER TABLE brands ADD COLUMN IF NOT EXISTS terms_conditions TEXT;

ALTER TABLE quotations ADD COLUMN IF NOT EXISTS terms_conditions TEXT;

UPDATE quotations
SET terms_conditions = E'This quotation is having legal force and binding effect on client and TMN\nAdvertising Tax included\nMedia Plan will be sent after Quotation Signed\nAdvertiser must send Purchase Order as confirmation 7 working days before campaign start\nAdvertiser must provide contents in accordance with the requirements set out in TMN - Content Standardization Guideline\nContents for any advertisements must adhere to TMN’s technical specifications and be delivered to TMN on Monday one week before placement date\nBuilding List & Summary Media Performance Attached in Separated Document\nDue to external and technical factors, there is a possibility the screens will be error maximun error recorded internally is 5% from total screen\nCancelation Policies : 50% of the total amount stated in Signed Quotation will be charged if cancellation is made before PO. 100% of the total amount stated in Signed Quotation will be charged if cancellation is made after PO\nIn order to support the implementation of cooperation based on this quotation, each Party is permitted to use the names, logos, promotional materials of all kinds of intellectual property rights of the other Party. Including and limited if there is a promo code and talent project, will be attached in separated document.'
WHERE terms_conditions IS NULL;

ALTER TABLE quotations ALTER COLUMN terms_conditions SET NOT NULL;
