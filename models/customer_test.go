package models_test

import (
	"database/sql"
	"testing"

	"github.com/malikabdulaziz/tmn-backend/models"
	"github.com/stretchr/testify/assert"
)

// Every column read from the database reaches the customer. Payment terms were once
// scanned but dropped here, so they saved and then read back empty (2026-11-27).
func TestNullAbleCustomerToCustomer_CarriesEveryColumn(t *testing.T) {
	c := models.NullAbleCustomerToCustomer(models.NullAbleCustomer{
		Id:           sql.NullInt64{Int64: 1, Valid: true},
		Code:         sql.NullString{String: "CUST-ACME", Valid: true},
		Name:         sql.NullString{String: "Acme Foods", Valid: true},
		IndustryId:   sql.NullInt64{Int64: 3, Valid: true},
		Industry:     sql.NullString{String: "Food & Beverage", Valid: true},
		PaymentTerms: sql.NullString{String: "30% Down Payment\n70% Final Payment", Valid: true},
		Status:       sql.NullString{String: "active", Valid: true},
		CreatedAt:    sql.NullString{String: "2026-11-27", Valid: true},
		UpdatedAt:    sql.NullString{String: "2026-11-27", Valid: true},
	})

	assert.Equal(t, models.Customer{
		Id: 1, Code: "CUST-ACME", Name: "Acme Foods", IndustryId: 3, Industry: "Food & Beverage",
		PaymentTerms: "30% Down Payment\n70% Final Payment", Status: "active",
		CreatedAt: "2026-11-27", UpdatedAt: "2026-11-27",
	}, c)
}

func TestNullAbleCustomerToCustomer_NullsAreEmpty(t *testing.T) {
	c := models.NullAbleCustomerToCustomer(models.NullAbleCustomer{})

	assert.Equal(t, 0, c.IndustryId)
	assert.Equal(t, "", c.PaymentTerms)
}
