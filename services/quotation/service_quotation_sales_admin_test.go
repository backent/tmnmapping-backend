package quotation_test

import (
	"context"
	"errors"
	"testing"

	"github.com/malikabdulaziz/tmn-backend/models"
	repositoriesQuotation "github.com/malikabdulaziz/tmn-backend/repositories/quotation"
	service "github.com/malikabdulaziz/tmn-backend/services/quotation"
	webQuotation "github.com/malikabdulaziz/tmn-backend/web/quotation"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

// Sales admin is admin for quotations (2026-11-11): every rule that let admin past
// the per-user scoping lets sales admin past it too.

func salesAdminActor() service.Actor {
	return service.Actor{UserId: 900, Role: models.RoleSalesAdmin}
}

func TestSalesAdmin_ListsEveryQuotation(t *testing.T) {
	svc, d, assertMock := newQuotationService(t, true)

	d.quotation.On("FindAll", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything,
		repositoriesQuotation.ListScope{}).Return([]models.Quotation{}, nil)
	d.quotation.On("CountAll", mock.Anything, mock.Anything, repositoriesQuotation.ListScope{}).Return(0, nil)
	d.quotation.On("FindCampaignLines", mock.Anything, mock.Anything, mock.Anything).
		Return([]models.QuotationCampaignLine{}, nil).Maybe()

	svc.FindAll(context.Background(), webQuotation.QuotationRequestFindAll{}, salesAdminActor())

	// An empty scope means no OwnedByUserId: the whole pipeline.
	d.quotation.AssertCalled(t, "CountAll", mock.Anything, mock.Anything, repositoriesQuotation.ListScope{})
	assertMock()
}

func TestSalesAdmin_ReadsAnotherSellersQuotation(t *testing.T) {
	svc, d, assertMock := newQuotationService(t, true)

	d.quotation.On("FindById", mock.Anything, mock.Anything, 5).Return(draftQuotation(5, 111), nil)
	d.quotation.On("FindApprovals", mock.Anything, mock.Anything, 5).Return([]models.QuotationApproval{}, nil)

	resp := svc.FindById(context.Background(), 5, salesAdminActor())

	assert.Equal(t, 5, resp.Id)
	assertMock()
}

// Proxy entry for any owner, on a brand that owner holds -- without an allow-list
// entry, as for admin.
func TestSalesAdmin_EntersAQuotationForAnyOwner(t *testing.T) {
	svc, d, assertMock := newQuotationService(t, false)

	d.user.On("FindById", mock.Anything, mock.Anything, 900).Return(models.User{Id: 900, Role: models.RoleSalesAdmin}, nil)
	d.customer.On("FindById", mock.Anything, mock.Anything, 1).Return(models.Customer{Id: 1}, nil)
	d.brand.On("FindById", mock.Anything, mock.Anything, 2).Return(models.Brand{Id: 2, CustomerId: 1}, nil)
	d.assignment.On("FindByCustomerAndBrand", mock.Anything, mock.Anything, 1, 2).Return(usableAssignment(7), nil)
	// Reaching the number proves every guard let the sales admin through.
	d.quotation.On("NextQuoteNumber", mock.Anything, mock.Anything, mock.Anything).Return("", errors.New("stop"))

	assert.PanicsWithError(t, "stop", func() {
		svc.Create(context.Background(), webQuotation.CreateQuotationRequest{
			SalesOwnerUserId: 7, CustomerId: 1, BrandId: 2,
		}, salesAdminActor())
	})
	d.user.AssertNotCalled(t, "CanCreateOnBehalfOf", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
	assertMock()
}

// Approving stays with the approver roles: sales admin is refused like admin.
func TestSalesAdmin_CannotApprove(t *testing.T) {
	assert.False(t, models.RoleCan(models.RoleSalesAdmin, models.PermissionQuotationsApprove))
	assert.False(t, service.IsApproverRole(models.RoleSalesAdmin))
}
