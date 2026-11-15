package quotation_test

import (
	"testing"

	"github.com/malikabdulaziz/tmn-backend/services/quotation"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A stored price -- a building's or a package's -- buys one base unit: 15 seconds,
// 60 or 90 spots a day (both at the base rate since 2026-11-15; it was 180), one
// week. Everything here is about what happens when a campaign asks for more.

func TestAllowedValuesAreTheBaseUnitAndItsMultiples(t *testing.T) {
	assert.Equal(t, []int{15, 30, 45, 60, 75}, quotation.AllowedTvcDurations())
	// 60 × 1..5 and 90 × 1..5, each value once.
	assert.Equal(t, []int{60, 90, 120, 180, 240, 270, 300, 360, 450}, quotation.AllowedSpots())
	assert.Equal(t, []int{60, 90}, quotation.SpotsBases)
}

func TestUnitMultiplier(t *testing.T) {
	tests := []struct {
		name     string
		value    int
		base     int
		expected int
		ok       bool
	}{
		{"the base unit itself", 15, 15, 1, true},
		{"double", 30, 15, 2, true},
		{"the cap", 75, 15, 5, true},
		{"spots base 60", 60, 60, 1, true},
		{"spots base 90 at the cap", 450, 90, 5, true},

		// There is no defensible price for 20 seconds when the rate card sells 15.
		{"not a whole multiple", 20, 15, 0, false},
		{"below the base", 10, 15, 0, false},
		{"beyond the cap", 90, 15, 0, false},
		{"zero", 0, 15, 0, false},
		{"negative", -15, 15, 0, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			multiplier, ok := quotation.UnitMultiplier(tt.value, tt.base)

			assert.Equal(t, tt.ok, ok)
			assert.Equal(t, tt.expected, multiplier)
		})
	}
}

// The rule the business asked for (2026-11-15): 60 and 90 spots both cost the base
// rate, and a higher frequency multiplies by the base the seller picked.
func TestSelectionGross_MultipliesEveryCampaignDimension(t *testing.T) {
	const rate = 1_000_000

	tests := []struct {
		name     string
		weeks    int
		duration int
		spots    int
		base     int
		expected int64
	}{
		{"60 spots is the base rate", 1, 15, 60, 60, 1_000_000},
		{"90 spots is the base rate too", 1, 15, 90, 90, 1_000_000},
		{"four weeks", 4, 15, 90, 90, 4_000_000},
		{"120 is 60 × 2", 1, 15, 120, 60, 2_000_000},
		{"270 is 90 × 3", 1, 15, 270, 90, 3_000_000},
		{"180 on base 60 is × 3", 1, 15, 180, 60, 3_000_000},
		{"180 on base 90 is × 2", 1, 15, 180, 90, 2_000_000},
		{"double duration", 1, 30, 90, 90, 2_000_000},
		{"double both compounds to four", 1, 30, 180, 90, 4_000_000},
		{"everything at the cap", 4, 75, 450, 90, 100_000_000},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gross, err := quotation.SelectionGross(rate, tt.weeks, tt.duration, tt.spots, tt.base)

			require.NoError(t, err)
			assert.Equal(t, tt.expected, gross)
		})
	}
}

// The real template is a base-unit campaign: one base unit for four weeks.
func TestSelectionGross_LeavesTheRealTemplateUnchanged(t *testing.T) {
	gross, err := quotation.SelectionGross(380_000_000, 4, quotation.BaseTvcDurationSeconds, 90, 90)

	require.NoError(t, err)
	assert.Equal(t, int64(1_520_000_000), gross, "Package A total gross on the signed document")
}

func TestSelectionGross_RefusesAnOffLadderCampaign(t *testing.T) {
	_, err := quotation.SelectionGross(1_000_000, 4, 20, 90, 90)
	assert.ErrorIs(t, err, quotation.ErrTvcDurationUnit)

	_, err = quotation.SelectionGross(1_000_000, 4, 15, 200, 60)
	assert.ErrorIs(t, err, quotation.ErrSpotsUnit)

	_, err = quotation.SelectionGross(1_000_000, 4, 15, 120, 90)
	assert.ErrorIs(t, err, quotation.ErrSpotsUnit, "120 is not a multiple of 90")

	_, err = quotation.SelectionGross(1_000_000, 4, 15, 360, 60)
	assert.ErrorIs(t, err, quotation.ErrSpotsUnit, "60 × 6 is beyond the cap")

	_, err = quotation.SelectionGross(1_000_000, 4, 90, 90, 90)
	assert.ErrorIs(t, err, quotation.ErrTvcDurationUnit, "beyond the 5x cap")

	// The old 180 base is never priced on again.
	_, err = quotation.SelectionGross(1_000_000, 4, 15, 180, quotation.LegacySpotsBase)
	assert.ErrorIs(t, err, quotation.ErrSpotsBase)
}

// An unpriced resource stays unpriced however long the campaign runs.
func TestSelectionGross_IsZeroWithoutARateOrWeeks(t *testing.T) {
	gross, err := quotation.SelectionGross(0, 4, 60, 360, 90)
	require.NoError(t, err)
	assert.Equal(t, int64(0), gross)

	gross, err = quotation.SelectionGross(1_000_000, 0, 60, 360, 90)
	require.NoError(t, err)
	assert.Equal(t, int64(0), gross)
}

// A value with no base given (an older client, or a selection stored before
// 2026-11-15) takes 90 where both bases reach it.
func TestInferSpotsBase(t *testing.T) {
	assert.Equal(t, 60, quotation.InferSpotsBase(60))
	assert.Equal(t, 60, quotation.InferSpotsBase(120))
	assert.Equal(t, 90, quotation.InferSpotsBase(90))
	assert.Equal(t, 90, quotation.InferSpotsBase(180), "180 becomes 90 × 2")
	assert.Equal(t, 90, quotation.InferSpotsBase(360))
	assert.Equal(t, 0, quotation.InferSpotsBase(540), "neither base reaches 540 within the cap")
	assert.Equal(t, 0, quotation.InferSpotsBase(100))
}

// A selection priced before 2026-11-15 still reads the multiplier it was priced with.
func TestSpotsMultiplier_ReadsTheLegacyBase(t *testing.T) {
	m, ok := quotation.SpotsMultiplier(180, quotation.LegacySpotsBase)
	assert.True(t, ok)
	assert.Equal(t, 1, m)

	m, ok = quotation.SpotsMultiplier(180, 60)
	assert.True(t, ok)
	assert.Equal(t, 3, m)

	_, ok = quotation.SpotsMultiplier(180, 45)
	assert.False(t, ok)
}

// The error names what the seller may choose, so the wizard can show it verbatim.
func TestUnitErrorsNameTheAllowedValues(t *testing.T) {
	assert.Contains(t, quotation.ErrTvcDurationUnit.Error(), "15 30 45 60 75")
	assert.Contains(t, quotation.ErrSpotsUnit.Error(), "60 90 120 180 240 270 300 360 450")
}
