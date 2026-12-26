package building

import (
	"context"
	"database/sql"

	"github.com/malikabdulaziz/tmn-backend/helpers"
	"github.com/malikabdulaziz/tmn-backend/models"
	"github.com/malikabdulaziz/tmn-backend/spreadsheets"
)

// Export writes the current table in the template's shape, so an export can be edited
// and uploaded back. The key column is always present: an export without it could
// only ever create duplicates on re-upload.
func (service *ServiceBuildingImpl) Export(ctx context.Context) ([]byte, error) {
	tx, err := service.DB.Begin()
	if err != nil {
		return nil, err
	}
	defer helpers.CommitOrRollback(tx)

	list, err := service.RepositoryBuildingInterface.FindAllForExport(ctx, tx)
	if err != nil {
		return nil, err
	}

	rows := make([][]interface{}, len(list))
	for i, b := range list {
		rows[i] = []interface{}{
			b.ExternalBuildingId, b.Name, b.IrisCode,
			// Joined from building_projects, so an export can be edited and
			// re-uploaded without losing the link.
			b.ProjectIdIris,
			blankIfZeroFloat(b.Latitude), blankIfZeroFloat(b.Longitude),
			b.Subdistrict, b.Citytown, b.Province, b.CbdArea,
			b.BuildingType, b.GradeResource, blankIfZero(b.CompletionYear),
			b.BuildingStatus, yesNoCell(b.CompetitorPresence), yesNoCell(b.CompetitorExclusive),
			blankIfZero(b.Audience), blankIfZero(b.Impression),
			b.Sellable, b.Connectivity, b.ResourceType,
		}
	}

	return spreadsheets.BuildExport(BuildingSheetName, TemplateHeaders(), rows)
}

// resolveProject turns a project code into an id, creating an empty project when the
// code is unknown. Returns the id and whether it had to create one.
//
// On a dry run nothing is created: the preview reports what WOULD be created and
// returns 0, so a preview never leaves rows behind.
func (service *ServiceBuildingImpl) resolveProject(ctx context.Context, tx *sql.Tx, code string, cache map[string]int, actor Actor, source string, batchId string, dryRun bool) (int, bool) {
	if id, seen := cache[code]; seen {
		return id, false
	}

	existing, err := service.RepositoryBuildingProject.FindByIris(ctx, tx, code, false)
	if err == nil {
		cache[code] = existing.Id

		return existing.Id, false
	}

	if dryRun {
		return 0, true
	}

	created, err := service.RepositoryBuildingProject.Create(ctx, tx, models.BuildingProject{
		ProjectIdIris: code,
		// Named after the code until the projects file fills it in. A blank name
		// would fail the NOT NULL check, and inventing a plausible name would be
		// worse -- it would look like real data.
		Name: code,
	})
	helpers.PanicIfError(err)

	helpers.PanicIfError(service.RepositoryBuildingProject.RecordChanges(ctx, tx,
		[]models.BuildingProjectChange{{
			ProjectId: created.Id, ProjectIdIris: code,
			ActorUserId: actor.UserId, ActorRole: actor.Role,
			Action: models.BuildingProjectActionCreated,
			// The caller's source, not a hardcoded one: a stub raised while saving
			// the building FORM must not be recorded as an import, and the database
			// refuses it anyway -- a form row has no batch id, and the check
			// constraint pairs the two.
			Source:  source,
			BatchId: batchId, NewValue: code,
		}}))

	cache[code] = created.Id

	return created.Id, true
}

// FindChanges is the history of one building, newest first.
func (service *ServiceBuildingImpl) FindChanges(ctx context.Context, buildingId int, take int, skip int) ([]models.BuildingChange, int) {
	tx, err := service.DB.Begin()
	helpers.PanicIfError(err)
	defer helpers.CommitOrRollback(tx)

	list, err := service.RepositoryBuildingInterface.FindChanges(ctx, tx, buildingId, take, skip)
	helpers.PanicIfError(err)

	total, err := service.RepositoryBuildingInterface.CountChanges(ctx, tx, buildingId)
	helpers.PanicIfError(err)

	return list, total
}

// blankIfZero writes an unset count as an empty cell rather than 0. Exporting 0 and
// re-importing it would turn "never filled in" into a real zero on the way back.
func blankIfZero(v int) interface{} {
	if v == 0 {
		return ""
	}

	return v
}

func blankIfZeroFloat(v float64) interface{} {
	if v == 0 {
		return ""
	}

	return v
}

// yesNoCell writes the words the column's vocabulary uses, so an exported file reads
// the same as one a person filled in.
func yesNoCell(v bool) interface{} {
	if v {
		return "yes"
	}

	return "no"
}
