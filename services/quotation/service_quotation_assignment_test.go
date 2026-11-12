package quotation_test

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/malikabdulaziz/tmn-backend/exceptions"
	"github.com/malikabdulaziz/tmn-backend/helpers"
	"github.com/malikabdulaziz/tmn-backend/models"
	service "github.com/malikabdulaziz/tmn-backend/services/quotation"
	servicesSalesAssignment "github.com/malikabdulaziz/tmn-backend/services/salesassignment"
	webQuotation "github.com/malikabdulaziz/tmn-backend/web/quotation"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

// usableAssignment is a live, active assignment of customer 1 / brand 2 to the PIC.
func usableAssignment(picId int) models.SalesAssignment {
	return models.SalesAssignment{
		Id: 42, CustomerId: 1, BrandId: 2, SalesUserId: picId, Status: models.StatusActive,
		RegistrationDate: "2026-01-01", ExpiryDate: servicesSalesAssignment.TermExpiry(helpers.BusinessToday()),
	}
}

// stubGuardsUpToAssignment passes every Create check before the assignment one.
func stubGuardsUpToAssignment(d svcDeps, assignment models.SalesAssignment, err error) {
	d.user.On("FindById", mock.Anything, mock.Anything, 7).
		Return(models.User{Id: 7, Role: models.RoleSales, CanCreateQuotations: true}, nil)
	d.customer.On("FindById", mock.Anything, mock.Anything, 1).Return(models.Customer{Id: 1}, nil)
	d.brand.On("FindById", mock.Anything, mock.Anything, 2).Return(models.Brand{Id: 2, CustomerId: 1}, nil)
	d.assignment.On("FindByCustomerAndBrand", mock.Anything, mock.Anything, 1, 2).Return(assignment, err)
}

func TestCreate_RefusesABrandWithoutAUsableAssignment(t *testing.T) {
	inactive := usableAssignment(7)
	inactive.Status = models.StatusInactive

	ended := usableAssignment(7)
	ended.ExpiryDate = "2026-01-31"

	cases := []struct {
		name       string
		assignment models.SalesAssignment
		err        error
		message    string
	}{
		{"none, or only expired history", models.SalesAssignment{}, sql.ErrNoRows,
			"that brand has no current sales PIC (an expired assignment does not count), so it cannot be quoted"},
		{"inactive", inactive, nil, "that brand's sales assignment is inactive, so it cannot be quoted"},
		// The daily job has not marked it yet; the date alone is enough.
		{"term ended", ended, nil,
			"that brand's sales assignment expired on 2026-01-31, so it cannot be quoted until an admin creates a new assignment"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			svc, d, assertMock := newQuotationService(t, false)
			stubGuardsUpToAssignment(d, c.assignment, c.err)

			assert.PanicsWithValue(t, exceptions.NewBadRequestError(c.message), func() {
				svc.Create(context.Background(), webQuotation.CreateQuotationRequest{CustomerId: 1, BrandId: 2},
					service.Actor{UserId: 7, Role: models.RoleSales})
			})
			d.quotation.AssertNotCalled(t, "NextQuoteNumber", mock.Anything, mock.Anything, mock.Anything)
			assertMock()
		})
	}
}

func TestCreate_AcceptsAUsableAssignment(t *testing.T) {
	svc, d, assertMock := newQuotationService(t, false)
	stubGuardsUpToAssignment(d, usableAssignment(7), nil)
	// Reaching the number means every assignment check passed.
	d.quotation.On("NextQuoteNumber", mock.Anything, mock.Anything, mock.Anything).Return("", errors.New("stop"))

	assert.PanicsWithError(t, "stop", func() {
		svc.Create(context.Background(), webQuotation.CreateQuotationRequest{CustomerId: 1, BrandId: 2},
			service.Actor{UserId: 7, Role: models.RoleSales})
	})
	assertMock()
}

// A draft raised while the assignment was live can still be finished after it
// expires: saving it without changing customer or brand does not re-check.
func TestUpdate_DoesNotRecheckTheAssignmentOfAnUnchangedBrand(t *testing.T) {
	svc, d, assertMock := newQuotationService(t, false)

	q := draftQuotation(5, 7)
	q.CustomerId, q.BrandId = 1, 2
	d.quotation.On("FindById", mock.Anything, mock.Anything, 5).Return(q, nil)
	// The next step after the check; failing it ends the test.
	d.quotation.On("UpdateDraft", mock.Anything, mock.Anything, mock.Anything).Return(errors.New("stop"))

	assert.Panics(t, func() {
		svc.Update(context.Background(), webQuotation.UpdateQuotationRequest{CustomerId: 1, BrandId: 2}, 5,
			service.Actor{UserId: 7, Role: models.RoleSales})
	})
	// Reaching UpdateDraft proves the save got past where the check used to be.
	d.quotation.AssertCalled(t, "UpdateDraft", mock.Anything, mock.Anything, mock.Anything)
	d.assignment.AssertNotCalled(t, "FindByCustomerAndBrand", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
	assertMock()
}

func TestUpdate_ChecksTheAssignmentWhenTheBrandChanges(t *testing.T) {
	svc, d, assertMock := newQuotationService(t, false)

	q := draftQuotation(5, 7)
	q.CustomerId, q.BrandId = 1, 3
	d.quotation.On("FindById", mock.Anything, mock.Anything, 5).Return(q, nil)
	d.customer.On("FindById", mock.Anything, mock.Anything, 1).Return(models.Customer{Id: 1}, nil)
	d.brand.On("FindById", mock.Anything, mock.Anything, 2).Return(models.Brand{Id: 2, CustomerId: 1}, nil)
	d.assignment.On("FindByCustomerAndBrand", mock.Anything, mock.Anything, 1, 2).
		Return(models.SalesAssignment{}, sql.ErrNoRows)

	assert.PanicsWithValue(t, exceptions.NewBadRequestError(
		"that brand has no current sales PIC (an expired assignment does not count), so it cannot be quoted"),
		func() {
			svc.Update(context.Background(), webQuotation.UpdateQuotationRequest{CustomerId: 1, BrandId: 2}, 5,
				service.Actor{UserId: 7, Role: models.RoleSales})
		})
	assertMock()
}

// Approval keeps the brand with the quotation's owner for another term from today.
func TestApprove_RenewsTheOwnersAssignment(t *testing.T) {
	svc, d, assertMock := newQuotationService(t, true)
	today := helpers.BusinessToday()

	q := draftQuotation(5, 7)
	q.CustomerId, q.BrandId = 1, 2
	q.Status = service.StatusPendingManager
	q.RequiredApproverUserId = 222
	d.quotation.On("FindById", mock.Anything, mock.Anything, 5).Return(q, nil)
	d.quotation.On("UpdatePricingAndStatus", mock.Anything, mock.Anything, mock.Anything).Return(nil)
	d.quotation.On("CreateApproval", mock.Anything, mock.Anything, mock.Anything).Return(nil)
	d.user.On("FindById", mock.Anything, mock.Anything, 222).
		Return(models.User{Id: 222, Name: "Head", Role: models.RoleHeadOfSales, SignatureId: 9}, nil)
	d.quotation.On("SetApprovalSignature", mock.Anything, mock.Anything, 5, mock.Anything).Return(nil)
	d.assignment.On("RenewExpiry", mock.Anything, mock.Anything, 1, 2, 7, today,
		servicesSalesAssignment.TermExpiry(today)).Return(true, nil).Once()

	svc.Approve(context.Background(), 5, service.Actor{UserId: 222, Role: models.RoleHeadOfSales})

	d.assignment.AssertExpectations(t)
	assertMock()
}

// Returning a quotation is not an approval and renews nothing.
func TestReturn_DoesNotRenewTheAssignment(t *testing.T) {
	svc, d, assertMock := newQuotationService(t, true)

	q := draftQuotation(5, 7)
	q.Status = service.StatusPendingManager
	q.RequiredApproverUserId = 222
	d.quotation.On("FindById", mock.Anything, mock.Anything, 5).Return(q, nil)
	d.quotation.On("UpdatePricingAndStatus", mock.Anything, mock.Anything, mock.Anything).Return(nil)
	d.quotation.On("CreateApproval", mock.Anything, mock.Anything, mock.Anything).Return(nil)

	svc.Return(context.Background(), 5, "too much discount", service.Actor{UserId: 222, Role: models.RoleHeadOfSales})

	d.assignment.AssertNotCalled(t, "RenewExpiry", mock.Anything, mock.Anything, mock.Anything, mock.Anything,
		mock.Anything, mock.Anything, mock.Anything)
	assertMock()
}
