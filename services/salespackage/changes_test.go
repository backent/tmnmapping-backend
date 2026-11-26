package salespackage_test

import (
	"context"
	"testing"

	"github.com/malikabdulaziz/tmn-backend/models"
	serviceSalesPackage "github.com/malikabdulaziz/tmn-backend/services/salespackage"
	"github.com/malikabdulaziz/tmn-backend/testutil"
	"github.com/malikabdulaziz/tmn-backend/testutil/mocks"
	webSalesPackage "github.com/malikabdulaziz/tmn-backend/web/salespackage"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// Sales package change history (migration 035, 2026-11-26).

var (
	refA = models.BuildingRef{Id: 10, Name: "Tower A", IrisCode: "TB0432"}
	refB = models.BuildingRef{Id: 20, Name: "Tower B", IrisCode: "B002619"}
	refC = models.BuildingRef{Id: 30, Name: "Tower C"} // no IRIS code
)

func storedPackage() models.SalesPackage {
	return models.SalesPackage{
		Id: 7, PackageCode: "SP000001", Name: "Paket hemat", Description: "Kept",
		Status: models.StatusActive, ScreenCount: 12, Traffic: 3400, Impressions: 9000,
		PriceIdrPerWeek: 25_000_000, Buildings: []models.BuildingRef{refA, refC},
	}
}

func byField(rows []models.SalesPackageChange) map[string]models.SalesPackageChange {
	out := map[string]models.SalesPackageChange{}
	for _, row := range rows {
		out[row.Field] = row
	}

	return out
}

func onlySave(t *testing.T, history *mocks.MockRepositoryChangeHistory) []models.SalesPackageChange {
	t.Helper()

	calls := history.CapturedPackageChanges()
	require.Len(t, calls, 1, "one save writes its history once")

	return calls[0]
}

func TestCreate_RecordsEachFieldItWasCreatedWithUnderOneChangeId(t *testing.T) {
	db, sqlMock := testutil.NewMockDB(t)
	repoPkg := &mocks.MockRepositorySalesPackage{}
	repoBuilding := &mocks.MockRepositoryBuilding{}
	svc, history := newSalesPackageServiceWithHistory(db, repoPkg, repoBuilding)
	sqlMock.ExpectBegin()
	sqlMock.ExpectCommit()

	repoBuilding.On("FindById", mock.Anything, mock.Anything, mock.Anything).Return(models.Building{}, nil)
	repoPkg.On("Create", mock.Anything, mock.Anything, mock.Anything, []int{10, 30}).
		Return(models.SalesPackage{Id: 9, PackageCode: "SP-NEW", Name: "New one", Status: "active",
			PriceIdrPerWeek: 5_000_000, Buildings: []models.BuildingRef{refA, refC}}, nil)

	svc.Create(context.Background(), webSalesPackage.CreateSalesPackageRequest{
		PackageCode: "SP-NEW", Name: "New one", Status: "active", PriceIdrPerWeek: 5_000_000,
		BuildingIds: []int{10, 30},
	}, testActor)

	rows := onlySave(t, history)
	fields := byField(rows)
	assert.ElementsMatch(t, []string{"package_code", "name", "status", "price_idr_per_week", "buildings"},
		keys(fields), "empty text and zero figures are not values it was created with")
	assert.Equal(t, `["TB0432","Tower C"]`, fields["buildings"].NewValue, "IRIS code, or the name where there is none")
	assert.Equal(t, "5000000", fields["price_idr_per_week"].NewValue)

	for _, row := range rows {
		assert.Equal(t, models.ChangeActionCreated, row.Action)
		assert.Equal(t, models.ChangeSourceForm, row.Source)
		assert.Equal(t, rows[0].ChangeId, row.ChangeId, "one save, one change id")
		assert.Equal(t, 9, row.SalesPackageId)
		assert.Equal(t, 42, row.ActorUserId)
		assert.Equal(t, "sales_admin", row.ActorRole)
		assert.Empty(t, row.BatchId)
	}
}

// One form save that changes the name, the price and the buildings is ONE entry:
// three rows sharing a change id. Unchanged fields are not stored.
func TestUpdate_MultiFieldSaveSharesOneChangeId(t *testing.T) {
	db, sqlMock := testutil.NewMockDB(t)
	repoPkg := &mocks.MockRepositorySalesPackage{}
	repoBuilding := &mocks.MockRepositoryBuilding{}
	svc, history := newSalesPackageServiceWithHistory(db, repoPkg, repoBuilding)
	sqlMock.ExpectBegin()
	sqlMock.ExpectCommit()

	before := storedPackage()
	repoPkg.On("FindById", mock.Anything, mock.Anything, 7).Return(before, nil)
	repoBuilding.On("FindById", mock.Anything, mock.Anything, mock.Anything).Return(models.Building{}, nil)

	after := before
	after.Name = "Paket hemat plus"
	after.PriceIdrPerWeek = 27_500_000
	after.Buildings = []models.BuildingRef{refA, refB} // Tower C out, Tower B in
	repoPkg.On("Update", mock.Anything, mock.Anything, mock.Anything, []int{10, 20}).Return(after, nil)

	svc.Update(context.Background(), webSalesPackage.UpdateSalesPackageRequest{
		PackageCode: before.PackageCode, Name: "Paket hemat plus", Description: before.Description,
		Status: before.Status, ScreenCount: before.ScreenCount, Traffic: before.Traffic,
		Impressions: before.Impressions, PriceIdrPerWeek: 27_500_000, BuildingIds: []int{10, 20},
	}, 7, testActor)

	rows := onlySave(t, history)
	require.Len(t, rows, 3)
	fields := byField(rows)

	assert.Equal(t, "Paket hemat", fields["name"].OldValue)
	assert.Equal(t, "Paket hemat plus", fields["name"].NewValue)
	assert.Equal(t, "25000000", fields["price_idr_per_week"].OldValue)
	assert.Equal(t, "27500000", fields["price_idr_per_week"].NewValue)
	assert.Equal(t, `["Tower C"]`, fields["buildings"].OldValue, "old holds the buildings removed")
	assert.Equal(t, `["B002619"]`, fields["buildings"].NewValue, "new holds the buildings added")

	for _, row := range rows {
		assert.Equal(t, rows[0].ChangeId, row.ChangeId)
		assert.Equal(t, models.ChangeActionUpdated, row.Action)
		assert.Equal(t, "Paket hemat plus", row.PackageName, "filed under the name it ended up with")
	}
}

func TestUpdate_SaveThatChangesNothingWritesNothing(t *testing.T) {
	db, sqlMock := testutil.NewMockDB(t)
	repoPkg := &mocks.MockRepositorySalesPackage{}
	repoBuilding := &mocks.MockRepositoryBuilding{}
	svc, history := newSalesPackageServiceWithHistory(db, repoPkg, repoBuilding)
	sqlMock.ExpectBegin()
	sqlMock.ExpectCommit()

	before := storedPackage()
	repoPkg.On("FindById", mock.Anything, mock.Anything, 7).Return(before, nil)
	repoBuilding.On("FindById", mock.Anything, mock.Anything, mock.Anything).Return(models.Building{}, nil)

	resp := svc.Update(context.Background(), webSalesPackage.UpdateSalesPackageRequest{
		PackageCode: before.PackageCode, Name: before.Name, Description: before.Description,
		Status: before.Status, ScreenCount: before.ScreenCount, Traffic: before.Traffic,
		Impressions: before.Impressions, PriceIdrPerWeek: before.PriceIdrPerWeek,
		BuildingIds: []int{30, 10, 10}, // same set, other order, repeated
	}, 7, testActor)

	assert.Equal(t, 7, resp.Id)
	repoPkg.AssertNotCalled(t, "Update", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
	assert.Empty(t, history.CapturedPackageChanges())
}

func TestDelete_RecordsOneDeletionRowBeforeTheRowGoes(t *testing.T) {
	db, sqlMock := testutil.NewMockDB(t)
	repoPkg := &mocks.MockRepositorySalesPackage{}
	repoBuilding := &mocks.MockRepositoryBuilding{}
	svc, history := newSalesPackageServiceWithHistory(db, repoPkg, repoBuilding)
	sqlMock.ExpectBegin()
	sqlMock.ExpectCommit()

	var order []string
	repoPkg.On("FindById", mock.Anything, mock.Anything, 7).Return(storedPackage(), nil)
	repoPkg.On("Delete", mock.Anything, mock.Anything, 7).Run(func(mock.Arguments) { order = append(order, "delete") }).Return(nil)
	history.ExpectedCalls = nil
	history.On("RecordSalesPackageChanges", mock.Anything, mock.Anything, mock.Anything).
		Run(func(mock.Arguments) { order = append(order, "history") }).Return(nil)

	svc.Delete(context.Background(), 7, testActor)

	rows := onlySave(t, history)
	require.Len(t, rows, 1)
	assert.Equal(t, models.ChangeActionDeleted, rows[0].Action)
	assert.Equal(t, "Paket hemat", rows[0].OldValue)
	assert.Equal(t, "SP000001", rows[0].PackageCode, "the code keeps a deleted package findable")
	assert.Equal(t, []string{"history", "delete"}, order,
		"the history row must be written while the package it points at still exists")
}

// Re-importing an untouched export is a no-op: the package is not rewritten and no
// history is written, though the upload itself is recorded.
func TestImport_UnchangedBuildingListWritesNothing(t *testing.T) {
	db, sqlMock := testutil.NewMockDB(t)
	repoPkg := &mocks.MockRepositorySalesPackage{}
	repoBuilding := &mocks.MockRepositoryBuilding{}
	svc, history := newSalesPackageServiceWithHistory(db, repoPkg, repoBuilding)
	sqlMock.ExpectBegin()
	sqlMock.ExpectCommit()

	repoBuilding.On("FindAllDropdown", mock.Anything, mock.Anything).Return(importBuildings(), nil)
	repoPkg.On("FindByNames", mock.Anything, mock.Anything, []string{"Paket hemat"}).
		Return([]models.SalesPackage{storedPackage()}, nil)

	responses := svc.Import(context.Background(),
		[]byte("Name,IRIS Code,Building Name\nPaket hemat,,Tower C\nPaket hemat,TB0432,\n"), "csv", "packages.xlsx", testActor)

	require.Len(t, responses, 1)
	assert.Equal(t, 7, responses[0].Id)
	repoPkg.AssertNotCalled(t, "Update", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
	assert.Empty(t, history.CapturedPackageChanges())

	batches := history.CapturedBatches()
	require.Len(t, batches, 1)
	assert.Equal(t, 1, batches[0].UnchangedCount)
	assert.Equal(t, 0, batches[0].UpdatedCount)
}

func TestImport_ChangedBuildingListRecordsTheDiffUnderTheBatch(t *testing.T) {
	db, sqlMock := testutil.NewMockDB(t)
	repoPkg := &mocks.MockRepositorySalesPackage{}
	repoBuilding := &mocks.MockRepositoryBuilding{}
	svc, history := newSalesPackageServiceWithHistory(db, repoPkg, repoBuilding)
	sqlMock.ExpectBegin()
	sqlMock.ExpectCommit()

	before := storedPackage()
	after := before
	after.Buildings = []models.BuildingRef{refA, refB}
	repoBuilding.On("FindAllDropdown", mock.Anything, mock.Anything).Return(importBuildings(), nil)
	repoPkg.On("FindByNames", mock.Anything, mock.Anything, []string{"Paket hemat", "Brand new"}).
		Return([]models.SalesPackage{before}, nil)
	repoPkg.On("Update", mock.Anything, mock.Anything, before, []int{10, 20}).Return(after, nil)
	repoPkg.On("Create", mock.Anything, mock.Anything, mock.Anything, []int{20}).
		Return(models.SalesPackage{Id: 8, PackageCode: "BRAND-NEW", Name: "Brand new", Status: "active",
			Buildings: []models.BuildingRef{refB}}, nil)

	svc.Import(context.Background(), []byte("Name,IRIS Code\nPaket hemat,TB0432\nPaket hemat,B002619\nBrand new,B002619\n"),
		"csv", "packages Nov.xlsx", testActor)

	batches := history.CapturedBatches()
	require.Len(t, batches, 1)
	batch := batches[0]
	assert.Equal(t, models.ImportBatchKindSalesPackages, batch.Kind)
	assert.Equal(t, "packages Nov.xlsx", batch.FileName)
	assert.Equal(t, 3, batch.RowCount)
	assert.Equal(t, 1, batch.UpdatedCount)
	assert.Equal(t, 1, batch.CreatedCount)

	rows := onlySave(t, history)
	var updated, created []models.SalesPackageChange
	for _, row := range rows {
		assert.Equal(t, models.ChangeSourceImport, row.Source)
		assert.Equal(t, batch.Id, row.BatchId)
		if row.SalesPackageId == 7 {
			updated = append(updated, row)
		} else {
			created = append(created, row)
		}
	}

	require.Len(t, updated, 1, "only the building list came from the file")
	assert.Equal(t, "buildings", updated[0].Field)
	assert.Equal(t, `["Tower C"]`, updated[0].OldValue)
	assert.Equal(t, `["B002619"]`, updated[0].NewValue)

	require.NotEmpty(t, created)
	for _, row := range created {
		assert.Equal(t, models.ChangeActionCreated, row.Action)
		assert.Equal(t, created[0].ChangeId, row.ChangeId)
	}
	assert.NotEqual(t, updated[0].ChangeId, created[0].ChangeId, "each package is its own save")
}

func TestGroupPackageChanges_OneEntryPerSaveInOrder(t *testing.T) {
	entries := serviceSalesPackage.GroupPackageChanges([]models.SalesPackageChange{
		{ChangeId: "b", Action: "updated", Source: "form", ActorName: "Sales Admin", Field: "name", OldValue: "A", NewValue: "B"},
		{ChangeId: "b", Action: "updated", Source: "form", Field: "price_idr_per_week", OldValue: "1", NewValue: "2"},
		{ChangeId: "a", Action: "created", Source: "import", FileName: "p.xlsx", Field: "name", NewValue: "A"},
	})

	require.Len(t, entries, 2)
	assert.Equal(t, "b", entries[0].ChangeId)
	assert.Equal(t, "Sales Admin", entries[0].ActorName)
	require.Len(t, entries[0].Fields, 2)
	assert.Equal(t, "name", entries[0].Fields[0].Field)
	assert.Equal(t, "price_idr_per_week", entries[0].Fields[1].Field)
	assert.Equal(t, "p.xlsx", entries[1].FileName)
}

func keys(m map[string]models.SalesPackageChange) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}

	return out
}
