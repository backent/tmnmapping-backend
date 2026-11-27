package brand_test

import (
	"strings"
	"testing"

	"github.com/go-playground/validator/v10"
	"github.com/malikabdulaziz/tmn-backend/services/quotation"
	webBrand "github.com/malikabdulaziz/tmn-backend/web/brand"
	webQuotation "github.com/malikabdulaziz/tmn-backend/web/quotation"
	"github.com/stretchr/testify/assert"
)

// Payment terms are capped at 500 characters (2026-11-27, was 2000), on brands and
// quotations alike, so a brand's terms always fit on a quotation.
func TestPaymentTerms_CappedAt500Characters(t *testing.T) {
	v := validator.New()

	cases := map[string]func(terms string) error{
		"create brand": func(terms string) error {
			return v.StructPartial(webBrand.CreateBrandRequest{PaymentTerms: terms}, "PaymentTerms")
		},
		"update brand": func(terms string) error {
			return v.StructPartial(webBrand.UpdateBrandRequest{PaymentTerms: terms}, "PaymentTerms")
		},
		"quotation": func(terms string) error {
			return v.StructPartial(webQuotation.CreateQuotationRequest{PaymentTerms: terms}, "PaymentTerms")
		},
	}

	for name, validate := range cases {
		t.Run(name, func(t *testing.T) {
			assert.NoError(t, validate(""))
			assert.NoError(t, validate(quotation.DefaultPaymentTerms))
			assert.NoError(t, validate(strings.Repeat("a", 500)))
			// Counted in characters, not bytes.
			assert.NoError(t, validate(strings.Repeat("é", 500)))
			assert.Error(t, validate(strings.Repeat("a", 501)))
		})
	}
}
