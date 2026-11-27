package models_test

import (
	"database/sql"
	"testing"

	"github.com/malikabdulaziz/tmn-backend/models"
	"github.com/stretchr/testify/assert"
)

// The waiting approver's name and job title reach the quotation (2026-11-27): the
// document prints them before the quotation is approved.
func TestNullAbleQuotationToQuotation_CarriesTheWaitingApprover(t *testing.T) {
	q := models.NullAbleQuotationToQuotation(models.NullAbleQuotation{
		RequiredApproverUserId:   sql.NullInt64{Int64: 9, Valid: true},
		RequiredApproverName:     sql.NullString{String: "Business Control Tester", Valid: true},
		RequiredApproverJobTitle: sql.NullString{String: "Head of Business Control", Valid: true},
	})

	assert.Equal(t, 9, q.RequiredApproverUserId)
	assert.Equal(t, "Business Control Tester", q.RequiredApproverName)
	assert.Equal(t, "Head of Business Control", q.RequiredApproverJobTitle)
}
