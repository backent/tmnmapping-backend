package buildingprice

import (
	"context"

	"github.com/malikabdulaziz/tmn-backend/web"
	webBuildingPrice "github.com/malikabdulaziz/tmn-backend/web/buildingprice"
)

type ServiceBuildingPriceInterface interface {
	FindAll(ctx context.Context, request webBuildingPrice.BuildingPriceRequestFindAll) ([]webBuildingPrice.BuildingPriceResponse, int)
	// Upsert and Delete record who changed the price in the building's price
	// history, in the same transaction as the change.
	Upsert(ctx context.Context, request webBuildingPrice.UpsertBuildingPriceRequest, actor Actor) webBuildingPrice.BuildingPriceResponse
	Delete(ctx context.Context, buildingId int, actor Actor)

	// Import checks and counts every row; with dryRun it stops there and writes
	// nothing, so an upload can be previewed before it reprices anything. Rows that
	// fail are listed in the result and left out; the valid rows apply.
	//
	// An applied import records the upload (file name, who, counts) and one history
	// row per price it actually changes. A dry run records nothing.
	Import(ctx context.Context, fileBytes []byte, fileType string, fileName string, dryRun bool, actor Actor) web.ImportResult

	// FindChanges is one building's price history, one entry per save, newest first.
	FindChanges(ctx context.Context, buildingId int, take int, skip int) ([]web.ChangeEntryResponse, int)

	Export(ctx context.Context) ([]byte, error)
	Template() ([]byte, error)
}
