package brand_test

import (
	"context"
	"database/sql"
	"testing"

	"github.com/malikabdulaziz/tmn-backend/exceptions"
	"github.com/malikabdulaziz/tmn-backend/models"
	webBrand "github.com/malikabdulaziz/tmn-backend/web/brand"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

// A brand's industry comes from the customers' industry list (2026-11-27, migration
// 040: in place of the free-text category).

func industryRequest(industryId int) webBrand.CreateBrandRequest {
	request := brandRequest("")
	request.IndustryId = industryId

	return request
}

func TestCreate_SavesTheChosenIndustry(t *testing.T) {
	svc, brands, assertMock := newBrandService(t)

	brands.On("FindByCode", mock.Anything, mock.Anything, "BRND-040").Return(models.Brand{}, sql.ErrNoRows)
	brands.On("Create", mock.Anything, mock.Anything, mock.MatchedBy(func(b models.Brand) bool {
		return b.IndustryId == 1
	})).Return(models.Brand{Id: 40}, nil).Once()
	brands.On("FindById", mock.Anything, mock.Anything, 40).
		Return(models.Brand{Id: 40, IndustryId: 1, Industry: "Food & Beverage"}, nil)

	response := svc.Create(context.Background(), industryRequest(1))

	assert.Equal(t, 1, response.IndustryId)
	assert.Equal(t, "Food & Beverage", response.Industry)
	brands.AssertExpectations(t)
	assertMock()
}

// A name, as an older client sends, must be one on the list, matched as the list
// spells it.
func TestCreate_TakesAnIndustryByNameFromTheList(t *testing.T) {
	svc, brands, industries, assertMock := newBrandServiceWithIndustries(t, true)

	industries.On("FindByName", mock.Anything, mock.Anything, "food & beverage").Return(foodAndBeverage, nil).Once()
	brands.On("FindByCode", mock.Anything, mock.Anything, "BRND-040").Return(models.Brand{}, sql.ErrNoRows)
	brands.On("Create", mock.Anything, mock.Anything, mock.MatchedBy(func(b models.Brand) bool {
		return b.IndustryId == 1
	})).Return(models.Brand{Id: 40}, nil).Once()
	brands.On("FindById", mock.Anything, mock.Anything, 40).Return(models.Brand{Id: 40, IndustryId: 1}, nil)

	request := brandRequest("")
	request.Industry = "  food   & beverage "
	svc.Create(context.Background(), request)

	brands.AssertExpectations(t)
	assertMock()
}

func TestCreate_RefusesAnIndustryNotOnTheList(t *testing.T) {
	svc, brands, _, assertMock := newBrandServiceWithIndustries(t, false)

	brands.On("FindByCode", mock.Anything, mock.Anything, "BRND-040").Return(models.Brand{}, sql.ErrNoRows)

	assert.PanicsWithValue(t, exceptions.NewBadRequestError("that industry is not on the industry list"),
		func() { svc.Create(context.Background(), industryRequest(99)) })
	brands.AssertNotCalled(t, "Create", mock.Anything, mock.Anything, mock.Anything)
	assertMock()
}

func TestCreate_RefusesAnInactiveIndustry(t *testing.T) {
	svc, brands, _, assertMock := newBrandServiceWithIndustries(t, false)

	brands.On("FindByCode", mock.Anything, mock.Anything, "BRND-040").Return(models.Brand{}, sql.ErrNoRows)

	assert.PanicsWithValue(t, exceptions.NewBadRequestError("\"Tobacco\" is inactive; choose another industry"),
		func() { svc.Create(context.Background(), industryRequest(2)) })
	assertMock()
}

// A brand that already has an inactive industry keeps it on save, so editing its
// contact does not fail over an untouched field.
func TestUpdate_KeepsAnInactiveIndustryTheBrandAlreadyHas(t *testing.T) {
	svc, brands, assertMock := newBrandService(t)

	brands.On("FindById", mock.Anything, mock.Anything, 41).
		Return(models.Brand{Id: 41, Code: "BRND-040", CustomerId: 1, IndustryId: 2, Industry: "Tobacco"}, nil)
	brands.On("FindByCode", mock.Anything, mock.Anything, "BRND-040").Return(models.Brand{Id: 41, Code: "BRND-040"}, nil)
	brands.On("Update", mock.Anything, mock.Anything, mock.MatchedBy(func(b models.Brand) bool {
		return b.Id == 41 && b.IndustryId == 2
	})).Return(models.Brand{Id: 41}, nil).Once()

	svc.Update(context.Background(), webBrand.UpdateBrandRequest(industryRequest(2)), 41)

	brands.AssertExpectations(t)
	assertMock()
}

// Clearing the picker leaves the brand with no industry.
func TestUpdate_ClearsTheIndustry(t *testing.T) {
	svc, brands, assertMock := newBrandService(t)

	brands.On("FindById", mock.Anything, mock.Anything, 41).
		Return(models.Brand{Id: 41, Code: "BRND-040", CustomerId: 1, IndustryId: 1}, nil)
	brands.On("FindByCode", mock.Anything, mock.Anything, "BRND-040").Return(models.Brand{Id: 41, Code: "BRND-040"}, nil)
	brands.On("Update", mock.Anything, mock.Anything, mock.MatchedBy(func(b models.Brand) bool {
		return b.Id == 41 && b.IndustryId == 0
	})).Return(models.Brand{Id: 41}, nil).Once()

	svc.Update(context.Background(), webBrand.UpdateBrandRequest(industryRequest(0)), 41)

	brands.AssertExpectations(t)
	assertMock()
}

const brandFileHeader = "Brand Code,Customer Code,Brand Name,Industry,Status,Attention To,Job Title,Contact Phone,Contact Email\n"

func TestImport_MatchesTheIndustryIgnoringCaseAndSpaces(t *testing.T) {
	svc, brands, assertMock := newBrandService(t)

	brands.On("FindByCode", mock.Anything, mock.Anything, "BRND-050").Return(models.Brand{}, sql.ErrNoRows)
	brands.On("Create", mock.Anything, mock.Anything, mock.MatchedBy(func(b models.Brand) bool {
		return b.Code == "BRND-050" && b.IndustryId == 1
	})).Return(models.Brand{Id: 50}, nil).Once()

	result := svc.Import(context.Background(), []byte(brandFileHeader+
		"BRND-050,CUST-001,New Brand, FOOD  & beverage ,active,Budi,Director,+62 812,budi@example.com\n"), "csv")

	assert.True(t, result.Imported, "%+v", result)
	brands.AssertExpectations(t)
	assertMock()
}

// A file from before the change heads the column "Category"; it is read the same way.
func TestImport_ReadsAnOldCategoryColumnAsTheIndustry(t *testing.T) {
	svc, brands, assertMock := newBrandService(t)

	brands.On("FindByCode", mock.Anything, mock.Anything, "BRND-051").Return(models.Brand{}, sql.ErrNoRows)
	brands.On("Create", mock.Anything, mock.Anything, mock.MatchedBy(func(b models.Brand) bool {
		return b.IndustryId == 1
	})).Return(models.Brand{Id: 51}, nil).Once()

	result := svc.Import(context.Background(), []byte(
		"Brand Code,Customer Code,Brand Name,Category,Status,Attention To,Job Title,Contact Phone,Contact Email\n"+
			"BRND-051,CUST-001,Old File Brand,Food & Beverage,active,Budi,Director,+62 812,budi@example.com\n"), "csv")

	assert.True(t, result.Imported, "%+v", result)
	brands.AssertExpectations(t)
	assertMock()
}

// A name not on the list fails its row, and as always nothing in the file is written.
func TestImport_RefusesAnIndustryNotOnTheList(t *testing.T) {
	svc, brands, assertMock := newBrandService(t)

	brands.On("FindByCode", mock.Anything, mock.Anything, "BRND-052").Return(models.Brand{}, sql.ErrNoRows)

	result := svc.Import(context.Background(), []byte(brandFileHeader+
		"BRND-052,CUST-001,Typo Brand,Food & Bevrage,active,Budi,Director,+62 812,budi@example.com\n"), "csv")

	assert.False(t, result.Imported)
	if assert.Len(t, result.Errors, 1) {
		assert.Equal(t, "Industry", result.Errors[0].Column)
	}
	brands.AssertNotCalled(t, "Create", mock.Anything, mock.Anything, mock.Anything)
	assertMock()
}

func TestImport_RefusesAnInactiveIndustryForANewBrand(t *testing.T) {
	svc, brands, assertMock := newBrandService(t)

	brands.On("FindByCode", mock.Anything, mock.Anything, "BRND-053").Return(models.Brand{}, sql.ErrNoRows)

	result := svc.Import(context.Background(), []byte(brandFileHeader+
		"BRND-053,CUST-001,Smoke Brand,Tobacco,active,Budi,Director,+62 812,budi@example.com\n"), "csv")

	assert.False(t, result.Imported)
	if assert.Len(t, result.Errors, 1) {
		assert.Equal(t, "This industry is inactive", result.Errors[0].Message)
	}
	assertMock()
}
