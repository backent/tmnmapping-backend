package models

// QuotationSettingsTable holds settings admins keep for every quotation, one row
// per key (2026-12-23, migration 045).
var QuotationSettingsTable = "quotation_settings"

// QuotationSettingTermsConditions is the key of the master Terms & Conditions.
const QuotationSettingTermsConditions = "terms_conditions"

// QuotationTermsMaster is the master Terms & Conditions: one clause per line, what a
// quotation starts from when its brand has none of its own.
type QuotationTermsMaster struct {
	TermsConditions string `json:"terms_conditions"`
	UpdatedAt       string `json:"updated_at"`
	UpdatedByName   string `json:"updated_by_name"`
}
