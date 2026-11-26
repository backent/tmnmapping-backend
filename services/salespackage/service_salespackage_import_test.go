package salespackage_test

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"

	"github.com/malikabdulaziz/tmn-backend/exceptions"
	"github.com/malikabdulaziz/tmn-backend/models"
	"github.com/malikabdulaziz/tmn-backend/testutil"
	"github.com/malikabdulaziz/tmn-backend/testutil/mocks"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"github.com/xuri/excelize/v2"
)

// Import by IRIS code and update-in-place (2026-11-12).

func irisBuilding(id int, name, iris string) models.Building {
	b := testutil.NewBuilding(id, name)
	b.IrisCode = iris

	return b
}

func importBuildings() []models.Building {
	return []models.Building{
		irisBuilding(10, "Tower A", "TB0432"),
		irisBuilding(20, "Tower B", "B002619"),
		irisBuilding(30, "Tower C", ""), // no IRIS code: only reachable by name
	}
}

// importBadRequest runs Import and returns the BadRequestError it panics with.
func importBadRequest(t *testing.T, run func()) exceptions.BadRequestError {
	t.Helper()

	var got exceptions.BadRequestError
	func() {
		defer func() {
			r := recover()
			require.NotNil(t, r, "expected Import to refuse the file")
			var ok bool
			got, ok = r.(exceptions.BadRequestError)
			require.True(t, ok, "expected a BadRequestError, got %T: %v", r, r)
		}()
		run()
	}()

	return got
}

func toJSON(t *testing.T, v interface{}) string {
	t.Helper()
	b, err := json.Marshal(v)
	require.NoError(t, err)

	return string(b)
}

func TestSalesPackageImport_MatchesBuildingsByIrisCode(t *testing.T) {
	db, sqlMock := testutil.NewMockDB(t)
	repoPkg := &mocks.MockRepositorySalesPackage{}
	repoBuilding := &mocks.MockRepositoryBuilding{}
	svc := newSalesPackageService(db, repoPkg, repoBuilding)

	// Lower case and padding still match; IRIS codes are compared case-insensitively.
	csvData := "Name,IRIS Code\nPackage X, tb0432 \nPackage X,B002619\n"

	sqlMock.ExpectBegin()
	sqlMock.ExpectCommit()

	repoBuilding.On("FindAllDropdown", mock.Anything, mock.AnythingOfType("*sql.Tx")).Return(importBuildings(), nil)
	repoPkg.On("FindByNames", mock.Anything, mock.AnythingOfType("*sql.Tx"), []string{"Package X"}).
		Return([]models.SalesPackage{}, nil)
	repoPkg.On("Create", mock.Anything, mock.AnythingOfType("*sql.Tx"),
		mock.MatchedBy(func(p models.SalesPackage) bool { return p.Name == "Package X" && p.PackageCode == "PACKAGE-X" }),
		[]int{10, 20},
	).Return(models.SalesPackage{Id: 1, Name: "Package X"}, nil)

	responses := svc.Import(context.Background(), []byte(csvData), "csv", "packages.csv", testActor)

	assert.Len(t, responses, 1)
	repoPkg.AssertExpectations(t)
	assert.NoError(t, sqlMock.ExpectationsWereMet())
}

// The IRIS code wins over the building name when a row has both, so an edited
// export cannot be thrown off by a stale name column.
func TestSalesPackageImport_IrisCodeWinsOverBuildingName(t *testing.T) {
	db, sqlMock := testutil.NewMockDB(t)
	repoPkg := &mocks.MockRepositorySalesPackage{}
	repoBuilding := &mocks.MockRepositoryBuilding{}
	svc := newSalesPackageService(db, repoPkg, repoBuilding)

	// IRIS says Tower B, the name says Tower A. A row with no IRIS falls back to the name.
	csvData := "Name,IRIS Code,Building Name\nPackage X,B002619,Tower A\nPackage X,,Tower C\n"

	sqlMock.ExpectBegin()
	sqlMock.ExpectCommit()

	repoBuilding.On("FindAllDropdown", mock.Anything, mock.AnythingOfType("*sql.Tx")).Return(importBuildings(), nil)
	repoPkg.On("FindByNames", mock.Anything, mock.AnythingOfType("*sql.Tx"), []string{"Package X"}).
		Return([]models.SalesPackage{}, nil)
	repoPkg.On("Create", mock.Anything, mock.AnythingOfType("*sql.Tx"), mock.Anything, []int{20, 30}).
		Return(models.SalesPackage{Id: 1, Name: "Package X"}, nil)

	svc.Import(context.Background(), []byte(csvData), "csv", "packages.csv", testActor)

	repoPkg.AssertExpectations(t)
	assert.NoError(t, sqlMock.ExpectationsWereMet())
}

// An existing package keeps its id, code, price and figures: only its building list
// is replaced. It used to be deleted and recreated, which lost all of that and
// failed outright once a quotation or rate card referenced the package.
func TestSalesPackageImport_UpdatesAnExistingPackageInPlace(t *testing.T) {
	db, sqlMock := testutil.NewMockDB(t)
	repoPkg := &mocks.MockRepositorySalesPackage{}
	repoBuilding := &mocks.MockRepositoryBuilding{}
	svc := newSalesPackageService(db, repoPkg, repoBuilding)

	existing := models.SalesPackage{
		Id: 7, PackageCode: "SP000001", Name: "Paket hemat", Description: "Kept",
		Status: models.StatusActive, ScreenCount: 12, Traffic: 3400, Impressions: 9000,
		PriceIdrPerWeek: 25_000_000,
	}

	csvData := "Name,IRIS Code\nPaket hemat,TB0432\n"

	sqlMock.ExpectBegin()
	sqlMock.ExpectCommit()

	repoBuilding.On("FindAllDropdown", mock.Anything, mock.AnythingOfType("*sql.Tx")).Return(importBuildings(), nil)
	repoPkg.On("FindByNames", mock.Anything, mock.AnythingOfType("*sql.Tx"), []string{"Paket hemat"}).
		Return([]models.SalesPackage{existing}, nil)
	repoPkg.On("Update", mock.Anything, mock.AnythingOfType("*sql.Tx"), existing, []int{10}).
		Return(existing, nil)

	responses := svc.Import(context.Background(), []byte(csvData), "csv", "packages.csv", testActor)

	require.Len(t, responses, 1)
	assert.Equal(t, 7, responses[0].Id)
	assert.Equal(t, "SP000001", responses[0].PackageCode)
	assert.Equal(t, int64(25_000_000), responses[0].PriceIdrPerWeek)

	repoPkg.AssertExpectations(t)
	repoPkg.AssertNotCalled(t, "Delete", mock.Anything, mock.Anything, mock.Anything)
	repoPkg.AssertNotCalled(t, "Create", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
	assert.NoError(t, sqlMock.ExpectationsWereMet())
}

// Every unmatched row is reported at once, and nothing is written.
func TestSalesPackageImport_ReportsEveryUnmatchedRow(t *testing.T) {
	db, sqlMock := testutil.NewMockDB(t)
	repoPkg := &mocks.MockRepositorySalesPackage{}
	repoBuilding := &mocks.MockRepositoryBuilding{}
	svc := newSalesPackageService(db, repoPkg, repoBuilding)

	csvData := "Name,IRIS Code,Building Name\n" +
		"Package X,TB0432,\n" + // row 2: fine
		"Package X,XX9999,\n" + // row 3: unknown IRIS code
		"Package Y,,Nowhere Tower\n" // row 4: unknown building name

	sqlMock.ExpectBegin()
	sqlMock.ExpectRollback()

	repoBuilding.On("FindAllDropdown", mock.Anything, mock.AnythingOfType("*sql.Tx")).Return(importBuildings(), nil)

	err := importBadRequest(t, func() { svc.Import(context.Background(), []byte(csvData), "csv", "packages.csv", testActor) })

	assert.Equal(t, "2 row(s) could not be matched to a building.", err.Error)
	extras := err.Extras.(map[string]interface{})
	rowErrors := extras["row_errors"]
	assert.Len(t, rowErrors, 2)
	assert.Contains(t, toJSON(t, rowErrors), `"row":3`)
	assert.Contains(t, toJSON(t, rowErrors), `"value":"XX9999"`)
	assert.Contains(t, toJSON(t, rowErrors), `"message":"IRIS code not found"`)
	assert.Contains(t, toJSON(t, rowErrors), `"row":4`)
	assert.Contains(t, toJSON(t, rowErrors), `"message":"Building not found"`)

	repoPkg.AssertNotCalled(t, "FindByNames", mock.Anything, mock.Anything, mock.Anything)
	assert.NoError(t, sqlMock.ExpectationsWereMet())
}

// An IRIS code and a building name that point at the same building are one building.
func TestSalesPackageImport_DetectsDuplicatesAcrossIrisAndName(t *testing.T) {
	db, sqlMock := testutil.NewMockDB(t)
	repoPkg := &mocks.MockRepositorySalesPackage{}
	repoBuilding := &mocks.MockRepositoryBuilding{}
	svc := newSalesPackageService(db, repoPkg, repoBuilding)

	csvData := "Name,IRIS Code,Building Name\nPackage X,TB0432,\nPackage X,,Tower A\n"

	sqlMock.ExpectBegin()
	sqlMock.ExpectRollback()

	repoBuilding.On("FindAllDropdown", mock.Anything, mock.AnythingOfType("*sql.Tx")).Return(importBuildings(), nil)

	err := importBadRequest(t, func() { svc.Import(context.Background(), []byte(csvData), "csv", "packages.csv", testActor) })

	assert.Contains(t, err.Error, "Duplicate rows found")
	dupes := toJSON(t, err.Extras.(map[string]interface{})["duplicates"])
	assert.Contains(t, dupes, `"building_name":"Tower A"`)
	assert.Contains(t, dupes, `"iris_code":"TB0432"`)
	assert.Contains(t, dupes, `"rows":[2,3]`)
	assert.NoError(t, sqlMock.ExpectationsWereMet())
}

// Package names are not unique in the database. Updating in place needs exactly one.
func TestSalesPackageImport_RefusesAnAmbiguousPackageName(t *testing.T) {
	db, sqlMock := testutil.NewMockDB(t)
	repoPkg := &mocks.MockRepositorySalesPackage{}
	repoBuilding := &mocks.MockRepositoryBuilding{}
	svc := newSalesPackageService(db, repoPkg, repoBuilding)

	sqlMock.ExpectBegin()
	sqlMock.ExpectRollback()

	repoBuilding.On("FindAllDropdown", mock.Anything, mock.AnythingOfType("*sql.Tx")).Return(importBuildings(), nil)
	repoPkg.On("FindByNames", mock.Anything, mock.AnythingOfType("*sql.Tx"), []string{"Twin"}).
		Return([]models.SalesPackage{{Id: 1, Name: "Twin"}, {Id: 2, Name: "Twin"}}, nil)

	err := importBadRequest(t, func() {
		svc.Import(context.Background(), []byte("Name,IRIS Code\nTwin,TB0432\n"), "csv", "packages.csv", testActor)
	})

	assert.Contains(t, err.Error, `2 sales packages are named "Twin"`)
	repoPkg.AssertNotCalled(t, "Update", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
	assert.NoError(t, sqlMock.ExpectationsWereMet())
}

// Two buildings sharing an IRIS code would make the match a guess.
func TestSalesPackageImport_RefusesAnIrisCodeSharedByTwoBuildings(t *testing.T) {
	db, sqlMock := testutil.NewMockDB(t)
	repoPkg := &mocks.MockRepositorySalesPackage{}
	repoBuilding := &mocks.MockRepositoryBuilding{}
	svc := newSalesPackageService(db, repoPkg, repoBuilding)

	sqlMock.ExpectBegin()
	sqlMock.ExpectRollback()

	buildings := append(importBuildings(), irisBuilding(40, "Tower D", "tb0432"))
	repoBuilding.On("FindAllDropdown", mock.Anything, mock.AnythingOfType("*sql.Tx")).Return(buildings, nil)

	err := importBadRequest(t, func() {
		svc.Import(context.Background(), []byte("Name,IRIS Code\nPackage X,TB0432\n"), "csv", "packages.csv", testActor)
	})

	assert.Contains(t, toJSON(t, err.Extras.(map[string]interface{})["row_errors"]), "IRIS code matches 2 buildings")
	assert.NoError(t, sqlMock.ExpectationsWereMet())
}

func TestSalesPackageImport_NeedsABuildingColumn(t *testing.T) {
	db, sqlMock := testutil.NewMockDB(t)
	svc := newSalesPackageService(db, &mocks.MockRepositorySalesPackage{}, &mocks.MockRepositoryBuilding{})

	sqlMock.ExpectBegin()
	sqlMock.ExpectRollback()

	assert.PanicsWithValue(t,
		exceptions.BadRequestError{Error: "Missing required column: iris_code or building_name"},
		func() { svc.Import(context.Background(), []byte("Name,Notes\nPackage X,hello\n"), "csv", "packages.csv", testActor) },
	)
	assert.NoError(t, sqlMock.ExpectationsWereMet())
}

// The export writes the columns the import reads, IRIS code included, so it can be
// edited and imported back.
func TestSalesPackageExport_WritesIrisCodeColumn(t *testing.T) {
	db, sqlMock := testutil.NewMockDB(t)
	repoPkg := &mocks.MockRepositorySalesPackage{}
	svc := newSalesPackageService(db, repoPkg, &mocks.MockRepositoryBuilding{})

	sqlMock.ExpectBegin()
	sqlMock.ExpectCommit()

	repoPkg.On("FindAllFlat", mock.Anything, mock.AnythingOfType("*sql.Tx"), "").Return([]models.SalesPackage{
		{Id: 1, Name: "Package A", Buildings: []models.BuildingRef{{Id: 10, Name: "Tower A", IrisCode: "TB0432"}}},
		{Id: 2, Name: "Empty"},
	}, nil)

	data, err := svc.Export(context.Background(), "")
	require.NoError(t, err)

	f, err := excelize.OpenReader(bytes.NewReader(data))
	require.NoError(t, err)
	rows, err := f.GetRows(f.GetSheetName(0))
	require.NoError(t, err)

	assert.Equal(t, []string{"Name", "IRIS Code", "Building Name"}, rows[0])
	assert.Equal(t, []string{"Package A", "TB0432", "Tower A"}, rows[1])
	assert.Equal(t, []string{"Empty"}, rows[2])
	assert.NoError(t, sqlMock.ExpectationsWereMet())
}
