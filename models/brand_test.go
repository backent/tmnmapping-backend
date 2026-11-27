package models_test

import (
	"database/sql"
	"testing"

	"github.com/malikabdulaziz/tmn-backend/models"
	"github.com/stretchr/testify/assert"
)

// A brand's payment terms reach the brand once read (2026-11-27): the customer's once
// saved and then read back empty because the mapping dropped them.
func TestNullAbleBrandToBrand_CarriesThePaymentTerms(t *testing.T) {
	b := models.NullAbleBrandToBrand(models.NullAbleBrand{
		Id:           sql.NullInt64{Int64: 2, Valid: true},
		PaymentTerms: sql.NullString{String: "30% Down Payment\n70% Final Payment", Valid: true},
	})

	assert.Equal(t, "30% Down Payment\n70% Final Payment", b.PaymentTerms)
	assert.Equal(t, "", models.NullAbleBrandToBrand(models.NullAbleBrand{}).PaymentTerms)
}
