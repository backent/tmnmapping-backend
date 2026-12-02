package quotation

import (
	"errors"
	"fmt"
	"math"
	"sort"
)

// DefaultTaxRate is Indonesian PPN as it applies to TMN today: 11%, charged on the
// NETT amount, not on gross. Verified against the real quotation template
// (58,520,000 / 532,000,000 = 11.00%).
//
// Each quotation stores its own rate, so an approved quotation keeps the rate it was
// priced at even if this default later changes.
const DefaultTaxRate = 0.11

// Campaign base units.
//
// Every price in the system -- a building's weekly rate and a sales package's alike
// -- buys ONE unit for one week: a 15-second spot, shown either 60 or 90 times per day
// per screen (2026-11-15; it was 180). Both spot bases cost the base rate, and a
// higher frequency is a multiple of the base the seller picked: 120 spots is 60 × 2,
// 270 spots is 90 × 3. A value both bases reach (180 is 60 × 3 or 90 × 2) is offered
// twice and priced by the base chosen, so a selection stores its spots base.
//
// These are constants rather than settings because they define what a stored price
// MEANS. Changing one silently reprices every building and package already in the
// database -- a data migration, not a configuration change.
const (
	BaseTvcDurationSeconds = 15

	// LegacySpotsBase is the spot base before 2026-11-15. Selections priced then keep
	// it, so their multiplier still reads as it was priced; they are never repriced
	// with it.
	LegacySpotsBase = 180

	// MaxUnitMultiplier caps how far a campaign can scale off the base unit.
	MaxUnitMultiplier = 5
)

// SpotsBases are the spot bases a campaign may be priced on, both at the base rate.
var SpotsBases = []int{60, 90}

var (
	ErrDiscountRange = errors.New("discount must be between 0 and 100")
	ErrTaxRateRange  = errors.New("tax rate must be between 0 and 1")
	ErrAmountRange   = errors.New("amount is not a safe whole rupiah value")

	ErrTvcDurationUnit = fmt.Errorf("tvc duration must be one of %v seconds", AllowedTvcDurations())
	ErrSpotsUnit       = fmt.Errorf("spots per day must be a multiple of 60 or 90, up to %d times: %v",
		MaxUnitMultiplier, AllowedSpots())
	ErrSpotsBase = fmt.Errorf("the spots base must be one of %v", SpotsBases)
)

// AllowedTvcDurations and AllowedSpots are the values a campaign may take: the base
// unit and its multiples, up to MaxUnitMultiplier. The wizard offers exactly these,
// and the server refuses anything else rather than pricing a value nobody quoted.
func AllowedTvcDurations() []int { return unitLadder(BaseTvcDurationSeconds) }

// AllowedSpots lists every spots value either base reaches, each once, ascending.
func AllowedSpots() []int {
	seen := map[int]bool{}
	spots := []int{}
	for _, base := range SpotsBases {
		for _, value := range unitLadder(base) {
			if !seen[value] {
				seen[value] = true
				spots = append(spots, value)
			}
		}
	}
	sort.Ints(spots)

	return spots
}

func unitLadder(base int) []int {
	ladder := make([]int, 0, MaxUnitMultiplier)
	for multiplier := 1; multiplier <= MaxUnitMultiplier; multiplier++ {
		ladder = append(ladder, base*multiplier)
	}

	return ladder
}

// UnitMultiplier reports how many base units a campaign value buys.
//
// A value that is not a whole multiple of the base, or that exceeds the cap, buys
// nothing: there is no defensible price for 20 seconds when the rate card sells 15.
func UnitMultiplier(value int, base int) (int, bool) {
	if value <= 0 || base <= 0 || value%base != 0 {
		return 0, false
	}

	multiplier := value / base
	if multiplier > MaxUnitMultiplier {
		return 0, false
	}

	return multiplier, true
}

// IsSpotsBase reports whether base is one a campaign may be priced on now.
func IsSpotsBase(base int) bool {
	for _, b := range SpotsBases {
		if b == base {
			return true
		}
	}

	return false
}

// InferSpotsBase picks a base for a spots value that came without one: an older
// client, or a selection stored before 2026-11-15 being repriced. 90 wins where both
// reach the value (so 180 is 90 × 2); 0 means neither does.
func InferSpotsBase(spots int) int {
	for _, base := range []int{90, 60} {
		if _, ok := UnitMultiplier(spots, base); ok {
			return base
		}
	}

	return 0
}

// SpotsMultiplier is how many base units a spots value buys on its base. It reads a
// legacy base too, so a selection priced before 2026-11-15 shows the multiplier it
// was priced with; only SelectionGross refuses one.
func SpotsMultiplier(spots int, base int) (int, bool) {
	if !IsSpotsBase(base) && base != LegacySpotsBase {
		return 0, false
	}

	return UnitMultiplier(spots, base)
}

// SelectionGross is one selection's gross, before any discount:
//
//	gross = rate_per_week × weeks × (duration / 15) × (spots / spots base)
//
// The rate is what the building or package costs for one base unit for one week, so
// all three campaign dimensions multiply through it. The spots base is 60 or 90.
func SelectionGross(baseRatePerWeek int64, weeks int, durationSeconds int, spots int, spotsBase int) (int64, error) {
	durationMultiplier, ok := UnitMultiplier(durationSeconds, BaseTvcDurationSeconds)
	if !ok {
		return 0, ErrTvcDurationUnit
	}

	if !IsSpotsBase(spotsBase) {
		return 0, ErrSpotsBase
	}
	spotsMultiplier, ok := UnitMultiplier(spots, spotsBase)
	if !ok {
		return 0, ErrSpotsUnit
	}

	if baseRatePerWeek <= 0 || weeks <= 0 {
		return 0, nil
	}

	gross := baseRatePerWeek * int64(weeks) * int64(durationMultiplier) * int64(spotsMultiplier)
	if gross < 0 || gross > maxSafeIdr {
		return 0, ErrAmountRange
	}

	return gross, nil
}

// maxSafeIdr guards against overflow producing a silently wrong price. Rupiah amounts
// are whole numbers held in int64; anything beyond this is a data error, not a deal.
const maxSafeIdr = int64(1) << 53

// LinePricing is one line of a quotation reduced to what the totals need: the gross
// SelectionGross already worked out and, on a Placement line, its own discount in
// percent (2026-11-30; one discount used to cover the whole Placement side).
//
// It holds the finished gross rather than the parts, so the campaign multipliers are
// applied in exactly one place. Rebuilding a per-week rate here to multiply again is
// what would double-count them.
type LinePricing struct {
	Gross    int64
	Discount float64
}

// PricingInput is everything CalculatePricing needs. It deliberately takes no
// database handle: pricing is a pure function so it can be tested against the real
// worked example without any infrastructure.
type PricingInput struct {
	Placement []LinePricing

	// Bonus lines are always free; their Discount is ignored.
	Bonus []LinePricing

	// TaxRate is a fraction, e.g. 0.11. Zero is valid and means no tax.
	TaxRate float64
}

// PricingSummary is the full set of figures a quotation stores and the document
// prints.
type PricingSummary struct {
	PlacementGross          int64
	PlacementDiscountAmount int64
	PlacementNet            int64

	BonusGross int64
	BonusNet   int64

	TotalGross int64
	TotalNet   int64

	// EffectiveDiscountAmount and EffectiveDiscountRate describe the whole deal
	// including the free Bonus: (total gross − total nett) / total gross.
	//
	// Since 2026-11-30 this is also what routes approval, as ApprovalDiscount. Before,
	// it was analytics only and the one customer discount routed: on the real template
	// these read 1,268,000,000 and 70.44% while the customer discount was 65%, and
	// 70.44% is the figure the template flags for approval.
	EffectiveDiscountAmount int64
	EffectiveDiscountRate   float64

	// ApprovalDiscount is EffectiveDiscountRate to two decimals: what the quotation
	// stores as its discount, shows, and routes on, so the band read off the shown
	// figure is always the band it went to.
	ApprovalDiscount float64

	Tax               int64
	TotalIncludingTax int64
}

// LineDiscount is what one Placement line's discount works out to:
//
//	discount_amount = round(gross × discount%)
//	net             = gross − discount_amount
//
// Each line is rounded on its own, so the side's totals are the sum of what every line
// prints.
func LineDiscount(gross int64, discount float64) (amount int64, net int64, err error) {
	if discount < 0 || discount > 100 || math.IsNaN(discount) {
		return 0, 0, ErrDiscountRange
	}
	if gross < 0 || gross > maxSafeIdr {
		return 0, 0, ErrAmountRange
	}

	amount = roundHalfUp(float64(gross) * (discount / 100))

	return amount, gross - amount, nil
}

// ApprovalDiscountOf rounds an effective rate to the two decimals a quotation stores.
func ApprovalDiscountOf(effectiveRate float64) float64 {
	return math.Round(effectiveRate*100) / 100
}

// CalculatePricing reproduces the model verified against the real quotation, with a
// discount on every Placement line (2026-11-30):
//
//	line_net        = line_gross - round(line_gross * line_discount%)
//	placement_net   = sum of the Placement lines' nett
//	bonus_net       = 0                      // Bonus is always free
//	total_gross     = placement + bonus       // bonus still counts toward gross
//	total_net       = placement_net           // ... but contributes nothing to nett
//	approval        = (total_gross - total_net) / total_gross
//	tax             = round(total_net * rate) // on NETT, not gross
func CalculatePricing(input PricingInput) (PricingSummary, error) {
	if input.TaxRate < 0 || input.TaxRate > 1 || math.IsNaN(input.TaxRate) {
		return PricingSummary{}, ErrTaxRateRange
	}

	summary := PricingSummary{}
	for _, line := range input.Placement {
		amount, net, err := LineDiscount(line.Gross, line.Discount)
		if err != nil {
			return PricingSummary{}, err
		}
		summary.PlacementGross += line.Gross
		summary.PlacementDiscountAmount += amount
		summary.PlacementNet += net
	}
	for _, line := range input.Bonus {
		if line.Gross < 0 || line.Gross > maxSafeIdr {
			return PricingSummary{}, ErrAmountRange
		}
		summary.BonusGross += line.Gross
	}

	summary.TotalGross = summary.PlacementGross + summary.BonusGross
	summary.TotalNet = summary.PlacementNet

	summary.EffectiveDiscountAmount = summary.TotalGross - summary.TotalNet
	if summary.TotalGross > 0 {
		summary.EffectiveDiscountRate = float64(summary.EffectiveDiscountAmount) / float64(summary.TotalGross) * 100
	}
	summary.ApprovalDiscount = ApprovalDiscountOf(summary.EffectiveDiscountRate)

	summary.Tax = roundHalfUp(float64(summary.TotalNet) * input.TaxRate)
	summary.TotalIncludingTax = summary.TotalNet + summary.Tax

	for _, amount := range []int64{
		summary.PlacementGross, summary.PlacementNet, summary.BonusGross,
		summary.TotalGross, summary.TotalNet, summary.Tax, summary.TotalIncludingTax,
	} {
		if amount < 0 || amount > maxSafeIdr {
			return PricingSummary{}, ErrAmountRange
		}
	}

	return summary, nil
}

// roundHalfUp keeps rupiah whole. math.Round is half-away-from-zero, which for the
// non-negative amounts here is half-up.
func roundHalfUp(value float64) int64 {
	return int64(math.Round(value))
}
