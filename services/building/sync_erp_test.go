package building

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/malikabdulaziz/tmn-backend/models"
	"github.com/malikabdulaziz/tmn-backend/services/erp"
	webBuilding "github.com/malikabdulaziz/tmn-backend/web/building"
)

func erpRecord() erp.ERPBuilding {
	return erp.ERPBuilding{
		BuildingId:          "BLDG-1",
		IrisCode:            "B000001",
		BuildingName:        "Menara Satu",
		BuildingProject:     "Kompleks Satu",
		AudienceActual:      1200,
		AudienceProjection:  3400,
		CbdArea:             "Sudirman",
		Subdistrict:         "Setiabudi",
		Citytown:            "Jakarta Selatan",
		Province:            "DKI Jakarta",
		GradeResource:       "Grade A",
		BuildingType:        "apartment",
		CompletionYear:      2015,
		Latitude:            -6.21,
		Longitude:           106.82,
		CompetitorPresence:  1,
		CompetitorExclusive: 0,
		FrontSidePhoto:      "/files/front.jpg",
	}
}

func TestApplyERPBuilding_WritesEveryERPColumn(t *testing.T) {
	building := applyERPBuilding(models.Building{}, erpRecord(), "BAST Signed")

	assert.Equal(t, "BLDG-1", building.ExternalBuildingId)
	assert.Equal(t, "B000001", building.IrisCode)
	assert.Equal(t, "Menara Satu", building.Name)
	assert.Equal(t, "Kompleks Satu", building.ProjectName)
	assert.Equal(t, 1200, building.Audience)
	assert.Equal(t, 3400, building.Impression, "ERP calls it audience_projection")
	assert.Equal(t, "Sudirman", building.CbdArea)
	assert.Equal(t, "Setiabudi", building.Subdistrict)
	assert.Equal(t, "Jakarta Selatan", building.Citytown)
	assert.Equal(t, "DKI Jakarta", building.Province)
	assert.Equal(t, "Grade A", building.GradeResource)
	assert.Equal(t, "Apartment", building.BuildingType, "canonicalised for the map's filter chips")
	assert.Equal(t, 2015, building.CompletionYear)
	assert.InDelta(t, -6.21, building.Latitude, 1e-9)
	assert.InDelta(t, 106.82, building.Longitude, 1e-9)
	assert.Equal(t, "BAST Signed", building.BuildingStatus, "from the latest acquisition")
	assert.True(t, building.CompetitorPresence)
	assert.True(t, building.CompetitorLocation, "kept equal to presence")
	assert.False(t, building.CompetitorExclusive)
	assert.Equal(t, "CoExist", building.LcdPresenceStatus)
	assert.Equal(t, []models.BuildingImage{{Name: "front", Path: "/files/front.jpg"}}, building.Images)
}

// The columns ERP does not hold belong to this application. A sync that blanked them
// would undo every edit made in the form within one cycle.
func TestApplyERPBuilding_KeepsTheColumnsERPDoesNotHold(t *testing.T) {
	stored := models.Building{
		Id:            42,
		Sellable:      "sell",
		Connectivity:  "online",
		ResourceType:  "LCD 42 inch",
		ProjectId:     7,
		ProjectIdIris: "PRJ-0007",
		CreatedAt:     "2026-01-01T00:00:00Z",
	}

	building := applyERPBuilding(stored, erpRecord(), "")

	assert.Equal(t, 42, building.Id)
	assert.Equal(t, "sell", building.Sellable)
	assert.Equal(t, "online", building.Connectivity)
	assert.Equal(t, "LCD 42 inch", building.ResourceType)
	assert.Equal(t, 7, building.ProjectId)
	assert.Equal(t, "PRJ-0007", building.ProjectIdIris)
	assert.Equal(t, "2026-01-01T00:00:00Z", building.CreatedAt)
}

// ERP holds 0 for a building nobody has placed. Writing it would take a building that
// is on the map off it.
func TestApplyERPBuilding_ZeroCoordinatesDoNotMoveABuilding(t *testing.T) {
	stored := models.Building{Latitude: -6.3, Longitude: 106.9}
	record := erpRecord()
	record.Latitude, record.Longitude = 0, 0

	building := applyERPBuilding(stored, record, "")

	assert.InDelta(t, -6.3, building.Latitude, 1e-9)
	assert.InDelta(t, 106.9, building.Longitude, 1e-9)
}

func TestApplyERPBuilding_NoAcquisitionClearsTheStatus(t *testing.T) {
	building := applyERPBuilding(models.Building{BuildingStatus: "Surveyed"}, erpRecord(), "")

	assert.Equal(t, "", building.BuildingStatus, "ERP is the source: no acquisition, no status")
	assert.Equal(t, "Competitor", building.LcdPresenceStatus)
}

func TestApplyERPBuilding_DerivesLcdPresence(t *testing.T) {
	cases := []struct {
		name      string
		status    string
		presence  int
		exclusive int
		want      string
	}{
		{"BAST signed, alone", "BAST Signed", 0, 0, "TMN"},
		{"BAST signed, competitor present", "BAST Signed", 1, 0, "CoExist"},
		{"BAST signed and exclusive contradicts", "BAST Signed", 0, 1, ""},
		{"status ERP added recently, competitor present", "Contract Signed", 1, 0, "Competitor"},
		{"status ERP added recently, alone", "Planned", 0, 0, "Opportunity"},
		{"no status", "", 0, 0, "Opportunity"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			record := erpRecord()
			record.CompetitorPresence, record.CompetitorExclusive = c.presence, c.exclusive

			assert.Equal(t, c.want, applyERPBuilding(models.Building{}, record, c.status).LcdPresenceStatus)
		})
	}
}

// Every column the sync writes must be one the change log records, or an ERP change
// would land without a trace in the building's history.
func TestApplyERPBuilding_EveryWrittenColumnIsTracked(t *testing.T) {
	values := fieldValues(applyERPBuilding(models.Building{}, erpRecord(), "BAST Signed"))

	for _, field := range []string{
		"external_building_id", "iris_code", "name", "project_name", "latitude",
		"longitude", "subdistrict", "citytown", "province", "cbd_area",
		"building_type", "grade_resource", "completion_year", "building_status",
		"competitor_presence", "audience", "impression",
	} {
		assert.NotEmpty(t, values[field], "%q is written by the sync but not tracked", field)
	}
}

func TestLatestWorkflowStates_NewestAcquisitionWins(t *testing.T) {
	states := latestWorkflowStates([]erp.ERPAcquisition{
		{BuildingProject: "Kompleks Satu", WorkflowState: "Surveyed", Modified: "2026-01-10 09:00:00.000000"},
		{BuildingProject: "Kompleks Satu", WorkflowState: "BAST Signed", Modified: "2026-12-18 16:23:37.504011"},
		{BuildingProject: "Kompleks Satu", WorkflowState: "Planning", Modified: "2026-06-01 12:00:00"},
		{BuildingProject: "Kompleks Dua", WorkflowState: "Cancelled", Modified: "2025-11-01 08:00:00.1"},
	})

	assert.Equal(t, map[string]string{"Kompleks Satu": "BAST Signed", "Kompleks Dua": "Cancelled"}, states)
}

func TestLatestWorkflowStates_UnreadableDateCountsAsOlder(t *testing.T) {
	states := latestWorkflowStates([]erp.ERPAcquisition{
		{BuildingProject: "P", WorkflowState: "Broken", Modified: "not a date"},
		{BuildingProject: "P", WorkflowState: "Surveyed", Modified: "2020-01-01 00:00:00"},
	})

	assert.Equal(t, "Surveyed", states["P"])
}

func TestLatestWorkflowStates_TrimsAndSkipsBlankProjects(t *testing.T) {
	states := latestWorkflowStates([]erp.ERPAcquisition{
		{BuildingProject: "  P\t", WorkflowState: " BAST Signed ", Modified: "2026-01-01 00:00:00"},
		{BuildingProject: "   ", WorkflowState: "Surveyed", Modified: "2026-02-01 00:00:00"},
	})

	assert.Equal(t, map[string]string{"P": "BAST Signed"}, states)
}

// The form edits the project link and three local columns. Anything else in the
// stored row is the ERP sync's and must come through a save untouched.
func TestApplySaveRequest_ChangesOnlyTheLocalColumns(t *testing.T) {
	stored := applyERPBuilding(models.Building{Id: 9, Sellable: "not_sell"}, erpRecord(), "BAST Signed")

	saved := applySaveRequest(stored, webBuilding.SaveBuildingRequest{
		Sellable: " sell ", Connectivity: "manual", ResourceType: " LCD ",
	})

	assert.Equal(t, "sell", saved.Sellable)
	assert.Equal(t, "manual", saved.Connectivity)
	assert.Equal(t, "LCD", saved.ResourceType)

	saved.Sellable, saved.Connectivity, saved.ResourceType = stored.Sellable, stored.Connectivity, stored.ResourceType
	assert.Equal(t, stored, saved, "every other column is carried over as stored")
}
