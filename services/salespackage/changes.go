package salespackage

import (
	"context"
	"database/sql"
	"encoding/json"
	"strconv"

	"github.com/malikabdulaziz/tmn-backend/helpers"
	"github.com/malikabdulaziz/tmn-backend/models"
	"github.com/malikabdulaziz/tmn-backend/web"
)

// Change history for sales packages (migration 035, 2026-11-26).

// Actor is the caller, resolved by RequireAuth. The role is recorded AS IT WAS,
// because roles change and an audit trail that changes with them is not one.
type Actor struct {
	UserId int
	Role   string
}

// BuildingsField is the history field for a package's building list. Its old and
// new values are the buildings REMOVED and ADDED, not the whole list twice: a
// 300-building package losing one should read as one building removed.
const BuildingsField = "buildings"

// trackedFields lists the package columns a change is recorded for, in the order a
// reader wants them. The building list is tracked separately, as BuildingsField.
var trackedFields = []string{
	"package_code",
	"name",
	"description",
	"status",
	"screen_count",
	"traffic",
	"impressions",
	"price_idr_per_week",
}

// fieldValues flattens a package into the string form stored in the change log, so
// every comparison is the same comparison the log makes.
func fieldValues(p models.SalesPackage) map[string]string {
	return map[string]string{
		"package_code":       p.PackageCode,
		"name":               p.Name,
		"description":        p.Description,
		"status":             p.Status,
		"screen_count":       strconv.Itoa(p.ScreenCount),
		"traffic":            strconv.Itoa(p.Traffic),
		"impressions":        strconv.Itoa(p.Impressions),
		"price_idr_per_week": strconv.FormatInt(p.PriceIdrPerWeek, 10),
	}
}

// buildingLabel is how a building is named in the history: its IRIS code, which is
// what the import matches on, or its name where it has none.
func buildingLabel(ref models.BuildingRef) string {
	if ref.IrisCode != "" {
		return ref.IrisCode
	}

	return ref.Name
}

// buildingsDiff returns the labels of the buildings removed and added, in the order
// each list holds them.
func buildingsDiff(before []models.BuildingRef, after []models.BuildingRef) ([]string, []string) {
	beforeIds := map[int]bool{}
	for _, b := range before {
		beforeIds[b.Id] = true
	}
	afterIds := map[int]bool{}
	for _, b := range after {
		afterIds[b.Id] = true
	}

	removed := []string{}
	for _, b := range before {
		if !afterIds[b.Id] {
			removed = append(removed, buildingLabel(b))
		}
	}
	added := []string{}
	for _, b := range after {
		if !beforeIds[b.Id] {
			added = append(added, buildingLabel(b))
		}
	}

	return removed, added
}

// sameBuildings reports whether a package's buildings are exactly the given ids,
// ignoring order and repeats. The links are a set, so [1,2] and [2,1,1] are the same.
func sameBuildings(current []models.BuildingRef, ids []int) bool {
	want := map[int]bool{}
	for _, id := range ids {
		want[id] = true
	}
	have := map[int]bool{}
	for _, b := range current {
		have[b.Id] = true
	}
	if len(want) != len(have) {
		return false
	}
	for id := range want {
		if !have[id] {
			return false
		}
	}

	return true
}

func labelsJSON(labels []string) string {
	if len(labels) == 0 {
		return ""
	}
	raw, err := json.Marshal(labels)
	helpers.PanicIfError(err)

	return string(raw)
}

// changeStamp is what every row of one save shares.
type changeStamp struct {
	actor    Actor
	source   string
	changeId string
	batchId  string
}

func newStamp(actor Actor, source string, batchId string) changeStamp {
	return changeStamp{actor: actor, source: source, changeId: helpers.NewUUID(), batchId: batchId}
}

func (st changeStamp) row(p models.SalesPackage, action string, field string, oldValue string, newValue string) models.SalesPackageChange {
	return models.SalesPackageChange{
		SalesPackageId: p.Id,
		PackageCode:    p.PackageCode,
		PackageName:    p.Name,
		ActorUserId:    st.actor.UserId,
		ActorRole:      st.actor.Role,
		Action:         action,
		Source:         st.source,
		ChangeId:       st.changeId,
		BatchId:        st.batchId,
		Field:          field,
		OldValue:       oldValue,
		NewValue:       newValue,
	}
}

// diffPackages returns one row per field that differs between before and after,
// all under one change id. Unchanged fields produce nothing, so a save that changes
// nothing produces no rows at all.
func diffPackages(before models.SalesPackage, after models.SalesPackage, st changeStamp) []models.SalesPackageChange {
	oldValues := fieldValues(before)
	newValues := fieldValues(after)

	changes := []models.SalesPackageChange{}
	for _, field := range trackedFields {
		if oldValues[field] != newValues[field] {
			changes = append(changes, st.row(after, models.ChangeActionUpdated, field, oldValues[field], newValues[field]))
		}
	}

	removed, added := buildingsDiff(before.Buildings, after.Buildings)
	if len(removed) > 0 || len(added) > 0 {
		changes = append(changes, st.row(after, models.ChangeActionUpdated, BuildingsField,
			labelsJSON(removed), labelsJSON(added)))
	}

	return changes
}

// creationChanges records a new package: one row per field it was created with,
// under one change id, so its first history entry shows what it started as. Empty
// text and zero figures are left out -- they are the absence of a value.
func creationChanges(created models.SalesPackage, st changeStamp) []models.SalesPackageChange {
	values := fieldValues(created)

	changes := []models.SalesPackageChange{}
	for _, field := range trackedFields {
		if v := values[field]; v != "" && v != "0" {
			changes = append(changes, st.row(created, models.ChangeActionCreated, field, "", v))
		}
	}

	_, added := buildingsDiff(nil, created.Buildings)
	if len(added) > 0 {
		changes = append(changes, st.row(created, models.ChangeActionCreated, BuildingsField, "", labelsJSON(added)))
	}

	return changes
}

// deletionChange is the single row recording that a package was deleted, keeping
// its name as the old value. Its id is nulled when the row goes; the code and name
// keep it findable.
func deletionChange(deleted models.SalesPackage, st changeStamp) models.SalesPackageChange {
	return st.row(deleted, models.ChangeActionDeleted, "", deleted.Name, "")
}

// GroupPackageChanges folds rows into one entry per save, newest first.
func GroupPackageChanges(rows []models.SalesPackageChange) []web.ChangeEntryResponse {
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
				Field:    row.Field,
				OldValue: row.OldValue,
				NewValue: row.NewValue,
			},
		}
	}

	return web.GroupChanges(generic)
}

// FindChanges is one package's history, one entry per save, newest first. take and
// skip count saves.
func (s *ServiceSalesPackageImpl) FindChanges(ctx context.Context, id int, take int, skip int) ([]web.ChangeEntryResponse, int) {
	tx, err := s.DB.Begin()
	helpers.PanicIfError(err)
	defer helpers.CommitOrRollback(tx)

	rows, err := s.RepositoryChangeHistory.FindSalesPackageChanges(ctx, tx, id, take, skip)
	helpers.PanicIfError(err)

	total, err := s.RepositoryChangeHistory.CountSalesPackageChangeEntries(ctx, tx, id)
	helpers.PanicIfError(err)

	return GroupPackageChanges(rows), total
}

// recordPackageChanges writes a save's rows, if it has any.
func (s *ServiceSalesPackageImpl) recordPackageChanges(ctx context.Context, tx *sql.Tx, changes []models.SalesPackageChange) {
	if len(changes) == 0 {
		return
	}
	helpers.PanicIfError(s.RepositoryChangeHistory.RecordSalesPackageChanges(ctx, tx, changes))
}
