package buildingprice

import (
	"context"
	"strconv"

	"github.com/malikabdulaziz/tmn-backend/helpers"
	"github.com/malikabdulaziz/tmn-backend/models"
	"github.com/malikabdulaziz/tmn-backend/web"
)

// Actor is the caller, resolved by RequireAuth. Both id and role are stored on every
// change row; the role is recorded AS IT WAS, because roles change and an audit trail
// that changes with them is not an audit trail.
type Actor struct {
	UserId int
	Role   string
}

// PriceField is the field name a price change is reported under. A building has one
// price, so the table has no field column; the response names it so a reader of the
// history (and the frontend's formatter) knows the values are rupiah.
const PriceField = "price_idr_per_week"

// priceChange builds the single history row for one building's price moving from
// before to after. nil means "no price": before is nil on creation, after on deletion.
func priceChange(building models.Building, before *int64, after *int64, actor Actor, source string, changeId string, batchId string) models.BuildingPriceChange {
	action := models.ChangeActionUpdated
	switch {
	case before == nil:
		action = models.ChangeActionCreated
	case after == nil:
		action = models.ChangeActionDeleted
	}

	return models.BuildingPriceChange{
		BuildingId:   building.Id,
		IrisCode:     building.IrisCode,
		BuildingName: building.Name,
		ActorUserId:  actor.UserId,
		ActorRole:    actor.Role,
		Action:       action,
		Source:       source,
		ChangeId:     changeId,
		BatchId:      batchId,
		OldPrice:     before,
		NewPrice:     after,
	}
}

func pricePtr(v int64) *int64 { return &v }

func priceToLog(v *int64) string {
	if v == nil {
		return ""
	}

	return strconv.FormatInt(*v, 10)
}

// GroupPriceChanges folds rows into one entry per save, newest first. Each entry
// has one field, the price, since a building has only the one.
func GroupPriceChanges(rows []models.BuildingPriceChange) []web.ChangeEntryResponse {
	generic := make([]web.ChangeRow, len(rows))
	for i, row := range rows {
		generic[i] = web.ChangeRow{
			ChangeId:    row.ChangeId,
			Action:      row.Action,
			Source:      row.Source,
			BatchId:     row.BatchId,
			FileName:    row.FileName,
			ActorUserId: row.ActorUserId,
			ActorName:   row.ActorName,
			ActorRole:   row.ActorRole,
			CreatedAt:   row.CreatedAt,
			Field: web.ChangeFieldResponse{
				Field:    PriceField,
				OldValue: priceToLog(row.OldPrice),
				NewValue: priceToLog(row.NewPrice),
			},
		}
	}

	return web.GroupChanges(generic)
}

// FindChanges is the price history of one building, one entry per save, newest
// first. take and skip count saves.
func (s *ServiceBuildingPriceImpl) FindChanges(ctx context.Context, buildingId int, take int, skip int) ([]web.ChangeEntryResponse, int) {
	tx, err := s.DB.Begin()
	helpers.PanicIfError(err)
	defer helpers.CommitOrRollback(tx)

	rows, err := s.RepositoryChangeHistory.FindBuildingPriceChanges(ctx, tx, buildingId, take, skip)
	helpers.PanicIfError(err)

	total, err := s.RepositoryChangeHistory.CountBuildingPriceChangeEntries(ctx, tx, buildingId)
	helpers.PanicIfError(err)

	return GroupPriceChanges(rows), total
}
