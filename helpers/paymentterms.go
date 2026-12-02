package helpers

import "strings"

// NormalizePaymentTerms trims each line of a "Terms Of Payment" text and drops blank
// ones, so what is stored is exactly what prints, one term per line. Windows line
// endings are folded to "\n". An all-blank input comes back empty, meaning "not given".
//
// Shared by quotations (migration 030) and customers (migration 038), so a customer's
// terms copied onto a quotation compare equal to what the quotation stores.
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
