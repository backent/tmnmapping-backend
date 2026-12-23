package customer_test

import (
	"context"
	"database/sql"
	"strings"
	"testing"

	"github.com/malikabdulaziz/tmn-backend/models"
	serviceCustomer "github.com/malikabdulaziz/tmn-backend/services/customer"
	"github.com/malikabdulaziz/tmn-backend/spreadsheets"
	webCustomer "github.com/malikabdulaziz/tmn-backend/web/customer"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// A customer's Tax ID (NPWP), printed on its quotations (2026-12-23, migration 043).

func TestCreate_StoresTheTaxIdTrimmed(t *testing.T) {
	svc, repo, assertMock := newService(t, true)

	repo.On("FindByCode", mock.Anything, mock.Anything, "CUST-030").Return(models.Customer{}, sql.ErrNoRows)
	repo.On("Create", mock.Anything, mock.Anything, mock.MatchedBy(func(c models.Customer) bool {
		return c.TaxId == "01.234.567.8-901.000"
	})).Return(models.Customer{Id: 30, TaxId: "01.234.567.8-901.000"}, nil).Once()

	response := svc.Create(context.Background(), webCustomer.CreateCustomerRequest{
		Code: "CUST-030", Name: "Taxed Co", Status: models.StatusActive, TaxId: "  01.234.567.8-901.000 ",
	})

	assert.Equal(t, "01.234.567.8-901.000", response.TaxId)
	repo.AssertExpectations(t)
	assertMock()
}

// The form is where a Tax ID is removed: an update without one clears it.
func TestUpdate_ClearsTheTaxId(t *testing.T) {
	svc, repo, assertMock := newService(t, true)

	repo.On("FindById", mock.Anything, mock.Anything, 31).
		Return(models.Customer{Id: 31, Code: "CUST-031", TaxId: "0123"}, nil)
	repo.On("FindByCode", mock.Anything, mock.Anything, "CUST-031").
		Return(models.Customer{Id: 31, Code: "CUST-031"}, nil)
	repo.On("Update", mock.Anything, mock.Anything, mock.MatchedBy(func(c models.Customer) bool {
		return c.Id == 31 && c.TaxId == ""
	})).Return(models.Customer{Id: 31}, nil).Once()

	svc.Update(context.Background(), webCustomer.UpdateCustomerRequest{
		Code: "CUST-031", Name: "Taxed Co", Status: models.StatusActive, TaxId: "   ",
	}, 31)

	repo.AssertExpectations(t)
	assertMock()
}

func TestImport_ReadsTheTaxIdColumn(t *testing.T) {
	svc, repo, assertMock := newService(t, true)

	repo.On("FindByCode", mock.Anything, mock.Anything, "CUST-032").Return(models.Customer{}, sql.ErrNoRows)
	repo.On("FindByCode", mock.Anything, mock.Anything, "CUST-033").
		Return(models.Customer{Id: 33, Code: "CUST-033", TaxId: "old"}, nil)
	repo.On("Create", mock.Anything, mock.Anything, mock.MatchedBy(func(c models.Customer) bool {
		return c.Code == "CUST-032" && c.TaxId == "0987654321098765"
	})).Return(models.Customer{Id: 32}, nil).Once()
	repo.On("Update", mock.Anything, mock.Anything, mock.MatchedBy(func(c models.Customer) bool {
		return c.Id == 33 && c.TaxId == "01.111.222.3-444.000"
	})).Return(models.Customer{Id: 33}, nil).Once()

	result := svc.Import(context.Background(), csv(
		"Customer Code,Customer Name,Status,Tax ID",
		"CUST-032,New Co,active,0987654321098765",
		"CUST-033,Old Co,active, 01.111.222.3-444.000 ",
	), "csv")

	assert.True(t, result.Imported, "%+v", result)
	repo.AssertExpectations(t)
	assertMock()
}

// An upload never wipes a Tax ID: a blank cell, or an older file without the column,
// keeps the one on record.
func TestImport_BlankOrMissingTaxIdKeepsTheOneOnRecord(t *testing.T) {
	for name, file := range map[string][]byte{
		"blank cell":     csv("Customer Code,Customer Name,Status,Tax ID", "CUST-034,Kept Co,active,"),
		"missing column": csv("Customer Code,Customer Name,Status", "CUST-034,Kept Co,active"),
	} {
		t.Run(name, func(t *testing.T) {
			svc, repo, assertMock := newService(t, true)

			repo.On("FindByCode", mock.Anything, mock.Anything, "CUST-034").
				Return(models.Customer{Id: 34, Code: "CUST-034", TaxId: "01.234.567.8-901.000"}, nil)
			repo.On("Update", mock.Anything, mock.Anything, mock.MatchedBy(func(c models.Customer) bool {
				return c.Id == 34 && c.TaxId == "01.234.567.8-901.000"
			})).Return(models.Customer{Id: 34}, nil).Once()

			result := svc.Import(context.Background(), file, "csv")

			assert.True(t, result.Imported, "%+v", result)
			repo.AssertExpectations(t)
			assertMock()
		})
	}
}

func TestImport_RefusesATaxIdLongerThanTheColumn(t *testing.T) {
	svc, repo, assertMock := newService(t, true)

	repo.On("FindByCode", mock.Anything, mock.Anything, mock.Anything).Return(models.Customer{}, sql.ErrNoRows).Maybe()

	result := svc.Import(context.Background(), csv(
		"Customer Code,Customer Name,Tax ID",
		"CUST-035,Long Co,"+strings.Repeat("9", 51),
	), "csv")

	assert.False(t, result.Imported)
	require.Len(t, result.Errors, 1)
	assert.Equal(t, "Tax ID", result.Errors[0].Column)
	repo.AssertNotCalled(t, "Create", mock.Anything, mock.Anything, mock.Anything)
	assertMock()
}

// Export carries the Tax ID under the template's header, so a downloaded file goes
// straight back up.
func TestExport_CarriesTheTaxId(t *testing.T) {
	svc, repo, assertMock := newService(t, true)

	repo.On("FindAll", mock.Anything, mock.Anything, 100000, 0, "code", "ASC", "").
		Return([]models.Customer{{Code: "CUST-036", Name: "Taxed Co", Status: models.StatusActive, TaxId: "0123456789"}}, nil)

	fileBytes, err := svc.Export(context.Background(), "")
	require.NoError(t, err)

	rows, err := spreadsheets.ParseSpreadsheet(fileBytes, "xlsx")
	require.NoError(t, err)
	colMap := spreadsheets.MapHeaderColumns(rows[0], serviceCustomer.TemplateColumns)
	assert.Equal(t, "0123456789", spreadsheets.ColValue(rows[1], colMap, "tax_id"))
	assertMock()
}
