package building

import (
	"context"
	"database/sql"
	"strings"

	"github.com/malikabdulaziz/tmn-backend/exceptions"
	"github.com/malikabdulaziz/tmn-backend/helpers"
	"github.com/malikabdulaziz/tmn-backend/models"
	webBuilding "github.com/malikabdulaziz/tmn-backend/web/building"
)

// Create raises a building from the form.
//
// Buildings used to arrive only from ERP, so there was no create path at all -- the
// form could edit three columns and nothing else. The spreadsheet owns them now, and
// a person adding one building should not have to prepare a file to do it.
// Save edits a building from the form: the project link, sellable, connectivity and
// resource_type -- the columns ERP does not hold. Everything else is the ERP sync's
// and is carried over from the stored row untouched, whatever the request held.
//
// A save that changes nothing leaves no trace: no write, no audit row, no updated_at.
func (service *ServiceBuildingImpl) Save(ctx context.Context, request webBuilding.SaveBuildingRequest, id int, actor Actor) webBuilding.BuildingResponse {
	tx, err := service.DB.Begin()
	helpers.PanicIfError(err)
	defer helpers.CommitOrRollback(tx)

	existing, err := service.RepositoryBuildingInterface.FindById(ctx, tx, id)
	if err == sql.ErrNoRows {
		panic(exceptions.NewNotFoundError("building not found"))
	}
	helpers.PanicIfError(err)

	updated := applySaveRequest(existing, request)
	service.linkProject(ctx, tx, &updated, request.ProjectIdIris, actor)

	changes := DiffBuildings(existing, updated, actor, models.BuildingSourceForm, "")
	if len(changes) == 0 {
		return service.responseById(ctx, tx, id)
	}

	_, err = service.RepositoryBuildingInterface.UpdateFromImport(ctx, tx, updated)
	helpers.PanicIfError(err)

	helpers.PanicIfError(service.RepositoryBuildingInterface.RecordChanges(ctx, tx, changes))

	return service.responseById(ctx, tx, id)
}

// applySaveRequest returns the stored building with the form's three local columns
// applied. The project link is resolved separately, because it needs the database.
func applySaveRequest(existing models.Building, request webBuilding.SaveBuildingRequest) models.Building {
	updated := existing
	updated.Sellable = strings.TrimSpace(request.Sellable)
	updated.Connectivity = strings.TrimSpace(request.Connectivity)
	updated.ResourceType = strings.TrimSpace(request.ResourceType)

	return updated
}

// linkProject resolves the project CODE the form sends. An unknown code raises an
// empty project rather than refusing the save, matching the import, so the two files
// can arrive in either order and a person is not blocked by a project that has not
// been set up yet. A blank code clears the link.
func (service *ServiceBuildingImpl) linkProject(ctx context.Context, tx *sql.Tx, building *models.Building, code string, actor Actor) {
	code = strings.TrimSpace(code)
	if code == "" {
		building.ProjectId = 0
		building.ProjectIdIris = ""

		return
	}

	projectId, _ := service.resolveProject(ctx, tx, code, map[string]int{},
		actor, models.BuildingProjectSourceForm, "", false)

	building.ProjectId = projectId
	building.ProjectIdIris = code
}

func (service *ServiceBuildingImpl) responseById(ctx context.Context, tx *sql.Tx, id int) webBuilding.BuildingResponse {
	building, err := service.RepositoryBuildingInterface.FindById(ctx, tx, id)
	if err != nil {
		panic(exceptions.NewNotFoundError("building not found"))
	}

	return webBuilding.BuildingModelToBuildingResponse(building)
}
