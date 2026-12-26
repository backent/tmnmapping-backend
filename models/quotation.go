package models

import "database/sql"

// Selection kinds and modes.
const (
	SelectionKindPlacement = "placement"
	SelectionKindBonus     = "bonus"

	SelectionModeBuilding = "building"
	SelectionModePackage  = "package"
)

// Approval actions recorded on the audit trail.
const (
	ApprovalActionSubmitted   = "submitted"
	ApprovalActionResubmitted = "resubmitted"
	ApprovalActionApproved    = "approved"
	ApprovalActionReturned    = "returned"
)

// Quotation is a priced, discounted proposal for one customer + brand.
//
// It carries two identities: SalesUserId is the commercial owner and drives
// visibility, routing and reporting; CreatedByUserId is whoever entered it and is
// audit only.
type Quotation struct {
	Id          int    `json:"id"`
	QuoteNumber string `json:"quote_number"`

	SalesUserId   int    `json:"sales_user_id"`
	SalesUsername string `json:"sales_username"`
	SalesName     string `json:"sales_name"`
	// SalesRole is the owner's current role, which picks the approval track of a draft.
	SalesRole       string `json:"sales_role"`
	CreatedByUserId int    `json:"created_by_user_id"`
	CreatedByName   string `json:"created_by_name"`

	CustomerId   int    `json:"customer_id"`
	CustomerCode string `json:"customer_code"`
	CustomerName string `json:"customer_name"`
	// CustomerTaxId is the customer's Tax ID (NPWP) as it is now, read with the
	// customer like its name (2026-12-23): not a copy kept on the quotation.
	CustomerTaxId string `json:"customer_tax_id"`
	BrandId       int    `json:"brand_id"`
	BrandCode     string `json:"brand_code"`
	BrandName     string `json:"brand_name"`

	RateCardVersionId   int    `json:"rate_card_version_id"`
	RateCardVersionCode string `json:"rate_card_version_code"`

	AttentionTo  string `json:"attention_to"`
	JobTitle     string `json:"job_title"`
	ContactPhone string `json:"contact_phone"`
	ContactEmail string `json:"contact_email"`

	CampaignYear int    `json:"campaign_year"`
	ValidUntil   string `json:"valid_until"`

	// Discount is the figure that routes approval. Since 2026-11-30 it is the discount
	// across the whole deal, Bonus included -- (total gross − total nett) / total gross,
	// to two decimals -- worked out from the lines, each of which carries its own
	// discount. Before, it was the one customer discount the seller typed.
	Discount float64 `json:"discount"`
	TaxRate  float64 `json:"tax_rate"`

	// PaymentTerms is the "Terms Of Payment" text printed on the document, one term
	// per line. It defaults to the template wording and may be changed per quotation,
	// because the down payment depends on the customer.
	PaymentTerms string `json:"payment_terms"`
	// TermsConditions is the "Terms & Conditions" text printed on the document, one
	// clause per line (2026-12-23). Like PaymentTerms it is this quotation's own copy,
	// taken from the brand when the quotation was raised.
	TermsConditions string `json:"terms_conditions"`

	Status                 string `json:"status"`
	RequiredApproverUserId int    `json:"required_approver_user_id"`
	RequiredApproverName   string `json:"required_approver_name"`
	// RequiredApproverJobTitle is that approver's job title today (2026-11-27), printed
	// under their name on the document while the quotation waits for them.
	RequiredApproverJobTitle string `json:"required_approver_job_title"`
	Version                  int    `json:"version"`

	PlacementGross          int64   `json:"placement_gross"`
	PlacementDiscountAmount int64   `json:"placement_discount_amount"`
	PlacementNet            int64   `json:"placement_net"`
	BonusGross              int64   `json:"bonus_gross"`
	BonusNet                int64   `json:"bonus_net"`
	TotalGross              int64   `json:"total_gross"`
	TotalNet                int64   `json:"total_net"`
	EffectiveDiscountAmount int64   `json:"effective_discount_amount"`
	EffectiveDiscountRate   float64 `json:"effective_discount_rate"`
	Tax                     int64   `json:"tax"`
	TotalIncludingTax       int64   `json:"total_including_tax"`

	Selections []QuotationSelection `json:"selections"`

	CreatedAt  string `json:"created_at"`
	UpdatedAt  string `json:"updated_at"`
	ApprovedAt string `json:"approved_at"`

	// The approval as signed (2026-11-12), copied when the quotation is approved so the
	// printed document never changes afterwards. Empty on quotations approved before.
	ApprovedByUserId    int    `json:"approved_by_user_id"`
	ApprovedByName      string `json:"approved_by_name"`
	ApprovedByJobTitle  string `json:"approved_by_job_title"`
	ApprovedSignatureId int    `json:"approved_signature_id"`

	// ApprovalTrack is "sales" or "executive", fixed at submit (2026-11-15). Empty on
	// a draft, whose track follows its owner's role.
	ApprovalTrack string `json:"approval_track"`
}

// QuotationCampaignLine is one line reduced to what the quotation list shows:
// what was chosen and for how long, without its buildings or prices.
type QuotationCampaignLine struct {
	QuotationId      int
	Kind             string
	Mode             string
	SalesPackageName string
	Weeks            int
	BuildingCount    int
}

// QuotationSelection is one line of a quotation: one package, or a group of
// buildings, with its own campaign values. Kind says which side it is on, Placement or
// Bonus, and Position orders the lines within that side, from 0 (2026-11-27; a side
// held exactly one selection before).
type QuotationSelection struct {
	Id          int    `json:"id"`
	QuotationId int    `json:"quotation_id"`
	Kind        string `json:"kind"`
	Position    int    `json:"position"`
	Mode        string `json:"mode"`

	SalesPackageId   int    `json:"sales_package_id"`
	SalesPackageName string `json:"sales_package_name"`

	TvcDurationSeconds int `json:"tvc_duration_seconds"`
	Weeks              int `json:"weeks"`
	Spots              int `json:"spots"`
	// SpotsBase is the spot base the selection is priced on: 60 or 90, or 180 on a
	// selection priced before 2026-11-15.
	SpotsBase int `json:"spots_base"`

	GrossPrice int64 `json:"gross_price"`
	// Discount is this line's discount in percent (2026-11-30; the quotation held one
	// discount before). DiscountAmount and NetPrice are what it works out to. A Bonus
	// line is free: 100%, nett 0.
	Discount       float64 `json:"discount"`
	DiscountAmount int64   `json:"discount_amount"`
	NetPrice       int64   `json:"net_price"`

	Traffic     int64 `json:"traffic"`
	Impressions int64 `json:"impressions"`
	ScreenCount int   `json:"screen_count"`

	Items []QuotationSelectionItem `json:"items"`
}

// QuotationSelectionItem is one building on a selection, snapshotted at submit so a
// later edit to the building cannot rewrite history.
type QuotationSelectionItem struct {
	Id                   int    `json:"id"`
	QuotationSelectionId int    `json:"quotation_selection_id"`
	BuildingId           int    `json:"building_id"`
	BuildingName         string `json:"building_name"`
	BuildingIrisCode     string `json:"building_iris_code"`
	BuildingType         string `json:"building_type"`
	Citytown             string `json:"citytown"`
	UnitPriceIdr         int64  `json:"unit_price_idr"`
	Traffic              int64  `json:"traffic"`
	Impressions          int64  `json:"impressions"`
}

// QuotationApproval is one entry in the audit trail.
type QuotationApproval struct {
	Id          int    `json:"id"`
	QuotationId int    `json:"quotation_id"`
	Version     int    `json:"version"`
	ActorUserId int    `json:"actor_user_id"`
	ActorName   string `json:"actor_name"`
	ActorRole   string `json:"actor_role"`
	Action      string `json:"action"`
	Comment     string `json:"comment"`
	CreatedAt   string `json:"created_at"`
}

var (
	QuotationTable              = "quotations"
	QuotationSelectionTable     = "quotation_selections"
	QuotationSelectionItemTable = "quotation_selection_items"
	QuotationVersionTable       = "quotation_versions"
	QuotationApprovalTable      = "quotation_approvals"
)

type NullAbleQuotation struct {
	Id                       sql.NullInt64
	QuoteNumber              sql.NullString
	SalesUserId              sql.NullInt64
	SalesUsername            sql.NullString
	SalesName                sql.NullString
	SalesRole                sql.NullString
	ApprovalTrack            sql.NullString
	CreatedByUserId          sql.NullInt64
	CreatedByName            sql.NullString
	CustomerId               sql.NullInt64
	CustomerCode             sql.NullString
	CustomerName             sql.NullString
	CustomerTaxId            sql.NullString
	BrandId                  sql.NullInt64
	BrandCode                sql.NullString
	BrandName                sql.NullString
	RateCardVersionId        sql.NullInt64
	RateCardVersionCode      sql.NullString
	AttentionTo              sql.NullString
	JobTitle                 sql.NullString
	ContactPhone             sql.NullString
	ContactEmail             sql.NullString
	CampaignYear             sql.NullInt64
	ValidUntil               sql.NullString
	Discount                 sql.NullFloat64
	TaxRate                  sql.NullFloat64
	PaymentTerms             sql.NullString
	TermsConditions          sql.NullString
	Status                   sql.NullString
	RequiredApproverUserId   sql.NullInt64
	RequiredApproverName     sql.NullString
	RequiredApproverJobTitle sql.NullString
	Version                  sql.NullInt64
	PlacementGross           sql.NullInt64
	PlacementDiscountAmount  sql.NullInt64
	PlacementNet             sql.NullInt64
	BonusGross               sql.NullInt64
	BonusNet                 sql.NullInt64
	TotalGross               sql.NullInt64
	TotalNet                 sql.NullInt64
	EffectiveDiscountAmount  sql.NullInt64
	EffectiveDiscountRate    sql.NullFloat64
	Tax                      sql.NullInt64
	TotalIncludingTax        sql.NullInt64
	CreatedAt                sql.NullString
	UpdatedAt                sql.NullString
	ApprovedAt               sql.NullString
	ApprovedByUserId         sql.NullInt64
	ApprovedByName           sql.NullString
	ApprovedByJobTitle       sql.NullString
	ApprovedSignatureId      sql.NullInt64
}

func NullAbleQuotationToQuotation(n NullAbleQuotation) Quotation {
	return Quotation{
		Id:                       int(n.Id.Int64),
		QuoteNumber:              n.QuoteNumber.String,
		SalesUserId:              int(n.SalesUserId.Int64),
		SalesUsername:            n.SalesUsername.String,
		SalesName:                n.SalesName.String,
		SalesRole:                n.SalesRole.String,
		ApprovalTrack:            n.ApprovalTrack.String,
		CreatedByUserId:          int(n.CreatedByUserId.Int64),
		CreatedByName:            n.CreatedByName.String,
		CustomerId:               int(n.CustomerId.Int64),
		CustomerCode:             n.CustomerCode.String,
		CustomerName:             n.CustomerName.String,
		CustomerTaxId:            n.CustomerTaxId.String,
		BrandId:                  int(n.BrandId.Int64),
		BrandCode:                n.BrandCode.String,
		BrandName:                n.BrandName.String,
		RateCardVersionId:        int(n.RateCardVersionId.Int64),
		RateCardVersionCode:      n.RateCardVersionCode.String,
		AttentionTo:              n.AttentionTo.String,
		JobTitle:                 n.JobTitle.String,
		ContactPhone:             n.ContactPhone.String,
		ContactEmail:             n.ContactEmail.String,
		CampaignYear:             int(n.CampaignYear.Int64),
		ValidUntil:               n.ValidUntil.String,
		Discount:                 n.Discount.Float64,
		TaxRate:                  n.TaxRate.Float64,
		PaymentTerms:             n.PaymentTerms.String,
		TermsConditions:          n.TermsConditions.String,
		Status:                   n.Status.String,
		RequiredApproverUserId:   int(n.RequiredApproverUserId.Int64),
		RequiredApproverName:     n.RequiredApproverName.String,
		RequiredApproverJobTitle: n.RequiredApproverJobTitle.String,
		Version:                  int(n.Version.Int64),
		PlacementGross:           n.PlacementGross.Int64,
		PlacementDiscountAmount:  n.PlacementDiscountAmount.Int64,
		PlacementNet:             n.PlacementNet.Int64,
		BonusGross:               n.BonusGross.Int64,
		BonusNet:                 n.BonusNet.Int64,
		TotalGross:               n.TotalGross.Int64,
		TotalNet:                 n.TotalNet.Int64,
		EffectiveDiscountAmount:  n.EffectiveDiscountAmount.Int64,
		EffectiveDiscountRate:    n.EffectiveDiscountRate.Float64,
		Tax:                      n.Tax.Int64,
		TotalIncludingTax:        n.TotalIncludingTax.Int64,
		Selections:               []QuotationSelection{},
		CreatedAt:                n.CreatedAt.String,
		UpdatedAt:                n.UpdatedAt.String,
		ApprovedAt:               n.ApprovedAt.String,
		ApprovedByUserId:         int(n.ApprovedByUserId.Int64),
		ApprovedByName:           n.ApprovedByName.String,
		ApprovedByJobTitle:       n.ApprovedByJobTitle.String,
		ApprovedSignatureId:      int(n.ApprovedSignatureId.Int64),
	}
}

// QuotationApprovalSignature is what an approval copies onto the quotation.
type QuotationApprovalSignature struct {
	UserId      int
	Name        string
	JobTitle    string
	SignatureId int
}
