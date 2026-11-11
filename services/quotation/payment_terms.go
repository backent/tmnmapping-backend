package quotation

import "strings"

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

// NormalizePaymentTerms trims each line and drops blank ones, so what is stored is
// exactly what prints, one term per line. Windows line endings are folded to "\n".
// An all-blank input comes back empty, meaning "not given".
func NormalizePaymentTerms(text string) string {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")

	kept := lines[:0]
	for _, line := range lines {
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			kept = append(kept, trimmed)
		}
	}

	return strings.Join(kept, "\n")
}
