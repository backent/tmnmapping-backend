package building

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/malikabdulaziz/tmn-backend/models"
	"github.com/malikabdulaziz/tmn-backend/services/erp"
)

func TestErpImages_DropsTheEmptyPaths(t *testing.T) {
	images := erpImages(erp.ERPBuilding{
		FrontSidePhoto: "/files/front.jpg",
		BackSidePhoto:  "",
		LeftSidePhoto:  "/files/left.jpg",
		RightSidePhoto: "",
	})

	assert.Equal(t, []models.BuildingImage{
		{Name: "front", Path: "/files/front.jpg"},
		{Name: "left", Path: "/files/left.jpg"},
	}, images)
}

func TestErpImages_NoPhotosIsAnEmptySliceNotNil(t *testing.T) {
	images := erpImages(erp.ERPBuilding{})

	assert.NotNil(t, images)
	assert.Empty(t, images)
}

// The sync runs on a timer against a table people now edit by hand. Writing a row
// whose photos have not moved would bump updated_at on all 3,747 buildings every run
// and make "when did this last change" meaningless.
func TestSameImages_OnlyWritesWhenThePhotosMoved(t *testing.T) {
	a := []models.BuildingImage{{Name: "front", Path: "/a.jpg"}, {Name: "back", Path: "/b.jpg"}}

	assert.True(t, sameImages(a, []models.BuildingImage{
		{Name: "front", Path: "/a.jpg"}, {Name: "back", Path: "/b.jpg"},
	}))

	assert.False(t, sameImages(a, []models.BuildingImage{
		{Name: "front", Path: "/CHANGED.jpg"}, {Name: "back", Path: "/b.jpg"},
	}), "a moved path is a change")

	assert.False(t, sameImages(a, []models.BuildingImage{{Name: "front", Path: "/a.jpg"}}),
		"a removed photo is a change")

	assert.True(t, sameImages(nil, []models.BuildingImage{}),
		"no photos either way is not a change")
}

// ERP holds more than one record for some building_ids. They are grouped, in ERP's
// order, so the sync can pick the one that matches the stored row.
func TestGroupERPBuildings_GathersRecordsPerId(t *testing.T) {
	groups, duplicates := groupERPBuildings([]erp.ERPBuilding{
		{BuildingId: "BLDG-1", BuildingName: "first"},
		{BuildingId: "BLDG-2", BuildingName: "other"},
		{BuildingId: "BLDG-1", BuildingName: "second"},
	})

	assert.Equal(t, 1, duplicates)
	assert.Len(t, groups, 2)
	assert.Equal(t, "first", groups[0][0].BuildingName, "ERP's order is kept")
	assert.Equal(t, "second", groups[0][1].BuildingName)
	assert.Equal(t, "BLDG-2", groups[1][0].BuildingId)
}

// Whitespace must not make one id look like two.
func TestGroupERPBuildings_MatchesOnTrimmedId(t *testing.T) {
	groups, duplicates := groupERPBuildings([]erp.ERPBuilding{
		{BuildingId: "BLDG-1"},
		{BuildingId: " BLDG-1 "},
	})

	assert.Equal(t, 1, duplicates)
	assert.Len(t, groups, 1)
}

// A record with no id cannot be matched to anything, so each stays on its own for
// the sync to skip, rather than every such record collapsing into one.
func TestGroupERPBuildings_KeepsUnidentifiedRecordsApart(t *testing.T) {
	groups, duplicates := groupERPBuildings([]erp.ERPBuilding{
		{BuildingId: ""}, {BuildingId: ""},
	})

	assert.Equal(t, 0, duplicates)
	assert.Len(t, groups, 2)
}

// The case found on 2026-12-21: one building_id holding two different towers.
var wismaAtlet = []erp.ERPBuilding{
	{BuildingId: "BLDG-2025-09-03423", BuildingName: "Wisma Atlet Kemayoran - Tower 1", IrisCode: "B000991"},
	{BuildingId: "BLDG-2025-09-03423", BuildingName: "Wisma Atlet Pademangan - Tower 1", IrisCode: "B000998"},
}

func TestPickERPRecord_FollowsTheStoredIrisCode(t *testing.T) {
	picked := pickERPRecord(wismaAtlet, models.Building{IrisCode: "B000998", Name: "anything"})

	assert.Equal(t, "Wisma Atlet Pademangan - Tower 1", picked.BuildingName,
		"the row stays the tower it is, not the one ERP lists first")
}

func TestPickERPRecord_FallsBackToTheName(t *testing.T) {
	picked := pickERPRecord(wismaAtlet, models.Building{Name: "Wisma Atlet Pademangan - Tower 1"})

	assert.Equal(t, "B000998", picked.IrisCode)
}

func TestPickERPRecord_OtherwiseTheFirst(t *testing.T) {
	assert.Equal(t, "B000991", pickERPRecord(wismaAtlet, models.Building{}).IrisCode)
	assert.Equal(t, "B000991", pickERPRecord(wismaAtlet, models.Building{IrisCode: "B999999"}).IrisCode)
}
