package models

import "database/sql"

// Change history for building prices and sales packages (migration 035, 2026-11-26).
//
// Same idea as BuildingChange: one row per changed field, attributed and timestamped.
// What is new is ChangeId: every row written by one save shares it, so a save that
// touches three fields reads back as ONE entry with three lines.

const (
	ChangeActionCreated = "created"
	ChangeActionUpdated = "updated"
	ChangeActionDeleted = "deleted"

	ChangeSourceForm   = "form"
	ChangeSourceImport = "import"

	ImportBatchKindBuildingPrices = "building_prices"
	ImportBatchKindSalesPackages  = "sales_packages"
)

var (
	ImportBatchTable         = "import_batches"
	BuildingPriceChangeTable = "building_price_changes"
	SalesPackageChangeTable  = "sales_package_changes"
)

// ImportBatch is one applied spreadsheet upload. It names the file, so an import's
// history entry can say where the change came from.
type ImportBatch struct {
	Id             string
	Kind           string
	FileName       string
	ActorUserId    int
	ActorRole      string
	RowCount       int
	CreatedCount   int
	UpdatedCount   int
	UnchangedCount int
}

// BuildingPriceChange is one building's weekly price changing. A building has one
// price, so there is no field column: old and new price are the change.
type BuildingPriceChange struct {
	Id           int
	BuildingId   int
	IrisCode     string
	BuildingName string

	ActorUserId int
	ActorName   string
	ActorRole   string

	Action   string
	Source   string
	ChangeId string
	BatchId  string
	FileName string

	// Nil on creation (no old price) and on deletion (no new price).
	OldPrice *int64
	NewPrice *int64

	CreatedAt string
}

type NullAbleBuildingPriceChange struct {
	Id           sql.NullInt64
	BuildingId   sql.NullInt64
	IrisCode     sql.NullString
	BuildingName sql.NullString
	ActorUserId  sql.NullInt64
	ActorName    sql.NullString
	ActorRole    sql.NullString
	Action       sql.NullString
	Source       sql.NullString
	ChangeId     sql.NullString
	BatchId      sql.NullString
	FileName     sql.NullString
	OldPrice     sql.NullInt64
	NewPrice     sql.NullInt64
	CreatedAt    sql.NullString
}

func NullAbleBuildingPriceChangeToChange(n NullAbleBuildingPriceChange) BuildingPriceChange {
	change := BuildingPriceChange{
		Id:           int(n.Id.Int64),
		BuildingId:   int(n.BuildingId.Int64),
		IrisCode:     n.IrisCode.String,
		BuildingName: n.BuildingName.String,
		ActorUserId:  int(n.ActorUserId.Int64),
		ActorName:    n.ActorName.String,
		ActorRole:    n.ActorRole.String,
		Action:       n.Action.String,
		Source:       n.Source.String,
		ChangeId:     n.ChangeId.String,
		BatchId:      n.BatchId.String,
		FileName:     n.FileName.String,
		CreatedAt:    n.CreatedAt.String,
	}
	if n.OldPrice.Valid {
		v := n.OldPrice.Int64
		change.OldPrice = &v
	}
	if n.NewPrice.Valid {
		v := n.NewPrice.Int64
		change.NewPrice = &v
	}

	return change
}

// SalesPackageChange is one field of one sales package changing. The building list
// is the field "buildings": OldValue holds the buildings REMOVED and NewValue those
// ADDED, each a JSON array of IRIS codes (the name where a building has none).
type SalesPackageChange struct {
	Id             int
	SalesPackageId int
	PackageCode    string
	PackageName    string

	ActorUserId int
	ActorName   string
	ActorRole   string

	Action   string
	Source   string
	ChangeId string
	BatchId  string
	FileName string

	Field    string
	OldValue string
	NewValue string

	CreatedAt string
}

type NullAbleSalesPackageChange struct {
	Id             sql.NullInt64
	SalesPackageId sql.NullInt64
	PackageCode    sql.NullString
	PackageName    sql.NullString
	ActorUserId    sql.NullInt64
	ActorName      sql.NullString
	ActorRole      sql.NullString
	Action         sql.NullString
	Source         sql.NullString
	ChangeId       sql.NullString
	BatchId        sql.NullString
	FileName       sql.NullString
	Field          sql.NullString
	OldValue       sql.NullString
	NewValue       sql.NullString
	CreatedAt      sql.NullString
}

func NullAbleSalesPackageChangeToChange(n NullAbleSalesPackageChange) SalesPackageChange {
	return SalesPackageChange{
		Id:             int(n.Id.Int64),
		SalesPackageId: int(n.SalesPackageId.Int64),
		PackageCode:    n.PackageCode.String,
		PackageName:    n.PackageName.String,
		ActorUserId:    int(n.ActorUserId.Int64),
		ActorName:      n.ActorName.String,
		ActorRole:      n.ActorRole.String,
		Action:         n.Action.String,
		Source:         n.Source.String,
		ChangeId:       n.ChangeId.String,
		BatchId:        n.BatchId.String,
		FileName:       n.FileName.String,
		Field:          n.Field.String,
		OldValue:       n.OldValue.String,
		NewValue:       n.NewValue.String,
		CreatedAt:      n.CreatedAt.String,
	}
}
