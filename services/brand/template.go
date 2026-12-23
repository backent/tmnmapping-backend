package brand

import "github.com/malikabdulaziz/tmn-backend/spreadsheets"

var TemplateColumns = []spreadsheets.SheetColumn{
	{
		Key: "code", Header: "Brand Code", Required: true, Example: "BRND-001",
		Note: "Unique identifier for the brand. Re-uploading the same code updates that brand instead of creating a duplicate.",
	},
	{
		Key: "customer_code", Header: "Customer Code", Required: true, Example: "CUST-001",
		Note: "Must match a Customer Code that already exists. Upload the customer file first.",
	},
	{
		Key: "name", Header: "Brand Name", Required: true, Example: "Kopi Kenangan",
		Note: "The advertiser brand a quotation is raised for.",
	},
	{
		Key: "industry", Header: "Industry", Required: false, Example: "Food & Beverage",
		Note: "Optional. A name from the industry list (Sales → Industries), the same list customers use. Case and extra spaces are ignored. A file with this column headed Category, as before, is read the same way.",
	},
	{
		Key: "status", Header: "Status", Required: false, Example: "active",
		Note: "active or inactive. Defaults to active when left blank.",
	},
	{
		Key: "attention_to", Header: "Attention To", Required: true, Example: "Budi Santoso",
		Note: "The person a quotation for this brand is addressed to. Printed on the quotation document.",
	},
	{
		Key: "job_title", Header: "Job Title", Required: true, Example: "Marketing Director",
		Note: "Their job title, printed beneath their name on the quotation document.",
	},
	{
		Key: "contact_phone", Header: "Contact Phone", Required: true, Example: "+62 812 3456 7890",
		Note: "Contact number printed on the quotation document.",
	},
	{
		Key: "contact_email", Header: "Contact Email", Required: true, Example: "budi@example.com",
		Note: "Contact email printed on the quotation document.",
	},
	{
		Key: "payment_terms", Header: "Terms Of Payment", Required: false,
		Example: "50% Down Payment before campaign start\n50% Final Payment after campaign end",
		Note:    "Optional. The brand's Terms Of Payment, one term per line: start a new line inside the cell with Alt+Enter (Option+Enter on a Mac). A new quotation for the brand starts from them. Up to 500 characters. Left blank, a new brand uses the template wording and an existing brand keeps the terms it has.",
	},
	{
		Key: "terms_conditions", Header: "Terms And Conditions", Required: false,
		Example: "This quotation is having legal force and binding effect on client and TMN\nAdvertising Tax included",
		Note:    "Optional (2026-12-23). The brand's Terms & Conditions, one clause per line: start a new line inside the cell with Alt+Enter (Option+Enter on a Mac). Don't number them; the document does. A new quotation for the brand starts from them. Up to 3000 characters. Left blank, a new brand uses the template wording and an existing brand keeps the clauses it has.",
	},
}

// maxPaymentTermsLength matches the brand form's limit (web/brand, max=500).
const maxPaymentTermsLength = 500

// maxTermsConditionsLength matches the brand form's limit (web/brand, max=3000).
const maxTermsConditionsLength = 3000

// brandContactError reports what is missing from a brand's contact, or "" when it is
// complete.
//
// A quotation is addressed to a person, and the printed document carries all four
// fields, so a brand without them cannot be quoted usefully. Kept beside the template
// columns so the spreadsheet rule and the column list stay together.
func brandContactError(attentionTo, jobTitle, contactPhone, contactEmail string) string {
	switch {
	case attentionTo == "":
		return "Attention To is required"
	case jobTitle == "":
		return "Job Title is required"
	case contactPhone == "":
		return "Contact Phone is required"
	case contactEmail == "":
		return "Contact Email is required"
	}

	return ""
}

// legacyCategoryColumn reads the industry from a column headed "Category", as brand
// files were before 2026-11-27.
var legacyCategoryColumn = []spreadsheets.SheetColumn{{Key: "industry", Header: "Category"}}
