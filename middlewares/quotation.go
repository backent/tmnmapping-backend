package middlewares

import (
	"context"
	"database/sql"
	"net/http"
	"strconv"

	"github.com/go-playground/validator/v10"
	"github.com/julienschmidt/httprouter"
	"github.com/malikabdulaziz/tmn-backend/exceptions"
	"github.com/malikabdulaziz/tmn-backend/helpers"
	repositoriesQuotation "github.com/malikabdulaziz/tmn-backend/repositories/quotation"
	webQuotation "github.com/malikabdulaziz/tmn-backend/web/quotation"
)

type QuotationMiddleware struct {
	*validator.Validate
	DB *sql.DB
	repositoriesQuotation.RepositoryQuotationInterface
}

func NewQuotationMiddleware(validate *validator.Validate, db *sql.DB, repo repositoriesQuotation.RepositoryQuotationInterface) *QuotationMiddleware {
	return &QuotationMiddleware{Validate: validate, DB: db, RepositoryQuotationInterface: repo}
}

func (m *QuotationMiddleware) ValidateCreate(next httprouter.Handle) httprouter.Handle {
	return func(w http.ResponseWriter, r *http.Request, p httprouter.Params) {
		var req webQuotation.CreateQuotationRequest
		helpers.DecodeRequest(r, &req)
		helpers.PanicIfError(m.Validate.Struct(req))
		validateSelections(m.Validate, req.Placement, req.Bonus)

		ctx := context.WithValue(r.Context(), helpers.ContextKey("createQuotationRequest"), req)
		next(w, r.WithContext(ctx), p)
	}
}

func (m *QuotationMiddleware) ValidateUpdate(next httprouter.Handle) httprouter.Handle {
	return func(w http.ResponseWriter, r *http.Request, p httprouter.Params) {
		var req webQuotation.UpdateQuotationRequest
		helpers.DecodeRequest(r, &req)
		helpers.PanicIfError(m.Validate.Struct(req))
		validateSelections(m.Validate, req.Placement, req.Bonus)

		id := parseId(p, "invalid quotation id")

		tx, err := m.DB.Begin()
		helpers.PanicIfError(err)
		defer helpers.CommitOrRollback(tx)

		if _, err := m.RepositoryQuotationInterface.FindById(r.Context(), tx, id); err == sql.ErrNoRows {
			panic(exceptions.NewNotFoundError("quotation not found"))
		} else {
			helpers.PanicIfError(err)
		}

		ctx := context.WithValue(r.Context(), helpers.ContextKey("updateQuotationRequest"), req)
		ctx = context.WithValue(ctx, helpers.ContextKey("quotationId"), id)
		next(w, r.WithContext(ctx), p)
	}
}

func (m *QuotationMiddleware) ValidateReturn(next httprouter.Handle) httprouter.Handle {
	return func(w http.ResponseWriter, r *http.Request, p httprouter.Params) {
		var req webQuotation.ReturnQuotationRequest
		helpers.DecodeRequest(r, &req)
		helpers.PanicIfError(m.Validate.Struct(req))

		ctx := context.WithValue(r.Context(), helpers.ContextKey("returnQuotationRequest"), req)
		next(w, r.WithContext(ctx), p)
	}
}

func (m *QuotationMiddleware) ValidatePricingPreview(next httprouter.Handle) httprouter.Handle {
	return func(w http.ResponseWriter, r *http.Request, p httprouter.Params) {
		var req webQuotation.PricingPreviewRequest
		helpers.DecodeRequest(r, &req)
		helpers.PanicIfError(m.Validate.Struct(req))
		validateSelections(m.Validate, req.Placement, req.Bonus)

		ctx := context.WithValue(r.Context(), helpers.ContextKey("pricingPreviewRequest"), req)
		next(w, r.WithContext(ctx), p)
	}
}

// validateSelections checks every line of each side, which struct validation on the
// parent does not reach into, and caps how many lines a side may hold.
func validateSelections(validate *validator.Validate, sides ...webQuotation.SelectionLines) {
	for _, lines := range sides {
		if len(lines) > webQuotation.MaxLinesPerSide {
			panic(exceptions.NewBadRequestError(
				"a side can hold at most " + strconv.Itoa(webQuotation.MaxLinesPerSide) + " lines"))
		}
		for _, line := range lines {
			helpers.PanicIfError(validate.Struct(line))
		}
	}
}

// ValidateTermsMaster checks a save of the master Terms & Conditions (2026-12-23).
func (m *QuotationMiddleware) ValidateTermsMaster(next httprouter.Handle) httprouter.Handle {
	return func(w http.ResponseWriter, r *http.Request, p httprouter.Params) {
		var req webQuotation.TermsMasterRequest
		helpers.DecodeRequest(r, &req)
		helpers.PanicIfError(m.Validate.Struct(req))

		ctx := context.WithValue(r.Context(), helpers.ContextKey("termsMasterRequest"), req)
		next(w, r.WithContext(ctx), p)
	}
}
