package quotation_test

import (
	"encoding/json"
	"testing"

	webQuotation "github.com/malikabdulaziz/tmn-backend/web/quotation"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A side is a list of lines since 2026-11-27. The single object an older page sends
// still decodes, as a side of one line, so a browser mid-deploy can still save.
func TestSelectionLines_ReadsAListOfLines(t *testing.T) {
	var request webQuotation.CreateQuotationRequest
	require.NoError(t, json.Unmarshal([]byte(`{"placement":[
		{"mode":"package","sales_package_id":1,"weeks":4},
		{"mode":"package","sales_package_id":2,"weeks":2}]}`), &request))

	if assert.Len(t, request.Placement, 2) {
		assert.Equal(t, 1, request.Placement[0].SalesPackageId)
		assert.Equal(t, 2, request.Placement[1].SalesPackageId)
		assert.Equal(t, 2, request.Placement[1].Weeks)
	}
	assert.Empty(t, request.Bonus, "a missing side has no lines")
}

func TestSelectionLines_ReadsTheOldSingleObjectAsOneLine(t *testing.T) {
	var request webQuotation.CreateQuotationRequest
	require.NoError(t, json.Unmarshal([]byte(
		`{"placement":{"mode":"building","building_ids":[3,4],"weeks":4},"bonus":null}`), &request))

	if assert.Len(t, request.Placement, 1) {
		assert.Equal(t, []int{3, 4}, request.Placement[0].BuildingIds)
	}
	assert.Nil(t, request.Bonus, "null is no lines")
}

func TestSelectionLines_RefusesSomethingThatIsNeither(t *testing.T) {
	var request webQuotation.CreateQuotationRequest
	assert.Error(t, json.Unmarshal([]byte(`{"placement":"package"}`), &request))
}
