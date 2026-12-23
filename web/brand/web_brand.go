package brand

import "strings"

type CreateBrandRequest struct {
	Code       string `json:"code" validate:"required,max=50"`
	CustomerId int    `json:"customer_id" validate:"required,gt=0"`
	Name       string `json:"name" validate:"required,max=255"`
	Status     string `json:"status" validate:"required,oneof=active inactive"`

	// IndustryId is chosen from the industry list, the customers' one (2026-11-27,
	// in place of the free-text category); 0 is none.
	IndustryId int `json:"industry_id" validate:"omitempty,gt=0"`
	// Industry is read only when IndustryId is 0: an industry's name. It must name an
	// industry on the list.
	Industry string `json:"industry" validate:"omitempty,max=100"`

	// A quotation is addressed to a person, so a brand must name one. Required on
	// create and update; the columns stay nullable for brands that predate this.
	AttentionTo  string `json:"attention_to" validate:"required,max=255"`
	JobTitle     string `json:"job_title" validate:"required,max=255"`
	ContactPhone string `json:"contact_phone" validate:"required,max=50"`
	ContactEmail string `json:"contact_email" validate:"required,email,max=255"`

	// PaymentTerms is this brand's Terms Of Payment, one term per line (2026-11-27,
	// moved here from the customer). Empty means the template wording. At most 500
	// characters: about three times the template wording, and still fits under Terms
	// Of Payment on the printed document.
	PaymentTerms string `json:"payment_terms" validate:"omitempty,max=500"`

	// TermsConditions is this brand's Terms & Conditions, one clause per line
	// (2026-12-23). Empty means the template wording. At most 3000 characters, a
	// little over twice the template wording.
	TermsConditions string `json:"terms_conditions" validate:"omitempty,max=3000"`
}

type UpdateBrandRequest struct {
	Code       string `json:"code" validate:"required,max=50"`
	CustomerId int    `json:"customer_id" validate:"required,gt=0"`
	Name       string `json:"name" validate:"required,max=255"`
	Status     string `json:"status" validate:"required,oneof=active inactive"`

	// IndustryId is chosen from the industry list, the customers' one (2026-11-27,
	// in place of the free-text category); 0 is none.
	IndustryId int `json:"industry_id" validate:"omitempty,gt=0"`
	// Industry is read only when IndustryId is 0: an industry's name. It must name an
	// industry on the list.
	Industry string `json:"industry" validate:"omitempty,max=100"`

	// A quotation is addressed to a person, so a brand must name one. Required on
	// create and update; the columns stay nullable for brands that predate this.
	AttentionTo  string `json:"attention_to" validate:"required,max=255"`
	JobTitle     string `json:"job_title" validate:"required,max=255"`
	ContactPhone string `json:"contact_phone" validate:"required,max=50"`
	ContactEmail string `json:"contact_email" validate:"required,email,max=255"`

	// PaymentTerms is this brand's Terms Of Payment, one term per line (2026-11-27,
	// moved here from the customer). Empty means the template wording. At most 500
	// characters: about three times the template wording, and still fits under Terms
	// Of Payment on the printed document.
	PaymentTerms string `json:"payment_terms" validate:"omitempty,max=500"`

	// TermsConditions is this brand's Terms & Conditions, one clause per line
	// (2026-12-23). Empty means the template wording. At most 3000 characters, a
	// little over twice the template wording.
	TermsConditions string `json:"terms_conditions" validate:"omitempty,max=3000"`
}

type BrandResponse struct {
	Id              int    `json:"id"`
	Code            string `json:"code"`
	CustomerId      int    `json:"customer_id"`
	CustomerCode    string `json:"customer_code"`
	CustomerName    string `json:"customer_name"`
	Name            string `json:"name"`
	IndustryId      int    `json:"industry_id"`
	Industry        string `json:"industry"`
	Status          string `json:"status"`
	AttentionTo     string `json:"attention_to"`
	JobTitle        string `json:"job_title"`
	ContactPhone    string `json:"contact_phone"`
	ContactEmail    string `json:"contact_email"`
	PaymentTerms    string `json:"payment_terms"`
	TermsConditions string `json:"terms_conditions"`
	CreatedAt       string `json:"created_at"`
	UpdatedAt       string `json:"updated_at"`
}

type BrandRequestFindAll struct {
	take           int
	skip           int
	orderBy        string
	orderDirection string
	search         string
	CustomerId     int
}

func (r *BrandRequestFindAll) SetSkip(skip int)          { r.skip = skip }
func (r *BrandRequestFindAll) SetTake(take int)          { r.take = take }
func (r *BrandRequestFindAll) GetSkip() int              { return r.skip }
func (r *BrandRequestFindAll) GetTake() int              { return r.take }
func (r *BrandRequestFindAll) SetOrderBy(orderBy string) { r.orderBy = orderBy }
func (r *BrandRequestFindAll) SetOrderDirection(orderDirection string) {
	r.orderDirection = strings.ToUpper(orderDirection)
}

func (r *BrandRequestFindAll) GetOrderBy() string {
	if r.orderBy == "" {
		return "created_at"
	}
	return r.orderBy
}

func (r *BrandRequestFindAll) GetOrderDirection() string {
	if r.orderDirection == "" {
		return "DESC"
	}
	return r.orderDirection
}

func (r *BrandRequestFindAll) SetSearch(search string) { r.search = search }
func (r *BrandRequestFindAll) GetSearch() string       { return r.search }
