package quotation

import "github.com/malikabdulaziz/tmn-backend/helpers"

// DefaultTermsConditions is the "Terms & Conditions" wording of the 2026 quotation
// template, one clause per line (2026-12-23). It is what a new quotation starts with
// when neither the seller nor the brand gives any, and what migration 044 stored on
// every older quotation. The document numbers the lines.
//
// The frontend prefills the wizard with the same text (TERMS_AND_CONDITIONS in
// src/config/quotationDocument.ts). Change both together, and the text in migration
// 044. Transcribed verbatim, typos included, as the rest of the template is.
const DefaultTermsConditions = "This quotation is having legal force and binding effect on client and TMN\n" +
	"Advertising Tax included\n" +
	"Media Plan will be sent after Quotation Signed\n" +
	"Advertiser must send Purchase Order as confirmation 7 working days before campaign start\n" +
	"Advertiser must provide contents in accordance with the requirements set out in TMN - Content Standardization Guideline\n" +
	"Contents for any advertisements must adhere to TMN’s technical specifications and be delivered to TMN on Monday one week before placement date\n" +
	"Building List & Summary Media Performance Attached in Separated Document\n" +
	"Due to external and technical factors, there is a possibility the screens will be error maximun error recorded internally is 5% from total screen\n" +
	"Cancelation Policies : 50% of the total amount stated in Signed Quotation will be charged if cancellation is made before PO. 100% of the total amount stated in Signed Quotation will be charged if cancellation is made after PO\n" +
	"In order to support the implementation of cooperation based on this quotation, each Party is permitted to use the names, logos, promotional materials of all kinds of intellectual property rights of the other Party. Including and limited if there is a promo code and talent project, will be attached in separated document."

// MaxTermsConditionsLength caps a brand's or a quotation's clauses: a little over
// twice the template wording, so they still fit on the printed document.
const MaxTermsConditionsLength = 3000

// initialTermsConditions is what a new quotation stores: the seller's clauses, which
// the wizard prefills from the brand; failing that the brand's own, then the
// template's. The same order as initialPaymentTerms.
func initialTermsConditions(sent string, brandTerms string) string {
	if terms := helpers.NormalizePaymentTerms(sent); terms != "" {
		return terms
	}
	if terms := helpers.NormalizePaymentTerms(brandTerms); terms != "" {
		return terms
	}

	return DefaultTermsConditions
}
