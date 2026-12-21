package building_test

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"testing"

	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"github.com/malikabdulaziz/tmn-backend/models"
	serviceBuilding "github.com/malikabdulaziz/tmn-backend/services/building"
	"github.com/malikabdulaziz/tmn-backend/services/erp"
	"github.com/malikabdulaziz/tmn-backend/testutil"
	"github.com/malikabdulaziz/tmn-backend/testutil/mocks"
)

// fakeERP stands in for the ERP client.
type fakeERP struct {
	buildings       []erp.ERPBuilding
	acquisitions    []erp.ERPAcquisition
	buildingsErr    error
	acquisitionsErr error
}

func (f fakeERP) FetchBuildings() ([]erp.ERPBuilding, error) { return f.buildings, f.buildingsErr }
func (f fakeERP) FetchAcquisitions() ([]erp.ERPAcquisition, error) {
	return f.acquisitions, f.acquisitionsErr
}

func newSyncService(db *sql.DB, repo *mocks.MockRepositoryBuilding, source serviceBuilding.ERPSource) *serviceBuilding.ServiceBuildingImpl {
	logger := logrus.New()
	logger.SetOutput(io.Discard)

	return &serviceBuilding.ServiceBuildingImpl{
		DB:                          db,
		RepositoryBuildingInterface: repo,
		ERPClient:                   source,
		Logger:                      logger,
	}
}

func tower(id string, name string) erp.ERPBuilding {
	return erp.ERPBuilding{
		BuildingId: id, BuildingName: name, BuildingProject: "Kompleks",
		Citytown: "Jakarta Selatan", BuildingType: "Office", Latitude: -6.2, Longitude: 106.8,
	}
}

var acquisitions = []erp.ERPAcquisition{
	{BuildingProject: "Kompleks", WorkflowState: "BAST Signed", Modified: "2026-12-18 16:23:37.504011"},
}

// stored is what the database holds for a tower after an earlier sync of the same
// ERP record: the starting point for "nothing changed".
func stored(id int, record erp.ERPBuilding) models.Building {
	return models.Building{
		Id: id, ExternalBuildingId: record.BuildingId, Name: record.BuildingName,
		ProjectName: record.BuildingProject, Citytown: record.Citytown, BuildingType: record.BuildingType,
		Latitude: record.Latitude, Longitude: record.Longitude,
		BuildingStatus: "BAST Signed", LcdPresenceStatus: "TMN", Images: []models.BuildingImage{},
		Sellable: "sell", Connectivity: "online",
	}
}

func TestSyncFromERP_CreatesABuildingThisDatabaseDoesNotHave(t *testing.T) {
	db, sqlMock := testutil.NewMockDB(t)
	repo := &mocks.MockRepositoryBuilding{}
	record := tower("BLDG-NEW", "Gedung Baru")

	sqlMock.ExpectBegin()
	sqlMock.ExpectCommit()

	repo.On("FindByExternalId", mock.Anything, mock.Anything, "BLDG-NEW").Return(models.Building{}, sql.ErrNoRows)
	repo.On("Create", mock.Anything, mock.Anything, mock.MatchedBy(func(b models.Building) bool {
		return b.ExternalBuildingId == "BLDG-NEW" && b.Name == "Gedung Baru" &&
			b.BuildingStatus == "BAST Signed" && b.LcdPresenceStatus == "TMN" && b.SyncedAt != ""
	})).Return(models.Building{Id: 99, ExternalBuildingId: "BLDG-NEW", Name: "Gedung Baru"}, nil)
	repo.On("RecordChanges", mock.Anything, mock.Anything, mock.MatchedBy(func(changes []models.BuildingChange) bool {
		return len(changes) == 1 && changes[0].Action == models.BuildingActionCreated &&
			changes[0].Source == models.BuildingSourceSync && changes[0].BuildingId == 99
	})).Return(nil)

	err := newSyncService(db, repo, fakeERP{buildings: []erp.ERPBuilding{record}, acquisitions: acquisitions}).
		SyncFromERP(context.Background())

	assert.NoError(t, err)
	repo.AssertExpectations(t)
	assert.NoError(t, sqlMock.ExpectationsWereMet())
}

func TestSyncFromERP_UpdatesWhatERPChangedAndRecordsIt(t *testing.T) {
	db, sqlMock := testutil.NewMockDB(t)
	repo := &mocks.MockRepositoryBuilding{}
	record := tower("BLDG-1", "Menara Satu")
	current := stored(5, record)
	record.BuildingName = "Menara Satu (Renamed)"
	record.Citytown = "Jakarta Pusat"

	sqlMock.ExpectBegin()
	sqlMock.ExpectCommit()

	repo.On("FindByExternalId", mock.Anything, mock.Anything, "BLDG-1").Return(current, nil)
	repo.On("UpdateFromSync", mock.Anything, mock.Anything, mock.MatchedBy(func(b models.Building) bool {
		return b.Id == 5 && b.Name == "Menara Satu (Renamed)" && b.Citytown == "Jakarta Pusat" &&
			b.Sellable == "sell" && b.Connectivity == "online" && b.SyncedAt != ""
	})).Return(models.Building{}, nil)
	repo.On("RecordChanges", mock.Anything, mock.Anything, mock.MatchedBy(func(changes []models.BuildingChange) bool {
		fields := map[string]bool{}
		for _, c := range changes {
			if c.Source != models.BuildingSourceSync || c.Action != models.BuildingActionUpdated {
				return false
			}
			fields[c.Field] = true
		}

		return len(changes) == 2 && fields["name"] && fields["citytown"]
	})).Return(nil)

	err := newSyncService(db, repo, fakeERP{buildings: []erp.ERPBuilding{record}, acquisitions: acquisitions}).
		SyncFromERP(context.Background())

	assert.NoError(t, err)
	repo.AssertExpectations(t)
	assert.NoError(t, sqlMock.ExpectationsWereMet())
}

// A building whose ERP values match what is stored is not written: otherwise every
// run would bump updated_at on thousands of rows and fill the history with nothing.
func TestSyncFromERP_LeavesAnUnchangedBuildingAlone(t *testing.T) {
	db, sqlMock := testutil.NewMockDB(t)
	repo := &mocks.MockRepositoryBuilding{}
	record := tower("BLDG-1", "Menara Satu")

	sqlMock.ExpectBegin()
	sqlMock.ExpectCommit()

	repo.On("FindByExternalId", mock.Anything, mock.Anything, "BLDG-1").Return(stored(5, record), nil)

	err := newSyncService(db, repo, fakeERP{buildings: []erp.ERPBuilding{record}, acquisitions: acquisitions}).
		SyncFromERP(context.Background())

	assert.NoError(t, err)
	repo.AssertNotCalled(t, "UpdateFromSync", mock.Anything, mock.Anything, mock.Anything)
	repo.AssertNotCalled(t, "RecordChanges", mock.Anything, mock.Anything, mock.Anything)
	assert.NoError(t, sqlMock.ExpectationsWereMet())
}

// ERP holds more than one record for some building_ids. Only the first is applied,
// or the building would flip between them on every run.
func TestSyncFromERP_AppliesOneRecordPerBuildingIdAndSkipsBlankIds(t *testing.T) {
	db, sqlMock := testutil.NewMockDB(t)
	repo := &mocks.MockRepositoryBuilding{}
	first := tower("BLDG-1", "Menara Satu")
	second := tower("BLDG-1", "Menara Satu (duplicate)")
	blank := tower("  ", "No id")

	sqlMock.ExpectBegin()
	sqlMock.ExpectCommit()

	repo.On("FindByExternalId", mock.Anything, mock.Anything, "BLDG-1").Return(stored(5, first), nil).Once()

	err := newSyncService(db, repo, fakeERP{buildings: []erp.ERPBuilding{first, second, blank}, acquisitions: acquisitions}).
		SyncFromERP(context.Background())

	assert.NoError(t, err)
	repo.AssertExpectations(t)
	repo.AssertNotCalled(t, "UpdateFromSync", mock.Anything, mock.Anything, mock.Anything)
	assert.NoError(t, sqlMock.ExpectationsWereMet())
}

// Each building has its own transaction, so one that fails is rolled back alone and
// the rest of the run still lands.
func TestSyncFromERP_OneFailingBuildingDoesNotStopTheRest(t *testing.T) {
	db, sqlMock := testutil.NewMockDB(t)
	repo := &mocks.MockRepositoryBuilding{}
	broken := tower("BLDG-BAD", "Rusak")
	fine := tower("BLDG-OK", "Baik")

	sqlMock.ExpectBegin()
	sqlMock.ExpectRollback()
	sqlMock.ExpectBegin()
	sqlMock.ExpectCommit()

	repo.On("FindByExternalId", mock.Anything, mock.Anything, "BLDG-BAD").Return(models.Building{}, sql.ErrNoRows)
	repo.On("Create", mock.Anything, mock.Anything, mock.MatchedBy(func(b models.Building) bool {
		return b.ExternalBuildingId == "BLDG-BAD"
	})).Return(models.Building{}, errors.New("duplicate key value violates unique constraint"))
	repo.On("FindByExternalId", mock.Anything, mock.Anything, "BLDG-OK").Return(models.Building{}, sql.ErrNoRows)
	repo.On("Create", mock.Anything, mock.Anything, mock.MatchedBy(func(b models.Building) bool {
		return b.ExternalBuildingId == "BLDG-OK"
	})).Return(models.Building{Id: 2, ExternalBuildingId: "BLDG-OK", Name: "Baik"}, nil)
	repo.On("RecordChanges", mock.Anything, mock.Anything, mock.Anything).Return(nil)

	err := newSyncService(db, repo, fakeERP{buildings: []erp.ERPBuilding{broken, fine}, acquisitions: acquisitions}).
		SyncFromERP(context.Background())

	assert.NoError(t, err, "a per-building failure is logged, not returned")
	repo.AssertExpectations(t)
	assert.NoError(t, sqlMock.ExpectationsWereMet())
}

// Without acquisitions every building_status would be blanked, so the run stops
// before writing anything.
func TestSyncFromERP_StopsWhenAcquisitionsCannotBeFetched(t *testing.T) {
	db, sqlMock := testutil.NewMockDB(t)
	repo := &mocks.MockRepositoryBuilding{}

	err := newSyncService(db, repo, fakeERP{
		buildings:       []erp.ERPBuilding{tower("BLDG-1", "Menara Satu")},
		acquisitionsErr: errors.New("ERP API returned status 502"),
	}).SyncFromERP(context.Background())

	assert.Error(t, err)
	repo.AssertNotCalled(t, "FindByExternalId", mock.Anything, mock.Anything, mock.Anything)
	assert.NoError(t, sqlMock.ExpectationsWereMet())
}

func TestSyncFromERP_StopsWhenBuildingsCannotBeFetched(t *testing.T) {
	db, sqlMock := testutil.NewMockDB(t)
	repo := &mocks.MockRepositoryBuilding{}

	err := newSyncService(db, repo, fakeERP{buildingsErr: errors.New("timeout")}).SyncFromERP(context.Background())

	assert.Error(t, err)
	assert.NoError(t, sqlMock.ExpectationsWereMet())
}
