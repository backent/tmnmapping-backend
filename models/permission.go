package models

import "sort"

// Permission keys.
//
// This file is the single place that decides who may do what. Adding a feature
// means adding keys here and listing the roles that hold them — the role
// vocabulary and the route definitions stay untouched.
//
// Naming: "<area>.view" reads, "<area>.manage" writes.
const (
	PermissionDashboardView = "dashboard.view"

	PermissionBuildingsView   = "buildings.view"
	PermissionBuildingsManage = "buildings.manage"

	PermissionMappingView = "mapping.view"

	PermissionPOIsView   = "pois.view"
	PermissionPOIsManage = "pois.manage"

	PermissionSalesPackagesView   = "sales-packages.view"
	PermissionSalesPackagesManage = "sales-packages.manage"

	PermissionBuildingRestrictionsView   = "building-restrictions.view"
	PermissionBuildingRestrictionsManage = "building-restrictions.manage"

	PermissionSavedPolygonsView   = "saved-polygons.view"
	PermissionSavedPolygonsManage = "saved-polygons.manage"

	PermissionMasterDataView   = "master-data.view"
	PermissionMasterDataManage = "master-data.manage"

	PermissionUsersView   = "users.view"
	PermissionUsersManage = "users.manage"

	// Phase 1 advertiser master data. Sales need to read customers and brands to
	// raise a quotation; only admin maintains them.
	PermissionCustomersView   = "customers.view"
	PermissionCustomersManage = "customers.manage"

	// The industry list a customer is chosen against (2026-11-27). Reading it needs
	// customers.view; maintaining it is administered, so nobody can add a misspelled
	// industry while saving a customer.
	PermissionIndustriesManage = "industries.manage"

	PermissionBrandsView   = "brands.view"
	PermissionBrandsManage = "brands.manage"

	PermissionSalesAssignmentsView   = "sales-assignments.view"
	PermissionSalesAssignmentsManage = "sales-assignments.manage"

	// The rate card. Everyone reads it -- a quotation cannot be priced otherwise --
	// but only admin edits a draft, and publishing is its own permission because it
	// changes what every future quotation is priced against.
	PermissionRateCardsView    = "rate-cards.view"
	PermissionRateCardsManage  = "rate-cards.manage"
	PermissionRateCardsPublish = "rate-cards.publish"

	// Building prices: what one week on one building costs. Everyone reads them --
	// a quotation cannot be priced otherwise -- only admin edits. One price per
	// building, no versions and no publish step; see migration 021.
	PermissionBuildingPricesView   = "building-prices.view"
	PermissionBuildingPricesManage = "building-prices.manage"

	// Building projects: the landlord side of a building. Reads are open like the
	// other master data, writes are admin, but the contract money is its own
	// permission -- see the .finance note below.
	PermissionBuildingProjectsView   = "building-projects.view"
	PermissionBuildingProjectsManage = "building-projects.manage"

	// What TMN PAYS the landlord, as opposed to what an advertiser pays TMN. Every
	// other figure in this application is revenue; this is cost, and it sits in the
	// same row as the name and status that everyone needs to read. Splitting it out
	// is the only way to let sales see a project without seeing its rental.
	PermissionBuildingProjectsFinance = "building-projects.finance"

	// Quotations. Reading and writing are open to every role because the service
	// scopes them per user: a salesperson only ever sees their own pipeline, and an
	// approver only their queue. Restricting the endpoint by role instead would
	// stop approvers reading the quotations they must decide on.
	PermissionQuotationsView   = "quotations.view"
	PermissionQuotationsManage = "quotations.manage"

	// Acting on an approval is separate: only the three approver roles may.
	PermissionQuotationsApprove = "quotations.approve"

	// Administering quotations as a whole, as opposed to one's own pipeline: reading
	// every quotation, entering one for any sales owner, and quoting any brand whatever
	// its PIC. The quotation service checks it; the frontend reads it to offer the
	// sales owner picker. Approval is not part of it.
	PermissionQuotationsAdmin = "quotations.admin"

	// The master Terms & Conditions (2026-12-23): what a quotation starts from when
	// its brand has none. Everyone who reads brands reads it; admin and sales admin
	// edit it.
	PermissionQuotationTermsManage = "quotation-terms.manage"

	// Navigation-only permissions. No route enforces these; they decide which
	// sections the frontend shows. They live here so that the whole policy is
	// readable in one file, and so the frontend does not need a second copy of it.
	//
	// They exist because some screens are administration tooling even though the
	// data behind them is readable by everyone: the mapping page loads categories,
	// mother brands and restrictions for every role, so the reads must stay open
	// while the management screens stay hidden.
	PermissionMasterDataScreen           = "master-data.screen"
	PermissionBuildingRestrictionsScreen = "building-restrictions.screen"
	PermissionAdvertiserScreen           = "advertiser.screen"
)

// Permissions maps each permission to the roles that hold it.
//
// Every authenticated role can read; only admin can write. The deliberate exceptions
// are documented inline.
//
// The mapping side (map, dashboard, buildings, POIs, restrictions, saved polygons,
// master data, sales packages) is read by MappingRoles and also written by mapping
// user, which runs that side without the quotation side (2026-12-01). The quotation
// side is granted to StaffRoles, which mapping user is not part of.
var Permissions = map[string][]string{
	PermissionDashboardView: MappingRoles,

	PermissionBuildingsView:   MappingRoles,
	PermissionBuildingsManage: {RoleAdmin, RoleMappingUser},

	PermissionMappingView: MappingRoles,

	PermissionPOIsView:   MappingRoles,
	PermissionPOIsManage: {RoleAdmin, RoleMappingUser},

	PermissionSalesPackagesView:   MappingRoles,
	PermissionSalesPackagesManage: {RoleAdmin, RoleSalesAdmin, RoleSales, RoleMappingUser},

	PermissionBuildingRestrictionsView:   MappingRoles,
	PermissionBuildingRestrictionsManage: {RoleAdmin, RoleMappingUser},

	// Saved polygons are a working tool on the map, not master data, and the table
	// is not user-scoped. Restricting writes would break the mapping page for
	// every non-admin.
	PermissionSavedPolygonsView:   MappingRoles,
	PermissionSavedPolygonsManage: MappingRoles,

	PermissionMasterDataView:   MappingRoles,
	PermissionMasterDataManage: {RoleAdmin, RoleMappingUser},

	// Unlike the other list screens, /users has no mapping-page dependency forcing
	// its reads open, so it is administered end to end: admin, and since 2026-12-02
	// sales admin, with the same reach as admin (decided by the owner, knowing it).
	//
	// That reach is total. The user service limits nobody by the actor's role: only
	// changing one's own role, deleting oneself and removing the last admin are
	// refused. So sales admin can create admins, give any role (approvers included),
	// reset anyone's password -- and so sign in as an approver -- and replace any
	// approver's signature. Narrow it in services/user before relying on the
	// separation between entering quotations and approving them. See
	// docs/SALES_ADMIN_ROLE.md.
	PermissionUsersView:   {RoleAdmin, RoleSalesAdmin},
	PermissionUsersManage: {RoleAdmin, RoleSalesAdmin},

	PermissionCustomersView:   StaffRoles,
	PermissionCustomersManage: {RoleAdmin, RoleSalesAdmin, RoleSales},

	// The list exists so an industry is spelled one way; letting every seller add to
	// it would bring the misspellings back. Admin and sales admin maintain it.
	PermissionIndustriesManage: {RoleAdmin, RoleSalesAdmin},

	PermissionBrandsView:   StaffRoles,
	PermissionBrandsManage: {RoleAdmin, RoleSalesAdmin, RoleSales},

	PermissionSalesAssignmentsView: StaffRoles,
	// Who holds which brand decides who may quote it, so it is administered, not
	// self-served: admin and sales admin only.
	PermissionSalesAssignmentsManage: {RoleAdmin, RoleSalesAdmin},

	PermissionRateCardsView:    StaffRoles,
	PermissionRateCardsManage:  {RoleAdmin, RoleSalesAdmin},
	PermissionRateCardsPublish: {RoleAdmin, RoleSalesAdmin},

	PermissionBuildingPricesView:   StaffRoles,
	PermissionBuildingPricesManage: {RoleAdmin, RoleSalesAdmin, RoleSales},

	// Mapping user reads projects -- the building form picks one -- but maintaining
	// them stays admin: building projects are new with this release, not part of the
	// mapping application mapping user takes over.
	PermissionBuildingProjectsView:   MappingRoles,
	PermissionBuildingProjectsManage: {RoleAdmin},

	// Landlord contract values follow the finance hierarchy, not the sales one:
	// business control owns cost, and the CEO sees everything. head_of_sales is
	// deliberately absent -- revisit if margin per building becomes a sales tool.
	PermissionBuildingProjectsFinance: {RoleAdmin, RoleHeadOfBusinessControl, RoleCEO},

	PermissionQuotationsView:   StaffRoles,
	PermissionQuotationsManage: StaffRoles,

	// admin is deliberately absent: approval authority follows the sales
	// hierarchy, not system administration.
	PermissionQuotationsApprove: {RoleHeadOfSales, RoleHeadOfBusinessControl, RoleCEO},

	// Sales admin is admin for everything quotation-related, short of approving.
	PermissionQuotationsAdmin: {RoleAdmin, RoleSalesAdmin},

	PermissionQuotationTermsManage: {RoleAdmin, RoleSalesAdmin},

	PermissionMasterDataScreen:           {RoleAdmin, RoleMappingUser},
	PermissionBuildingRestrictionsScreen: {RoleAdmin, RoleMappingUser},
	PermissionAdvertiserScreen:           {RoleAdmin, RoleSalesAdmin},
}

// RoleCan reports whether role holds permission.
// An empty role, or an unknown permission, holds nothing.
func RoleCan(role string, permission string) bool {
	allowed, ok := Permissions[permission]
	if !ok {
		return false
	}

	return HasRole(role, allowed...)
}

// IsValidPermission reports whether permission is one this application defines.
// RequirePermission uses it to fail at startup on a typo rather than silently
// rejecting every request to that route.
func IsValidPermission(permission string) bool {
	_, ok := Permissions[permission]

	return ok
}

// PermissionsForRole lists everything role holds, sorted for a stable API response.
// The frontend uses this instead of keeping its own copy of the policy.
func PermissionsForRole(role string) []string {
	held := make([]string, 0, len(Permissions))

	for permission, allowed := range Permissions {
		if HasRole(role, allowed...) {
			held = append(held, permission)
		}
	}

	sort.Strings(held)

	return held
}
