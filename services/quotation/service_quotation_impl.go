package quotation

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/malikabdulaziz/tmn-backend/exceptions"
	"github.com/malikabdulaziz/tmn-backend/helpers"
	"github.com/malikabdulaziz/tmn-backend/models"
	repositoriesBrand "github.com/malikabdulaziz/tmn-backend/repositories/brand"
	repositoriesBuilding "github.com/malikabdulaziz/tmn-backend/repositories/building"
	repositoriesBuildingPrice "github.com/malikabdulaziz/tmn-backend/repositories/buildingprice"
	repositoriesCustomer "github.com/malikabdulaziz/tmn-backend/repositories/customer"
	repositoriesQuotation "github.com/malikabdulaziz/tmn-backend/repositories/quotation"
	repositoriesSalesAssignment "github.com/malikabdulaziz/tmn-backend/repositories/salesassignment"
	repositoriesSalesPackage "github.com/malikabdulaziz/tmn-backend/repositories/salespackage"
	repositoriesUser "github.com/malikabdulaziz/tmn-backend/repositories/user"
	servicesSalesAssignment "github.com/malikabdulaziz/tmn-backend/services/salesassignment"
	webQuotation "github.com/malikabdulaziz/tmn-backend/web/quotation"
)

// DefaultValidityDays matches the real template: prepared 22 June, valid until
// 22 July.
const DefaultValidityDays = 30

// QuoteNumberLocation is the clock a quotation number's month and year are read on:
// WIB, so a quotation created at 06:00 WIB on the 1st is not filed under the previous
// month by the UTC server.
var QuoteNumberLocation = helpers.BusinessLocation

type ServiceQuotationImpl struct {
	DB *sql.DB
	repositoriesQuotation.RepositoryQuotationInterface
	RepositoryBuildingPrice   repositoriesBuildingPrice.RepositoryBuildingPriceInterface
	RepositoryBuilding        repositoriesBuilding.RepositoryBuildingInterface
	RepositoryCustomer        repositoriesCustomer.RepositoryCustomerInterface
	RepositoryBrand           repositoriesBrand.RepositoryBrandInterface
	RepositoryUser            repositoriesUser.RepositoryUserInterface
	RepositorySalesAssignment repositoriesSalesAssignment.RepositorySalesAssignmentInterface
	RepositorySalesPackage    repositoriesSalesPackage.RepositorySalesPackageInterface
	Thresholds                Thresholds
}

func NewServiceQuotationImpl(
	db *sql.DB,
	repoQuotation repositoriesQuotation.RepositoryQuotationInterface,
	repoBuildingPrice repositoriesBuildingPrice.RepositoryBuildingPriceInterface,
	repoBuilding repositoriesBuilding.RepositoryBuildingInterface,
	repoCustomer repositoriesCustomer.RepositoryCustomerInterface,
	repoBrand repositoriesBrand.RepositoryBrandInterface,
	repoUser repositoriesUser.RepositoryUserInterface,
	repoSalesAssignment repositoriesSalesAssignment.RepositorySalesAssignmentInterface,
	repoSalesPackage repositoriesSalesPackage.RepositorySalesPackageInterface,
) ServiceQuotationInterface {
	return &ServiceQuotationImpl{
		DB:                           db,
		RepositoryQuotationInterface: repoQuotation,
		RepositoryBuildingPrice:      repoBuildingPrice,
		RepositoryBuilding:           repoBuilding,
		RepositoryCustomer:           repoCustomer,
		RepositoryBrand:              repoBrand,
		RepositoryUser:               repoUser,
		RepositorySalesAssignment:    repoSalesAssignment,
		RepositorySalesPackage:       repoSalesPackage,
		Thresholds:                   DefaultThresholds(),
	}
}

// txDirectory adapts the user repository to the ApproverDirectory the pure routing
// function needs, binding it to one transaction.
type txDirectory struct {
	ctx  context.Context
	tx   *sql.Tx
	repo repositoriesUser.RepositoryUserInterface
}

func (d txDirectory) FindUsersByRole(role string) ([]models.User, error) {
	return d.repo.FindByRole(d.ctx, d.tx, role)
}

// ---------------------------------------------------------------------------
// Reads
// ---------------------------------------------------------------------------

func (s *ServiceQuotationImpl) FindAll(ctx context.Context, request webQuotation.QuotationRequestFindAll, actor Actor) ([]webQuotation.QuotationResponse, int) {
	tx, err := s.DB.Begin()
	helpers.PanicIfError(err)
	defer helpers.CommitOrRollback(tx)

	scope := s.scopeFor(request, actor)

	list, err := s.RepositoryQuotationInterface.FindAll(ctx, tx, request.GetTake(), request.GetSkip(),
		request.GetOrderBy(), request.GetOrderDirection(), scope)
	helpers.PanicIfError(err)

	total, err := s.RepositoryQuotationInterface.CountAll(ctx, tx, scope)
	helpers.PanicIfError(err)

	ids := make([]int, len(list))
	for i, item := range list {
		ids[i] = item.Id
	}
	lines, err := s.RepositoryQuotationInterface.FindCampaignLines(ctx, tx, ids)
	helpers.PanicIfError(err)

	campaigns := map[int][]webQuotation.CampaignLineResponse{}
	for _, l := range lines {
		campaigns[l.QuotationId] = append(campaigns[l.QuotationId], webQuotation.CampaignLineResponse{
			Kind: l.Kind, Mode: l.Mode, PackageName: l.SalesPackageName,
			BuildingCount: l.BuildingCount, Weeks: l.Weeks,
		})
	}

	responses := make([]webQuotation.QuotationResponse, len(list))
	for i, item := range list {
		responses[i] = toResponse(item, nil)

		// Always a list on a list row, even when nothing is selected yet, so the
		// client can tell "no selection" from "not loaded".
		responses[i].Campaign = campaigns[item.Id]
		if responses[i].Campaign == nil {
			responses[i].Campaign = []webQuotation.CampaignLineResponse{}
		}
	}

	return responses, total
}

// scopeFor is the visibility rule.
//
// A quotation admin (admin, sales admin) sees everything. Everyone else sees only
// their own pipeline -- what they own plus what they entered for someone else --
// unless they are explicitly asking for their approval queue: an approver must be
// able to read a quotation they did not write in order to decide on it. "mine"
// narrows a quotation admin to their own pipeline the same way.
func (s *ServiceQuotationImpl) scopeFor(request webQuotation.QuotationRequestFindAll, actor Actor) repositoriesQuotation.ListScope {
	scope := repositoriesQuotation.ListScope{Status: request.Status, Search: request.GetSearch()}

	switch {
	case request.AwaitingMe:
		scope.AwaitingApprovalByUserId = actor.UserId
	case request.Mine:
		scope.MineUserId = actor.UserId
	case IsQuotationAdmin(actor.Role):
		// unrestricted
	default:
		scope.MineUserId = actor.UserId
	}

	return scope
}

func (s *ServiceQuotationImpl) FindById(ctx context.Context, id int, actor Actor) webQuotation.QuotationResponse {
	tx, err := s.DB.Begin()
	helpers.PanicIfError(err)
	defer helpers.CommitOrRollback(tx)

	quotation := s.mustFind(ctx, tx, id)

	// Loaded before the check, not after: the audit trail is part of who may read.
	approvals, err := s.RepositoryQuotationInterface.FindApprovals(ctx, tx, id)
	helpers.PanicIfError(err)

	s.assertCanRead(quotation, approvals, actor)

	return toResponse(quotation, approvals)
}

// DashboardCounts counts the status tabs. By default it covers the caller's own
// pipeline (owned or entered). everyone asks for the whole pipeline instead, which
// only a quotation admin gets: anyone else asking is counted on their own pipeline,
// exactly as the list would scope them.
func (s *ServiceQuotationImpl) DashboardCounts(ctx context.Context, actor Actor, everyone bool) webQuotation.DashboardCounts {
	tx, err := s.DB.Begin()
	helpers.PanicIfError(err)
	defer helpers.CommitOrRollback(tx)

	scope := repositoriesQuotation.ListScope{MineUserId: actor.UserId}
	if everyone && IsQuotationAdmin(actor.Role) {
		scope = repositoriesQuotation.ListScope{}
	}

	byStatus, err := s.RepositoryQuotationInterface.CountByStatus(ctx, tx, scope)
	helpers.PanicIfError(err)

	counts := webQuotation.DashboardCounts{
		Draft:    byStatus[StatusDraft],
		Returned: byStatus[StatusReturned],
		Approved: byStatus[StatusApproved],
	}
	counts.Pending = byStatus[StatusPendingManager] +
		byStatus[StatusPendingBusinessControl] + byStatus[StatusPendingCEO]
	for _, n := range byStatus {
		counts.All += n
	}

	awaiting, err := s.RepositoryQuotationInterface.CountAll(ctx, tx,
		repositoriesQuotation.ListScope{AwaitingApprovalByUserId: actor.UserId})
	helpers.PanicIfError(err)
	counts.AwaitingMe = awaiting

	return counts
}

// ---------------------------------------------------------------------------
// Writes
// ---------------------------------------------------------------------------

func (s *ServiceQuotationImpl) Create(ctx context.Context, request webQuotation.CreateQuotationRequest, actor Actor) webQuotation.QuotationResponse {
	tx, err := s.DB.Begin()
	helpers.PanicIfError(err)
	defer helpers.CommitOrRollback(tx)

	ownerId := request.SalesOwnerUserId
	if ownerId == 0 {
		ownerId = actor.UserId
	}
	s.assertCanCreateFor(ctx, tx, actor, ownerId)
	brand := s.assertCustomerAndBrand(ctx, tx, request.CustomerId, request.BrandId, ownerId, actor)

	now := helpers.BusinessNow()

	year := request.CampaignYear
	if year == 0 {
		year = now.Year()
	}

	// The number carries the month and year the quotation was created, in Jakarta
	// time, not the campaign's.
	number, err := s.RepositoryQuotationInterface.NextQuoteNumber(ctx, tx, now)
	helpers.PanicIfError(err)

	validUntil := request.ValidUntil
	if validUntil == "" {
		validUntil = time.Now().AddDate(0, 0, DefaultValidityDays).Format("2006-01-02")
	}

	taxRate := request.TaxRate
	if taxRate == 0 {
		taxRate = DefaultTaxRate
	}

	// The seller's wording, which the wizard prefills from the brand; failing that the
	// brand's own terms, then the template's (2026-11-27).
	paymentTerms := initialPaymentTerms(request.PaymentTerms, brand)
	termsConditions := initialTermsConditions(request.TermsConditions, brand.TermsConditions,
		func() string { return s.masterTermsConditions(ctx, tx) })

	lines := s.buildLines(ctx, tx, request.Placement, request.Bonus, request.Discount)

	created, err := s.RepositoryQuotationInterface.Create(ctx, tx, models.Quotation{
		QuoteNumber:     number,
		SalesUserId:     ownerId,
		CreatedByUserId: actor.UserId,
		CustomerId:      request.CustomerId,
		BrandId:         request.BrandId,
		AttentionTo:     request.AttentionTo,
		JobTitle:        request.JobTitle,
		ContactPhone:    request.ContactPhone,
		ContactEmail:    request.ContactEmail,
		CampaignYear:    year,
		ValidUntil:      validUntil,
		Discount:        approvalDiscountOf(lines),
		TaxRate:         taxRate,
		PaymentTerms:    paymentTerms,
		TermsConditions: termsConditions,
		Status:          StatusDraft,
	})
	helpers.PanicIfError(err)

	helpers.PanicIfError(s.RepositoryQuotationInterface.ReplaceSelections(ctx, tx, created.Id, lines))

	return toResponse(s.mustFind(ctx, tx, created.Id), nil)
}

func (s *ServiceQuotationImpl) Update(ctx context.Context, request webQuotation.UpdateQuotationRequest, id int, actor Actor) webQuotation.QuotationResponse {
	tx, err := s.DB.Begin()
	helpers.PanicIfError(err)
	defer helpers.CommitOrRollback(tx)

	existing := s.mustFindEditable(ctx, tx, id, actor)
	// The assignment is checked when the quotation moves to another customer or brand,
	// not on every save: a draft raised while the assignment was live may still be
	// finished after it expires or is set inactive.
	if request.CustomerId != existing.CustomerId || request.BrandId != existing.BrandId {
		s.assertCustomerAndBrand(ctx, tx, request.CustomerId, request.BrandId, existing.SalesUserId, actor)
	}

	existing.CustomerId = request.CustomerId
	existing.BrandId = request.BrandId
	existing.AttentionTo = request.AttentionTo
	existing.JobTitle = request.JobTitle
	existing.ContactPhone = request.ContactPhone
	existing.ContactEmail = request.ContactEmail
	lines := s.buildLines(ctx, tx, request.Placement, request.Bonus, request.Discount)
	existing.Discount = approvalDiscountOf(lines)
	if request.CampaignYear > 0 {
		existing.CampaignYear = request.CampaignYear
	}
	if request.ValidUntil != "" {
		existing.ValidUntil = request.ValidUntil
	}
	if request.TaxRate > 0 {
		existing.TaxRate = request.TaxRate
	}
	if terms := NormalizePaymentTerms(request.PaymentTerms); terms != "" {
		existing.PaymentTerms = terms
	}
	if terms := NormalizePaymentTerms(request.TermsConditions); terms != "" {
		existing.TermsConditions = terms
	}

	helpers.PanicIfError(s.RepositoryQuotationInterface.UpdateDraft(ctx, tx, existing))
	helpers.PanicIfError(s.RepositoryQuotationInterface.ReplaceSelections(ctx, tx, id, lines))

	return toResponse(s.mustFind(ctx, tx, id), nil)
}

func (s *ServiceQuotationImpl) Delete(ctx context.Context, id int, actor Actor) {
	tx, err := s.DB.Begin()
	helpers.PanicIfError(err)
	defer helpers.CommitOrRollback(tx)

	s.mustFindEditable(ctx, tx, id, actor)
	helpers.PanicIfError(s.RepositoryQuotationInterface.Delete(ctx, tx, id))
}

// Submit prices the quotation server-side, resolves the approver, and records an
// immutable version snapshot.
//
// The client never supplies money. Everything is recomputed here from the current
// rate card, so a stale or tampered client cannot change what is charged.
func (s *ServiceQuotationImpl) Submit(ctx context.Context, id int, actor Actor) webQuotation.QuotationResponse {
	tx, err := s.DB.Begin()
	helpers.PanicIfError(err)
	defer helpers.CommitOrRollback(tx)

	quotation := s.mustFindEditable(ctx, tx, id, actor)

	if len(quotation.Selections) == 0 {
		panic(exceptions.NewBadRequestError("this quotation has nothing selected"))
	}
	if !hasKind(quotation.Selections, models.SelectionKindPlacement) {
		panic(exceptions.NewBadRequestError("a quotation needs a placement; bonus alone cannot be sold"))
	}

	// Re-price every line at current prices, then add each side up. The gross was
	// worked out when the line was priced, campaign multipliers included; dividing it
	// back into a weekly rate here would lose precision and re-apply them.
	priced := make([]models.QuotationSelection, len(quotation.Selections))
	for i, selection := range quotation.Selections {
		priced[i] = s.repriceSelection(ctx, tx, selection)
	}
	input := pricingInputFor(priced, quotation.TaxRate)

	summary, err := CalculatePricing(input)
	if err != nil {
		panic(exceptions.NewBadRequestError(err.Error()))
	}

	// The quotation routes on the whole deal's discount, Bonus included, worked out
	// from the repriced lines (2026-11-30), and stores it as its discount.
	quotation.Discount = summary.ApprovalDiscount

	// The owner's role picks the approval track (2026-11-15): the owner, not whoever
	// entered the quotation.
	owner, err := s.RepositoryUser.FindById(ctx, tx, quotation.SalesUserId)
	helpers.PanicIfError(err)

	route, err := ResolveApprovalRoute(quotation.Discount, owner.Id, owner.Role, s.Thresholds,
		txDirectory{ctx: ctx, tx: tx, repo: s.RepositoryUser})
	if err != nil {
		panic(exceptions.NewBadRequestError(approvalErrorMessage(err)))
	}

	// A CEO's own quotation in the CEO's band is approved on submit, and prints the
	// CEO's signature: refuse before anything is written when there is none.
	if route.AutoApproved && !owner.HasSignature() {
		panic(exceptions.NewBadRequestError(ErrOwnSignatureRequired.Error()))
	}

	helpers.PanicIfError(s.RepositoryQuotationInterface.ReplaceSelections(ctx, tx, id, priced))

	isResubmission := quotation.Status == StatusReturned
	if isResubmission {
		quotation.Version++
	}

	quotation.Status = route.Status
	quotation.RequiredApproverUserId = route.ApproverId
	quotation.ApprovalTrack = route.Track
	applyPricing(&quotation, summary)
	quotation.ApprovedAt = ""
	if route.AutoApproved {
		// Recorded as submitted first, then approved by the owner below.
		quotation.Status = StatusPendingCEO
	}

	helpers.PanicIfError(s.RepositoryQuotationInterface.UpdatePricingAndStatus(ctx, tx, quotation))

	snapshot, err := json.Marshal(quotation)
	helpers.PanicIfError(err)
	helpers.PanicIfError(s.RepositoryQuotationInterface.CreateVersionSnapshot(ctx, tx, id, quotation.Version, snapshot, route.ApproverId))

	action := models.ApprovalActionSubmitted
	if isResubmission {
		action = models.ApprovalActionResubmitted
	}
	helpers.PanicIfError(s.RepositoryQuotationInterface.CreateApproval(ctx, tx, models.QuotationApproval{
		QuotationId: id, Version: quotation.Version, ActorUserId: actor.UserId,
		ActorRole: actor.Role, Action: action,
	}))

	if route.AutoApproved {
		s.completeApproval(ctx, tx, quotation, owner, route.ApproverRole, AutoApprovedComment)
	}

	return toResponse(s.mustFind(ctx, tx, id), nil)
}

func (s *ServiceQuotationImpl) Approve(ctx context.Context, id int, actor Actor) webQuotation.QuotationResponse {
	tx, err := s.DB.Begin()
	helpers.PanicIfError(err)
	defer helpers.CommitOrRollback(tx)

	quotation := s.mustFindPendingForApprover(ctx, tx, id, actor)

	approver, err := s.RepositoryUser.FindById(ctx, tx, actor.UserId)
	helpers.PanicIfError(err)

	s.completeApproval(ctx, tx, quotation, approver, actor.Role, "")

	return toResponse(s.mustFind(ctx, tx, id), nil)
}

// Return sends a quotation back to its owner. The comment is mandatory -- the
// database enforces it too, but refusing here gives a readable message.
func (s *ServiceQuotationImpl) Return(ctx context.Context, id int, comment string, actor Actor) webQuotation.QuotationResponse {
	tx, err := s.DB.Begin()
	helpers.PanicIfError(err)
	defer helpers.CommitOrRollback(tx)

	if isBlank(comment) {
		panic(exceptions.NewBadRequestError("a reason is required when returning a quotation"))
	}

	quotation := s.mustFindPendingForApprover(ctx, tx, id, actor)

	quotation.Status = StatusReturned
	quotation.RequiredApproverUserId = 0
	quotation.ApprovedAt = ""
	helpers.PanicIfError(s.RepositoryQuotationInterface.UpdatePricingAndStatus(ctx, tx, quotation))

	helpers.PanicIfError(s.RepositoryQuotationInterface.CreateApproval(ctx, tx, models.QuotationApproval{
		QuotationId: id, Version: quotation.Version, ActorUserId: actor.UserId,
		ActorRole: actor.Role, Action: models.ApprovalActionReturned, Comment: comment,
	}))

	return toResponse(s.mustFind(ctx, tx, id), nil)
}

// PreviewPricing runs the same functions Submit will, so the figure the wizard shows
// is the figure the seller gets.
func (s *ServiceQuotationImpl) PreviewPricing(ctx context.Context, request webQuotation.PricingPreviewRequest, actor Actor) webQuotation.PricingPreviewResponse {
	tx, err := s.DB.Begin()
	helpers.PanicIfError(err)
	defer helpers.CommitOrRollback(tx)

	taxRate := request.TaxRate
	if taxRate == 0 {
		taxRate = DefaultTaxRate
	}

	lines := s.buildLines(ctx, tx, request.Placement, request.Bonus, request.Discount)
	input := pricingInputFor(lines, taxRate)

	sections := make([]webQuotation.SelectionResponse, len(lines))
	for i, line := range lines {
		sections[i] = toSelectionResponse(line)
	}

	summary, err := CalculatePricing(input)
	if err != nil {
		panic(exceptions.NewBadRequestError(err.Error()))
	}

	return webQuotation.PricingPreviewResponse{
		Pricing:  toPricingResponse(summary),
		Approval: s.approvalHint(ctx, tx, summary.ApprovalDiscount, s.previewOwnerId(request.SalesUserId, actor)),
		Sections: sections,
	}
}

// approvalHint answers "who will approve this" before submit, without failing the
// request when the directory is incomplete -- the wizard should still price.
func (s *ServiceQuotationImpl) approvalHint(ctx context.Context, tx *sql.Tx, discount float64, ownerId int) webQuotation.ApprovalHint {
	band := s.Thresholds.GetDiscountBand(discount)

	// The owner's role picks the track (2026-11-15). An owner that cannot be loaded
	// previews the sales track, and submit will say what is wrong.
	ownerRole := models.RoleSales
	if owner, err := s.RepositoryUser.FindById(ctx, tx, ownerId); err == nil {
		ownerRole = owner.Role
	}
	track := TrackForOwnerRole(ownerRole)

	hint := webQuotation.ApprovalHint{Discount: discount, Band: band, Track: track, ApproverRole: RoleForTrack(band, track)}

	route, err := ResolveApprovalRoute(discount, ownerId, ownerRole, s.Thresholds,
		txDirectory{ctx: ctx, tx: tx, repo: s.RepositoryUser})
	if err != nil {
		hint.Reason = approvalErrorMessage(err)

		return hint
	}

	approver, err := s.RepositoryUser.FindById(ctx, tx, route.ApproverId)
	if err == nil {
		hint.ApproverName = approver.Name
	}
	hint.ApproverRole = route.ApproverRole
	hint.AutoApproved = route.AutoApproved
	hint.Resolvable = true

	return hint
}

// previewOwnerId is whose quotation the wizard is pricing. A quotation admin entering
// one for someone else names the owner; everyone else prices their own.
func (s *ServiceQuotationImpl) previewOwnerId(requested int, actor Actor) int {
	if requested > 0 && IsQuotationAdmin(actor.Role) {
		return requested
	}

	return actor.UserId
}

func approvalErrorMessage(err error) string {
	switch {
	case errorsIs(err, ErrNoApproverForRole):
		return "no user holds the approver role this discount requires; assign one under Administration > Users"
	case errorsIs(err, ErrAmbiguousApproverForRole):
		return "more than one user holds the approver role this discount requires; exactly one is needed"
	default:
		return err.Error()
	}
}

// ApprovalSignatureImage returns the signature an approved quotation was signed with,
// to whoever may read the quotation (2026-11-12).
func (s *ServiceQuotationImpl) ApprovalSignatureImage(ctx context.Context, id int, actor Actor) []byte {
	tx, err := s.DB.Begin()
	helpers.PanicIfError(err)
	defer helpers.CommitOrRollback(tx)

	quotation := s.mustFind(ctx, tx, id)
	approvals, err := s.RepositoryQuotationInterface.FindApprovals(ctx, tx, id)
	helpers.PanicIfError(err)
	s.assertCanRead(quotation, approvals, actor)

	if quotation.Status != StatusApproved || quotation.ApprovedSignatureId == 0 {
		panic(exceptions.NewNotFoundError("this quotation has no approval signature"))
	}

	signature, err := s.RepositoryUser.FindSignatureById(ctx, tx, quotation.ApprovedSignatureId)
	if err == sql.ErrNoRows {
		panic(exceptions.NewNotFoundError("this quotation has no approval signature"))
	}
	helpers.PanicIfError(err)

	return signature.Content
}

// completeApproval marks a quotation approved by approver and does everything an
// approval does: the audit row, the signature snapshot and the assignment renewal.
// Used by Approve and by a CEO's own quotation, approved on submit (2026-11-15).
func (s *ServiceQuotationImpl) completeApproval(
	ctx context.Context, tx *sql.Tx, quotation models.Quotation, approver models.User, role string, comment string,
) {
	// The approved document prints the approver's signature, so there must be one
	// (2026-11-12). Copied as it is now, so later changes leave this document alone.
	if !approver.HasSignature() {
		panic(exceptions.NewBadRequestError(ErrSignatureRequired.Error()))
	}

	quotation.Status = StatusApproved
	quotation.ApprovedAt = time.Now().Format(time.RFC3339)
	quotation.RequiredApproverUserId = 0
	helpers.PanicIfError(s.RepositoryQuotationInterface.UpdatePricingAndStatus(ctx, tx, quotation))

	helpers.PanicIfError(s.RepositoryQuotationInterface.CreateApproval(ctx, tx, models.QuotationApproval{
		QuotationId: quotation.Id, Version: quotation.Version, ActorUserId: approver.Id,
		ActorRole: role, Action: models.ApprovalActionApproved, Comment: comment,
	}))

	helpers.PanicIfError(s.RepositoryQuotationInterface.SetApprovalSignature(ctx, tx, quotation.Id, models.QuotationApprovalSignature{
		UserId: approver.Id, Name: approver.Name, JobTitle: approver.JobTitle, SignatureId: approver.SignatureId,
	}))

	// An approved quotation keeps the brand with its PIC for another term from today.
	// Nothing is renewed when the brand has moved to another PIC or the term already
	// expired: expired assignments are history.
	today := helpers.BusinessToday()
	_, err := s.RepositorySalesAssignment.RenewExpiry(ctx, tx, quotation.CustomerId, quotation.BrandId,
		quotation.SalesUserId, today, servicesSalesAssignment.TermExpiry(today))
	helpers.PanicIfError(err)
}

// AutoApprovedComment is recorded on a CEO's own quotation, approved on submit.
const AutoApprovedComment = "Approved on submit: the owner is the CEO, the top approver."
