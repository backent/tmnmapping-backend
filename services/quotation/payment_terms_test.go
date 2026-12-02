package quotation_test

import (
	"context"
	"errors"
	"testing"

	"github.com/malikabdulaziz/tmn-backend/models"
	service "github.com/malikabdulaziz/tmn-backend/services/quotation"
	webQuotation "github.com/malikabdulaziz/tmn-backend/web/quotation"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

func TestNormalizePaymentTerms(t *testing.T) {
	cases := map[string]string{
		"30% DP\n70% Final":               "30% DP\n70% Final",
		"  30% DP  \r\n\r\n 70% Final \n": "30% DP\n70% Final",
		"   \n\t\n":                       "",
		"":                                "",
	}

	for in, want := range cases {
		assert.Equal(t, want, service.NormalizePaymentTerms(in), "%q", in)
	}
}

// The default is the 2026 template wording, two terms, and is already normalised.
func TestDefaultPaymentTerms_IsTheTemplateWording(t *testing.T) {
	assert.Equal(t, service.DefaultPaymentTerms, service.NormalizePaymentTerms(service.DefaultPaymentTerms))
	assert.Contains(t, service.DefaultPaymentTerms, "50% Down Payment before campaign start")
	assert.Contains(t, service.DefaultPaymentTerms, "\n50% Final Payment after campaign end")
}

// createCapturing runs Create far enough to see the quotation it writes.
func createCapturing(t *testing.T, terms string) models.Quotation {
	t.Helper()
	svc, d, _ := newQuotationService(t, false)
	stubGuardsUpToAssignment(d, usableAssignment(7), nil)
	d.quotation.On("NextQuoteNumber", mock.Anything, mock.Anything, mock.Anything).Return("001/XI/2026/QT", nil)

	var captured models.Quotation
	d.quotation.On("Create", mock.Anything, mock.Anything, mock.AnythingOfType("models.Quotation")).
		Run(func(args mock.Arguments) { captured = args.Get(2).(models.Quotation) }).
		Return(models.Quotation{}, errors.New("stop"))

	assert.Panics(t, func() {
		svc.Create(context.Background(), webQuotation.CreateQuotationRequest{
			CustomerId: 1, BrandId: 2, PaymentTerms: terms,
		}, service.Actor{UserId: 7, Role: models.RoleSales})
	})

	return captured
}

func TestCreate_PaymentTerms(t *testing.T) {
	t.Run("left empty gets the template wording", func(t *testing.T) {
		assert.Equal(t, service.DefaultPaymentTerms, createCapturing(t, "").PaymentTerms)
	})

	t.Run("a customer's own down payment is kept, tidied", func(t *testing.T) {
		got := createCapturing(t, " 30% Down Payment \r\n\r\n70% Final Payment after campaign end")
		assert.Equal(t, "30% Down Payment\n70% Final Payment after campaign end", got.PaymentTerms)
	})
}

func TestUpdate_PaymentTerms(t *testing.T) {
	for name, c := range map[string]struct{ sent, want string }{
		"changed terms are saved":       {"40% DP\n60% Final", "40% DP\n60% Final"},
		"left empty keeps what it had":  {"", "20% DP\n80% Final"},
		"blank lines alone keep it too": {"  \n ", "20% DP\n80% Final"},
	} {
		t.Run(name, func(t *testing.T) {
			svc, d, _ := newQuotationService(t, false)

			q := draftQuotation(5, 7)
			q.CustomerId, q.BrandId = 1, 2
			q.PaymentTerms = "20% DP\n80% Final"
			d.quotation.On("FindById", mock.Anything, mock.Anything, 5).Return(q, nil)
			var captured models.Quotation
			d.quotation.On("UpdateDraft", mock.Anything, mock.Anything, mock.AnythingOfType("models.Quotation")).
				Run(func(args mock.Arguments) { captured = args.Get(2).(models.Quotation) }).
				Return(errors.New("stop"))

			assert.Panics(t, func() {
				svc.Update(context.Background(), webQuotation.UpdateQuotationRequest{
					CustomerId: 1, BrandId: 2, PaymentTerms: c.sent,
				}, 5, service.Actor{UserId: 7, Role: models.RoleSales})
			})
			assert.Equal(t, c.want, captured.PaymentTerms)
		})
	}
}
