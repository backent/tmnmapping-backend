package models

import "database/sql"

// SalesAssignment names the sales PIC for one customer + brand pair.
//
// This is what scopes the quotation wizard's customer list. users.sales_group does
// not: it is a reporting attribute that no rule reads.
type SalesAssignment struct {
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
	ExpiredAt        string `json:"expired_at"`
	CreatedAt        string `json:"created_at"`
	UpdatedAt        string `json:"updated_at"`
}

type NullAbleSalesAssignment struct {
	Id               sql.NullInt64
	CustomerId       sql.NullInt64
	CustomerCode     sql.NullString
	CustomerName     sql.NullString
	BrandId          sql.NullInt64
	BrandCode        sql.NullString
	BrandName        sql.NullString
	SalesUserId      sql.NullInt64
	SalesUsername    sql.NullString
	SalesName        sql.NullString
	Status           sql.NullString
	RegistrationDate sql.NullString
	ExpiryDate       sql.NullString
	ExpiredAt        sql.NullString
	CreatedAt        sql.NullString
	UpdatedAt        sql.NullString
}

var SalesAssignmentTable string = "sales_assignments"

// AssignmentTermMonths is how long a PIC holds a brand without an approved quotation.
// The term starts at the registration date and restarts whenever a quotation the PIC
// owns for that brand is approved. When it runs out, a daily job marks the row
// AssignmentStatusExpired.
const AssignmentTermMonths = 3

// AssignmentStatusExpired is set only by the system. An expired assignment is history:
// it cannot be edited or deleted, and the brand needs a new assignment to be quoted.
// active and inactive (StatusActive / StatusInactive) are what an admin chooses.
const AssignmentStatusExpired = "expired"

// IsFrozen reports whether the row is history that may no longer change: marked
// expired, or past its expiry date and waiting for the daily job to mark it.
func (a SalesAssignment) IsFrozen(today string) bool {
	return a.Status == AssignmentStatusExpired || a.TermEnded(today)
}

// TermEnded reports whether the term ended before `today` (YYYY-MM-DD). The expiry
// date itself is still inside the term. Dates are compared as YYYY-MM-DD strings.
func (a SalesAssignment) TermEnded(today string) bool {
	return a.ExpiryDate != "" && a.ExpiryDate < today
}

// IsUsable reports whether new quotations may be raised on this assignment.
func (a SalesAssignment) IsUsable(today string) bool {
	return a.Status == StatusActive && !a.TermEnded(today)
}

func NullAbleSalesAssignmentToSalesAssignment(n NullAbleSalesAssignment) SalesAssignment {
	return SalesAssignment{
		Id:               int(n.Id.Int64),
		CustomerId:       int(n.CustomerId.Int64),
		CustomerCode:     n.CustomerCode.String,
		CustomerName:     n.CustomerName.String,
		BrandId:          int(n.BrandId.Int64),
		BrandCode:        n.BrandCode.String,
		BrandName:        n.BrandName.String,
		SalesUserId:      int(n.SalesUserId.Int64),
		SalesUsername:    n.SalesUsername.String,
		SalesName:        n.SalesName.String,
		Status:           n.Status.String,
		RegistrationDate: n.RegistrationDate.String,
		ExpiryDate:       n.ExpiryDate.String,
		ExpiredAt:        n.ExpiredAt.String,
		CreatedAt:        n.CreatedAt.String,
		UpdatedAt:        n.UpdatedAt.String,
	}
}
