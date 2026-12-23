package models

import "database/sql"

// Brand is one advertiser brand belonging to a Customer. A quotation is raised for
// a customer + brand pair.
type Brand struct {
	Id           int    `json:"id"`
	Code         string `json:"code"`
	CustomerId   int    `json:"customer_id"`
	CustomerName string `json:"customer_name"`
	CustomerCode string `json:"customer_code"`
	Name         string `json:"name"`
	Status       string `json:"status"`

	// IndustryId points at the industry list, the one customers pick from
	// (2026-11-27, migration 040: replaced the free-text category); 0 is none.
	// Industry is that industry's name, read with it.
	IndustryId int    `json:"industry_id"`
	Industry   string `json:"industry"`

	// The person a quotation for this brand is addressed to. The quotation wizard
	// prefills from here; the quotation then keeps its own copy, so editing these
	// never rewrites a quotation already sent.
	AttentionTo  string `json:"attention_to"`
	JobTitle     string `json:"job_title"`
	ContactPhone string `json:"contact_phone"`
	ContactEmail string `json:"contact_email"`

	// PaymentTerms is this brand's "Terms Of Payment", one term per line (2026-11-27,
	// moved here from the customer). Empty means the template wording. A new quotation
	// for the brand starts from it and keeps its own copy.
	PaymentTerms string `json:"payment_terms"`

	// TermsConditions is this brand's "Terms & Conditions", one clause per line
	// (2026-12-23). Empty means the template wording. Like PaymentTerms, a new
	// quotation for the brand starts from it and keeps its own copy.
	TermsConditions string `json:"terms_conditions"`

	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

type NullAbleBrand struct {
	Id              sql.NullInt64
	Code            sql.NullString
	CustomerId      sql.NullInt64
	CustomerName    sql.NullString
	CustomerCode    sql.NullString
	Name            sql.NullString
	IndustryId      sql.NullInt64
	Industry        sql.NullString
	Status          sql.NullString
	AttentionTo     sql.NullString
	JobTitle        sql.NullString
	ContactPhone    sql.NullString
	ContactEmail    sql.NullString
	PaymentTerms    sql.NullString
	TermsConditions sql.NullString
	CreatedAt       sql.NullString
	UpdatedAt       sql.NullString
}

var BrandTable string = "brands"

func NullAbleBrandToBrand(n NullAbleBrand) Brand {
	return Brand{
		Id:              int(n.Id.Int64),
		Code:            n.Code.String,
		CustomerId:      int(n.CustomerId.Int64),
		CustomerName:    n.CustomerName.String,
		CustomerCode:    n.CustomerCode.String,
		Name:            n.Name.String,
		IndustryId:      int(n.IndustryId.Int64),
		Industry:        n.Industry.String,
		Status:          n.Status.String,
		AttentionTo:     n.AttentionTo.String,
		JobTitle:        n.JobTitle.String,
		ContactPhone:    n.ContactPhone.String,
		ContactEmail:    n.ContactEmail.String,
		PaymentTerms:    n.PaymentTerms.String,
		TermsConditions: n.TermsConditions.String,
		CreatedAt:       n.CreatedAt.String,
		UpdatedAt:       n.UpdatedAt.String,
	}
}
