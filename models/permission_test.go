package models_test

import (
	"sort"
	"strings"
	"testing"

	"github.com/malikabdulaziz/tmn-backend/models"
	"github.com/stretchr/testify/assert"
)

// TestPermissions_EveryEntryGrantsSomething catches an entry left empty by a bad
// merge, which would silently lock everyone out of that area.
func TestPermissions_EveryEntryGrantsSomething(t *testing.T) {
	for permission, roles := range models.Permissions {
		assert.NotEmpty(t, roles, "%q grants no roles", permission)

		for _, role := range roles {
			assert.True(t, models.IsValidRole(role),
				"%q lists %q, which is not a valid role", permission, role)
		}
	}
}

// TestPermissions_NamingConvention keeps the keys parseable and consistent, since
// the frontend receives them as opaque strings.
func TestPermissions_NamingConvention(t *testing.T) {
	// .publish exists because publishing a rate card is a different act from editing
	// one: it changes what every future quotation is priced against.
	// .approve exists because acting on an approval is not editing: it is restricted
	// to the approver roles and excludes admin.
	// .finance exists because seeing a project is not the same act as seeing what TMN
	// pays for it. It is the first permission that gates COLUMNS rather than a route:
	// building_projects holds the name and status everyone reads in the same row as
	// the landlord rental only finance may read.
	// .admin exists because administering quotations as a whole (every pipeline, any
	// owner, any brand) is not a write to one record: the service checks it in place
	// of a role.
	allowedSuffixes := []string{".view", ".manage", ".screen", ".publish", ".approve", ".finance", ".admin"}

	for permission := range models.Permissions {
		matched := false
		for _, suffix := range allowedSuffixes {
			if strings.HasSuffix(permission, suffix) {
				matched = true
				break
			}
		}
		assert.True(t, matched, "%q does not end in .view, .manage or .screen", permission)
	}
}

// Writes are admin-only apart from the exceptions below. If that ever stops being
// true this test should be updated deliberately, not deleted.
func TestPermissions_WritesAreAdminOnly(t *testing.T) {
	exceptions := map[string]bool{
		// Saved polygons are a map working tool, not master data.
		models.PermissionSavedPolygonsManage: true,

		// The commercial master data a salesperson maintains to raise a quotation:
		// the advertiser, its brands, the packages sold and what a building costs.
		// Admin-only meant a salesperson had to ask someone else to add a customer
		// before they could quote for it, and nobody but admin could see an Import
		// button. Note this also grants DELETE on these four -- the same permission
		// gates create, update, delete and import. Submitted quotations are
		// unaffected either way because they snapshot the name and price they were
		// raised with.
		models.PermissionCustomersManage:      true,
		models.PermissionBrandsManage:         true,
		models.PermissionSalesPackagesManage:  true,
		models.PermissionBuildingPricesManage: true,

		// Quotations are open to every role because the SERVICE scopes them per
		// user: a salesperson only ever sees and edits their own, and an approver
		// only their queue. Gating the endpoint by role instead would stop
		// approvers reading the quotations they have to decide on.
		models.PermissionQuotationsManage: true,
	}

	for permission, roles := range models.Permissions {
		isWrite := strings.HasSuffix(permission, ".manage") || strings.HasSuffix(permission, ".publish")
		if !isWrite || exceptions[permission] {
			continue
		}

		// Mapping user writes the mapping data that every account could write before
		// the quotation release (2026-12-01).
		if mappingAdministration[permission] {
			assert.Equal(t, []string{models.RoleAdmin, models.RoleMappingUser}, roles,
				"%q should be admin and mapping user only", permission)
			continue
		}

		// Sales admin manages user accounts too (2026-12-02).
		if userAdministration[permission] {
			assert.Equal(t, []string{models.RoleAdmin, models.RoleSalesAdmin}, roles,
				"%q should be admin and sales admin only", permission)
			continue
		}

		// Sales admin is admin for the quotation side (2026-11-11).
		if quotationAdministration[permission] {
			assert.Equal(t, []string{models.RoleAdmin, models.RoleSalesAdmin}, roles,
				"%q should be admin and sales admin only", permission)
			continue
		}

		assert.Equal(t, []string{models.RoleAdmin}, roles,
			"%q should be admin-only", permission)
	}
}

// mappingAdministration is every admin-only write that mapping user also holds.
var mappingAdministration = map[string]bool{
	models.PermissionBuildingsManage:            true,
	models.PermissionPOIsManage:                 true,
	models.PermissionBuildingRestrictionsManage: true,
	models.PermissionMasterDataManage:           true,
}

// userAdministration is user account management, which sales admin holds with the
// same reach as admin since 2026-12-02.
var userAdministration = map[string]bool{
	models.PermissionUsersManage: true,
}

// quotationAdministration is every admin-only write that sales admin also holds.
var quotationAdministration = map[string]bool{
	models.PermissionSalesAssignmentsManage: true,
	models.PermissionIndustriesManage:       true,
	models.PermissionRateCardsManage:        true,
	models.PermissionRateCardsPublish:       true,
	// The master Terms & Conditions (2026-12-23).
	models.PermissionQuotationTermsManage: true,
}

// Sales admin is admin for everything quotation-related, short of approving, and
// outside quotations holds only what sales does, plus user account management
// (2026-12-02, TestSalesAdminManagesUsers).
func TestSalesAdminAdministersQuotations(t *testing.T) {
	for _, permission := range []string{
		models.PermissionQuotationsAdmin,
		models.PermissionQuotationTermsManage,
		models.PermissionQuotationsView,
		models.PermissionQuotationsManage,
		models.PermissionSalesAssignmentsManage,
		models.PermissionCustomersManage,
		models.PermissionBrandsManage,
		models.PermissionSalesPackagesManage,
		models.PermissionBuildingPricesManage,
		models.PermissionRateCardsManage,
		models.PermissionRateCardsPublish,
		models.PermissionAdvertiserScreen,
		models.PermissionIndustriesManage,
	} {
		assert.True(t, models.RoleCan(models.RoleSalesAdmin, permission), "sales admin should hold %q", permission)
	}

	for _, permission := range []string{
		models.PermissionQuotationsApprove,
		models.PermissionBuildingsManage,
		models.PermissionBuildingProjectsManage,
		models.PermissionBuildingProjectsFinance,
		models.PermissionPOIsManage,
		models.PermissionMasterDataManage,
		models.PermissionMasterDataScreen,
	} {
		assert.False(t, models.RoleCan(models.RoleSalesAdmin, permission), "sales admin should NOT hold %q", permission)
	}
}

// Only admin and sales admin administer quotations; approvers and sales do not.
func TestQuotationsAdminIsAdminAndSalesAdminOnly(t *testing.T) {
	assert.Equal(t, []string{models.RoleAdmin, models.RoleSalesAdmin}, models.Permissions[models.PermissionQuotationsAdmin])
}

// Sales maintains the commercial master data it needs to raise a quotation. This
// pins the grant so it cannot be dropped by accident -- the four moved together and
// are only useful together.
func TestSalesManagesCommercialMasterData(t *testing.T) {
	for _, permission := range []string{
		models.PermissionCustomersManage,
		models.PermissionBrandsManage,
		models.PermissionSalesPackagesManage,
		models.PermissionBuildingPricesManage,
	} {
		assert.True(t, models.RoleCan(models.RoleSales, permission),
			"sales should hold %q", permission)
	}
}

// The industry list is maintained, not self-served (2026-11-27): a seller picks an
// industry but cannot add one, so a misspelling cannot reach the list.
func TestSalesPicksButDoesNotMaintainIndustries(t *testing.T) {
	assert.True(t, models.RoleCan(models.RoleSales, models.PermissionCustomersView))
	assert.False(t, models.RoleCan(models.RoleSales, models.PermissionIndustriesManage))
}

// Everything sales must NOT gain from that change: the map, the building records
// themselves and their landlord contracts stay with admin.
func TestSalesDoesNotManageOperationalData(t *testing.T) {
	for _, permission := range []string{
		models.PermissionBuildingsManage,
		models.PermissionBuildingProjectsManage,
		models.PermissionPOIsManage,
	} {
		assert.False(t, models.RoleCan(models.RoleSales, permission),
			"sales should NOT hold %q", permission)
	}
}

func TestRoleCan(t *testing.T) {
	tests := []struct {
		name       string
		role       string
		permission string
		expected   bool
	}{
		{"admin can manage pois", models.RoleAdmin, models.PermissionPOIsManage, true},
		{"sales cannot manage pois", models.RoleSales, models.PermissionPOIsManage, false},
		{"sales can view pois", models.RoleSales, models.PermissionPOIsView, true},
		{"ceo can view the mapping page", models.RoleCEO, models.PermissionMappingView, true},

		// Deliberate: the mapping page's polygon tool is open to everyone.
		{"sales can manage saved polygons", models.RoleSales, models.PermissionSavedPolygonsManage, true},

		// Deliberate: master data reads stay open so the mapping page works,
		// while the management screens do not.
		{"sales can view master data", models.RoleSales, models.PermissionMasterDataView, true},
		{"sales cannot open the master data screens", models.RoleSales, models.PermissionMasterDataScreen, false},

		{"sales cannot view users", models.RoleSales, models.PermissionUsersView, false},
		{"admin can view users", models.RoleAdmin, models.PermissionUsersView, true},

		// Landlord cost is gated apart from the project itself: everyone may read a
		// project, only finance roles may read what TMN pays for it.
		{"sales can view a building project", models.RoleSales, models.PermissionBuildingProjectsView, true},
		{"sales cannot see project finance", models.RoleSales, models.PermissionBuildingProjectsFinance, false},
		{"head of sales cannot see project finance", models.RoleHeadOfSales, models.PermissionBuildingProjectsFinance, false},
		{"business control can see project finance", models.RoleHeadOfBusinessControl, models.PermissionBuildingProjectsFinance, true},
		{"ceo can see project finance", models.RoleCEO, models.PermissionBuildingProjectsFinance, true},
		{"admin can see project finance", models.RoleAdmin, models.PermissionBuildingProjectsFinance, true},

		{"empty role holds nothing", "", models.PermissionPOIsView, false},
		{"unknown role holds nothing", "wizard", models.PermissionPOIsView, false},
		{"unknown permission is never held", models.RoleAdmin, "nonsense.manage", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, models.RoleCan(tt.role, tt.permission))
		})
	}
}

func TestIsValidPermission(t *testing.T) {
	assert.True(t, models.IsValidPermission(models.PermissionBuildingsManage))
	assert.False(t, models.IsValidPermission("buildings.destroy"))
	assert.False(t, models.IsValidPermission(""))
}

func TestPermissionsForRole(t *testing.T) {
	// Admin holds everything except approval. Approval authority follows the sales
	// hierarchy, not system administration -- the same reason admin is excluded from
	// ApproverRoles.
	t.Run("admin holds everything except approval", func(t *testing.T) {
		held := models.PermissionsForRole(models.RoleAdmin)

		assert.Len(t, held, len(models.Permissions)-1)
		assert.NotContains(t, held, models.PermissionQuotationsApprove)
	})

	t.Run("only the approver roles may approve", func(t *testing.T) {
		for _, role := range []string{models.RoleHeadOfSales, models.RoleHeadOfBusinessControl, models.RoleCEO} {
			assert.True(t, models.RoleCan(role, models.PermissionQuotationsApprove), role)
		}

		assert.False(t, models.RoleCan(models.RoleAdmin, models.PermissionQuotationsApprove))
		assert.False(t, models.RoleCan(models.RoleSales, models.PermissionQuotationsApprove))
	})

	t.Run("is sorted, so the API response is stable", func(t *testing.T) {
		held := models.PermissionsForRole(models.RoleSales)

		assert.True(t, sort.StringsAreSorted(held))
	})

	t.Run("sales holds reads but no writes", func(t *testing.T) {
		held := models.PermissionsForRole(models.RoleSales)

		assert.Contains(t, held, models.PermissionBuildingsView)
		assert.Contains(t, held, models.PermissionMappingView)
		assert.Contains(t, held, models.PermissionSavedPolygonsManage)

		assert.NotContains(t, held, models.PermissionBuildingsManage)
		assert.NotContains(t, held, models.PermissionUsersView)
		assert.NotContains(t, held, models.PermissionMasterDataScreen)
	})

	t.Run("an unrecognised role holds nothing", func(t *testing.T) {
		assert.Empty(t, models.PermissionsForRole("wizard"))
		assert.Empty(t, models.PermissionsForRole(""))
	})

	t.Run("every staff role can read the mapping page", func(t *testing.T) {
		for _, role := range models.StaffRoles {
			assert.Contains(t, models.PermissionsForRole(role), models.PermissionMappingView)
		}
	})

	// A freelancer has no access at all (2026-11-15): a sales admin enters their
	// quotations for them.
	t.Run("freelance holds nothing", func(t *testing.T) {
		assert.Empty(t, models.PermissionsForRole(models.RoleFreelance))
		for permission := range models.Permissions {
			assert.False(t, models.RoleCan(models.RoleFreelance, permission), permission)
		}
	})
}

// Mapping user (2026-12-01) keeps the mapping application an existing production
// account could use before the quotation release, and nothing of the quotation side
// or user administration.
func TestMappingUserRunsTheMappingSideOnly(t *testing.T) {
	for _, permission := range []string{
		models.PermissionDashboardView,
		models.PermissionMappingView,
		models.PermissionBuildingsView,
		models.PermissionBuildingsManage,
		models.PermissionPOIsView,
		models.PermissionPOIsManage,
		models.PermissionBuildingRestrictionsView,
		models.PermissionBuildingRestrictionsManage,
		models.PermissionBuildingRestrictionsScreen,
		models.PermissionSavedPolygonsView,
		models.PermissionSavedPolygonsManage,
		models.PermissionMasterDataView,
		models.PermissionMasterDataManage,
		models.PermissionMasterDataScreen,
		models.PermissionSalesPackagesView,
		models.PermissionSalesPackagesManage,
		models.PermissionBuildingProjectsView,
	} {
		assert.True(t, models.RoleCan(models.RoleMappingUser, permission), "mapping user should hold %q", permission)
	}

	for _, permission := range []string{
		models.PermissionQuotationsView,
		models.PermissionQuotationsManage,
		models.PermissionQuotationsApprove,
		models.PermissionQuotationsAdmin,
		models.PermissionCustomersView,
		models.PermissionCustomersManage,
		models.PermissionBrandsView,
		models.PermissionBrandsManage,
		models.PermissionIndustriesManage,
		models.PermissionSalesAssignmentsView,
		models.PermissionSalesAssignmentsManage,
		models.PermissionRateCardsView,
		models.PermissionRateCardsManage,
		models.PermissionRateCardsPublish,
		models.PermissionBuildingPricesView,
		models.PermissionBuildingPricesManage,
		models.PermissionAdvertiserScreen,
		models.PermissionBuildingProjectsManage,
		models.PermissionBuildingProjectsFinance,
		models.PermissionUsersView,
		models.PermissionUsersManage,
	} {
		assert.False(t, models.RoleCan(models.RoleMappingUser, permission), "mapping user should NOT hold %q", permission)
	}
}

// Catches a future quotation permission granted to MappingRoles by mistake, where
// StaffRoles was meant: no "quotations.*" key may reach mapping user.
func TestMappingUserHoldsNoQuotationPermission(t *testing.T) {
	for _, permission := range models.PermissionsForRole(models.RoleMappingUser) {
		assert.False(t, strings.HasPrefix(permission, "quotations."), "mapping user holds %q", permission)
	}
}

// Sales admin manages user accounts like admin (2026-12-02): the Users screen, create,
// edit, delete, and approvers' signatures, which /users/:id/signature gates with
// users.manage. Approving stays out of reach of the role itself.
func TestSalesAdminManagesUsers(t *testing.T) {
	assert.Equal(t, []string{models.RoleAdmin, models.RoleSalesAdmin}, models.Permissions[models.PermissionUsersView])
	assert.Equal(t, []string{models.RoleAdmin, models.RoleSalesAdmin}, models.Permissions[models.PermissionUsersManage])

	for _, role := range []string{
		models.RoleSales,
		models.RoleHeadOfSales,
		models.RoleHeadOfBusinessControl,
		models.RoleCEO,
		models.RoleMappingUser,
		models.RoleFreelance,
	} {
		assert.False(t, models.RoleCan(role, models.PermissionUsersView), "%s should not see users", role)
		assert.False(t, models.RoleCan(role, models.PermissionUsersManage), "%s should not manage users", role)
	}

	assert.False(t, models.RoleCan(models.RoleSalesAdmin, models.PermissionQuotationsApprove))
}
