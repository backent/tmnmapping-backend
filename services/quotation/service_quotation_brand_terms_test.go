package quotation_test

import (
	"context"
	"testing"

	"github.com/malikabdulaziz/tmn-backend/models"
	service "github.com/malikabdulaziz/tmn-backend/services/quotation"
	webQuotation "github.com/malikabdulaziz/tmn-backend/web/quotation"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

// Terms of payment per brand (2026-11-27; on the customer at first): a new quotation
// starts from the brand's terms. The wizard prefills them and the seller may change
// them for that one quotation; the server falls back to them when nothing is sent.

const brandTerms = "30% Down Payment before campaign start\n70% Final Payment after campaign end"

// createCapturingTerms runs Create for a brand with the given terms and returns the
// payment terms the new quotation was stored with.
func createCapturingTerms(t *testing.T, brand models.Brand, sent string) string {
	t.Helper()

	svc, d, assertMock := newQuotationService(t, true)

	d.user.On("FindById", mock.Anything, mock.Anything, 7).
		Return(models.User{Id: 7, Role: models.RoleSales, CanCreateQuotations: true}, nil)
	d.customer.On("FindById", mock.Anything, mock.Anything, 1).Return(models.Customer{Id: 1}, nil)
	d.brand.On("FindById", mock.Anything, mock.Anything, 2).Return(brand, nil)
	d.assignment.On("FindByCustomerAndBrand", mock.Anything, mock.Anything, 1, 2).Return(usableAssignment(7), nil)
	d.quotation.On("NextQuoteNumber", mock.Anything, mock.Anything, mock.Anything).Return("001/XI/2026/QT", nil)

	var stored string
	d.quotation.On("Create", mock.Anything, mock.Anything, mock.Anything).
		Run(func(args mock.Arguments) { stored = args.Get(2).(models.Quotation).PaymentTerms }).
		Return(models.Quotation{Id: 5}, nil).Once()
	d.quotation.On("ReplaceSelections", mock.Anything, mock.Anything, 5, mock.Anything).Return(nil)
	d.quotation.On("FindById", mock.Anything, mock.Anything, 5).Return(draftQuotation(5, 7), nil)

	svc.Create(context.Background(), webQuotation.CreateQuotationRequest{
		CustomerId: 1, BrandId: 2, PaymentTerms: sent,
	}, service.Actor{UserId: 7, Role: models.RoleSales})

	assertMock()

	return stored
}

func TestCreate_StartsFromTheBrandsPaymentTermsWhenNoneAreSent(t *testing.T) {
	stored := createCapturingTerms(t, models.Brand{Id: 2, CustomerId: 1, PaymentTerms: brandTerms}, "")

	assert.Equal(t, brandTerms, stored)
}

// The seller may change the terms for this one quotation; what they send wins.
func TestCreate_KeepsTermsTheSellerChangedForThisQuotation(t *testing.T) {
	stored := createCapturingTerms(t, models.Brand{Id: 2, CustomerId: 1, PaymentTerms: brandTerms},
		"  20% Down Payment  \n\n80% Final Payment ")

	assert.Equal(t, "20% Down Payment\n80% Final Payment", stored)
}

func TestCreate_UsesTheTemplateWordingForABrandWithoutTerms(t *testing.T) {
	stored := createCapturingTerms(t, models.Brand{Id: 2, CustomerId: 1}, "")

	assert.Equal(t, service.DefaultPaymentTerms, stored)
}
