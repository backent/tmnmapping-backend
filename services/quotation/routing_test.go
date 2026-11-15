package quotation_test

import (
	"testing"

	"github.com/malikabdulaziz/tmn-backend/models"
	"github.com/malikabdulaziz/tmn-backend/services/quotation"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// stubDirectory answers "who holds this role" from a fixed map.
type stubDirectory struct {
	byRole map[string][]models.User
	err    error
}

func (s stubDirectory) FindUsersByRole(role string) ([]models.User, error) {
	if s.err != nil {
		return nil, s.err
	}

	return s.byRole[role], nil
}

// A full directory: one person per approver role, which is the model chosen for
// Phase 3.
func fullDirectory() stubDirectory {
	return stubDirectory{byRole: map[string][]models.User{
		models.RoleHeadOfSales:           {{Id: 10, Username: "ayu", Role: models.RoleHeadOfSales}},
		models.RoleHeadOfBusinessControl: {{Id: 20, Username: "april", Role: models.RoleHeadOfBusinessControl}},
		models.RoleCEO:                   {{Id: 30, Username: "thomas", Role: models.RoleCEO}},
	}}
}

func TestGetDiscountBand_Boundaries(t *testing.T) {
	th := quotation.DefaultThresholds()
	require.Equal(t, float64(65), th.Standard)
	require.Equal(t, float64(70), th.Executive)

	tests := []struct {
		discount float64
		band     string
	}{
		{0, quotation.BandStandard},
		{64.99, quotation.BandStandard},
		{65, quotation.BandStandard},    // inclusive upper bound
		{65.01, quotation.BandElevated}, // just over
		{69.99, quotation.BandElevated}, // just under the CEO
		{70, quotation.BandExecutive},   // the CEO from 70%, inclusive (2026-11-11)
		{75, quotation.BandExecutive},   // was Business Control before 2026-11-11
		{100, quotation.BandExecutive},
	}

	for _, tt := range tests {
		t.Run("", func(t *testing.T) {
			assert.Equal(t, tt.band, th.GetDiscountBand(tt.discount), "discount %.2f%%", tt.discount)
		})
	}
}

func TestResolveApprovalRoute_RoutesByBand(t *testing.T) {
	th := quotation.DefaultThresholds()
	dir := fullDirectory()

	tests := []struct {
		discount float64
		role     string
		approver int
		status   string
	}{
		{50, models.RoleHeadOfSales, 10, quotation.StatusPendingManager},
		{65, models.RoleHeadOfSales, 10, quotation.StatusPendingManager},
		{67.5, models.RoleHeadOfBusinessControl, 20, quotation.StatusPendingBusinessControl},
		{69.99, models.RoleHeadOfBusinessControl, 20, quotation.StatusPendingBusinessControl},
		// The CEO from 70%, inclusive (2026-11-11; it was above 75%).
		{70, models.RoleCEO, 30, quotation.StatusPendingCEO},
		{75, models.RoleCEO, 30, quotation.StatusPendingCEO},
		{80, models.RoleCEO, 30, quotation.StatusPendingCEO},
	}

	for _, tt := range tests {
		t.Run("", func(t *testing.T) {
			route, err := quotation.ResolveApprovalRoute(tt.discount, 999, models.RoleSales, th, dir)
			require.NoError(t, err)
			assert.Equal(t, tt.role, route.ApproverRole)
			assert.Equal(t, tt.approver, route.ApproverId)
			assert.Equal(t, tt.status, route.Status)
			assert.Empty(t, route.EscalatedFrom)
		})
	}
}

// The real quotation carries a 65% customer discount and a 70.44% effective rate.
// Routing must use 65% and go to Head of Sales -- the effective figure is analytics.
func TestResolveApprovalRoute_UsesTheCustomerDiscountNotTheEffectiveOne(t *testing.T) {
	th := quotation.DefaultThresholds()

	onCustomerDiscount, err := quotation.ResolveApprovalRoute(65, 999, models.RoleSales, th, fullDirectory())
	require.NoError(t, err)
	assert.Equal(t, models.RoleHeadOfSales, onCustomerDiscount.ApproverRole)

	// Had it routed on the effective 70.44%, it would have gone to the CEO instead
	// (Business Control before the CEO threshold moved to 70% on 2026-11-11).
	onEffective, err := quotation.ResolveApprovalRoute(70.44, 999, models.RoleSales, th, fullDirectory())
	require.NoError(t, err)
	assert.Equal(t, models.RoleCEO, onEffective.ApproverRole)
	assert.NotEqual(t, onCustomerDiscount.ApproverRole, onEffective.ApproverRole,
		"the two figures route differently, which is why only one of them may be used")
}

// Owners outside sales skip Head of Sales (2026-11-15): Business Control below the
// executive threshold, the CEO from it. Any role but sales, sales admin included.
func TestResolveApprovalRoute_ExecutiveTrackSkipsHeadOfSales(t *testing.T) {
	th := quotation.DefaultThresholds()

	tests := []struct {
		ownerRole string
		discount  float64
		role      string
		approver  int
		status    string
	}{
		{models.RoleAdmin, 10, models.RoleHeadOfBusinessControl, 20, quotation.StatusPendingBusinessControl},
		{models.RoleAdmin, 65, models.RoleHeadOfBusinessControl, 20, quotation.StatusPendingBusinessControl},
		{models.RoleAdmin, 69.99, models.RoleHeadOfBusinessControl, 20, quotation.StatusPendingBusinessControl},
		{models.RoleAdmin, 70, models.RoleCEO, 30, quotation.StatusPendingCEO},
		{"some_future_role", 40, models.RoleHeadOfBusinessControl, 20, quotation.StatusPendingBusinessControl},
	}

	for _, tt := range tests {
		t.Run(tt.ownerRole, func(t *testing.T) {
			route, err := quotation.ResolveApprovalRoute(tt.discount, 999, tt.ownerRole, th, fullDirectory())
			require.NoError(t, err)
			assert.Equal(t, quotation.TrackExecutive, route.Track)
			assert.Equal(t, tt.role, route.ApproverRole)
			assert.Equal(t, tt.approver, route.ApproverId)
			assert.Equal(t, tt.status, route.Status)
			assert.False(t, route.AutoApproved)
		})
	}
}

// Only sales owners keep the three levels. A sales admin owner skips Head of Sales.
func TestResolveApprovalRoute_SalesTrack(t *testing.T) {
	route, err := quotation.ResolveApprovalRoute(50, 999, models.RoleSales, quotation.DefaultThresholds(), fullDirectory())
	require.NoError(t, err)
	assert.Equal(t, quotation.TrackSales, route.Track)
	assert.Equal(t, models.RoleHeadOfSales, route.ApproverRole)

	route, err = quotation.ResolveApprovalRoute(50, 999, models.RoleSalesAdmin, quotation.DefaultThresholds(), fullDirectory())
	require.NoError(t, err)
	assert.Equal(t, quotation.TrackExecutive, route.Track)
	assert.Equal(t, models.RoleHeadOfBusinessControl, route.ApproverRole)
}

func TestTrackForOwnerRole(t *testing.T) {
	assert.Equal(t, quotation.TrackSales, quotation.TrackForOwnerRole(models.RoleSales))
	for _, role := range []string{models.RoleFreelance, models.RoleSalesAdmin, models.RoleAdmin, models.RoleHeadOfSales, models.RoleHeadOfBusinessControl, models.RoleCEO, "anything"} {
		assert.Equal(t, quotation.TrackExecutive, quotation.TrackForOwnerRole(role), role)
	}
}

// A Head of Sales owner is on the executive track, so goes straight to Business
// Control: nothing to escalate.
func TestResolveApprovalRoute_HeadOfSalesOwnerGoesToBusinessControl(t *testing.T) {
	route, err := quotation.ResolveApprovalRoute(50, 10, models.RoleHeadOfSales, quotation.DefaultThresholds(), fullDirectory())
	require.NoError(t, err)
	assert.Equal(t, models.RoleHeadOfBusinessControl, route.ApproverRole)
	assert.Equal(t, 20, route.ApproverId)
	assert.Empty(t, route.EscalatedFrom)
}

// "Ayu must never approve her own quotation." Business Control owns a 50% quotation:
// it escalates to the CEO.
func TestResolveApprovalRoute_EscalatesRatherThanSelfApprove(t *testing.T) {
	route, err := quotation.ResolveApprovalRoute(50, 20, models.RoleHeadOfBusinessControl, quotation.DefaultThresholds(), fullDirectory())
	require.NoError(t, err)
	assert.Equal(t, models.RoleCEO, route.ApproverRole)
	assert.Equal(t, 30, route.ApproverId)
	assert.Equal(t, quotation.StatusPendingCEO, route.Status)
	assert.Equal(t, models.RoleHeadOfBusinessControl, route.EscalatedFrom)
	assert.False(t, route.AutoApproved)
}

// Escalation chains: if the owner holds both lower roles' seats it keeps climbing.
func TestResolveApprovalRoute_EscalationChains(t *testing.T) {
	dir := stubDirectory{byRole: map[string][]models.User{
		models.RoleHeadOfSales:           {{Id: 10}},
		models.RoleHeadOfBusinessControl: {{Id: 10}}, // same person holds both
		models.RoleCEO:                   {{Id: 30}},
	}}

	route, err := quotation.ResolveApprovalRoute(50, 10, models.RoleSales, quotation.DefaultThresholds(), dir)
	require.NoError(t, err)
	assert.Equal(t, models.RoleCEO, route.ApproverRole)
	assert.Equal(t, 30, route.ApproverId)
}

// The CEO is the top of the chain: their own quotation in the CEO's band is approved
// on submit, with the CEO as approver (2026-11-15; it used to be refused).
func TestResolveApprovalRoute_CeoOwnQuotationIsAutoApproved(t *testing.T) {
	route, err := quotation.ResolveApprovalRoute(90, 30, models.RoleCEO, quotation.DefaultThresholds(), fullDirectory())
	require.NoError(t, err)
	assert.True(t, route.AutoApproved)
	assert.Equal(t, quotation.StatusApproved, route.Status)
	assert.Equal(t, models.RoleCEO, route.ApproverRole)
	assert.Equal(t, 30, route.ApproverId)
}

// Below the CEO's band, the CEO's own quotation goes to Business Control like anyone's.
func TestResolveApprovalRoute_CeoOwnQuotationBelowTheirBandGoesToBusinessControl(t *testing.T) {
	route, err := quotation.ResolveApprovalRoute(50, 30, models.RoleCEO, quotation.DefaultThresholds(), fullDirectory())
	require.NoError(t, err)
	assert.False(t, route.AutoApproved)
	assert.Equal(t, models.RoleHeadOfBusinessControl, route.ApproverRole)
	assert.Equal(t, 20, route.ApproverId)
}

// Nobody holds the role: refuse at submit rather than create an unapprovable
// quotation. This is the state the system is in today, with every user an admin.
func TestResolveApprovalRoute_NoApproverForRole(t *testing.T) {
	empty := stubDirectory{byRole: map[string][]models.User{}}

	_, err := quotation.ResolveApprovalRoute(50, 999, models.RoleSales, quotation.DefaultThresholds(), empty)
	assert.ErrorIs(t, err, quotation.ErrNoApproverForRole)
}

// Two holders means the system would be guessing. Refuse loudly.
func TestResolveApprovalRoute_AmbiguousApprover(t *testing.T) {
	dir := stubDirectory{byRole: map[string][]models.User{
		models.RoleHeadOfSales: {{Id: 10}, {Id: 11}},
	}}

	_, err := quotation.ResolveApprovalRoute(50, 999, models.RoleSales, quotation.DefaultThresholds(), dir)
	assert.ErrorIs(t, err, quotation.ErrAmbiguousApproverForRole)
}

func TestResolveApprovalRoute_RejectsOutOfRangeDiscount(t *testing.T) {
	_, err := quotation.ResolveApprovalRoute(-1, 1, models.RoleSales, quotation.DefaultThresholds(), fullDirectory())
	assert.ErrorIs(t, err, quotation.ErrDiscountRange)

	_, err = quotation.ResolveApprovalRoute(101, 1, models.RoleSales, quotation.DefaultThresholds(), fullDirectory())
	assert.ErrorIs(t, err, quotation.ErrDiscountRange)
}

// Thresholds are commercial policy, not a system rule, so they are configurable.
func TestThresholds_AreConfigurable(t *testing.T) {
	custom := quotation.Thresholds{Standard: 50, Executive: 60}

	assert.Equal(t, quotation.BandStandard, custom.GetDiscountBand(50))
	assert.Equal(t, quotation.BandElevated, custom.GetDiscountBand(55))
	assert.Equal(t, quotation.BandExecutive, custom.GetDiscountBand(65),
		"65%% is standard under the default thresholds but executive under these")
}

func TestDefaultThresholds_ReadFromEnvironment(t *testing.T) {
	t.Setenv("QUOTATION_DISCOUNT_THRESHOLD_STANDARD", "55")
	t.Setenv("QUOTATION_DISCOUNT_THRESHOLD_EXECUTIVE", "80")

	th := quotation.DefaultThresholds()
	assert.Equal(t, float64(55), th.Standard)
	assert.Equal(t, float64(80), th.Executive)

	// The retired variable means nothing now: its meaning changed with its name.
	t.Setenv("QUOTATION_DISCOUNT_THRESHOLD_EXECUTIVE", "")
	t.Setenv("QUOTATION_DISCOUNT_THRESHOLD_ELEVATED", "75")
	assert.Equal(t, float64(70), quotation.DefaultThresholds().Executive)

	// A nonsense value falls back rather than silently routing everything to the CEO.
	t.Setenv("QUOTATION_DISCOUNT_THRESHOLD_STANDARD", "not-a-number")
	assert.Equal(t, float64(65), quotation.DefaultThresholds().Standard)
}
