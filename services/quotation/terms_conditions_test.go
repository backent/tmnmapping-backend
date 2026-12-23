package quotation_test

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/malikabdulaziz/tmn-backend/models"
	service "github.com/malikabdulaziz/tmn-backend/services/quotation"
	"github.com/malikabdulaziz/tmn-backend/testutil"
	"github.com/malikabdulaziz/tmn-backend/testutil/mocks"
	webQuotation "github.com/malikabdulaziz/tmn-backend/web/quotation"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// Terms & Conditions per brand and per quotation (2026-12-23), handled as Terms Of
// Payment are: the brand's clauses or the template's, copied onto each quotation.

const brandClauses = "Advertising Tax included\nCancellation 100% after PO"

// The default is the template's ten clauses, already tidied.
func TestDefaultTermsConditions_IsTheTemplateWording(t *testing.T) {
	assert.Equal(t, service.DefaultTermsConditions, service.NormalizePaymentTerms(service.DefaultTermsConditions))
	assert.Len(t, strings.Split(service.DefaultTermsConditions, "\n"), 10)
	assert.True(t, strings.HasPrefix(service.DefaultTermsConditions,
		"This quotation is having legal force and binding effect on client and TMN\nAdvertising Tax included\n"))
	assert.LessOrEqual(t, len([]rune(service.DefaultTermsConditions)), service.MaxTermsConditionsLength)
}

// Migration 044 stores the template wording on every older quotation. It must be the
// same text, or an old quotation would read as "changed" against the template.
func TestMigration044StoresTheSameDefaultTermsConditions(t *testing.T) {
	raw, err := os.ReadFile("../../database/migrations/044_add_terms_conditions.up.sql")
	require.NoError(t, err)

	sql := string(raw)
	start := strings.Index(sql, "SET terms_conditions = E'")
	require.NotEqual(t, -1, start)
	start += len("SET terms_conditions = E'")
	end := strings.Index(sql[start:], "'\nWHERE")
	require.NotEqual(t, -1, end)

	stored := strings.NewReplacer(`\n`, "\n", `\'`, "'", `\\`, `\`).Replace(sql[start : start+end])
	assert.Equal(t, service.DefaultTermsConditions, stored)
}

func createCapturingClauses(t *testing.T, brand models.Brand, sent string) string {
	t.Helper()

	svc, d, assertMock := newQuotationService(t, true)

	d.user.On("FindById", mock.Anything, mock.Anything, 7).
		Return(models.User{Id: 7, Role: models.RoleSales, CanCreateQuotations: true}, nil)
	d.customer.On("FindById", mock.Anything, mock.Anything, 1).Return(models.Customer{Id: 1}, nil)
	d.brand.On("FindById", mock.Anything, mock.Anything, 2).Return(brand, nil)
	d.assignment.On("FindByCustomerAndBrand", mock.Anything, mock.Anything, 1, 2).Return(usableAssignment(7), nil)
	d.quotation.On("NextQuoteNumber", mock.Anything, mock.Anything, mock.Anything).Return("001/XII/2026/QT", nil)

	var stored string
	d.quotation.On("Create", mock.Anything, mock.Anything, mock.Anything).
		Run(func(args mock.Arguments) { stored = args.Get(2).(models.Quotation).TermsConditions }).
		Return(models.Quotation{Id: 5}, nil).Once()
	d.quotation.On("ReplaceSelections", mock.Anything, mock.Anything, 5, mock.Anything).Return(nil)
	d.quotation.On("FindById", mock.Anything, mock.Anything, 5).Return(draftQuotation(5, 7), nil)

	svc.Create(context.Background(), webQuotation.CreateQuotationRequest{
		CustomerId: 1, BrandId: 2, TermsConditions: sent,
	}, service.Actor{UserId: 7, Role: models.RoleSales})

	assertMock()

	return stored
}

func TestCreate_TermsConditions(t *testing.T) {
	t.Run("starts from the brand's clauses when none are sent", func(t *testing.T) {
		assert.Equal(t, brandClauses,
			createCapturingClauses(t, models.Brand{Id: 2, CustomerId: 1, TermsConditions: brandClauses}, ""))
	})

	t.Run("what the seller sends wins, tidied", func(t *testing.T) {
		assert.Equal(t, "Clause one\nClause two",
			createCapturingClauses(t, models.Brand{Id: 2, CustomerId: 1, TermsConditions: brandClauses},
				"  Clause one \r\n\r\n Clause two "))
	})

	t.Run("a brand without clauses gets the template wording", func(t *testing.T) {
		assert.Equal(t, service.DefaultTermsConditions,
			createCapturingClauses(t, models.Brand{Id: 2, CustomerId: 1}, ""))
	})
}

func TestUpdate_TermsConditions(t *testing.T) {
	for name, c := range map[string]struct{ sent, want string }{
		"changed clauses are saved":     {"New clause", "New clause"},
		"left empty keeps what it had":  {"", "Old clause"},
		"blank lines alone keep it too": {"  \n ", "Old clause"},
	} {
		t.Run(name, func(t *testing.T) {
			svc, d, _ := newQuotationService(t, false)

			q := draftQuotation(5, 7)
			q.CustomerId, q.BrandId = 1, 2
			q.TermsConditions = "Old clause"
			d.quotation.On("FindById", mock.Anything, mock.Anything, 5).Return(q, nil)
			var captured models.Quotation
			d.quotation.On("UpdateDraft", mock.Anything, mock.Anything, mock.AnythingOfType("models.Quotation")).
				Run(func(args mock.Arguments) { captured = args.Get(2).(models.Quotation) }).
				Return(errors.New("stop"))

			assert.Panics(t, func() {
				svc.Update(context.Background(), webQuotation.UpdateQuotationRequest{
					CustomerId: 1, BrandId: 2, TermsConditions: c.sent,
				}, 5, service.Actor{UserId: 7, Role: models.RoleSales})
			})
			assert.Equal(t, c.want, captured.TermsConditions)
		})
	}
}

// The master Terms & Conditions (2026-12-23): a brand's own clauses come first, the
// master second, the template last.

// withMaster replaces the helper's "no master stored" with the given master.
func withMaster(d svcDeps, master string) {
	d.quotation.ExpectedCalls = nil
	d.quotation.On("FindTermsMaster", mock.Anything, mock.Anything).
		Return(models.QuotationTermsMaster{TermsConditions: master}, nil)
}

func createWithMaster(t *testing.T, brand models.Brand, master string) string {
	t.Helper()

	svc, d, assertMock := newQuotationService(t, true)
	withMaster(d, master)

	d.user.On("FindById", mock.Anything, mock.Anything, 7).
		Return(models.User{Id: 7, Role: models.RoleSales, CanCreateQuotations: true}, nil)
	d.customer.On("FindById", mock.Anything, mock.Anything, 1).Return(models.Customer{Id: 1}, nil)
	d.brand.On("FindById", mock.Anything, mock.Anything, 2).Return(brand, nil)
	d.assignment.On("FindByCustomerAndBrand", mock.Anything, mock.Anything, 1, 2).Return(usableAssignment(7), nil)
	d.quotation.On("NextQuoteNumber", mock.Anything, mock.Anything, mock.Anything).Return("001/XII/2026/QT", nil)

	var stored string
	d.quotation.On("Create", mock.Anything, mock.Anything, mock.Anything).
		Run(func(args mock.Arguments) { stored = args.Get(2).(models.Quotation).TermsConditions }).
		Return(models.Quotation{Id: 5}, nil).Once()
	d.quotation.On("ReplaceSelections", mock.Anything, mock.Anything, 5, mock.Anything).Return(nil)
	d.quotation.On("FindById", mock.Anything, mock.Anything, 5).Return(draftQuotation(5, 7), nil)

	svc.Create(context.Background(), webQuotation.CreateQuotationRequest{CustomerId: 1, BrandId: 2},
		service.Actor{UserId: 7, Role: models.RoleSales})

	assertMock()

	return stored
}

func TestCreate_TermsConditionsComeFromTheMasterWhenTheBrandHasNone(t *testing.T) {
	assert.Equal(t, "Master clause one\nMaster clause two",
		createWithMaster(t, models.Brand{Id: 2, CustomerId: 1}, " Master clause one \n\nMaster clause two"))
}

func TestCreate_TheBrandsTermsConditionsWinOverTheMaster(t *testing.T) {
	assert.Equal(t, brandClauses,
		createWithMaster(t, models.Brand{Id: 2, CustomerId: 1, TermsConditions: brandClauses}, "Master clause"))
}

func TestCreate_AnEmptyMasterFallsBackToTheTemplate(t *testing.T) {
	assert.Equal(t, service.DefaultTermsConditions,
		createWithMaster(t, models.Brand{Id: 2, CustomerId: 1}, "  \n "))
}

func TestFindTermsMaster(t *testing.T) {
	t.Run("returns what is stored, with the template for a reset", func(t *testing.T) {
		svc, d, assertMock := newQuotationService(t, true)
		d.quotation.ExpectedCalls = nil
		d.quotation.On("FindTermsMaster", mock.Anything, mock.Anything).
			Return(models.QuotationTermsMaster{TermsConditions: "Master clause", UpdatedByName: "Amalia"}, nil)

		got := svc.FindTermsMaster(context.Background())

		assert.Equal(t, "Master clause", got.TermsConditions)
		assert.Equal(t, "Amalia", got.UpdatedByName)
		assert.Equal(t, service.DefaultTermsConditions, got.DefaultTermsConditions)
		assertMock()
	})

	t.Run("none stored reads as the template", func(t *testing.T) {
		svc, _, assertMock := newQuotationService(t, true)

		assert.Equal(t, service.DefaultTermsConditions, svc.FindTermsMaster(context.Background()).TermsConditions)
		assertMock()
	})
}

func TestSaveTermsMaster(t *testing.T) {
	t.Run("stores the clauses tidied, with who saved them", func(t *testing.T) {
		db, sqlMock := testutil.NewMockDB(t)
		d := svcDeps{quotation: &mocks.MockRepositoryQuotation{}}
		sqlMock.ExpectBegin()
		sqlMock.ExpectCommit()
		sqlMock.ExpectBegin()
		sqlMock.ExpectCommit()
		d.quotation.On("SaveTermsMaster", mock.Anything, mock.Anything, "Clause one\nClause two", 9).Return(nil).Once()
		d.quotation.On("FindTermsMaster", mock.Anything, mock.Anything).
			Return(models.QuotationTermsMaster{TermsConditions: "Clause one\nClause two"}, nil)
		svc := service.NewServiceQuotationImpl(db, d.quotation, nil, nil, nil, nil, nil, nil, nil)

		got := svc.SaveTermsMaster(context.Background(),
			webQuotation.TermsMasterRequest{TermsConditions: " Clause one \r\n\r\n Clause two "},
			service.Actor{UserId: 9, Role: models.RoleSalesAdmin})

		assert.Equal(t, "Clause one\nClause two", got.TermsConditions)
		d.quotation.AssertExpectations(t)
		assert.NoError(t, sqlMock.ExpectationsWereMet())
	})

	t.Run("refuses blank clauses", func(t *testing.T) {
		svc, _, _ := newQuotationService(t, false)

		assert.Panics(t, func() {
			svc.SaveTermsMaster(context.Background(), webQuotation.TermsMasterRequest{TermsConditions: " \n "},
				service.Actor{UserId: 9, Role: models.RoleAdmin})
		})
	})
}

// The 045 seed must be the same template wording as the Go default.
func TestMigration045SeedsTheTemplateTermsConditions(t *testing.T) {
	raw, err := os.ReadFile("../../database/migrations/045_create_quotation_settings.up.sql")
	require.NoError(t, err)

	sql := string(raw)
	start := strings.Index(sql, "VALUES ('terms_conditions', E'")
	require.NotEqual(t, -1, start)
	start += len("VALUES ('terms_conditions', E'")
	end := strings.Index(sql[start:], "')\nON CONFLICT")
	require.NotEqual(t, -1, end)

	seeded := strings.NewReplacer(`\n`, "\n", `\'`, "'", `\\`, `\`).Replace(sql[start : start+end])
	assert.Equal(t, service.DefaultTermsConditions, seeded)
}
