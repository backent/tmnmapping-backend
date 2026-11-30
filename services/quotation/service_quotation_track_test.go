package quotation_test

import (
	"context"
	"testing"

	"github.com/malikabdulaziz/tmn-backend/exceptions"
	"github.com/malikabdulaziz/tmn-backend/models"
	service "github.com/malikabdulaziz/tmn-backend/services/quotation"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

// Approval tracks by owner role, and the CEO's own quotation approved on submit
// (2026-11-15).

// submittable is a draft owned by ownerId, entered by the sales admin (id 7), with a
// placement that prices.
func submittable(ownerId int, discount float64) models.Quotation {
	q := draftQuotation(5, ownerId)
	q.CreatedByUserId = 7
	q.CustomerId, q.BrandId = 1, 2
	q.Discount = discount
	q.Selections[0].Discount = discount // one line, no bonus: the line's discount routes
	q.Selections[0].TvcDurationSeconds = 15
	q.Selections[0].Spots = 180

	return q
}

func enteringSalesAdmin() service.Actor { return service.Actor{UserId: 7, Role: models.RoleSalesAdmin} }

func approverDirectory(d svcDeps) {
	d.user.On("FindByRole", mock.Anything, mock.Anything, models.RoleHeadOfSales).
		Return([]models.User{{Id: 10, Name: "Ayu"}}, nil).Maybe()
	d.user.On("FindByRole", mock.Anything, mock.Anything, models.RoleHeadOfBusinessControl).
		Return([]models.User{{Id: 20, Name: "April"}}, nil).Maybe()
	d.user.On("FindByRole", mock.Anything, mock.Anything, models.RoleCEO).
		Return([]models.User{{Id: 30, Name: "Thomas"}}, nil).Maybe()
}

func priceable(d svcDeps) {
	d.building.On("FindByIds", mock.Anything, mock.Anything, []int{1}).
		Return([]models.Building{buildingAt(1, "A", 10, 100)}, nil)
	d.buildingPrice.On("FindPricesByBuildingIds", mock.Anything, mock.Anything, []int{1}).
		Return(map[int]int64{1: 1_000_000}, nil)
}

// The quotation belongs to the PIC, not to the sales admin who entered it: an owner
// outside sales goes straight to Business Control, and the track is stored.
func TestSubmit_OwnerOutsideSalesGoesToBusinessControl(t *testing.T) {
	svc, d, assertMock := newQuotationService(t, true)

	d.quotation.On("FindById", mock.Anything, mock.Anything, 5).Return(submittable(40, 50), nil)
	d.user.On("FindById", mock.Anything, mock.Anything, 40).
		Return(models.User{Id: 40, Name: "Rudi", Role: models.RoleAdmin}, nil)
	approverDirectory(d)
	priceable(d)
	d.quotation.On("ReplaceSelections", mock.Anything, mock.Anything, 5, mock.Anything).Return(nil)
	d.quotation.On("UpdatePricingAndStatus", mock.Anything, mock.Anything, mock.MatchedBy(func(q models.Quotation) bool {
		return q.Status == service.StatusPendingBusinessControl && q.RequiredApproverUserId == 20 &&
			q.ApprovalTrack == service.TrackExecutive
	})).Return(nil).Once()
	d.quotation.On("CreateVersionSnapshot", mock.Anything, mock.Anything, 5, 1, mock.Anything, 20).Return(nil)
	d.quotation.On("CreateApproval", mock.Anything, mock.Anything, mock.MatchedBy(func(a models.QuotationApproval) bool {
		return a.Action == models.ApprovalActionSubmitted && a.ActorUserId == 7
	})).Return(nil).Once()

	svc.Submit(context.Background(), 5, enteringSalesAdmin())

	d.quotation.AssertExpectations(t)
	d.quotation.AssertNotCalled(t, "SetApprovalSignature", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
	assertMock()
}

// A sales owner keeps Head of Sales, even when a sales admin entered the quotation.
func TestSubmit_SalesOwnerKeepsHeadOfSales(t *testing.T) {
	svc, d, assertMock := newQuotationService(t, true)

	d.quotation.On("FindById", mock.Anything, mock.Anything, 5).Return(submittable(111, 50), nil)
	d.user.On("FindById", mock.Anything, mock.Anything, 111).
		Return(models.User{Id: 111, Role: models.RoleSales}, nil)
	approverDirectory(d)
	priceable(d)
	d.quotation.On("ReplaceSelections", mock.Anything, mock.Anything, 5, mock.Anything).Return(nil)
	d.quotation.On("UpdatePricingAndStatus", mock.Anything, mock.Anything, mock.MatchedBy(func(q models.Quotation) bool {
		return q.Status == service.StatusPendingManager && q.RequiredApproverUserId == 10 &&
			q.ApprovalTrack == service.TrackSales
	})).Return(nil).Once()
	d.quotation.On("CreateVersionSnapshot", mock.Anything, mock.Anything, 5, 1, mock.Anything, 10).Return(nil)
	d.quotation.On("CreateApproval", mock.Anything, mock.Anything, mock.Anything).Return(nil).Once()

	svc.Submit(context.Background(), 5, enteringSalesAdmin())

	d.quotation.AssertExpectations(t)
	assertMock()
}

// The CEO is the top of the chain: their own quotation in the CEO's band is approved
// on submit, by the CEO, with the CEO's signature, and the brand's term renewed.
func TestSubmit_CeoOwnQuotationIsApprovedOnSubmit(t *testing.T) {
	svc, d, assertMock := newQuotationService(t, true)

	ceo := models.User{Id: 30, Name: "Thomas", Role: models.RoleCEO, JobTitle: "Chief Executive Officer", SignatureId: 41}
	d.quotation.On("FindById", mock.Anything, mock.Anything, 5).Return(submittable(30, 75), nil)
	d.user.On("FindById", mock.Anything, mock.Anything, 30).Return(ceo, nil)
	approverDirectory(d)
	priceable(d)
	d.quotation.On("ReplaceSelections", mock.Anything, mock.Anything, 5, mock.Anything).Return(nil)
	d.quotation.On("UpdatePricingAndStatus", mock.Anything, mock.Anything, mock.MatchedBy(func(q models.Quotation) bool {
		return q.Status == service.StatusPendingCEO
	})).Return(nil).Once()
	d.quotation.On("UpdatePricingAndStatus", mock.Anything, mock.Anything, mock.MatchedBy(func(q models.Quotation) bool {
		return q.Status == service.StatusApproved && q.ApprovedAt != "" && q.ApprovalTrack == service.TrackExecutive
	})).Return(nil).Once()
	d.quotation.On("CreateVersionSnapshot", mock.Anything, mock.Anything, 5, 1, mock.Anything, 30).Return(nil)
	d.quotation.On("CreateApproval", mock.Anything, mock.Anything, mock.MatchedBy(func(a models.QuotationApproval) bool {
		return a.Action == models.ApprovalActionSubmitted && a.ActorUserId == 7
	})).Return(nil).Once()
	d.quotation.On("CreateApproval", mock.Anything, mock.Anything, mock.MatchedBy(func(a models.QuotationApproval) bool {
		return a.Action == models.ApprovalActionApproved && a.ActorUserId == 30 &&
			a.ActorRole == models.RoleCEO && a.Comment == service.AutoApprovedComment
	})).Return(nil).Once()
	d.quotation.On("SetApprovalSignature", mock.Anything, mock.Anything, 5, models.QuotationApprovalSignature{
		UserId: 30, Name: "Thomas", JobTitle: "Chief Executive Officer", SignatureId: 41,
	}).Return(nil).Once()
	d.assignment.On("RenewExpiry", mock.Anything, mock.Anything, 1, 2, 30, mock.Anything, mock.Anything).
		Return(true, nil).Once()

	svc.Submit(context.Background(), 5, enteringSalesAdmin())

	d.quotation.AssertExpectations(t)
	d.assignment.AssertExpectations(t)
	assertMock()
}

// Approved on submit means the CEO's signature is printed: without one, nothing is
// written.
func TestSubmit_CeoOwnQuotationNeedsTheCeosSignature(t *testing.T) {
	svc, d, assertMock := newQuotationService(t, false)

	d.quotation.On("FindById", mock.Anything, mock.Anything, 5).Return(submittable(30, 75), nil)
	d.user.On("FindById", mock.Anything, mock.Anything, 30).
		Return(models.User{Id: 30, Name: "Thomas", Role: models.RoleCEO}, nil)
	approverDirectory(d)
	priceable(d)

	assert.PanicsWithValue(t,
		exceptions.NewBadRequestError(service.ErrOwnSignatureRequired.Error()),
		func() { svc.Submit(context.Background(), 5, enteringSalesAdmin()) })

	d.quotation.AssertNotCalled(t, "ReplaceSelections", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
	d.quotation.AssertNotCalled(t, "UpdatePricingAndStatus", mock.Anything, mock.Anything, mock.Anything)
	assertMock()
}

// The wizard previews the owner a quotation admin picked, not the admin themself.
func TestPreviewPricing_UsesTheChosenOwnersTrack(t *testing.T) {
	svc, d, assertMock := newQuotationService(t, true)

	d.user.On("FindById", mock.Anything, mock.Anything, 30).
		Return(models.User{Id: 30, Name: "Thomas", Role: models.RoleCEO}, nil)
	approverDirectory(d)
	priceable(d)

	request := previewRequest(1)
	request.Discount = 75
	request.SalesUserId = 30

	response := svc.PreviewPricing(context.Background(), request, enteringSalesAdmin())

	assert.Equal(t, service.TrackExecutive, response.Approval.Track)
	assert.True(t, response.Approval.AutoApproved)
	assert.Equal(t, models.RoleCEO, response.Approval.ApproverRole)
	assertMock()
}

// A seller cannot preview someone else's track by naming them.
func TestPreviewPricing_IgnoresTheOwnerForNonAdmins(t *testing.T) {
	svc, d, assertMock := newQuotationService(t, true)

	d.user.On("FindById", mock.Anything, mock.Anything, 111).
		Return(models.User{Id: 111, Role: models.RoleSales}, nil)
	d.user.On("FindById", mock.Anything, mock.Anything, 10).Return(models.User{Id: 10, Name: "Ayu"}, nil)
	approverDirectory(d)
	priceable(d)

	request := previewRequest(1)
	request.SalesUserId = 30

	response := svc.PreviewPricing(context.Background(), request, salesActor(111))

	assert.Equal(t, service.TrackSales, response.Approval.Track)
	assert.Equal(t, models.RoleHeadOfSales, response.Approval.ApproverRole)
	d.user.AssertNotCalled(t, "FindById", mock.Anything, mock.Anything, 30)
	assertMock()
}

// A draft's track follows its owner's role; once submitted, the stored one wins.
func TestFindById_ApprovalTrack(t *testing.T) {
	cases := []struct {
		name  string
		edit  func(*models.Quotation)
		track string
	}{
		{"draft, sales owner", func(q *models.Quotation) { q.SalesRole = models.RoleSales }, service.TrackSales},
		{"draft, admin owner", func(q *models.Quotation) { q.SalesRole = models.RoleAdmin }, service.TrackExecutive},
		{"submitted on the sales track, owner since promoted", func(q *models.Quotation) {
			q.Status, q.SalesRole, q.ApprovalTrack = service.StatusPendingManager, models.RoleCEO, service.TrackSales
		}, service.TrackSales},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, d, assertMock := newQuotationService(t, true)

			q := draftQuotation(5, 111)
			tc.edit(&q)
			d.quotation.On("FindById", mock.Anything, mock.Anything, 5).Return(q, nil)
			d.quotation.On("FindApprovals", mock.Anything, mock.Anything, 5).Return([]models.QuotationApproval{}, nil)

			response := svc.FindById(context.Background(), 5, salesActor(111))

			assert.Equal(t, tc.track, response.ApprovalTrack)
			assertMock()
		})
	}
}

// The seller's spots base is what prices a selection (2026-11-15): 180 spots costs
// three base units on 60 and two on 90, and the base is stored with the selection.
func TestPreviewPricing_PricesSpotsOnTheChosenBase(t *testing.T) {
	for _, tc := range []struct {
		base, multiplier int
	}{{60, 3}, {90, 2}} {
		svc, d, assertMock := newQuotationService(t, true)

		d.user.On("FindById", mock.Anything, mock.Anything, 111).Return(models.User{Id: 111, Role: models.RoleSales}, nil)
		d.user.On("FindById", mock.Anything, mock.Anything, 10).Return(models.User{Id: 10, Name: "Ayu"}, nil)
		approverDirectory(d)
		priceable(d)

		request := previewRequest(1)
		request.Placement[0].Spots, request.Placement[0].SpotsBase = 180, tc.base

		response := svc.PreviewPricing(context.Background(), request, salesActor(111))

		assert.Equal(t, int64(1_000_000*4*tc.multiplier), response.Pricing.PlacementGross, "base %d", tc.base)
		assert.Equal(t, tc.base, response.Sections[0].SpotsBase)
		assert.Equal(t, tc.multiplier, response.Sections[0].SpotsMultiplier)
		assertMock()
	}
}

// An off-ladder pair is refused with the allowed values named.
func TestPreviewPricing_RefusesSpotsOffTheChosenBase(t *testing.T) {
	svc, d, assertMock := newQuotationService(t, false)
	priceable(d)

	request := previewRequest(1)
	request.Placement[0].Spots, request.Placement[0].SpotsBase = 120, 90

	assert.PanicsWithValue(t,
		exceptions.NewBadRequestError(service.ErrSpotsUnit.Error()),
		func() { svc.PreviewPricing(context.Background(), request, salesActor(111)) })
	assertMock()
}
