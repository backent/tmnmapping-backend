package changehistory

import (
	"context"
	"database/sql"

	"github.com/malikabdulaziz/tmn-backend/models"
)

// RepositoryChangeHistoryInterface stores and reads the change history of building
// prices and sales packages (migration 035, 2026-11-26).
//
// Every write is called inside the same transaction as the change it describes, so a
// change cannot be logged for a write that rolled back, nor a write land unlogged.
type RepositoryChangeHistoryInterface interface {
	// CreateImportBatch records one applied upload. It must be written before the
	// change rows that point at it.
	CreateImportBatch(ctx context.Context, tx *sql.Tx, batch models.ImportBatch) error

	RecordBuildingPriceChanges(ctx context.Context, tx *sql.Tx, changes []models.BuildingPriceChange) error
	RecordSalesPackageChanges(ctx context.Context, tx *sql.Tx, changes []models.SalesPackageChange) error

	// FindBuildingPriceChanges returns every row of one page of SAVES (change ids),
	// newest save first and rows within a save in the order written. take and skip
	// count saves, not rows, so a page never splits one save in two.
	FindBuildingPriceChanges(ctx context.Context, tx *sql.Tx, buildingId int, take int, skip int) ([]models.BuildingPriceChange, error)
	// CountBuildingPriceChangeEntries counts saves (distinct change ids).
	CountBuildingPriceChangeEntries(ctx context.Context, tx *sql.Tx, buildingId int) (int, error)

	FindSalesPackageChanges(ctx context.Context, tx *sql.Tx, salesPackageId int, take int, skip int) ([]models.SalesPackageChange, error)
	CountSalesPackageChangeEntries(ctx context.Context, tx *sql.Tx, salesPackageId int) (int, error)
}
