package models

// Role vocabulary for the sales quotation workflow.
// See docs/QUOTATION_FEATURE_ANALYSIS.md §5.3.
const (
	RoleAdmin = "admin"
	RoleSales = "sales"
	// RoleSalesAdmin runs the commercial side of quotations (2026-11-11): customers,
	// brands, sales assignments, prices, packages and the rate card, every quotation
	// and proxy entry. It does not approve, and it has no reach outside quotations.
	RoleSalesAdmin            = "sales_admin"
	RoleHeadOfSales           = "head_of_sales"
	RoleHeadOfBusinessControl = "head_of_business_control"
	RoleCEO                   = "ceo"
	// RoleFreelance is a seller with no access to the app (2026-11-15). The account
	// signs in like any other but holds no permission; a sales admin or admin enters
	// their quotations, which they own and which go to Business Control or the CEO.
	RoleFreelance = "freelance"
)

// Sales group values, used by the quotation wizard to scope customer visibility.
const (
	SalesGroupSalesTeam     = "sales_team"
	SalesGroupEveryoneSales = "everyone_sales"
	SalesGroupFreelancer    = "freelancer"
)

// StaffRoles are the roles that use the application, in ascending order of
// authority. "Every role" in the permission map means these: a freelancer, who has
// no access at all, is deliberately not among them.
//
// This file describes the org chart and nothing more. What a given feature does
// with these roles belongs to that feature — quotation approval bands, for one,
// live in services/quotation.
var StaffRoles = []string{
	RoleSales,
	RoleSalesAdmin,
	RoleHeadOfSales,
	RoleHeadOfBusinessControl,
	RoleCEO,
	RoleAdmin,
}

// Roles is every role the application recognises: the staff roles and freelance.
var Roles = append(append([]string{}, StaffRoles...), RoleFreelance)

// legacyRoleAliases maps the pre-Phase-0 vocabulary onto the current one.
// Migration 015 rewrites the column, so these only matter for rows written by
// something outside the app (a manual INSERT, a restored dump) after the migration ran.
var legacyRoleAliases = map[string]string{
	"user":     RoleAdmin,
	"author":   RoleAdmin,
	"approver": RoleHeadOfSales,
	"guest":    RoleSales,
}

// NormalizeRole maps a stored role onto the canonical vocabulary.
//
// An unrecognised role normalises to the empty string rather than to a default,
// so that garbage in the column denies access instead of silently granting it.
func NormalizeRole(role string) string {
	if IsValidRole(role) {
		return role
	}
	if alias, ok := legacyRoleAliases[role]; ok {
		return alias
	}

	return ""
}

// IsValidRole reports whether role is part of the canonical vocabulary.
func IsValidRole(role string) bool {
	for _, known := range Roles {
		if known == role {
			return true
		}
	}

	return false
}

// HasRole reports whether role is one of allowed. An empty role never matches,
// so a request that never passed through RequireAuth cannot satisfy it.
func HasRole(role string, allowed ...string) bool {
	if role == "" {
		return false
	}

	for _, candidate := range allowed {
		if candidate == role {
			return true
		}
	}

	return false
}
