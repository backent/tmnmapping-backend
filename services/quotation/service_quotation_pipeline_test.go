package quotation_test

import (
	"context"
	"testing"

	"github.com/malikabdulaziz/tmn-backend/models"
	repositoriesQuotation "github.com/malikabdulaziz/tmn-backend/repositories/quotation"
	service "github.com/malikabdulaziz/tmn-backend/services/quotation"
	webQuotation "github.com/malikabdulaziz/tmn-backend/web/quotation"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

// 2026-11-26: an admin or sales admin who entered a quotation for another seller
// could not see it afterwards, because "My quotations" matched the owner only and the
// list always asked for it. These pin down who sees what in the list and its counts.

func expectList(d svcDeps, scope repositoriesQuotation.ListScope) {
	d.quotation.On("FindAll", mock.Anything, mock.Anything, mock.Anything, mock.Anything,
		mock.Anything, mock.Anything, scope).Return([]models.Quotation{}, nil)
	d.quotation.On("CountAll", mock.Anything, mock.Anything, scope).Return(0, nil)
	d.quotation.On("FindCampaignLines", mock.Anything, mock.Anything, mock.Anything).
		Return([]models.QuotationCampaignLine{}, nil).Maybe()
}

func TestFindAll_ASellerSeesWhatTheyOwnOrEntered(t *testing.T) {
	svc, d, assertMock := newQuotationService(t, true)
	expectList(d, repositoriesQuotation.ListScope{MineUserId: 111})

	svc.FindAll(context.Background(), webQuotation.QuotationRequestFindAll{}, salesActor(111))
	assertMock()
}

func TestFindAll_AQuotationAdminSeesEverythingByDefault(t *testing.T) {
	for _, role := range []string{models.RoleAdmin, models.RoleSalesAdmin} {
		t.Run(role, func(t *testing.T) {
			svc, d, assertMock := newQuotationService(t, true)
			expectList(d, repositoriesQuotation.ListScope{})

			svc.FindAll(context.Background(), webQuotation.QuotationRequestFindAll{},
				service.Actor{UserId: 900, Role: role})
			assertMock()
		})
	}
}

// "My quotations" for a quotation admin includes what they entered for others.
func TestFindAll_MineNarrowsAQuotationAdminToOwnedOrEntered(t *testing.T) {
	for _, role := range []string{models.RoleAdmin, models.RoleSalesAdmin} {
		t.Run(role, func(t *testing.T) {
			svc, d, assertMock := newQuotationService(t, true)
			expectList(d, repositoriesQuotation.ListScope{MineUserId: 900})

			svc.FindAll(context.Background(), webQuotation.QuotationRequestFindAll{Mine: true},
				service.Actor{UserId: 900, Role: role})
			assertMock()
		})
	}
}

func expectCounts(d svcDeps, userId int, scope repositoriesQuotation.ListScope) {
	d.quotation.On("CountByStatus", mock.Anything, mock.Anything, scope).
		Return(map[string]int{service.StatusDraft: 1}, nil)
	d.quotation.On("CountAll", mock.Anything, mock.Anything,
		repositoriesQuotation.ListScope{AwaitingApprovalByUserId: userId}).Return(0, nil)
}

func TestDashboardCounts_EveryoneCountsTheWholePipelineForAQuotationAdmin(t *testing.T) {
	for _, role := range []string{models.RoleAdmin, models.RoleSalesAdmin} {
		t.Run(role, func(t *testing.T) {
			svc, d, assertMock := newQuotationService(t, true)
			expectCounts(d, 900, repositoriesQuotation.ListScope{})

			counts := svc.DashboardCounts(context.Background(), service.Actor{UserId: 900, Role: role}, true)

			assert.Equal(t, 1, counts.All)
			assertMock()
		})
	}
}

func TestDashboardCounts_DefaultCountsOwnedOrEntered(t *testing.T) {
	svc, d, assertMock := newQuotationService(t, true)
	expectCounts(d, 900, repositoriesQuotation.ListScope{MineUserId: 900})

	svc.DashboardCounts(context.Background(), service.Actor{UserId: 900, Role: models.RoleSalesAdmin}, false)
	assertMock()
}

// Asking for everyone does not widen anyone else's counts past their own pipeline.
func TestDashboardCounts_EveryoneIsIgnoredForASeller(t *testing.T) {
	svc, d, assertMock := newQuotationService(t, true)
	expectCounts(d, 111, repositoriesQuotation.ListScope{MineUserId: 111})

	svc.DashboardCounts(context.Background(), salesActor(111), true)
	assertMock()
}

// The person who entered it can act on it from the app: the server already allowed
// a quotation admin to delete another owner's draft; this pins it.
func TestDelete_AllowsAQuotationAdminOnAnotherOwnersDraft(t *testing.T) {
	svc, d, assertMock := newQuotationService(t, true)

	q := draftQuotation(5, 111)
	q.CreatedByUserId = 900
	d.quotation.On("FindById", mock.Anything, mock.Anything, 5).Return(q, nil)
	d.quotation.On("Delete", mock.Anything, mock.Anything, 5).Return(nil)

	svc.Delete(context.Background(), 5, salesAdminActor())

	d.quotation.AssertCalled(t, "Delete", mock.Anything, mock.Anything, 5)
	assertMock()
}
