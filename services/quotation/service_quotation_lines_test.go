package quotation_test

import (
	"context"
	"testing"

	"github.com/malikabdulaziz/tmn-backend/exceptions"
	"github.com/malikabdulaziz/tmn-backend/models"
	service "github.com/malikabdulaziz/tmn-backend/services/quotation"
	webQuotation "github.com/malikabdulaziz/tmn-backend/web/quotation"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

// Several lines per side (2026-11-27): each package is its own line with its own TVC
// duration, spots and weeks. A side's gross is the sum of its lines. Since 2026-11-30
// every Placement line has its own discount too, and the quotation routes on the whole
// deal's discount, Bonus included.

// Two packages that share buildings: each keeps its own price and audience.
var (
	paketLokal = models.SalesPackage{Id: 1, Name: "Paket Lokal", PriceIdrPerWeek: 25_000_000,
		ScreenCount: 3, Traffic: 3_000, Impressions: 30_000}
	paketBaru = models.SalesPackage{Id: 2, Name: "Paket Baru", PriceIdrPerWeek: 15_000_000,
		ScreenCount: 2, Traffic: 2_000, Impressions: 20_000}
)

func packages(d svcDeps) {
	d.pkg.On("FindById", mock.Anything, mock.Anything, paketLokal.Id).Return(paketLokal, nil)
	d.pkg.On("FindById", mock.Anything, mock.Anything, paketBaru.Id).Return(paketBaru, nil)
}

func packageLine(packageId, weeks, duration, spots, base int) webQuotation.SelectionRequest {
	return webQuotation.SelectionRequest{
		Mode: models.SelectionModePackage, SalesPackageId: packageId,
		TvcDurationSeconds: duration, Weeks: weeks, Spots: spots, SpotsBase: base,
	}
}

// discounted gives a requested line its own discount (2026-11-30).
func discounted(line webQuotation.SelectionRequest, discount float64) webQuotation.SelectionRequest {
	line.Discount = &discount

	return line
}

func salesOwner(d svcDeps) {
	d.user.On("FindById", mock.Anything, mock.Anything, 111).Return(models.User{Id: 111, Role: models.RoleSales}, nil)
	d.user.On("FindById", mock.Anything, mock.Anything, 10).Return(models.User{Id: 10, Name: "Ayu"}, nil).Maybe()
	approverDirectory(d)
}

func TestPreviewPricing_AddsUpEveryLineOfASideOnItsOwnCampaignValues(t *testing.T) {
	svc, d, assertMock := newQuotationService(t, true)
	salesOwner(d)
	packages(d)

	response := svc.PreviewPricing(context.Background(), webQuotation.PricingPreviewRequest{
		Discount: 50,
		Placement: webQuotation.SelectionLines{
			packageLine(paketLokal.Id, 4, 15, 90, 90), // 25m × 4 weeks              = 100m
			packageLine(paketBaru.Id, 2, 30, 180, 90), // 15m × 2 weeks × 2 × 2      = 120m
		},
		Bonus: webQuotation.SelectionLines{
			packageLine(paketBaru.Id, 1, 15, 60, 60), // 15m × 1 week               =  15m
		},
	}, salesActor(111))

	assert.Equal(t, int64(220_000_000), response.Pricing.PlacementGross, "the sum of both placement lines")
	assert.Equal(t, int64(110_000_000), response.Pricing.PlacementDiscountAmount,
		"lines that send no discount take the request's, as a page open from before sends")
	assert.Equal(t, int64(110_000_000), response.Pricing.PlacementNet)
	assert.Equal(t, int64(15_000_000), response.Pricing.BonusGross)
	assert.Equal(t, int64(0), response.Pricing.BonusNet, "bonus is still free")
	assert.Equal(t, int64(235_000_000), response.Pricing.TotalGross)
	assert.Equal(t, int64(110_000_000), response.Pricing.TotalNet)

	if assert.Len(t, response.Sections, 3, "one section per line") {
		first, second, bonus := response.Sections[0], response.Sections[1], response.Sections[2]

		assert.Equal(t, []string{"placement", "placement", "bonus"}, []string{first.Kind, second.Kind, bonus.Kind})
		assert.Equal(t, []int{0, 1, 0}, []int{first.Position, second.Position, bonus.Position},
			"lines are numbered within their side")

		assert.Equal(t, "Paket Lokal", first.SalesPackageName)
		assert.Equal(t, int64(100_000_000), first.GrossPrice)
		assert.Equal(t, 4, first.Weeks)

		assert.Equal(t, "Paket Baru", second.SalesPackageName)
		assert.Equal(t, int64(120_000_000), second.GrossPrice)
		assert.Equal(t, []int{2, 30, 180}, []int{second.Weeks, second.TvcDurationSeconds, second.Spots})
		assert.Equal(t, 2, second.DurationMultiplier)
		assert.Equal(t, 2, second.SpotsMultiplier)
	}
	assertMock()
}

// Packages that share buildings are each counted in full (decided 2026-11-27): they
// are two products, so each line keeps its own screens, traffic and impressions.
func TestPreviewPricing_PackagesSharingBuildingsEachCountInFull(t *testing.T) {
	svc, d, assertMock := newQuotationService(t, true)
	salesOwner(d)
	packages(d)

	response := svc.PreviewPricing(context.Background(), webQuotation.PricingPreviewRequest{
		Placement: webQuotation.SelectionLines{
			packageLine(paketLokal.Id, 4, 15, 90, 90),
			packageLine(paketBaru.Id, 4, 15, 90, 90),
		},
	}, salesActor(111))

	if assert.Len(t, response.Sections, 2) {
		assert.Equal(t, []int{3, 2}, []int{response.Sections[0].ScreenCount, response.Sections[1].ScreenCount})
		assert.Equal(t, []int64{3_000, 2_000}, []int64{response.Sections[0].Traffic, response.Sections[1].Traffic})
	}
	assert.Equal(t, int64(160_000_000), response.Pricing.PlacementGross)
	assertMock()
}

// A side can mix a package line with a buildings line.
func TestPreviewPricing_MixesAPackageLineWithABuildingsLine(t *testing.T) {
	svc, d, assertMock := newQuotationService(t, true)
	salesOwner(d)
	packages(d)
	priceable(d) // building 1 at 1,000,000 a week

	request := previewRequest(1) // 1 building, 4 weeks, base unit
	request.Placement = append(request.Placement, packageLine(paketBaru.Id, 2, 15, 90, 90))

	response := svc.PreviewPricing(context.Background(), request, salesActor(111))

	assert.Equal(t, int64(4_000_000+30_000_000), response.Pricing.PlacementGross)
	if assert.Len(t, response.Sections, 2) {
		assert.Equal(t, models.SelectionModeBuilding, response.Sections[0].Mode)
		assert.Len(t, response.Sections[0].Items, 1)
		assert.Equal(t, models.SelectionModePackage, response.Sections[1].Mode)
	}
	assertMock()
}

// One unpriced package refuses the whole preview, naming it.
func TestPreviewPricing_RefusesAnUnpricedPackageOnAnyLine(t *testing.T) {
	svc, d, assertMock := newQuotationService(t, false)
	packages(d)
	d.pkg.On("FindById", mock.Anything, mock.Anything, 3).
		Return(models.SalesPackage{Id: 3, Name: "Paket Kosong"}, nil)

	assert.PanicsWithValue(t,
		exceptions.NewBadRequestError("\"Paket Kosong\" has no price yet, so it cannot be quoted"),
		func() {
			svc.PreviewPricing(context.Background(), webQuotation.PricingPreviewRequest{
				Placement: webQuotation.SelectionLines{
					packageLine(paketLokal.Id, 4, 15, 90, 90),
					packageLine(3, 4, 15, 90, 90),
				},
			}, salesActor(111))
		})
	assertMock()
}

func TestPreviewPricing_RefusesMoreLinesThanTheCap(t *testing.T) {
	svc, _, assertMock := newQuotationService(t, false)

	lines := make(webQuotation.SelectionLines, webQuotation.MaxLinesPerSide+1)
	for i := range lines {
		lines[i] = packageLine(paketLokal.Id, 4, 15, 90, 90)
	}

	assert.PanicsWithValue(t,
		exceptions.NewBadRequestError("a side can hold at most 20 lines"),
		func() {
			svc.PreviewPricing(context.Background(),
				webQuotation.PricingPreviewRequest{Bonus: lines}, salesActor(111))
		})
	assertMock()
}

// Saving stores every line, Placement first, each numbered from 0 within its side in
// the order the client sent.
func TestUpdate_StoresEveryLineInOrderNumberedWithinItsSide(t *testing.T) {
	svc, d, assertMock := newQuotationService(t, true)
	packages(d)

	draft := draftQuotation(5, 111)
	draft.CustomerId, draft.BrandId = 1, 2
	d.quotation.On("FindById", mock.Anything, mock.Anything, 5).Return(draft, nil)
	d.quotation.On("UpdateDraft", mock.Anything, mock.Anything, mock.Anything).Return(nil).Once()
	d.quotation.On("ReplaceSelections", mock.Anything, mock.Anything, 5,
		mock.MatchedBy(func(lines []models.QuotationSelection) bool {
			if len(lines) != 3 {
				return false
			}
			want := []struct {
				kind     string
				position int
				name     string
			}{
				{models.SelectionKindPlacement, 0, "Paket Baru"},
				{models.SelectionKindPlacement, 1, "Paket Lokal"},
				{models.SelectionKindBonus, 0, "Paket Lokal"},
			}
			for i, w := range want {
				if lines[i].Kind != w.kind || lines[i].Position != w.position || lines[i].SalesPackageName != w.name {
					return false
				}
			}

			return lines[0].Weeks == 2 && lines[1].Weeks == 6
		})).Return(nil).Once()

	svc.Update(context.Background(), webQuotation.UpdateQuotationRequest{
		CustomerId: 1, BrandId: 2, Discount: 40,
		Placement: webQuotation.SelectionLines{
			packageLine(paketBaru.Id, 2, 15, 90, 90),
			packageLine(paketLokal.Id, 6, 15, 90, 90),
		},
		Bonus: webQuotation.SelectionLines{packageLine(paketLokal.Id, 1, 15, 90, 90)},
	}, 5, salesActor(111))

	d.quotation.AssertExpectations(t)
	assertMock()
}

// Submit reprices every line, keeps each line's position, and stores the side totals.
func TestSubmit_PricesEachSideAsTheSumOfItsLines(t *testing.T) {
	svc, d, assertMock := newQuotationService(t, true)
	packages(d)

	q := draftQuotation(5, 111)
	q.Discount = 50
	q.Selections = []models.QuotationSelection{
		{Kind: models.SelectionKindPlacement, Position: 0, Mode: models.SelectionModePackage,
			SalesPackageId: paketLokal.Id, TvcDurationSeconds: 15, Weeks: 4, Spots: 90, SpotsBase: 90, Discount: 50},
		{Kind: models.SelectionKindPlacement, Position: 1, Mode: models.SelectionModePackage,
			SalesPackageId: paketBaru.Id, TvcDurationSeconds: 15, Weeks: 2, Spots: 90, SpotsBase: 90, Discount: 50},
		{Kind: models.SelectionKindBonus, Position: 0, Mode: models.SelectionModePackage,
			SalesPackageId: paketBaru.Id, TvcDurationSeconds: 15, Weeks: 1, Spots: 90, SpotsBase: 90},
	}
	d.quotation.On("FindById", mock.Anything, mock.Anything, 5).Return(q, nil)
	salesOwner(d)

	d.quotation.On("ReplaceSelections", mock.Anything, mock.Anything, 5,
		mock.MatchedBy(func(lines []models.QuotationSelection) bool {
			return len(lines) == 3 &&
				lines[0].Position == 0 && lines[0].GrossPrice == 100_000_000 && lines[0].NetPrice == 50_000_000 &&
				lines[1].Position == 1 && lines[1].GrossPrice == 30_000_000 && lines[1].NetPrice == 15_000_000 &&
				lines[2].Kind == models.SelectionKindBonus && lines[2].GrossPrice == 15_000_000 &&
				lines[2].Discount == 100 && lines[2].NetPrice == 0
		})).Return(nil).Once()
	d.quotation.On("UpdatePricingAndStatus", mock.Anything, mock.Anything,
		mock.MatchedBy(func(saved models.Quotation) bool {
			return saved.PlacementGross == 130_000_000 && saved.PlacementDiscountAmount == 65_000_000 &&
				saved.PlacementNet == 65_000_000 && saved.BonusGross == 15_000_000 &&
				saved.TotalGross == 145_000_000 && saved.TotalNet == 65_000_000 &&
				// 80m off 145m, bonus included: 55.17%, still Head of Sales.
				saved.Discount == 55.17 && saved.Status == service.StatusPendingManager
		})).Return(nil).Once()
	d.quotation.On("CreateVersionSnapshot", mock.Anything, mock.Anything, 5, 1, mock.Anything, 10).Return(nil)
	d.quotation.On("CreateApproval", mock.Anything, mock.Anything, mock.Anything).Return(nil).Once()

	svc.Submit(context.Background(), 5, salesActor(111))

	d.quotation.AssertExpectations(t)
	assertMock()
}

// ---------------------------------------------------------------------------
// A discount on every Placement line (2026-11-30)
// ---------------------------------------------------------------------------

// Each Placement line is discounted on its own, the bonus is free whatever it sends,
// and the approval hint reads the whole deal's discount.
func TestPreviewPricing_DiscountsEveryPlacementLineOnItsOwn(t *testing.T) {
	svc, d, assertMock := newQuotationService(t, true)
	salesOwner(d)
	packages(d)

	response := svc.PreviewPricing(context.Background(), webQuotation.PricingPreviewRequest{
		Discount: 10, // ignored: every line sends its own
		Placement: webQuotation.SelectionLines{
			discounted(packageLine(paketLokal.Id, 4, 15, 90, 90), 20), // 100m, 20m off
			discounted(packageLine(paketBaru.Id, 2, 15, 90, 90), 0),   //  30m, an explicit 0 stays 0
		},
		Bonus: webQuotation.SelectionLines{
			discounted(packageLine(paketBaru.Id, 1, 15, 90, 90), 5), // 15m, free whatever it sends
		},
	}, salesActor(111))

	if assert.Len(t, response.Sections, 3) {
		first, second, bonus := response.Sections[0], response.Sections[1], response.Sections[2]
		assert.Equal(t, []float64{20, 0, 100}, []float64{first.Discount, second.Discount, bonus.Discount})
		assert.Equal(t, []int64{20_000_000, 0, 15_000_000},
			[]int64{first.DiscountAmount, second.DiscountAmount, bonus.DiscountAmount})
		assert.Equal(t, []int64{80_000_000, 30_000_000, 0}, []int64{first.NetPrice, second.NetPrice, bonus.NetPrice})
	}

	assert.Equal(t, int64(20_000_000), response.Pricing.PlacementDiscountAmount)
	assert.Equal(t, int64(110_000_000), response.Pricing.PlacementNet)
	assert.Equal(t, int64(145_000_000), response.Pricing.TotalGross)

	// 35m off 145m: 24.14%, which is what the hint reads its band from.
	assert.Equal(t, 24.14, response.Approval.Discount)
	assert.Equal(t, service.BandStandard, response.Approval.Band)
	assertMock()
}

// The user's case: A at 20%, B at 80%, a free bonus worth more than both. The lines
// alone give 60%, Business Control; the whole deal gives 82.86%, the CEO.
func TestSubmit_RoutesOnTheWholeDealsDiscountBonusIncluded(t *testing.T) {
	svc, d, assertMock := newQuotationService(t, true)
	d.pkg.On("FindById", mock.Anything, mock.Anything, 11).
		Return(models.SalesPackage{Id: 11, Name: "A", PriceIdrPerWeek: 1_000_000}, nil)
	d.pkg.On("FindById", mock.Anything, mock.Anything, 12).
		Return(models.SalesPackage{Id: 12, Name: "B", PriceIdrPerWeek: 2_000_000}, nil)
	d.pkg.On("FindById", mock.Anything, mock.Anything, 13).
		Return(models.SalesPackage{Id: 13, Name: "C", PriceIdrPerWeek: 4_000_000}, nil)

	line := func(kind string, position, packageId int, discount float64) models.QuotationSelection {
		return models.QuotationSelection{Kind: kind, Position: position, Mode: models.SelectionModePackage,
			SalesPackageId: packageId, TvcDurationSeconds: 15, Weeks: 1, Spots: 90, SpotsBase: 90, Discount: discount}
	}
	q := draftQuotation(5, 111)
	q.Selections = []models.QuotationSelection{
		line(models.SelectionKindPlacement, 0, 11, 20),
		line(models.SelectionKindPlacement, 1, 12, 80),
		line(models.SelectionKindBonus, 0, 13, 0),
	}
	d.quotation.On("FindById", mock.Anything, mock.Anything, 5).Return(q, nil)
	d.user.On("FindById", mock.Anything, mock.Anything, 111).Return(models.User{Id: 111, Role: models.RoleSales}, nil)
	approverDirectory(d)

	d.quotation.On("ReplaceSelections", mock.Anything, mock.Anything, 5, mock.Anything).Return(nil).Once()
	d.quotation.On("UpdatePricingAndStatus", mock.Anything, mock.Anything,
		mock.MatchedBy(func(saved models.Quotation) bool {
			return saved.PlacementNet == 1_200_000 && saved.TotalGross == 7_000_000 &&
				saved.Discount == 82.86 &&
				saved.Status == service.StatusPendingCEO && saved.RequiredApproverUserId == 30
		})).Return(nil).Once()
	d.quotation.On("CreateVersionSnapshot", mock.Anything, mock.Anything, 5, 1, mock.Anything, 30).Return(nil)
	d.quotation.On("CreateApproval", mock.Anything, mock.Anything, mock.Anything).Return(nil).Once()

	svc.Submit(context.Background(), 5, salesActor(111))

	d.quotation.AssertExpectations(t)
	assertMock()
}

// A saved draft stores the discount it would route on, so the list shows its band.
func TestUpdate_StoresTheWholeDealsDiscountOnTheDraft(t *testing.T) {
	svc, d, assertMock := newQuotationService(t, true)
	packages(d)

	draft := draftQuotation(5, 111)
	draft.CustomerId, draft.BrandId = 1, 2
	d.quotation.On("FindById", mock.Anything, mock.Anything, 5).Return(draft, nil)
	d.quotation.On("UpdateDraft", mock.Anything, mock.Anything,
		mock.MatchedBy(func(saved models.Quotation) bool {
			// 100m at 40% and a 15m bonus: 55m off 115m.
			return saved.Discount == 47.83
		})).Return(nil).Once()
	d.quotation.On("ReplaceSelections", mock.Anything, mock.Anything, 5, mock.Anything).Return(nil).Once()

	svc.Update(context.Background(), webQuotation.UpdateQuotationRequest{
		CustomerId: 1, BrandId: 2,
		Placement: webQuotation.SelectionLines{discounted(packageLine(paketLokal.Id, 4, 15, 90, 90), 40)},
		Bonus:     webQuotation.SelectionLines{packageLine(paketBaru.Id, 1, 15, 90, 90)},
	}, 5, salesActor(111))

	d.quotation.AssertExpectations(t)
	assertMock()
}
