package quotation

import "github.com/malikabdulaziz/tmn-backend/helpers"

// DefaultPaymentTerms is the "Terms Of Payment" wording of the 2026 quotation
// template, one term per line (2026-11-11). It is what a new quotation starts with
// when the seller leaves it alone, and what migration 030 stored on every older
// quotation.
//
// The frontend prefills the wizard with the same text (PAYMENT_TERMS in
// src/config/quotationDocument.ts). Change both together. Transcribed verbatim,
// typos included, as the rest of the template is.
const DefaultPaymentTerms = "50% Down Payment before campaign start (The invoice need to be pay within 30 days after received the invoice)\n" +
	"50% Final Payment after campaign end"

// NormalizePaymentTerms trims each line and drops blank ones; see
// helpers.NormalizePaymentTerms, which customers share (2026-11-27).
func NormalizePaymentTerms(text string) string {
	return helpers.NormalizePaymentTerms(text)
}
