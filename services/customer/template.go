package customer

import "github.com/malikabdulaziz/tmn-backend/spreadsheets"

// TemplateColumns defines the upload template and, by the same definition, what an
// uploaded file is parsed against. Template and importer cannot drift because they
// read the same list.
var TemplateColumns = []spreadsheets.SheetColumn{
	{
		Key: "code", Header: "Customer Code", Required: true, Example: "CUST-001",
		Note: "Unique identifier for the advertiser. Re-uploading the same code updates that customer instead of creating a duplicate.",
	},
	{
		Key: "name", Header: "Customer Name", Required: true, Example: "Kopi Nusantara Group",
		Note: "Registered or trading name of the advertiser.",
	},
	{
		Key: "industry", Header: "Industry", Required: false, Example: "Food & Beverage",
		Note: "Optional. A name from the industry list (Customers > Industries), in any case. A name not on the list is refused.",
	},
	{
		Key: "status", Header: "Status", Required: false, Example: "active",
		Note: "active or inactive. Defaults to active when left blank. Inactive customers stay in history but are hidden from the quotation wizard.",
	},
	{
		Key: "tax_id", Header: "Tax ID", Required: false, Example: "01.234.567.8-901.000",
		Note: "Optional. The customer's Tax ID (NPWP), printed on its quotations under the company name. Up to 50 characters. Left blank, an existing customer keeps the Tax ID it has.",
	},
}

// maxTaxIdLength matches customers.tax_id (VARCHAR(50), migration 043).
const maxTaxIdLength = 50
