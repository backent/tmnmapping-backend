package buildingprice_test

import (
	"context"
	"database/sql"
	"testing"

	"github.com/malikabdulaziz/tmn-backend/models"
	service "github.com/malikabdulaziz/tmn-backend/services/buildingprice"
	"github.com/malikabdulaziz/tmn-backend/testutil/mocks"
	webBuildingPrice "github.com/malikabdulaziz/tmn-backend/web/buildingprice"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// Price change history (migration 035, 2026-11-26): every write path records who
// changed what, and only real changes are recorded.

func price(v int64) *int64 { return &v }

func onlyRow(t *testing.T, history *mocks.MockRepositoryChangeHistory) models.BuildingPriceChange {
	t.Helper()

	calls := history.CapturedPriceChanges()
	require.Len(t, calls, 1, "one save writes once")
	require.Len(t, calls[0], 1, "a building has one price, so one row")

	return calls[0][0]
}

func TestUpsert_FirstPriceIsRecordedAsCreated(t *testing.T) {
	svc, prices, buildings, history := newServiceWithHistory(t)
	buildings.On("FindById", mock.Anything, mock.Anything, 6).
		Return(models.Building{Id: 6, Name: "Kubikahomy", IrisCode: "B000006"}, nil)
	prices.On("FindByBuildingId", mock.Anything, mock.Anything, 6).
		Return(models.BuildingPrice{}, sql.ErrNoRows).Once()
	prices.On("Upsert", mock.Anything, mock.Anything, 6, int64(1_100_000)).Return(nil)
	prices.On("FindByBuildingId", mock.Anything, mock.Anything, 6).
		Return(models.BuildingPrice{BuildingId: 6, PriceIdrPerWeek: 1_100_000}, nil)

	svc.Upsert(context.Background(), webBuildingPrice.UpsertBuildingPriceRequest{BuildingId: 6, PriceIdrPerWeek: 1_100_000}, testActor)

	row := onlyRow(t, history)
	assert.Equal(t, models.ChangeActionCreated, row.Action)
	assert.Equal(t, models.ChangeSourceForm, row.Source)
	assert.Nil(t, row.OldPrice)
	assert.Equal(t, price(1_100_000), row.NewPrice)
	assert.Equal(t, 6, row.BuildingId)
	assert.Equal(t, "B000006", row.IrisCode)
	assert.Equal(t, "Kubikahomy", row.BuildingName)
	assert.Equal(t, 42, row.ActorUserId)
	assert.Equal(t, "sales_admin", row.ActorRole)
	assert.NotEmpty(t, row.ChangeId)
	assert.Empty(t, row.BatchId, "a form edit has no batch")
}

func TestUpsert_ChangedPriceRecordsOldAndNew(t *testing.T) {
	svc, prices, buildings, history := newServiceWithHistory(t)
	buildings.On("FindById", mock.Anything, mock.Anything, 6).Return(models.Building{Id: 6, Name: "Kubikahomy"}, nil)
	prices.On("FindByBuildingId", mock.Anything, mock.Anything, 6).
		Return(models.BuildingPrice{BuildingId: 6, PriceIdrPerWeek: 1_000_000}, nil).Once()
	prices.On("Upsert", mock.Anything, mock.Anything, 6, int64(1_250_000)).Return(nil)
	prices.On("FindByBuildingId", mock.Anything, mock.Anything, 6).
		Return(models.BuildingPrice{BuildingId: 6, PriceIdrPerWeek: 1_250_000}, nil)

	svc.Upsert(context.Background(), webBuildingPrice.UpsertBuildingPriceRequest{BuildingId: 6, PriceIdrPerWeek: 1_250_000}, testActor)

	row := onlyRow(t, history)
	assert.Equal(t, models.ChangeActionUpdated, row.Action)
	assert.Equal(t, price(1_000_000), row.OldPrice)
	assert.Equal(t, price(1_250_000), row.NewPrice)
}

// Saving the price a building already has is not a change: nothing is written, so
// neither updated_at nor the history claims one.
func TestUpsert_SamePriceWritesNothing(t *testing.T) {
	svc, prices, buildings, history := newServiceWithHistory(t)
	buildings.On("FindById", mock.Anything, mock.Anything, 6).Return(models.Building{Id: 6}, nil)
	prices.On("FindByBuildingId", mock.Anything, mock.Anything, 6).
		Return(models.BuildingPrice{BuildingId: 6, PriceIdrPerWeek: 1_000_000}, nil)

	resp := svc.Upsert(context.Background(), webBuildingPrice.UpsertBuildingPriceRequest{BuildingId: 6, PriceIdrPerWeek: 1_000_000}, testActor)

	assert.Equal(t, int64(1_000_000), resp.PriceIdrPerWeek)
	prices.AssertNotCalled(t, "Upsert", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
	assert.Empty(t, history.CapturedPriceChanges())
}

func TestDelete_RecordsThePriceThatWasRemoved(t *testing.T) {
	svc, prices, _, history := newServiceWithHistory(t)
	prices.On("FindByBuildingId", mock.Anything, mock.Anything, 6).
		Return(models.BuildingPrice{BuildingId: 6, BuildingName: "Kubikahomy", BuildingIrisCode: "B000006", PriceIdrPerWeek: 900_000}, nil)
	prices.On("Delete", mock.Anything, mock.Anything, 6).Return(nil)

	svc.Delete(context.Background(), 6, testActor)

	row := onlyRow(t, history)
	assert.Equal(t, models.ChangeActionDeleted, row.Action)
	assert.Equal(t, price(900_000), row.OldPrice)
	assert.Nil(t, row.NewPrice)
	assert.Equal(t, 6, row.BuildingId, "filed under the building, which outlives its price")
	assert.Equal(t, "B000006", row.IrisCode)
}

// An applied upload records the file, and exactly the rows it changes: B1 already
// costs 1,000 and is neither rewritten nor logged.
func TestImport_RecordsOnlyTheRowsItChangesUnderOneBatch(t *testing.T) {
	svc, prices, buildings, history := newServiceWithHistory(t)
	prices.On("FindAllPrices", mock.Anything, mock.Anything).Return(map[int]int64{1: 1000, 2: 2000}, nil)
	knownBuildings(buildings, map[string]int{"B1": 1, "B2": 2, "B3": 3})
	prices.On("Upsert", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil)

	svc.Import(context.Background(), []byte(threeRows), "csv", "rate card Nov.xlsx", false, testActor)

	batches := history.CapturedBatches()
	require.Len(t, batches, 1)
	batch := batches[0]
	assert.Equal(t, models.ImportBatchKindBuildingPrices, batch.Kind)
	assert.Equal(t, "rate card Nov.xlsx", batch.FileName)
	assert.Equal(t, 42, batch.ActorUserId)
	assert.Equal(t, 3, batch.RowCount)
	assert.Equal(t, 1, batch.CreatedCount)
	assert.Equal(t, 1, batch.UpdatedCount)
	assert.Equal(t, 1, batch.UnchangedCount)

	calls := history.CapturedPriceChanges()
	require.Len(t, calls, 1)
	rows := calls[0]
	require.Len(t, rows, 2, "B1 is unchanged and writes no history")

	byBuilding := map[int]models.BuildingPriceChange{}
	for _, row := range rows {
		byBuilding[row.BuildingId] = row
		assert.Equal(t, models.ChangeSourceImport, row.Source)
		assert.Equal(t, batch.Id, row.BatchId, "every row of the upload shares its batch")
	}
	assert.NotContains(t, byBuilding, 1)

	assert.Equal(t, models.ChangeActionUpdated, byBuilding[2].Action)
	assert.Equal(t, price(2000), byBuilding[2].OldPrice)
	assert.Equal(t, price(2500), byBuilding[2].NewPrice)

	assert.Equal(t, models.ChangeActionCreated, byBuilding[3].Action)
	assert.Nil(t, byBuilding[3].OldPrice)
	assert.Equal(t, price(3000), byBuilding[3].NewPrice)

	assert.NotEqual(t, byBuilding[2].ChangeId, byBuilding[3].ChangeId,
		"each building is its own save; the upload is the batch")
}

func TestImport_DryRunRecordsNoBatchAndNoHistory(t *testing.T) {
	svc, prices, buildings, history := newServiceWithHistory(t)
	prices.On("FindAllPrices", mock.Anything, mock.Anything).Return(map[int]int64{1: 1000}, nil)
	knownBuildings(buildings, map[string]int{"B1": 1, "B2": 2, "B3": 3})

	svc.Import(context.Background(), []byte(threeRows), "csv", "prices.xlsx", true, testActor)

	assert.Empty(t, history.CapturedBatches())
	assert.Empty(t, history.CapturedPriceChanges())
}

// An upload that changes nothing is still a recorded upload, with no change rows.
func TestImport_AllUnchangedRecordsTheBatchOnly(t *testing.T) {
	svc, prices, buildings, history := newServiceWithHistory(t)
	prices.On("FindAllPrices", mock.Anything, mock.Anything).Return(map[int]int64{1: 1000, 2: 2500, 3: 3000}, nil)
	knownBuildings(buildings, map[string]int{"B1": 1, "B2": 2, "B3": 3})

	svc.Import(context.Background(), []byte(threeRows), "csv", "prices.xlsx", false, testActor)

	require.Len(t, history.CapturedBatches(), 1)
	assert.Equal(t, 3, history.CapturedBatches()[0].UnchangedCount)
	assert.Empty(t, history.CapturedPriceChanges())
	prices.AssertNotCalled(t, "Upsert", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
}

func TestGroupPriceChanges_OneEntryPerSave(t *testing.T) {
	entries := service.GroupPriceChanges([]models.BuildingPriceChange{
		{ChangeId: "b", Action: "updated", Source: "import", BatchId: "x", FileName: "prices.xlsx",
			ActorName: "Sales Admin", OldPrice: price(1000), NewPrice: price(2000), CreatedAt: "2026-11-26T22:40:00Z"},
		{ChangeId: "a", Action: "created", Source: "form", NewPrice: price(1000)},
	})

	require.Len(t, entries, 2)
	assert.Equal(t, "b", entries[0].ChangeId, "order is kept: newest first")
	assert.Equal(t, "prices.xlsx", entries[0].FileName)
	require.Len(t, entries[0].Fields, 1)
	assert.Equal(t, service.PriceField, entries[0].Fields[0].Field)
	assert.Equal(t, "1000", entries[0].Fields[0].OldValue)
	assert.Equal(t, "2000", entries[0].Fields[0].NewValue)
	assert.Equal(t, "", entries[1].Fields[0].OldValue, "no old price on creation")
}

func TestFindChanges_ReturnsGroupedEntriesAndTheirCount(t *testing.T) {
	svc, _, _, history := newServiceWithHistory(t)
	history.On("FindBuildingPriceChanges", mock.Anything, mock.Anything, 6, 20, 0).
		Return([]models.BuildingPriceChange{{ChangeId: "a", Action: "created", NewPrice: price(1000)}}, nil)
	history.On("CountBuildingPriceChangeEntries", mock.Anything, mock.Anything, 6).Return(1, nil)

	entries, total := svc.FindChanges(context.Background(), 6, 20, 0)

	assert.Equal(t, 1, total)
	require.Len(t, entries, 1)
	assert.Equal(t, "1000", entries[0].Fields[0].NewValue)
}
