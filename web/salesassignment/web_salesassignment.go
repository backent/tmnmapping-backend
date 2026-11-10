package salesassignment

import (
	"net/url"
	"strconv"
	"strings"
)

type CreateSalesAssignmentRequest struct {
	CustomerId  int    `json:"customer_id" validate:"required,gt=0"`
	BrandId     int    `json:"brand_id" validate:"required,gt=0"`
	SalesUserId int    `json:"sales_user_id" validate:"required,gt=0"`
	Status      string `json:"status" validate:"required,oneof=active inactive"`
	// Registration and expiry dates are not accepted: the system sets the registration
	// date to the day the assignment is created, the expiry 3 months after it, and only
	// an approved quotation renews the expiry.
}

type UpdateSalesAssignmentRequest struct {
	CustomerId  int    `json:"customer_id" validate:"required,gt=0"`
	BrandId     int    `json:"brand_id" validate:"required,gt=0"`
	SalesUserId int    `json:"sales_user_id" validate:"required,gt=0"`
	Status      string `json:"status" validate:"required,oneof=active inactive"`
	// Registration and expiry dates are not accepted: the system sets the registration
	// date to the day the assignment is created, the expiry 3 months after it, and only
	// an approved quotation renews the expiry.
}

type SalesAssignmentResponse struct {
	Id               int    `json:"id"`
	CustomerId       int    `json:"customer_id"`
	CustomerCode     string `json:"customer_code"`
	CustomerName     string `json:"customer_name"`
	BrandId          int    `json:"brand_id"`
	BrandCode        string `json:"brand_code"`
	BrandName        string `json:"brand_name"`
	SalesUserId      int    `json:"sales_user_id"`
	SalesUsername    string `json:"sales_username"`
	SalesName        string `json:"sales_name"`
	Status           string `json:"status"`
	RegistrationDate string `json:"registration_date"`
	ExpiryDate       string `json:"expiry_date"`
	// IsExpired is true once the term has ended, including the hours between the end
	// of the expiry date and the daily job marking the row expired.
	IsExpired bool   `json:"is_expired"`
	ExpiredAt string `json:"expired_at"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

type SalesAssignmentRequestFindAll struct {
	take           int
	skip           int
	orderBy        string
	orderDirection string
	search         string
	salesUserId    int
	status         string
	usable         bool
}

func (r *SalesAssignmentRequestFindAll) SetSkip(skip int)          { r.skip = skip }
func (r *SalesAssignmentRequestFindAll) SetTake(take int)          { r.take = take }
func (r *SalesAssignmentRequestFindAll) GetSkip() int              { return r.skip }
func (r *SalesAssignmentRequestFindAll) GetTake() int              { return r.take }
func (r *SalesAssignmentRequestFindAll) SetOrderBy(orderBy string) { r.orderBy = orderBy }
func (r *SalesAssignmentRequestFindAll) SetOrderDirection(orderDirection string) {
	r.orderDirection = strings.ToUpper(orderDirection)
}

func (r *SalesAssignmentRequestFindAll) GetOrderBy() string {
	if r.orderBy == "" {
		return "created_at"
	}
	return r.orderBy
}

func (r *SalesAssignmentRequestFindAll) GetOrderDirection() string {
	if r.orderDirection == "" {
		return "DESC"
	}
	return r.orderDirection
}

func (r *SalesAssignmentRequestFindAll) SetSearch(search string) { r.search = search }
func (r *SalesAssignmentRequestFindAll) GetSearch() string       { return r.search }

// SetFilters reads sales_user_id, status and usable=true from the query string.
func (r *SalesAssignmentRequestFindAll) SetFilters(query url.Values) {
	if id, err := strconv.Atoi(query.Get("sales_user_id")); err == nil && id > 0 {
		r.salesUserId = id
	}
	r.status = query.Get("status")
	r.usable = query.Get("usable") == "true"
}

func (r *SalesAssignmentRequestFindAll) GetSalesUserId() int { return r.salesUserId }
func (r *SalesAssignmentRequestFindAll) GetStatus() string   { return r.status }

// GetUsable asks for only the assignments a quotation may be raised on today.
func (r *SalesAssignmentRequestFindAll) GetUsable() bool { return r.usable }
