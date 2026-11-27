package customer_test

import (
	"context"
	"database/sql"
	"testing"

	"github.com/malikabdulaziz/tmn-backend/exceptions"
	"github.com/malikabdulaziz/tmn-backend/models"
	serviceCustomer "github.com/malikabdulaziz/tmn-backend/services/customer"
	"github.com/malikabdulaziz/tmn-backend/spreadsheets"
	"github.com/malikabdulaziz/tmn-backend/testutil"
	"github.com/malikabdulaziz/tmn-backend/testutil/mocks"
	webCustomer "github.com/malikabdulaziz/tmn-backend/web/customer"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func newService(t *testing.T, commits bool) (serviceCustomer.ServiceCustomerInterface, *mocks.MockRepositoryCustomer, func()) {
	t.Helper()

	svc, repo, _, assertMock := newServiceWithIndustries(t, commits)

	return svc, repo, assertMock
}

// The industry list the tests run against (2026-11-27): three active industries and
// one inactive.
var (
	retail  = models.Industry{Id: 1, Name: "Retail", Status: models.StatusActive}
	banking = models.Industry{Id: 2, Name: "Banking", Status: models.StatusActive}
	telco   = models.Industry{Id: 3, Name: "Telco", Status: models.StatusActive}
	tobacco = models.Industry{Id: 4, Name: "Tobacco", Status: models.StatusInactive}
)

func newServiceWithIndustries(t *testing.T, commits bool) (
	serviceCustomer.ServiceCustomerInterface, *mocks.MockRepositoryCustomer, *mocks.MockRepositoryIndustry, func(),
) {
	t.Helper()

	db, sqlMock := testutil.NewMockDB(t)
	repo := &mocks.MockRepositoryCustomer{}
	industries := &mocks.MockRepositoryIndustry{}
	industries.On("FindAll", mock.Anything, mock.Anything, mock.Anything, 0, "", "").
		Return([]models.Industry{retail, banking, telco, tobacco}, nil).Maybe()

	sqlMock.ExpectBegin()
	if commits {
		sqlMock.ExpectCommit()
	} else {
		sqlMock.ExpectRollback()
	}

	return serviceCustomer.NewServiceCustomerImpl(db, repo, industries), repo, industries, func() {
		assert.NoError(t, sqlMock.ExpectationsWereMet())
	}
}

// csv builds an upload body. CSV and XLSX share the same parsing path once rows are
// extracted, so the import tests use CSV for readability.
func csv(lines ...string) []byte {
	out := ""
	for _, line := range lines {
		out += line + "\n"
	}

	return []byte(out)
}

// ---------------------------------------------------------------------------
// Template
// ---------------------------------------------------------------------------

// The template and the importer read the same column list, so a template that omits
// a required column would mean an upload of that template always fails.
func TestTemplate_RoundTripsThroughTheImporter(t *testing.T) {
	svc, _, _ := newService(t, true)

	fileBytes, err := svc.Template()
	require.NoError(t, err)
	assert.NotEmpty(t, fileBytes)

	rows, err := spreadsheets.ParseSpreadsheet(fileBytes, "xlsx")
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(rows), 2, "template needs a header and an example row")

	colMap := spreadsheets.MapHeaderColumns(rows[0], serviceCustomer.TemplateColumns)
	assert.Empty(t, spreadsheets.MissingRequiredColumns(colMap, serviceCustomer.TemplateColumns),
		"the template must satisfy its own importer")
}

// ---------------------------------------------------------------------------
// Import
// ---------------------------------------------------------------------------

func TestImport_CreatesAndUpdatesByCode(t *testing.T) {
	svc, repo, assertMock := newService(t, true)

	repo.On("FindByCode", mock.Anything, mock.Anything, "CUST-001").
		Return(models.Customer{}, sql.ErrNoRows)
	repo.On("FindByCode", mock.Anything, mock.Anything, "CUST-002").
		Return(models.Customer{Id: 7, Code: "CUST-002"}, nil)
	repo.On("Create", mock.Anything, mock.Anything, mock.AnythingOfType("models.Customer")).
		Return(models.Customer{Id: 1}, nil)
	repo.On("Update", mock.Anything, mock.Anything, mock.AnythingOfType("models.Customer")).
		Return(models.Customer{Id: 7}, nil)

	result := svc.Import(context.Background(), csv(
		"Customer Code,Customer Name,Industry,Status",
		"CUST-001,New Advertiser,Retail,active",
		"CUST-002,Existing Advertiser,Banking,inactive",
	), "csv")

	assert.True(t, result.Imported)
	assert.Equal(t, 2, result.Rows)
	assert.Equal(t, 1, result.Created)
	assert.Equal(t, 1, result.Updated)
	assert.Empty(t, result.Errors)
	assertMock()
}

// Column order is the operator's business, not ours.
func TestImport_ResolvesColumnsByHeaderNotPosition(t *testing.T) {
	svc, repo, assertMock := newService(t, true)

	var captured models.Customer
	repo.On("FindByCode", mock.Anything, mock.Anything, "CUST-009").
		Return(models.Customer{}, sql.ErrNoRows)
	repo.On("Create", mock.Anything, mock.Anything, mock.AnythingOfType("models.Customer")).
		Run(func(args mock.Arguments) { captured = args.Get(2).(models.Customer) }).
		Return(models.Customer{Id: 1}, nil)

	result := svc.Import(context.Background(), csv(
		"Status,Industry,Customer Name,Customer Code",
		"active,Telco,Reordered Co,CUST-009",
	), "csv")

	assert.True(t, result.Imported)
	assert.Equal(t, "CUST-009", captured.Code)
	assert.Equal(t, "Reordered Co", captured.Name)
	assert.Equal(t, "Telco", captured.Industry)
	assert.Equal(t, telco.Id, captured.IndustryId)
	assertMock()
}

func TestImport_StatusDefaultsToActive(t *testing.T) {
	svc, repo, assertMock := newService(t, true)

	var captured models.Customer
	repo.On("FindByCode", mock.Anything, mock.Anything, "CUST-003").
		Return(models.Customer{}, sql.ErrNoRows)
	repo.On("Create", mock.Anything, mock.Anything, mock.AnythingOfType("models.Customer")).
		Run(func(args mock.Arguments) { captured = args.Get(2).(models.Customer) }).
		Return(models.Customer{Id: 2}, nil)

	result := svc.Import(context.Background(), csv(
		"Customer Code,Customer Name,Industry,Status",
		"CUST-003,No Status Given,,",
	), "csv")

	assert.True(t, result.Imported)
	assert.Equal(t, models.StatusActive, captured.Status)
	assertMock()
}

// The whole point of validating first: a bad row must leave the database untouched.
func TestImport_WritesNothingWhenAnyRowFails(t *testing.T) {
	svc, repo, assertMock := newService(t, true)

	repo.On("FindByCode", mock.Anything, mock.Anything, "CUST-001").
		Return(models.Customer{}, sql.ErrNoRows)

	result := svc.Import(context.Background(), csv(
		"Customer Code,Customer Name,Industry,Status",
		"CUST-001,Good Row,Retail,active",
		",Missing Code,Retail,active",
		"CUST-004,Bad Status,Retail,pending",
	), "csv")

	assert.False(t, result.Imported)
	assert.Equal(t, 0, result.Created)
	assert.Equal(t, 0, result.Updated)
	assert.Len(t, result.Errors, 2, "every problem is reported in one pass")

	repo.AssertNotCalled(t, "Create", mock.Anything, mock.Anything, mock.Anything)
	repo.AssertNotCalled(t, "Update", mock.Anything, mock.Anything, mock.Anything)
	assertMock()
}

// Row numbers must match what the operator sees in Excel: row 1 is the header.
func TestImport_ReportsSpreadsheetRowNumbers(t *testing.T) {
	svc, repo, assertMock := newService(t, true)

	repo.On("FindByCode", mock.Anything, mock.Anything, "CUST-001").
		Return(models.Customer{}, sql.ErrNoRows)

	result := svc.Import(context.Background(), csv(
		"Customer Code,Customer Name",
		"CUST-001,Fine",
		",Broken",
	), "csv")

	require.Len(t, result.Errors, 1)
	assert.Equal(t, 3, result.Errors[0].Row)
	assert.Equal(t, "Customer Code", result.Errors[0].Column)
	assertMock()
}

func TestImport_RejectsDuplicateCodeWithinOneFile(t *testing.T) {
	svc, repo, assertMock := newService(t, true)

	repo.On("FindByCode", mock.Anything, mock.Anything, "CUST-001").
		Return(models.Customer{}, sql.ErrNoRows)

	result := svc.Import(context.Background(), csv(
		"Customer Code,Customer Name",
		"CUST-001,First",
		"CUST-001,Second",
	), "csv")

	assert.False(t, result.Imported)
	require.Len(t, result.Errors, 1)
	assert.Contains(t, result.Errors[0].Message, "row 2")
	assertMock()
}

// Excel leaves formatted-but-empty rows below real data all the time.
func TestImport_SkipsBlankRows(t *testing.T) {
	svc, repo, assertMock := newService(t, true)

	repo.On("FindByCode", mock.Anything, mock.Anything, "CUST-001").
		Return(models.Customer{}, sql.ErrNoRows)
	repo.On("Create", mock.Anything, mock.Anything, mock.AnythingOfType("models.Customer")).
		Return(models.Customer{Id: 1}, nil)

	result := svc.Import(context.Background(), csv(
		"Customer Code,Customer Name,Industry,Status",
		"CUST-001,Only Real Row,Retail,active",
		",,,",
		",,,",
	), "csv")

	assert.True(t, result.Imported)
	assert.Equal(t, 1, result.Rows)
	assert.Equal(t, 1, result.Created)
	assertMock()
}

// A file missing a required column is rejected before any transaction is opened,
// so a malformed upload never touches the database at all.
func TestImport_RejectsFileMissingARequiredColumn(t *testing.T) {
	db, sqlMock := testutil.NewMockDB(t)
	repo := &mocks.MockRepositoryCustomer{}
	svc := serviceCustomer.NewServiceCustomerImpl(db, repo, &mocks.MockRepositoryIndustry{})

	assert.PanicsWithValue(t,
		exceptions.NewBadRequestError("Missing required column(s): Customer Name"),
		func() {
			svc.Import(context.Background(), csv(
				"Customer Code,Industry",
				"CUST-001,Retail",
			), "csv")
		})

	// No ExpectBegin was registered, and none was needed.
	assert.NoError(t, sqlMock.ExpectationsWereMet())
}

// ---------------------------------------------------------------------------
// Delete
// ---------------------------------------------------------------------------

// The FK is ON DELETE RESTRICT, so this must be a readable 400, not a 500.
func TestDelete_RefusesWhileCustomerHasBrands(t *testing.T) {
	svc, repo, assertMock := newService(t, false)

	repo.On("FindById", mock.Anything, mock.Anything, 5).
		Return(models.Customer{Id: 5, Code: "CUST-005"}, nil)
	repo.On("CountBrands", mock.Anything, mock.Anything, 5).Return(2, nil)

	assert.PanicsWithValue(t,
		exceptions.NewBadRequestError("this customer still has brands; delete or reassign them first"),
		func() { svc.Delete(context.Background(), 5) })

	repo.AssertNotCalled(t, "Delete", mock.Anything, mock.Anything, mock.Anything)
	assertMock()
}

func TestDelete_HappyPath(t *testing.T) {
	svc, repo, assertMock := newService(t, true)

	repo.On("FindById", mock.Anything, mock.Anything, 5).Return(models.Customer{Id: 5}, nil)
	repo.On("CountBrands", mock.Anything, mock.Anything, 5).Return(0, nil)
	repo.On("Delete", mock.Anything, mock.Anything, 5).Return(nil)

	svc.Delete(context.Background(), 5)

	repo.AssertExpectations(t)
	assertMock()
}

// ---------------------------------------------------------------------------
// Industry (2026-11-27): chosen from the list, never typed
// ---------------------------------------------------------------------------

// The file names an industry the way people type it; it matches the list ignoring
// case and extra spaces, and stores the list's id and spelling.
func TestImport_MatchesTheIndustryListIgnoringCaseAndSpaces(t *testing.T) {
	svc, repo, assertMock := newService(t, true)

	var captured models.Customer
	repo.On("FindByCode", mock.Anything, mock.Anything, "CUST-010").Return(models.Customer{}, sql.ErrNoRows)
	repo.On("Create", mock.Anything, mock.Anything, mock.AnythingOfType("models.Customer")).
		Run(func(args mock.Arguments) { captured = args.Get(2).(models.Customer) }).
		Return(models.Customer{Id: 10}, nil)

	result := svc.Import(context.Background(), csv(
		"Customer Code,Customer Name,Industry,Status",
		"CUST-010,Bank Co,  BANKING ,active",
	), "csv")

	assert.True(t, result.Imported)
	assert.Equal(t, banking.Id, captured.IndustryId)
	assert.Equal(t, "Banking", captured.Industry)
	assertMock()
}

// The point of the list: a misspelling is refused, not stored as a new industry.
func TestImport_RefusesAnIndustryNotOnTheList(t *testing.T) {
	svc, repo, assertMock := newService(t, true)

	repo.On("FindByCode", mock.Anything, mock.Anything, "CUST-011").Return(models.Customer{}, sql.ErrNoRows)

	result := svc.Import(context.Background(), csv(
		"Customer Code,Customer Name,Industry,Status",
		"CUST-011,Typo Co,Bankng,active",
	), "csv")

	assert.False(t, result.Imported)
	require.Len(t, result.Errors, 1)
	assert.Equal(t, "Industry", result.Errors[0].Column)
	assert.Equal(t, 2, result.Errors[0].Row)
	repo.AssertNotCalled(t, "Create", mock.Anything, mock.Anything, mock.Anything)
	assertMock()
}

// An inactive industry is not given to a new customer, but one that already has it
// keeps it through a re-import.
func TestImport_InactiveIndustryOnlyForACustomerThatAlreadyHasIt(t *testing.T) {
	svc, repo, assertMock := newService(t, true)

	repo.On("FindByCode", mock.Anything, mock.Anything, "CUST-012").Return(models.Customer{}, sql.ErrNoRows)
	repo.On("FindByCode", mock.Anything, mock.Anything, "CUST-013").
		Return(models.Customer{Id: 13, Code: "CUST-013", IndustryId: tobacco.Id}, nil)

	result := svc.Import(context.Background(), csv(
		"Customer Code,Customer Name,Industry,Status",
		"CUST-012,New Smoke Co,Tobacco,active",
		"CUST-013,Old Smoke Co,Tobacco,active",
	), "csv")

	assert.False(t, result.Imported)
	require.Len(t, result.Errors, 1, "only the new customer is refused")
	assert.Equal(t, 2, result.Errors[0].Row)
	assert.Contains(t, result.Errors[0].Message, "inactive")
	assertMock()
}

func TestCreate_StoresTheChosenIndustry(t *testing.T) {
	svc, repo, industries, assertMock := newServiceWithIndustries(t, true)

	industries.On("FindById", mock.Anything, mock.Anything, retail.Id).Return(retail, nil)
	repo.On("FindByCode", mock.Anything, mock.Anything, "CUST-020").Return(models.Customer{}, sql.ErrNoRows)
	repo.On("Create", mock.Anything, mock.Anything, mock.MatchedBy(func(c models.Customer) bool {
		return c.IndustryId == retail.Id && c.Industry == "Retail"
	})).Return(models.Customer{Id: 20, IndustryId: retail.Id, Industry: "Retail"}, nil).Once()

	response := svc.Create(context.Background(), webCustomer.CreateCustomerRequest{
		Code: "CUST-020", Name: "Shop Co", Status: models.StatusActive, IndustryId: retail.Id,
	})

	assert.Equal(t, retail.Id, response.IndustryId)
	assert.Equal(t, "Retail", response.Industry)
	repo.AssertExpectations(t)
	assertMock()
}

func TestCreate_WithoutAnIndustryStoresNone(t *testing.T) {
	svc, repo, industries, assertMock := newServiceWithIndustries(t, true)

	repo.On("FindByCode", mock.Anything, mock.Anything, "CUST-021").Return(models.Customer{}, sql.ErrNoRows)
	repo.On("Create", mock.Anything, mock.Anything, mock.MatchedBy(func(c models.Customer) bool {
		return c.IndustryId == 0
	})).Return(models.Customer{Id: 21}, nil).Once()

	svc.Create(context.Background(), webCustomer.CreateCustomerRequest{
		Code: "CUST-021", Name: "Plain Co", Status: models.StatusActive,
	})

	industries.AssertNotCalled(t, "FindById", mock.Anything, mock.Anything, mock.Anything)
	repo.AssertExpectations(t)
	assertMock()
}

// A client from before the list sends the industry's name; it must be on the list.
func TestCreate_AcceptsAnIndustryNameOnTheListAndRefusesOneThatIsNot(t *testing.T) {
	svc, repo, industries, assertMock := newServiceWithIndustries(t, true)

	industries.On("FindByName", mock.Anything, mock.Anything, "Telco").Return(telco, nil)
	repo.On("FindByCode", mock.Anything, mock.Anything, "CUST-022").Return(models.Customer{}, sql.ErrNoRows)
	repo.On("Create", mock.Anything, mock.Anything, mock.MatchedBy(func(c models.Customer) bool {
		return c.IndustryId == telco.Id
	})).Return(models.Customer{Id: 22}, nil).Once()

	svc.Create(context.Background(), webCustomer.CreateCustomerRequest{
		Code: "CUST-022", Name: "Phone Co", Status: models.StatusActive, Industry: "  Telco ",
	})
	repo.AssertExpectations(t)
	assertMock()

	svc, repo, industries, assertMock = newServiceWithIndustries(t, false)
	industries.On("FindByName", mock.Anything, mock.Anything, "Telko").Return(models.Industry{}, sql.ErrNoRows)
	repo.On("FindByCode", mock.Anything, mock.Anything, "CUST-023").Return(models.Customer{}, sql.ErrNoRows)

	assert.PanicsWithValue(t,
		exceptions.NewBadRequestError("that industry is not on the industry list"),
		func() {
			svc.Create(context.Background(), webCustomer.CreateCustomerRequest{
				Code: "CUST-023", Name: "Typo Co", Status: models.StatusActive, Industry: "Telko",
			})
		})
	repo.AssertNotCalled(t, "Create", mock.Anything, mock.Anything, mock.Anything)
	assertMock()
}

func TestCreate_RefusesAnInactiveIndustry(t *testing.T) {
	svc, repo, industries, assertMock := newServiceWithIndustries(t, false)

	industries.On("FindById", mock.Anything, mock.Anything, tobacco.Id).Return(tobacco, nil)
	repo.On("FindByCode", mock.Anything, mock.Anything, "CUST-024").Return(models.Customer{}, sql.ErrNoRows)

	assert.PanicsWithValue(t,
		exceptions.NewBadRequestError("\"Tobacco\" is inactive; choose another industry"),
		func() {
			svc.Create(context.Background(), webCustomer.CreateCustomerRequest{
				Code: "CUST-024", Name: "Smoke Co", Status: models.StatusActive, IndustryId: tobacco.Id,
			})
		})
	assertMock()
}

// Saving a customer whose industry has since gone inactive must not fail over the
// field nobody touched.
func TestUpdate_KeepsAnIndustryThatWentInactive(t *testing.T) {
	svc, repo, industries, assertMock := newServiceWithIndustries(t, true)

	repo.On("FindById", mock.Anything, mock.Anything, 30).
		Return(models.Customer{Id: 30, Code: "CUST-030", IndustryId: tobacco.Id}, nil)
	repo.On("FindByCode", mock.Anything, mock.Anything, "CUST-030").
		Return(models.Customer{Id: 30, Code: "CUST-030"}, nil)
	industries.On("FindById", mock.Anything, mock.Anything, tobacco.Id).Return(tobacco, nil)
	repo.On("Update", mock.Anything, mock.Anything, mock.MatchedBy(func(c models.Customer) bool {
		return c.IndustryId == tobacco.Id && c.Name == "Renamed Smoke Co"
	})).Return(models.Customer{Id: 30, IndustryId: tobacco.Id}, nil).Once()

	svc.Update(context.Background(), webCustomer.UpdateCustomerRequest{
		Code: "CUST-030", Name: "Renamed Smoke Co", Status: models.StatusActive, IndustryId: tobacco.Id,
	}, 30)

	repo.AssertExpectations(t)
	assertMock()
}

// Clearing the industry on update stores none.
func TestUpdate_ClearsTheIndustry(t *testing.T) {
	svc, repo, _, assertMock := newServiceWithIndustries(t, true)

	repo.On("FindById", mock.Anything, mock.Anything, 31).
		Return(models.Customer{Id: 31, Code: "CUST-031", IndustryId: retail.Id, Industry: "Retail"}, nil)
	repo.On("FindByCode", mock.Anything, mock.Anything, "CUST-031").
		Return(models.Customer{Id: 31, Code: "CUST-031"}, nil)
	repo.On("Update", mock.Anything, mock.Anything, mock.MatchedBy(func(c models.Customer) bool {
		return c.IndustryId == 0 && c.Industry == ""
	})).Return(models.Customer{Id: 31}, nil).Once()

	svc.Update(context.Background(), webCustomer.UpdateCustomerRequest{
		Code: "CUST-031", Name: "Shop", Status: models.StatusActive,
	}, 31)

	repo.AssertExpectations(t)
	assertMock()
}

// ---------------------------------------------------------------------------
// Terms of payment per customer (2026-11-27)
// ---------------------------------------------------------------------------

// Stored as it prints: one term per line, trimmed, blank lines dropped.
func TestCreate_StoresTheCustomersPaymentTermsTidied(t *testing.T) {
	svc, repo, assertMock := newService(t, true)

	repo.On("FindByCode", mock.Anything, mock.Anything, "CUST-040").Return(models.Customer{}, sql.ErrNoRows)
	repo.On("Create", mock.Anything, mock.Anything, mock.MatchedBy(func(c models.Customer) bool {
		return c.PaymentTerms == "30% Down Payment\n70% Final Payment"
	})).Return(models.Customer{Id: 40, PaymentTerms: "30% Down Payment\n70% Final Payment"}, nil).Once()

	response := svc.Create(context.Background(), webCustomer.CreateCustomerRequest{
		Code: "CUST-040", Name: "Terms Co", Status: models.StatusActive,
		PaymentTerms: "  30% Down Payment \r\n\n 70% Final Payment  ",
	})

	assert.Equal(t, "30% Down Payment\n70% Final Payment", response.PaymentTerms)
	repo.AssertExpectations(t)
	assertMock()
}

// Emptying the field returns the customer to the template wording.
func TestUpdate_ClearsTheCustomersPaymentTerms(t *testing.T) {
	svc, repo, assertMock := newService(t, true)

	repo.On("FindById", mock.Anything, mock.Anything, 41).
		Return(models.Customer{Id: 41, Code: "CUST-041", PaymentTerms: "30% Down Payment"}, nil)
	repo.On("FindByCode", mock.Anything, mock.Anything, "CUST-041").Return(models.Customer{Id: 41, Code: "CUST-041"}, nil)
	repo.On("Update", mock.Anything, mock.Anything, mock.MatchedBy(func(c models.Customer) bool {
		return c.PaymentTerms == ""
	})).Return(models.Customer{Id: 41}, nil).Once()

	svc.Update(context.Background(), webCustomer.UpdateCustomerRequest{
		Code: "CUST-041", Name: "Terms Co", Status: models.StatusActive, PaymentTerms: "  \n ",
	}, 41)

	repo.AssertExpectations(t)
	assertMock()
}

// The upload template has no payment terms column, so re-importing a customer must
// not wipe the terms someone set on the form.
func TestImport_KeepsTheCustomersPaymentTermsOnUpdate(t *testing.T) {
	svc, repo, assertMock := newService(t, true)

	repo.On("FindByCode", mock.Anything, mock.Anything, "CUST-042").
		Return(models.Customer{Id: 42, Code: "CUST-042", PaymentTerms: "30% Down Payment"}, nil)
	repo.On("Update", mock.Anything, mock.Anything, mock.MatchedBy(func(c models.Customer) bool {
		return c.Id == 42 && c.Name == "Renamed by upload" && c.PaymentTerms == "30% Down Payment"
	})).Return(models.Customer{Id: 42}, nil).Once()

	result := svc.Import(context.Background(), csv(
		"Customer Code,Customer Name,Industry,Status",
		"CUST-042,Renamed by upload,,active",
	), "csv")

	assert.True(t, result.Imported)
	repo.AssertExpectations(t)
	assertMock()
}
