package quotation

import (
	"errors"
	"os"
	"strconv"

	"github.com/malikabdulaziz/tmn-backend/models"
)

// Discount bands and the status each produces.
const (
	StatusDraft                  = "draft"
	StatusPendingManager         = "pending_manager"
	StatusPendingBusinessControl = "pending_business_control"
	StatusPendingCEO             = "pending_ceo"
	StatusReturned               = "returned"
	StatusApproved               = "approved"
)

var QuotationStatuses = []string{
	StatusDraft, StatusPendingManager, StatusPendingBusinessControl,
	StatusPendingCEO, StatusReturned, StatusApproved,
}

// Approval tracks (2026-11-15). Which approvers a quotation can reach depends on the
// role of its owner (the brand's PIC), not on who entered it.
//
//   - TrackSales: owners with the sales role, and only them (2026-11-15: sales admin
//     was on it for a day, then moved to the executive track). Head of Sales up to the
//     standard threshold, Business Control below the executive one, CEO from there.
//   - TrackExecutive: every other owner, whatever their role. Head of Sales is skipped:
//     Business Control below the executive threshold, CEO from there.
//
// Hard-coded for these two cases on purpose; see docs/SALES_GROUP_APPROVAL_NOTES.md.
const (
	TrackSales     = "sales"
	TrackExecutive = "executive"
)

// TrackForOwnerRole is the approval track for a quotation owned by someone holding role.
func TrackForOwnerRole(role string) string {
	switch models.NormalizeRole(role) {
	case models.RoleSales:
		return TrackSales
	default:
		return TrackExecutive
	}
}

// Band names, used for the "who will approve this" hint shown in the wizard.
const (
	BandStandard  = "standard"
	BandElevated  = "elevated"
	BandExecutive = "executive"
)

var (
	ErrNoApproverForRole        = errors.New("no user holds the required approver role")
	ErrAmbiguousApproverForRole = errors.New("more than one user holds the required approver role")

	// ErrSignatureRequired: the approved document prints the approver's signature.
	ErrSignatureRequired = errors.New("upload your signature before approving: an approved quotation prints it")

	// ErrOwnSignatureRequired: a CEO's own quotation is approved on submit and prints
	// the CEO's signature (2026-11-15).
	ErrOwnSignatureRequired = errors.New("this quotation is approved on submit because its owner is the CEO, " +
		"and it prints the CEO's signature: upload it under My Signature first")
)

// Thresholds are the discount boundaries between approval bands, in percent.
//
//   - <= Standard routes to Head of Sales;
//   - above Standard and below Executive routes to Head of Business Control;
//   - Executive and above goes to the CEO.
//
// Standard is an inclusive upper bound; Executive is where the CEO starts, inclusive.
// Since 2026-11-11 a discount of exactly 70% goes to the CEO. Before that, the CEO
// started above 75% (QUOTATION_DISCOUNT_THRESHOLD_ELEVATED, an inclusive upper bound
// for Business Control). The env var was renamed with the change of meaning, so an
// old override cannot keep routing by the old rule unnoticed.
//
// Configurable rather than hardcoded because they are a commercial policy, not a
// system rule. Overridable per environment.
type Thresholds struct {
	Standard  float64
	Executive float64
}

// DefaultThresholds: Head of Sales up to 65%, Business Control above 65% and below
// 70%, the CEO from 70%.
func DefaultThresholds() Thresholds {
	return Thresholds{
		Standard:  envFloat("QUOTATION_DISCOUNT_THRESHOLD_STANDARD", 65),
		Executive: envFloat("QUOTATION_DISCOUNT_THRESHOLD_EXECUTIVE", 70),
	}
}

func envFloat(key string, fallback float64) float64 {
	raw := os.Getenv(key)
	if raw == "" {
		return fallback
	}

	value, err := strconv.ParseFloat(raw, 64)
	if err != nil || value < 0 || value > 100 {
		return fallback
	}

	return value
}

// GetDiscountBand classifies the discount a quotation routes on.
//
// Since 2026-11-30 that is the discount across the whole deal, Bonus included
// (PricingSummary.ApprovalDiscount), decided with the user: every Placement line has
// its own discount, and the free Bonus counts as discount too. Until then it was the
// one customer discount the seller typed, and the effective rate was analytics only.
// On the real quotation template the two read 70.44% and 65%; the template flags
// 70.44% for approval, which is what routes now. The thresholds did not change.
func (t Thresholds) GetDiscountBand(discount float64) string {
	switch {
	case discount <= t.Standard:
		return BandStandard
	case discount < t.Executive:
		return BandElevated
	default:
		return BandExecutive
	}
}

// RoleForBand maps a band to the role that approves it.
func RoleForBand(band string) string {
	switch band {
	case BandStandard:
		return models.RoleHeadOfSales
	case BandElevated:
		return models.RoleHeadOfBusinessControl
	default:
		return models.RoleCEO
	}
}

// RoleForTrack maps a band to the role that approves it on a track. The executive
// track has no Head of Sales step: what would go there goes to Business Control.
func RoleForTrack(band, track string) string {
	if track == TrackExecutive && band != BandExecutive {
		return models.RoleHeadOfBusinessControl
	}

	return RoleForBand(band)
}

// StatusForRole is the pending status a quotation takes while that role holds it.
func StatusForRole(role string) string {
	switch role {
	case models.RoleHeadOfSales:
		return StatusPendingManager
	case models.RoleHeadOfBusinessControl:
		return StatusPendingBusinessControl
	default:
		return StatusPendingCEO
	}
}

// ApproverDirectory answers "who holds this role". Implemented over the users table,
// which is the choice recorded in the Phase 3 decisions: exactly one user per
// approver role, resolved at submit time so a role change takes effect immediately.
type ApproverDirectory interface {
	FindUsersByRole(role string) ([]models.User, error)
}

// Route is the single atomic result of resolving an approval.
type Route struct {
	Band          string
	Track         string
	ApproverRole  string
	ApproverId    int
	Status        string
	EscalatedFrom string

	// AutoApproved: the owner holds the top approver role themself (the CEO), so
	// there is nobody to send it to and it is approved on submit (2026-11-15).
	// ApproverId is then the owner.
	AutoApproved bool
}

// ResolveApprovalRoute decides who approves a quotation, in one pass.
//
// Three rules, in order:
//
//  1. The owner's role picks the track (TrackForOwnerRole), the approval discount
//     (the whole deal's, Bonus included, since 2026-11-30) picks a band, and the two pick a role (RoleForTrack).
//  2. No self-approval. If the resolved approver is the quotation's own commercial
//     owner, it escalates one level -- Head of Sales to Head of Business Control,
//     Head of Business Control to CEO. The spec names this explicitly: "Ayu must
//     never approve her own quotation."
//  3. The top of the chain approves their own (2026-11-15). When escalation reaches
//     the CEO and the CEO is the owner, there is nobody above: the route is
//     AutoApproved, with the owner as approver. It used to be refused.
func ResolveApprovalRoute(
	discount float64,
	ownerUserId int,
	ownerRole string,
	thresholds Thresholds,
	directory ApproverDirectory,
) (Route, error) {
	if discount < 0 || discount > 100 {
		return Route{}, ErrDiscountRange
	}

	band := thresholds.GetDiscountBand(discount)
	track := TrackForOwnerRole(ownerRole)
	role := RoleForTrack(band, track)
	escalatedFrom := ""

	for {
		approver, err := resolveSingleApprover(directory, role)
		if err != nil {
			return Route{}, err
		}

		if approver.Id != ownerUserId {
			return Route{
				Band:          band,
				Track:         track,
				ApproverRole:  role,
				ApproverId:    approver.Id,
				Status:        StatusForRole(role),
				EscalatedFrom: escalatedFrom,
			}, nil
		}

		next := escalate(role)
		if next == "" {
			// The owner is the CEO, the top of the chain: approved on submit.
			return Route{
				Band:          band,
				Track:         track,
				ApproverRole:  role,
				ApproverId:    ownerUserId,
				Status:        StatusApproved,
				EscalatedFrom: escalatedFrom,
				AutoApproved:  true,
			}, nil
		}

		escalatedFrom = role
		role = next
	}
}

func escalate(role string) string {
	switch role {
	case models.RoleHeadOfSales:
		return models.RoleHeadOfBusinessControl
	case models.RoleHeadOfBusinessControl:
		return models.RoleCEO
	default:
		return ""
	}
}

// resolveSingleApprover requires exactly one holder of the role. Zero means nobody
// can approve; more than one means the system would be guessing. Both are refused
// loudly at submit time rather than silently picking someone.
func resolveSingleApprover(directory ApproverDirectory, role string) (models.User, error) {
	users, err := directory.FindUsersByRole(role)
	if err != nil {
		return models.User{}, err
	}

	switch len(users) {
	case 0:
		return models.User{}, ErrNoApproverForRole
	case 1:
		return users[0], nil
	default:
		return models.User{}, ErrAmbiguousApproverForRole
	}
}
