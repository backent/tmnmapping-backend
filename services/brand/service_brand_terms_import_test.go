package brand_test

import (
	"context"
	"database/sql"
	"strings"
	"testing"

	"github.com/malikabdulaziz/tmn-backend/models"
	serviceBrand "github.com/malikabdulaziz/tmn-backend/services/brand"
	"github.com/malikabdulaziz/tmn-backend/spreadsheets"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// The brand file carries Terms Of Payment (2026-12-23): one term per line inside the
// cell, tidied as the form tidies them.

const termsFileHeader = "Brand Code,Customer Code,Brand Name,Status,Attention To,Job Title,Contact Phone,Contact Email,Terms Of Payment\n"

func TestImport_SetsTheTermsOfPaymentFromTheFile(t *testing.T) {
	svc, brands, assertMock := newBrandService(t)

	brands.On("FindByCode", mock.Anything, mock.Anything, "BRND-050").Return(models.Brand{}, sql.ErrNoRows)
	brands.On("FindByCode", mock.Anything, mock.Anything, "BRND-051").
		Return(models.Brand{Id: 51, Code: "BRND-051", PaymentTerms: "Old terms"}, nil)
	brands.On("Create", mock.Anything, mock.Anything, mock.MatchedBy(func(b models.Brand) bool {
		return b.Code == "BRND-050" && b.PaymentTerms == "30% Down Payment\n70% Final Payment"
	})).Return(models.Brand{Id: 50}, nil).Once()
	brands.On("Update", mock.Anything, mock.Anything, mock.MatchedBy(func(b models.Brand) bool {
		return b.Id == 51 && b.PaymentTerms == "100% before campaign start"
	})).Return(models.Brand{Id: 51}, nil).Once()

	result := svc.Import(context.Background(), []byte(termsFileHeader+
		"BRND-050,CUST-001,New Brand,active,Budi,Director,+62 812,budi@example.com,\" 30% Down Payment \r\n\n70% Final Payment \"\n"+
		"BRND-051,CUST-001,Old Brand,active,Budi,Director,+62 812,budi@example.com,100% before campaign start\n",
	), "csv")

	assert.True(t, result.Imported, "%+v", result)
	assert.Equal(t, 1, result.Created)
	assert.Equal(t, 1, result.Updated)
	brands.AssertExpectations(t)
	assertMock()
}

// A blank cell keeps the brand's terms; a new brand with none uses the template wording.
func TestImport_BlankTermsKeepTheBrandsOwnOrLeaveANewBrandOnTheTemplate(t *testing.T) {
	svc, brands, assertMock := newBrandService(t)

	brands.On("FindByCode", mock.Anything, mock.Anything, "BRND-052").
		Return(models.Brand{Id: 52, Code: "BRND-052", PaymentTerms: "30% Down Payment"}, nil)
	brands.On("FindByCode", mock.Anything, mock.Anything, "BRND-053").Return(models.Brand{}, sql.ErrNoRows)
	brands.On("Update", mock.Anything, mock.Anything, mock.MatchedBy(func(b models.Brand) bool {
		return b.Id == 52 && b.PaymentTerms == "30% Down Payment"
	})).Return(models.Brand{Id: 52}, nil).Once()
	brands.On("Create", mock.Anything, mock.Anything, mock.MatchedBy(func(b models.Brand) bool {
		return b.Code == "BRND-053" && b.PaymentTerms == ""
	})).Return(models.Brand{Id: 53}, nil).Once()

	result := svc.Import(context.Background(), []byte(termsFileHeader+
		"BRND-052,CUST-001,Kept Terms,active,Budi,Director,+62 812,budi@example.com,\n"+
		"BRND-053,CUST-001,Template Terms,active,Budi,Director,+62 812,budi@example.com,\"  \n \"\n",
	), "csv")

	assert.True(t, result.Imported, "%+v", result)
	brands.AssertExpectations(t)
	assertMock()
}

func TestImport_RefusesTermsLongerThanTheFormAllows(t *testing.T) {
	svc, brands, assertMock := newBrandService(t)

	brands.On("FindByCode", mock.Anything, mock.Anything, mock.Anything).Return(models.Brand{}, sql.ErrNoRows).Maybe()

	result := svc.Import(context.Background(), []byte(termsFileHeader+
		"BRND-054,CUST-001,Wordy Brand,active,Budi,Director,+62 812,budi@example.com,"+strings.Repeat("x", 501)+"\n",
	), "csv")

	assert.False(t, result.Imported)
	require.Len(t, result.Errors, 1)
	assert.Equal(t, "Terms Of Payment", result.Errors[0].Column)
	brands.AssertNotCalled(t, "Create", mock.Anything, mock.Anything, mock.Anything)
	assertMock()
}

// Export writes the terms under the template's header, line breaks intact, so a
// downloaded file can be edited and uploaded straight back.
func TestExport_CarriesTheTermsOfPayment(t *testing.T) {
	svc, brands, assertMock := newBrandService(t)

	brands.On("FindAll", mock.Anything, mock.Anything, 100000, 0, "code", "ASC", "", 0).
		Return([]models.Brand{{Code: "BRND-055", CustomerCode: "CUST-001", Name: "Exported",
			Status: models.StatusActive, PaymentTerms: "30% Down Payment\n70% Final Payment"}}, nil)

	fileBytes, err := svc.Export(context.Background(), "")
	require.NoError(t, err)

	rows, err := spreadsheets.ParseSpreadsheet(fileBytes, "xlsx")
	require.NoError(t, err)
	colMap := spreadsheets.MapHeaderColumns(rows[0], serviceBrand.TemplateColumns)
	assert.Equal(t, "30% Down Payment\n70% Final Payment", spreadsheets.ColValue(rows[1], colMap, "payment_terms"))
	assertMock()
}

func TestTemplate_HasAnOptionalTermsOfPaymentColumn(t *testing.T) {
	var found bool
	for _, col := range serviceBrand.TemplateColumns {
		if col.Key == "payment_terms" {
			found = true
			assert.Equal(t, "Terms Of Payment", col.Header)
			assert.False(t, col.Required, "older files without the column must still upload")
		}
	}
	assert.True(t, found)
}

// Terms & Conditions (2026-12-23) follow the Terms Of Payment rules, on the form and
// in the file.

func TestCreate_StoresTheBrandsTermsConditionsTidied(t *testing.T) {
	svc, brands, assertMock := newBrandService(t)

	brands.On("FindByCode", mock.Anything, mock.Anything, "BRND-040").Return(models.Brand{}, sql.ErrNoRows)
	brands.On("Create", mock.Anything, mock.Anything, mock.MatchedBy(func(b models.Brand) bool {
		return b.TermsConditions == "Clause one\nClause two"
	})).Return(models.Brand{Id: 40}, nil).Once()
	brands.On("FindById", mock.Anything, mock.Anything, 40).Return(models.Brand{Id: 40}, nil)

	request := brandRequest("")
	request.TermsConditions = "  Clause one \r\n\n Clause two "
	svc.Create(context.Background(), request)

	brands.AssertExpectations(t)
	assertMock()
}

const clausesFileHeader = "Brand Code,Customer Code,Brand Name,Status,Attention To,Job Title,Contact Phone,Contact Email,Terms And Conditions\n"

func TestImport_SetsOrKeepsTheTermsConditions(t *testing.T) {
	svc, brands, assertMock := newBrandService(t)

	brands.On("FindByCode", mock.Anything, mock.Anything, "BRND-060").Return(models.Brand{}, sql.ErrNoRows)
	brands.On("FindByCode", mock.Anything, mock.Anything, "BRND-061").
		Return(models.Brand{Id: 61, Code: "BRND-061", TermsConditions: "Kept clause"}, nil)
	brands.On("Create", mock.Anything, mock.Anything, mock.MatchedBy(func(b models.Brand) bool {
		return b.Code == "BRND-060" && b.TermsConditions == "Clause one\nClause two"
	})).Return(models.Brand{Id: 60}, nil).Once()
	brands.On("Update", mock.Anything, mock.Anything, mock.MatchedBy(func(b models.Brand) bool {
		return b.Id == 61 && b.TermsConditions == "Kept clause"
	})).Return(models.Brand{Id: 61}, nil).Once()

	result := svc.Import(context.Background(), []byte(clausesFileHeader+
		"BRND-060,CUST-001,New Brand,active,Budi,Director,+62 812,budi@example.com,\" Clause one \n\nClause two\"\n"+
		"BRND-061,CUST-001,Old Brand,active,Budi,Director,+62 812,budi@example.com,\n",
	), "csv")

	assert.True(t, result.Imported, "%+v", result)
	brands.AssertExpectations(t)
	assertMock()
}

func TestImport_RefusesTermsConditionsLongerThanTheFormAllows(t *testing.T) {
	svc, brands, assertMock := newBrandService(t)

	brands.On("FindByCode", mock.Anything, mock.Anything, mock.Anything).Return(models.Brand{}, sql.ErrNoRows).Maybe()

	result := svc.Import(context.Background(), []byte(clausesFileHeader+
		"BRND-062,CUST-001,Wordy Brand,active,Budi,Director,+62 812,budi@example.com,"+strings.Repeat("x", 3001)+"\n",
	), "csv")

	assert.False(t, result.Imported)
	require.Len(t, result.Errors, 1)
	assert.Equal(t, "Terms And Conditions", result.Errors[0].Column)
	assertMock()
}

func TestExport_CarriesTheTermsConditions(t *testing.T) {
	svc, brands, assertMock := newBrandService(t)

	brands.On("FindAll", mock.Anything, mock.Anything, 100000, 0, "code", "ASC", "", 0).
		Return([]models.Brand{{Code: "BRND-063", CustomerCode: "CUST-001", Name: "Exported",
			Status: models.StatusActive, TermsConditions: "Clause one\nClause two"}}, nil)

	fileBytes, err := svc.Export(context.Background(), "")
	require.NoError(t, err)

	rows, err := spreadsheets.ParseSpreadsheet(fileBytes, "xlsx")
	require.NoError(t, err)
	colMap := spreadsheets.MapHeaderColumns(rows[0], serviceBrand.TemplateColumns)
	assert.Equal(t, "Clause one\nClause two", spreadsheets.ColValue(rows[1], colMap, "terms_conditions"))
	assertMock()
}
