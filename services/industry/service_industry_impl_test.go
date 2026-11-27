package industry_test

import (
	"context"
	"database/sql"
	"testing"

	"github.com/malikabdulaziz/tmn-backend/exceptions"
	"github.com/malikabdulaziz/tmn-backend/models"
	serviceIndustry "github.com/malikabdulaziz/tmn-backend/services/industry"
	"github.com/malikabdulaziz/tmn-backend/testutil"
	"github.com/malikabdulaziz/tmn-backend/testutil/mocks"
	webIndustry "github.com/malikabdulaziz/tmn-backend/web/industry"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

// The industry list (2026-11-27): one spelling per industry.

func newService(t *testing.T, commits bool) (serviceIndustry.ServiceIndustryInterface, *mocks.MockRepositoryIndustry, func()) {
	t.Helper()

	db, sqlMock := testutil.NewMockDB(t)
	repo := &mocks.MockRepositoryIndustry{}

	sqlMock.ExpectBegin()
	if commits {
		sqlMock.ExpectCommit()
	} else {
		sqlMock.ExpectRollback()
	}

	return serviceIndustry.NewServiceIndustryImpl(db, repo), repo, func() {
		assert.NoError(t, sqlMock.ExpectationsWereMet())
		repo.AssertExpectations(t)
	}
}

var foodAndBeverage = models.Industry{Id: 1, Name: "Food & Beverage", Status: models.StatusActive}

func TestNormalizeName_TrimsAndCollapsesSpacesButKeepsCase(t *testing.T) {
	assert.Equal(t, "Food & Beverage", serviceIndustry.NormalizeName("  Food   &  Beverage "))
	assert.Equal(t, "", serviceIndustry.NormalizeName("   "))
}

func TestCreate_StoresTheTidiedNameAsActive(t *testing.T) {
	svc, repo, assertMock := newService(t, true)

	repo.On("FindByName", mock.Anything, mock.Anything, "Real Estate").Return(models.Industry{}, sql.ErrNoRows).Once()
	repo.On("Create", mock.Anything, mock.Anything, models.Industry{Name: "Real Estate", Status: models.StatusActive}).
		Return(models.Industry{Id: 9, Name: "Real Estate", Status: models.StatusActive}, nil).Once()

	response := svc.Create(context.Background(), webIndustry.IndustryRequest{Name: " Real   Estate "})

	assert.Equal(t, 9, response.Id)
	assert.Equal(t, "Real Estate", response.Name)
	assertMock()
}

// The list exists so one industry has one spelling: a different case is the same name.
func TestCreate_RefusesANameAlreadyOnTheListInAnyCase(t *testing.T) {
	svc, repo, assertMock := newService(t, false)

	repo.On("FindByName", mock.Anything, mock.Anything, "food & beverage").Return(foodAndBeverage, nil).Once()

	assert.PanicsWithValue(t,
		exceptions.NewBadRequestError("\"Food & Beverage\" is already in the industry list"),
		func() { svc.Create(context.Background(), webIndustry.IndustryRequest{Name: "food & beverage"}) })
	repo.AssertNotCalled(t, "Create", mock.Anything, mock.Anything, mock.Anything)
	assertMock()
}

func TestCreate_RefusesABlankName(t *testing.T) {
	svc, _, assertMock := newService(t, false)

	assert.PanicsWithValue(t,
		exceptions.NewBadRequestError("industry name is required"),
		func() { svc.Create(context.Background(), webIndustry.IndustryRequest{Name: "   "}) })
	assertMock()
}

// Fixing an industry's own spelling or case is a rename of itself, not a clash.
func TestUpdate_RenamesAnIndustryIncludingItsOwnCase(t *testing.T) {
	svc, repo, assertMock := newService(t, true)

	repo.On("FindById", mock.Anything, mock.Anything, 1).Return(foodAndBeverage, nil).Once()
	repo.On("FindByName", mock.Anything, mock.Anything, "Food & beverage").Return(foodAndBeverage, nil).Once()
	repo.On("Update", mock.Anything, mock.Anything, mock.MatchedBy(func(i models.Industry) bool {
		return i.Id == 1 && i.Name == "Food & beverage" && i.Status == models.StatusInactive
	})).Return(models.Industry{Id: 1, Name: "Food & beverage", Status: models.StatusInactive}, nil).Once()

	response := svc.Update(context.Background(),
		webIndustry.IndustryRequest{Name: "Food & beverage", Status: models.StatusInactive}, 1)

	assert.Equal(t, "Food & beverage", response.Name)
	assert.Equal(t, models.StatusInactive, response.Status)
	assertMock()
}

func TestUpdate_RefusesAnotherIndustrysName(t *testing.T) {
	svc, repo, assertMock := newService(t, false)

	repo.On("FindById", mock.Anything, mock.Anything, 2).
		Return(models.Industry{Id: 2, Name: "F&B", Status: models.StatusActive}, nil).Once()
	repo.On("FindByName", mock.Anything, mock.Anything, "Food & Beverage").Return(foodAndBeverage, nil).Once()

	assert.PanicsWithValue(t,
		exceptions.NewBadRequestError("\"Food & Beverage\" is already in the industry list"),
		func() { svc.Update(context.Background(), webIndustry.IndustryRequest{Name: "Food & Beverage"}, 2) })
	assertMock()
}

func TestUpdate_RefusesAnUnknownIndustry(t *testing.T) {
	svc, repo, assertMock := newService(t, false)

	repo.On("FindById", mock.Anything, mock.Anything, 404).Return(models.Industry{}, sql.ErrNoRows).Once()

	assert.PanicsWithValue(t,
		exceptions.NewNotFoundError("industry not found"),
		func() { svc.Update(context.Background(), webIndustry.IndustryRequest{Name: "Anything"}, 404) })
	assertMock()
}

// An industry in use is refused with how many customers hold it, so the user knows
// to set it inactive instead. The foreign key would otherwise surface as a 500.
func TestDelete_RefusesAnIndustryInUse(t *testing.T) {
	svc, repo, assertMock := newService(t, false)

	inUse := foodAndBeverage
	inUse.CustomerCount = 3
	repo.On("FindById", mock.Anything, mock.Anything, 1).Return(inUse, nil).Once()

	assert.PanicsWithValue(t,
		exceptions.NewBadRequestError(
			"3 customers use this industry. Set it inactive instead, or move them to another industry first"),
		func() { svc.Delete(context.Background(), 1) })
	repo.AssertNotCalled(t, "Delete", mock.Anything, mock.Anything, mock.Anything)
	assertMock()
}

func TestDelete_RemovesAnUnusedIndustry(t *testing.T) {
	svc, repo, assertMock := newService(t, true)

	repo.On("FindById", mock.Anything, mock.Anything, 1).Return(foodAndBeverage, nil).Once()
	repo.On("Delete", mock.Anything, mock.Anything, 1).Return(nil).Once()

	svc.Delete(context.Background(), 1)
	assertMock()
}

func TestFindAll_FiltersByStatusAndRefusesAnUnknownOne(t *testing.T) {
	svc, repo, assertMock := newService(t, true)

	request := webIndustry.IndustryRequestFindAll{Status: models.StatusActive}
	request.SetTake(100)
	repo.On("FindAll", mock.Anything, mock.Anything, 100, 0, "", models.StatusActive).
		Return([]models.Industry{foodAndBeverage}, nil).Once()
	repo.On("CountAll", mock.Anything, mock.Anything, "", models.StatusActive).Return(1, nil).Once()

	list, total := svc.FindAll(context.Background(), request)

	assert.Equal(t, 1, total)
	assert.Equal(t, "Food & Beverage", list[0].Name)
	assertMock()

	unchecked, _, _ := newService(t, false)
	assert.PanicsWithValue(t,
		exceptions.NewBadRequestError("status must be active or inactive"),
		func() { unchecked.FindAll(context.Background(), webIndustry.IndustryRequestFindAll{Status: "pending"}) })
}

// Brands pick from the same list (2026-11-27, migration 040), so an industry a brand
// uses is just as much in use.
func TestDelete_RefusesAnIndustryABrandUses(t *testing.T) {
	svc, repo, assertMock := newService(t, false)

	inUse := foodAndBeverage
	inUse.BrandCount = 1
	repo.On("FindById", mock.Anything, mock.Anything, 1).Return(inUse, nil).Once()

	assert.PanicsWithValue(t,
		exceptions.NewBadRequestError(
			"1 brand uses this industry. Set it inactive instead, or move them to another industry first"),
		func() { svc.Delete(context.Background(), 1) })
	repo.AssertNotCalled(t, "Delete", mock.Anything, mock.Anything, mock.Anything)
	assertMock()
}

func TestDelete_NamesBothCustomersAndBrandsUsingAnIndustry(t *testing.T) {
	svc, repo, assertMock := newService(t, false)

	inUse := foodAndBeverage
	inUse.CustomerCount = 2
	inUse.BrandCount = 3
	repo.On("FindById", mock.Anything, mock.Anything, 1).Return(inUse, nil).Once()

	assert.PanicsWithValue(t,
		exceptions.NewBadRequestError(
			"2 customers and 3 brands use this industry. Set it inactive instead, or move them to another industry first"),
		func() { svc.Delete(context.Background(), 1) })
	assertMock()
}
