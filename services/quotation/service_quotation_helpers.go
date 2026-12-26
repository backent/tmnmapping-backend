package quotation

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"

	"github.com/malikabdulaziz/tmn-backend/exceptions"
	"github.com/malikabdulaziz/tmn-backend/helpers"
	"github.com/malikabdulaziz/tmn-backend/models"
	webQuotation "github.com/malikabdulaziz/tmn-backend/web/quotation"
)

// ---------------------------------------------------------------------------
// Guards
// ---------------------------------------------------------------------------

func (s *ServiceQuotationImpl) mustFind(ctx context.Context, tx *sql.Tx, id int) models.Quotation {
	quotation, err := s.RepositoryQuotationInterface.FindById(ctx, tx, id)
	if err == sql.ErrNoRows {
		panic(exceptions.NewNotFoundError("quotation not found"))
	}
	helpers.PanicIfError(err)

	return quotation
}

// assertCanRead: the owner, the assigned approver, anyone who has already acted on
// it, and a quotation admin (admin, sales admin). Nobody else reads someone else's pipeline.
func (s *ServiceQuotationImpl) assertCanRead(
	quotation models.Quotation, approvals []models.QuotationApproval, actor Actor,
) {
	if IsQuotationAdmin(actor.Role) ||
		quotation.SalesUserId == actor.UserId ||
		quotation.CreatedByUserId == actor.UserId ||
		(quotation.RequiredApproverUserId != 0 && quotation.RequiredApproverUserId == actor.UserId) {
		return
	}

	// Approving and returning both clear required_approver_user_id, so the check
	// above stops matching the instant the decision is made -- which locked an
	// approver out of the quotation they had just signed off. Anyone the audit trail
	// names keeps read access: they need to see what they decided.
	for _, approval := range approvals {
		if approval.ActorUserId != 0 && approval.ActorUserId == actor.UserId {
			return
		}
	}

	panic(exceptions.NewForbidden("this quotation belongs to someone else"))
}

// mustFindEditable enforces the two rules that govern every write: only the owner
// (or the proxy who entered it, or a quotation admin) may change a quotation, and only while
// it is a draft or has been returned.
func (s *ServiceQuotationImpl) mustFindEditable(ctx context.Context, tx *sql.Tx, id int, actor Actor) models.Quotation {
	quotation := s.mustFind(ctx, tx, id)

	if !IsQuotationAdmin(actor.Role) &&
		quotation.SalesUserId != actor.UserId &&
		quotation.CreatedByUserId != actor.UserId {
		panic(exceptions.NewForbidden("this quotation belongs to someone else"))
	}

	if quotation.Status != StatusDraft && quotation.Status != StatusReturned {
		panic(exceptions.NewBadRequestError(
			"this quotation is " + quotation.Status + " and can only be changed while it is a draft or returned"))
	}

	return quotation
}

// mustFindPendingForApprover: only the person the routing named may act, and only
// while the quotation is actually waiting.
func (s *ServiceQuotationImpl) mustFindPendingForApprover(ctx context.Context, tx *sql.Tx, id int, actor Actor) models.Quotation {
	quotation := s.mustFind(ctx, tx, id)

	if !isPending(quotation.Status) {
		panic(exceptions.NewBadRequestError("this quotation is " + quotation.Status + " and is not awaiting approval"))
	}

	if quotation.RequiredApproverUserId != actor.UserId {
		panic(exceptions.NewForbidden("this quotation is waiting on a different approver"))
	}

	return quotation
}

// assertCanCreateFor covers proxy entry: entering a quotation owned by someone else
// requires an explicit allow-list entry, per spec 2026-07-23.
func (s *ServiceQuotationImpl) assertCanCreateFor(ctx context.Context, tx *sql.Tx, actor Actor, ownerId int) {
	actorUser, err := s.RepositoryUser.FindById(ctx, tx, actor.UserId)
	if err == sql.ErrNoRows {
		panic(exceptions.NewUnAuthorized("authorization invalid"))
	}
	helpers.PanicIfError(err)

	if ownerId == actor.UserId {
		if !actorUser.CanRaiseQuotations() {
			panic(exceptions.NewForbidden("your account is not permitted to create quotations"))
		}

		return
	}

	// Entering on behalf of someone else.
	if IsQuotationAdmin(actor.Role) {
		return
	}

	allowed, err := s.RepositoryUser.CanCreateOnBehalfOf(ctx, tx, actor.UserId, ownerId)
	helpers.PanicIfError(err)
	if !allowed {
		panic(exceptions.NewForbidden("you are not permitted to enter quotations for that sales owner"))
	}
}

// assertCustomerAndBrand enforces the visibility rule the whole customer model
// exists for: a seller may only quote a customer+brand they are the PIC for.
//
// It returns the customer, whose payment terms a new quotation starts from.
func (s *ServiceQuotationImpl) assertCustomerAndBrand(ctx context.Context, tx *sql.Tx, customerId, brandId, ownerId int, actor Actor) models.Brand {
	_, err := s.RepositoryCustomer.FindById(ctx, tx, customerId)
	if err == sql.ErrNoRows {
		panic(exceptions.NewBadRequestError("customer not found"))
	}
	helpers.PanicIfError(err)

	brand, err := s.RepositoryBrand.FindById(ctx, tx, brandId)
	if err == sql.ErrNoRows {
		panic(exceptions.NewBadRequestError("brand not found"))
	}
	helpers.PanicIfError(err)

	if brand.CustomerId != customerId {
		panic(exceptions.NewBadRequestError("that brand does not belong to the selected customer"))
	}

	assignment, err := s.RepositorySalesAssignment.FindByCustomerAndBrand(ctx, tx, customerId, brandId)
	if err == sql.ErrNoRows {
		panic(exceptions.NewBadRequestError(
			"that brand has no current sales PIC (an expired assignment does not count), so it cannot be quoted"))
	}
	helpers.PanicIfError(err)

	today := helpers.BusinessToday()
	if assignment.TermEnded(today) {
		panic(exceptions.NewBadRequestError("that brand's sales assignment expired on " + assignment.ExpiryDate +
			", so it cannot be quoted until an admin creates a new assignment"))
	}
	if !assignment.IsUsable(today) {
		panic(exceptions.NewBadRequestError("that brand's sales assignment is inactive, so it cannot be quoted"))
	}

	// A quotation admin (admin, sales admin) can quote any brand; everyone else must own the assignment.
	if !IsQuotationAdmin(actor.Role) && assignment.SalesUserId != ownerId {
		panic(exceptions.NewForbidden("that customer and brand are assigned to a different sales owner"))
	}

	return brand
}

// initialPaymentTerms is what a new quotation stores when the seller sent none: the
// brand's terms, or the template wording when the brand has none (2026-11-27; the
// terms were on the customer at first).
func initialPaymentTerms(sent string, brand models.Brand) string {
	if terms := NormalizePaymentTerms(sent); terms != "" {
		return terms
	}
	if terms := NormalizePaymentTerms(brand.PaymentTerms); terms != "" {
		return terms
	}

	return DefaultPaymentTerms
}

// ---------------------------------------------------------------------------
// Selections
// ---------------------------------------------------------------------------

// buildLines resolves both sides into priced lines: Placement first, then Bonus, each
// side in the order the client sent it, numbered from 0 (2026-11-27). Every line
// carries its own discount (2026-11-30); fallbackDiscount is the one a line that sends
// none takes, which is what a page still open from before sends.
func (s *ServiceQuotationImpl) buildLines(
	ctx context.Context, tx *sql.Tx, placement, bonus webQuotation.SelectionLines, fallbackDiscount float64,
) []models.QuotationSelection {
	lines := []models.QuotationSelection{}
	for _, side := range []struct {
		kind  string
		lines webQuotation.SelectionLines
	}{
		{models.SelectionKindPlacement, placement},
		{models.SelectionKindBonus, bonus},
	} {
		// The middleware refuses this too; the service does not rely on it.
		if len(side.lines) > webQuotation.MaxLinesPerSide {
			panic(exceptions.NewBadRequestError(
				"a side can hold at most " + strconv.Itoa(webQuotation.MaxLinesPerSide) + " lines"))
		}

		for position, request := range side.lines {
			line := s.buildSelection(ctx, tx, side.kind, request)
			line.Position = position
			line.Discount = fallbackDiscount
			if request.Discount != nil {
				line.Discount = *request.Discount
			}
			applyLineDiscount(&line)
			lines = append(lines, line)
		}
	}

	return lines
}

// applyLineDiscount works out what a line's discount comes to (2026-11-30). A Placement
// line is discounted by its own percentage; a Bonus line is free, so it is stored at
// 100% with all of its gross discounted.
func applyLineDiscount(line *models.QuotationSelection) {
	if line.Kind == models.SelectionKindBonus {
		line.Discount = 100
		line.DiscountAmount = line.GrossPrice
		line.NetPrice = 0

		return
	}

	amount, net, err := LineDiscount(line.GrossPrice, line.Discount)
	if err != nil {
		panic(exceptions.NewBadRequestError(err.Error()))
	}
	line.DiscountAmount = amount
	line.NetPrice = net
}

// pricingInputFor hands every line to the pricing: each already priced on its own
// campaign values, each Placement line with its own discount (2026-11-30).
//
// Lines that share a building are each counted in full: a package is a product with
// its own price and audience, so two packages are two sales (decided 2026-11-27).
func pricingInputFor(lines []models.QuotationSelection, taxRate float64) PricingInput {
	input := PricingInput{TaxRate: taxRate}
	for _, line := range lines {
		priced := LinePricing{Gross: line.GrossPrice, Discount: line.Discount}
		if line.Kind == models.SelectionKindPlacement {
			input.Placement = append(input.Placement, priced)
		} else {
			input.Bonus = append(input.Bonus, priced)
		}
	}

	return input
}

// approvalDiscountOf is the discount a quotation with these lines stores and routes on:
// the whole deal's, Bonus included (2026-11-30). A draft stores it too, so the list
// shows the band it would go to.
func approvalDiscountOf(lines []models.QuotationSelection) float64 {
	summary, err := CalculatePricing(pricingInputFor(lines, 0))
	if err != nil {
		panic(exceptions.NewBadRequestError(err.Error()))
	}

	return summary.ApprovalDiscount
}

// buildSelection resolves a client's choice into a priced selection.
//
// The client sends only WHAT it picked. Every price, traffic and impression figure
// is read here from the current prices and the master data, so the client is never
// trusted for money.
func (s *ServiceQuotationImpl) buildSelection(ctx context.Context, tx *sql.Tx, kind string, request webQuotation.SelectionRequest) models.QuotationSelection {
	// The spots base the seller picked (2026-11-15); an older client sends none.
	if request.SpotsBase == 0 {
		request.SpotsBase = InferSpotsBase(request.Spots)
		if request.SpotsBase == 0 {
			panic(exceptions.NewBadRequestError(ErrSpotsUnit.Error()))
		}
	}
	if !IsSpotsBase(request.SpotsBase) {
		panic(exceptions.NewBadRequestError(ErrSpotsBase.Error()))
	}

	selection := models.QuotationSelection{
		Kind:               kind,
		Mode:               request.Mode,
		TvcDurationSeconds: request.TvcDurationSeconds,
		Weeks:              request.Weeks,
		Spots:              request.Spots,
		SpotsBase:          request.SpotsBase,
		Items:              []models.QuotationSelectionItem{},
	}

	switch request.Mode {
	case models.SelectionModePackage:
		if request.SalesPackageId == 0 {
			panic(exceptions.NewBadRequestError("a package selection needs exactly one package"))
		}

		pkg, err := s.RepositorySalesPackage.FindById(ctx, tx, request.SalesPackageId)
		if err == sql.ErrNoRows {
			panic(exceptions.NewBadRequestError("sales package not found"))
		}
		helpers.PanicIfError(err)

		// A package carries its own screen count, traffic and impressions rather
		// than summing its buildings. See docs/QUOTATION_DOCUMENT_ANALYSIS.md §4.1.
		selection.SalesPackageId = pkg.Id
		selection.SalesPackageName = pkg.Name
		selection.ScreenCount = pkg.ScreenCount
		selection.Traffic = int64(pkg.Traffic)
		selection.Impressions = int64(pkg.Impressions)

		// The package carries its own price -- migration 020. Zero means nobody has
		// priced it, which is refused rather than sold for nothing.
		if pkg.PriceIdrPerWeek == 0 {
			panic(exceptions.NewBadRequestError(
				"\"" + pkg.Name + "\" has no price yet, so it cannot be quoted"))
		}

		selection.GrossPrice = grossFor(pkg.PriceIdrPerWeek, request)

	case models.SelectionModeBuilding:
		ids := dedupeIds(request.BuildingIds)
		if len(ids) == 0 {
			panic(exceptions.NewBadRequestError("a building selection needs at least one building"))
		}

		// Two queries, whatever the selection size. This used to be two per
		// building, which made "select every building in Jakarta" cost hundreds of
		// round trips on every keystroke of the discount field -- pricing preview
		// runs this same path.
		buildings, err := s.RepositoryBuilding.FindByIds(ctx, tx, ids)
		helpers.PanicIfError(err)

		byId := make(map[int]models.Building, len(buildings))
		for _, building := range buildings {
			byId[building.Id] = building
		}

		prices, err := s.RepositoryBuildingPrice.FindPricesByBuildingIds(ctx, tx, ids)
		helpers.PanicIfError(err)

		var weeklyRate int64
		selection.Items = make([]models.QuotationSelectionItem, 0, len(ids))

		// Ranging over ids rather than the query result keeps the order the client
		// sent, and turns a missing row into the same message it gave before.
		for _, buildingId := range ids {
			building, found := byId[buildingId]
			if !found {
				panic(exceptions.NewBadRequestError("building not found"))
			}

			price := prices[buildingId]
			if price == 0 {
				panic(exceptions.NewBadRequestError(
					"\"" + building.Name + "\" has no price yet, so it cannot be quoted"))
			}

			weeklyRate += price
			selection.Traffic += int64(building.Audience)
			selection.Impressions += int64(building.Impression)
			selection.ScreenCount++
			selection.Items = append(selection.Items, models.QuotationSelectionItem{
				BuildingId:       building.Id,
				BuildingName:     building.Name,
				BuildingIrisCode: building.IrisCode,
				BuildingType:     building.BuildingType,
				Citytown:         building.Citytown,
				UnitPriceIdr:     price,
				Traffic:          int64(building.Audience),
				Impressions:      int64(building.Impression),
			})
		}

		selection.GrossPrice = grossFor(weeklyRate, request)

	default:
		panic(exceptions.NewBadRequestError("unknown selection mode"))
	}

	return selection
}

// repriceSelection re-reads prices at submit time from the current prices,
// discarding whatever was stored while the quotation was a draft.
func (s *ServiceQuotationImpl) repriceSelection(ctx context.Context, tx *sql.Tx, selection models.QuotationSelection) models.QuotationSelection {
	request := webQuotation.SelectionRequest{
		Mode:               selection.Mode,
		SalesPackageId:     selection.SalesPackageId,
		TvcDurationSeconds: selection.TvcDurationSeconds,
		Weeks:              selection.Weeks,
		Spots:              selection.Spots,
		SpotsBase:          selection.SpotsBase,
	}
	// A selection stored before 2026-11-15 carries the old 180 base: reprice it on
	// the new ones (180 becomes 90 × 2).
	if !IsSpotsBase(request.SpotsBase) {
		request.SpotsBase = InferSpotsBase(selection.Spots)
	}
	for _, item := range selection.Items {
		request.BuildingIds = append(request.BuildingIds, item.BuildingId)
	}

	repriced := s.buildSelection(ctx, tx, selection.Kind, request)
	repriced.Position = selection.Position
	// The discount is the seller's, kept; what it comes to follows the new gross.
	repriced.Discount = selection.Discount
	applyLineDiscount(&repriced)

	return repriced
}

// grossFor prices one selection from the base weekly rate the resources carry.
//
// A stored price buys one base unit -- 15 seconds, 60 or 90 spots a day, one week -- so a
// longer spot or a higher frequency multiplies it. Refusing an off-ladder value here
// rather than rounding it keeps the wizard and the invoice honest: there is no
// defensible price for 20 seconds when the rate card sells 15.
func grossFor(baseRatePerWeek int64, request webQuotation.SelectionRequest) int64 {
	gross, err := SelectionGross(baseRatePerWeek, request.Weeks, request.TvcDurationSeconds, request.Spots, request.SpotsBase)
	if err != nil {
		panic(exceptions.NewBadRequestError(err.Error()))
	}

	return gross
}

// dedupeIds keeps the first occurrence of each id and drops the rest.
//
// The same building cannot be sold twice on one selection, and a bulk "select all
// filtered" makes a repeated id easy to send by accident. Left in, a duplicate would
// have been charged, counted and printed twice.
func dedupeIds(ids []int) []int {
	seen := make(map[int]struct{}, len(ids))
	unique := make([]int, 0, len(ids))
	for _, id := range ids {
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		unique = append(unique, id)
	}

	return unique
}

// ---------------------------------------------------------------------------
// Mapping
// ---------------------------------------------------------------------------

func applyPricing(q *models.Quotation, summary PricingSummary) {
	q.PlacementGross = summary.PlacementGross
	q.PlacementDiscountAmount = summary.PlacementDiscountAmount
	q.PlacementNet = summary.PlacementNet
	q.BonusGross = summary.BonusGross
	q.BonusNet = summary.BonusNet
	q.TotalGross = summary.TotalGross
	q.TotalNet = summary.TotalNet
	q.EffectiveDiscountAmount = summary.EffectiveDiscountAmount
	q.EffectiveDiscountRate = summary.EffectiveDiscountRate
	q.Tax = summary.Tax
	q.TotalIncludingTax = summary.TotalIncludingTax
}

func toPricingResponse(s PricingSummary) webQuotation.PricingResponse {
	return webQuotation.PricingResponse{
		PlacementGross: s.PlacementGross, PlacementDiscountAmount: s.PlacementDiscountAmount,
		PlacementNet: s.PlacementNet, BonusGross: s.BonusGross, BonusNet: s.BonusNet,
		TotalGross: s.TotalGross, TotalNet: s.TotalNet,
		EffectiveDiscountAmount: s.EffectiveDiscountAmount,
		EffectiveDiscountRate:   s.EffectiveDiscountRate,
		Tax:                     s.Tax, TotalIncludingTax: s.TotalIncludingTax,
	}
}

func toSelectionResponse(s models.QuotationSelection) webQuotation.SelectionResponse {
	items := make([]webQuotation.SelectionItemResponse, len(s.Items))
	for i, item := range s.Items {
		items[i] = webQuotation.SelectionItemResponse{
			BuildingId: item.BuildingId, BuildingName: item.BuildingName,
			BuildingIrisCode: item.BuildingIrisCode, BuildingType: item.BuildingType,
			Citytown: item.Citytown, UnitPriceIdr: item.UnitPriceIdr,
			Traffic: item.Traffic, Impressions: item.Impressions,
		}
	}

	perWeek := int64(0)
	if s.Weeks > 0 {
		perWeek = s.GrossPrice / int64(s.Weeks)
	}

	durationMultiplier, _ := UnitMultiplier(s.TvcDurationSeconds, BaseTvcDurationSeconds)
	spotsMultiplier, _ := SpotsMultiplier(s.Spots, s.SpotsBase)

	return webQuotation.SelectionResponse{
		Kind: s.Kind, Position: s.Position, Mode: s.Mode, SalesPackageId: s.SalesPackageId,
		SalesPackageName: s.SalesPackageName, TvcDurationSeconds: s.TvcDurationSeconds,
		Weeks: s.Weeks, Spots: s.Spots, SpotsBase: s.SpotsBase, GrossPricePerWeek: perWeek, GrossPrice: s.GrossPrice,
		Discount: s.Discount, DiscountAmount: s.DiscountAmount, NetPrice: s.NetPrice,
		DurationMultiplier: durationMultiplier, SpotsMultiplier: spotsMultiplier,
		Traffic: s.Traffic, Impressions: s.Impressions, ScreenCount: s.ScreenCount,
		Items: items,
	}
}

func toResponse(q models.Quotation, approvals []models.QuotationApproval) webQuotation.QuotationResponse {
	selections := make([]webQuotation.SelectionResponse, len(q.Selections))
	for i, selection := range q.Selections {
		selections[i] = toSelectionResponse(selection)
	}

	events := make([]webQuotation.ApprovalResponse, len(approvals))
	for i, a := range approvals {
		events[i] = webQuotation.ApprovalResponse{
			Version: a.Version, ActorName: a.ActorName, ActorRole: a.ActorRole,
			Action: a.Action, Comment: a.Comment, CreatedAt: a.CreatedAt,
		}
	}

	var signature *webQuotation.ApprovalSignatureResponse
	if q.ApprovedByName != "" { // set only by Approve, and approved is final
		signature = &webQuotation.ApprovalSignatureResponse{
			Name: q.ApprovedByName, JobTitle: q.ApprovedByJobTitle, HasSignature: q.ApprovedSignatureId != 0,
		}
	}

	return webQuotation.QuotationResponse{
		Id: q.Id, QuoteNumber: q.QuoteNumber,
		SalesUserId: q.SalesUserId, SalesName: q.SalesName,
		CreatedByUserId: q.CreatedByUserId, CreatedByName: q.CreatedByName,
		IsProxyEntry: q.CreatedByUserId != q.SalesUserId,
		CustomerId:   q.CustomerId, CustomerName: q.CustomerName, CustomerTaxId: q.CustomerTaxId,
		BrandId: q.BrandId, BrandName: q.BrandName,
		RateCardVersionCode: q.RateCardVersionCode,
		AttentionTo:         q.AttentionTo, JobTitle: q.JobTitle,
		ContactPhone: q.ContactPhone, ContactEmail: q.ContactEmail,
		CampaignYear: q.CampaignYear, ValidUntil: q.ValidUntil,
		Discount: q.Discount, TaxRate: q.TaxRate, PaymentTerms: q.PaymentTerms, TermsConditions: q.TermsConditions,
		Status:               q.Status,
		ApprovalTrack:        approvalTrackOf(q),
		IsEditable:           q.Status == StatusDraft || q.Status == StatusReturned,
		RequiredApproverName: q.RequiredApproverName, RequiredApproverJobTitle: q.RequiredApproverJobTitle,
		Version: q.Version,
		Pricing: webQuotation.PricingResponse{
			PlacementGross: q.PlacementGross, PlacementDiscountAmount: q.PlacementDiscountAmount,
			PlacementNet: q.PlacementNet, BonusGross: q.BonusGross, BonusNet: q.BonusNet,
			TotalGross: q.TotalGross, TotalNet: q.TotalNet,
			EffectiveDiscountAmount: q.EffectiveDiscountAmount,
			EffectiveDiscountRate:   q.EffectiveDiscountRate,
			Tax:                     q.Tax, TotalIncludingTax: q.TotalIncludingTax,
		},
		Selections: selections, Approvals: events,
		Campaign:  campaignFromSelections(q.Selections),
		CreatedAt: q.CreatedAt, UpdatedAt: q.UpdatedAt, ApprovedAt: q.ApprovedAt,
		ApprovalSignature: signature,
	}
}

// campaignFromSelections gives a fully loaded quotation the same summary a list row
// carries. A list row has no selections loaded, so FindAll fills it from
// FindCampaignLines instead.
func campaignFromSelections(selections []models.QuotationSelection) []webQuotation.CampaignLineResponse {
	if len(selections) == 0 {
		return nil
	}

	lines := make([]webQuotation.CampaignLineResponse, len(selections))
	for i, s := range selections {
		lines[i] = webQuotation.CampaignLineResponse{
			Kind: s.Kind, Mode: s.Mode, PackageName: s.SalesPackageName,
			BuildingCount: len(s.Items), Weeks: s.Weeks,
		}
	}

	return lines
}

// ---------------------------------------------------------------------------

func isPending(status string) bool {
	return status == StatusPendingManager ||
		status == StatusPendingBusinessControl ||
		status == StatusPendingCEO
}

func hasKind(selections []models.QuotationSelection, kind string) bool {
	for _, s := range selections {
		if s.Kind == kind {
			return true
		}
	}

	return false
}

func isBlank(value string) bool { return strings.TrimSpace(value) == "" }

func errorsIs(err, target error) bool { return errors.Is(err, target) }

func max(a, b int) int {
	if a > b {
		return a
	}

	return b
}

// approvalTrackOf is the track a quotation was submitted on, or, for a draft, the one
// its owner's role would take.
func approvalTrackOf(q models.Quotation) string {
	if q.ApprovalTrack != "" {
		return q.ApprovalTrack
	}

	return TrackForOwnerRole(q.SalesRole)
}
