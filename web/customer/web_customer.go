package customer

import "strings"

type CreateCustomerRequest struct {
	Code   string `json:"code" validate:"required,max=50"`
	Name   string `json:"name" validate:"required,max=255"`
	Status string `json:"status" validate:"required,oneof=active inactive"`

	// IndustryId is chosen from the industry list (2026-11-27); 0 is none.
	IndustryId int `json:"industry_id" validate:"omitempty,gt=0"`
	// Industry is read only when IndustryId is 0: an industry's name, as a client sent
	// before the list existed. It must name an industry on the list.
	Industry string `json:"industry" validate:"omitempty,max=100"`

	// PaymentTerms is this customer's Terms Of Payment, one term per line
	// (2026-11-27). Empty means the template wording.
	// At most 500 characters (2026-11-27, was 2000): about three times the template
	// wording, and still fits under Terms Of Payment on the printed document.
	PaymentTerms string `json:"payment_terms" validate:"omitempty,max=500"`
}

type UpdateCustomerRequest struct {
	Code   string `json:"code" validate:"required,max=50"`
	Name   string `json:"name" validate:"required,max=255"`
	Status string `json:"status" validate:"required,oneof=active inactive"`

	// IndustryId is chosen from the industry list (2026-11-27); 0 is none.
	IndustryId int `json:"industry_id" validate:"omitempty,gt=0"`
	// Industry is read only when IndustryId is 0: an industry's name, as a client sent
	// before the list existed. It must name an industry on the list.
	Industry string `json:"industry" validate:"omitempty,max=100"`

	// PaymentTerms is this customer's Terms Of Payment, one term per line
	// (2026-11-27). Empty means the template wording.
	// At most 500 characters (2026-11-27, was 2000): about three times the template
	// wording, and still fits under Terms Of Payment on the printed document.
	PaymentTerms string `json:"payment_terms" validate:"omitempty,max=500"`
}

type CustomerResponse struct {
	Id           int    `json:"id"`
	Code         string `json:"code"`
	Name         string `json:"name"`
	IndustryId   int    `json:"industry_id"`
	Industry     string `json:"industry"`
	PaymentTerms string `json:"payment_terms"`
	Status       string `json:"status"`
	CreatedAt    string `json:"created_at"`
	UpdatedAt    string `json:"updated_at"`
}

type CustomerRequestFindAll struct {
	take           int
	skip           int
	orderBy        string
	orderDirection string
	search         string
}

func (r *CustomerRequestFindAll) SetSkip(skip int)          { r.skip = skip }
func (r *CustomerRequestFindAll) SetTake(take int)          { r.take = take }
func (r *CustomerRequestFindAll) GetSkip() int              { return r.skip }
func (r *CustomerRequestFindAll) GetTake() int              { return r.take }
func (r *CustomerRequestFindAll) SetOrderBy(orderBy string) { r.orderBy = orderBy }
func (r *CustomerRequestFindAll) SetOrderDirection(orderDirection string) {
	r.orderDirection = strings.ToUpper(orderDirection)
}

func (r *CustomerRequestFindAll) GetOrderBy() string {
	if r.orderBy == "" {
		return "created_at"
	}
	return r.orderBy
}

func (r *CustomerRequestFindAll) GetOrderDirection() string {
	if r.orderDirection == "" {
		return "DESC"
	}
	return r.orderDirection
}

func (r *CustomerRequestFindAll) SetSearch(search string) { r.search = search }
func (r *CustomerRequestFindAll) GetSearch() string       { return r.search }
