package brand_test

import (
	"context"
	"database/sql"
	"testing"

	"github.com/malikabdulaziz/tmn-backend/models"
	serviceBrand "github.com/malikabdulaziz/tmn-backend/services/brand"
	"github.com/malikabdulaziz/tmn-backend/testutil"
	"github.com/malikabdulaziz/tmn-backend/testutil/mocks"
	webBrand "github.com/malikabdulaziz/tmn-backend/web/brand"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

// Terms of payment per brand (2026-11-27; on the customer at first). A new quotation
// for the brand starts from them.

func newBrandService(t *testing.T) (serviceBrand.ServiceBrandInterface, *mocks.MockRepositoryBrand, func()) {
	t.Helper()

	svc, brands, _, assertMock := newBrandServiceWithIndustries(t, true)

	return svc, brands, assertMock
}

// The industry list the brand tests pick from (2026-11-27): Food & Beverage active,
// Tobacco inactive.
var (
	foodAndBeverage = models.Industry{Id: 1, Name: "Food & Beverage", Status: models.StatusActive}
	tobacco         = models.Industry{Id: 2, Name: "Tobacco", Status: models.StatusInactive}
)

// commits is false for a test whose save is refused, which rolls back.
func newBrandServiceWithIndustries(t *testing.T, commits bool) (serviceBrand.ServiceBrandInterface, *mocks.MockRepositoryBrand, *mocks.MockRepositoryIndustry, func()) {
	t.Helper()

	industries := &mocks.MockRepositoryIndustry{}
	industries.On("FindAll", mock.Anything, mock.Anything, mock.Anything, mock.Anything, "", "").
		Return([]models.Industry{foodAndBeverage, tobacco}, nil).Maybe()
	industries.On("FindById", mock.Anything, mock.Anything, 1).Return(foodAndBeverage, nil).Maybe()
	industries.On("FindById", mock.Anything, mock.Anything, 2).Return(tobacco, nil).Maybe()
	industries.On("FindById", mock.Anything, mock.Anything, 99).Return(models.Industry{}, sql.ErrNoRows).Maybe()

	db, sqlMock := testutil.NewMockDB(t)
	brands := &mocks.MockRepositoryBrand{}
	customers := &mocks.MockRepositoryCustomer{}
	customers.On("FindById", mock.Anything, mock.Anything, 1).Return(models.Customer{Id: 1}, nil).Maybe()
	customers.On("FindByCode", mock.Anything, mock.Anything, "CUST-001").
		Return(models.Customer{Id: 1, Code: "CUST-001"}, nil).Maybe()

	sqlMock.ExpectBegin()
	if commits {
		sqlMock.ExpectCommit()
	} else {
		sqlMock.ExpectRollback()
	}

	return serviceBrand.NewServiceBrandImpl(db, brands, customers, industries), brands, industries, func() {
		assert.NoError(t, sqlMock.ExpectationsWereMet())
	}
}

func brandRequest(terms string) webBrand.CreateBrandRequest {
	return webBrand.CreateBrandRequest{
		Code: "BRND-040", CustomerId: 1, Name: "Terms Brand", Status: models.StatusActive,
		AttentionTo: "Budi", JobTitle: "Director", ContactPhone: "+62 812", ContactEmail: "budi@example.com",
		PaymentTerms: terms,
	}
}

// Stored as it prints: one term per line, trimmed, blank lines dropped.
func TestCreate_StoresTheBrandsPaymentTermsTidied(t *testing.T) {
	svc, brands, assertMock := newBrandService(t)

	brands.On("FindByCode", mock.Anything, mock.Anything, "BRND-040").Return(models.Brand{}, sql.ErrNoRows)
	brands.On("Create", mock.Anything, mock.Anything, mock.MatchedBy(func(b models.Brand) bool {
		return b.PaymentTerms == "30% Down Payment\n70% Final Payment"
	})).Return(models.Brand{Id: 40}, nil).Once()
	brands.On("FindById", mock.Anything, mock.Anything, 40).
		Return(models.Brand{Id: 40, PaymentTerms: "30% Down Payment\n70% Final Payment"}, nil)

	response := svc.Create(context.Background(), brandRequest("  30% Down Payment \r\n\n 70% Final Payment  "))

	assert.Equal(t, "30% Down Payment\n70% Final Payment", response.PaymentTerms)
	brands.AssertExpectations(t)
	assertMock()
}

// Emptying the field returns the brand to the template wording.
func TestUpdate_ClearsTheBrandsPaymentTerms(t *testing.T) {
	svc, brands, assertMock := newBrandService(t)

	brands.On("FindById", mock.Anything, mock.Anything, 41).
		Return(models.Brand{Id: 41, Code: "BRND-040", CustomerId: 1, PaymentTerms: "30% Down Payment"}, nil)
	brands.On("FindByCode", mock.Anything, mock.Anything, "BRND-040").Return(models.Brand{Id: 41, Code: "BRND-040"}, nil)
	brands.On("Update", mock.Anything, mock.Anything, mock.MatchedBy(func(b models.Brand) bool {
		return b.Id == 41 && b.PaymentTerms == ""
	})).Return(models.Brand{Id: 41}, nil).Once()

	svc.Update(context.Background(), webBrand.UpdateBrandRequest(brandRequest("  \n ")), 41)

	brands.AssertExpectations(t)
	assertMock()
}

// A file without the Terms Of Payment column (every file before 2026-12-23) must not
// wipe the terms someone set on the form.
func TestImport_KeepsTheBrandsPaymentTermsOnUpdate(t *testing.T) {
	svc, brands, assertMock := newBrandService(t)

	brands.On("FindByCode", mock.Anything, mock.Anything, "BRND-042").
		Return(models.Brand{Id: 42, Code: "BRND-042", PaymentTerms: "30% Down Payment"}, nil)
	brands.On("Update", mock.Anything, mock.Anything, mock.MatchedBy(func(b models.Brand) bool {
		return b.Id == 42 && b.Name == "Renamed by upload" && b.PaymentTerms == "30% Down Payment"
	})).Return(models.Brand{Id: 42}, nil).Once()

	result := svc.Import(context.Background(), []byte(
		"Brand Code,Customer Code,Brand Name,Category,Status,Attention To,Job Title,Contact Phone,Contact Email\n"+
			"BRND-042,CUST-001,Renamed by upload,,active,Budi,Director,+62 812,budi@example.com\n",
	), "csv")

	assert.True(t, result.Imported, "%+v", result)
	brands.AssertExpectations(t)
	assertMock()
}
