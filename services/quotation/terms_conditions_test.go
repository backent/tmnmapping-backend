package quotation_test

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/malikabdulaziz/tmn-backend/models"
	service "github.com/malikabdulaziz/tmn-backend/services/quotation"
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
