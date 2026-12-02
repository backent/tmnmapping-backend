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

// Approval signatures (2026-11-12).

func pendingForHeadOfSales() models.Quotation {
	q := draftQuotation(5, 7)
	q.CustomerId, q.BrandId = 1, 2
	q.Status = service.StatusPendingManager
	q.RequiredApproverUserId = 222

	return q
}

// The approved document prints the approver's signature, so approving without one
// is refused and nothing is written.
func TestApprove_RequiresTheApproversSignature(t *testing.T) {
	svc, d, assertMock := newQuotationService(t, false)

	d.quotation.On("FindById", mock.Anything, mock.Anything, 5).Return(pendingForHeadOfSales(), nil)
	d.user.On("FindById", mock.Anything, mock.Anything, 222).
		Return(models.User{Id: 222, Name: "Ayu", Role: models.RoleHeadOfSales}, nil)

	assert.PanicsWithValue(t,
		exceptions.NewBadRequestError(service.ErrSignatureRequired.Error()),
		func() {
			svc.Approve(context.Background(), 5, service.Actor{UserId: 222, Role: models.RoleHeadOfSales})
		})

	d.quotation.AssertNotCalled(t, "UpdatePricingAndStatus", mock.Anything, mock.Anything, mock.Anything)
	d.quotation.AssertNotCalled(t, "SetApprovalSignature", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
	assertMock()
}

// The approval copies the approver as they are now: name, job title and the exact
// signature image, so later changes to the account leave the document alone.
func TestApprove_CopiesTheApproversSignatureOntoTheQuotation(t *testing.T) {
	svc, d, assertMock := newQuotationService(t, true)

	d.quotation.On("FindById", mock.Anything, mock.Anything, 5).Return(pendingForHeadOfSales(), nil)
	d.user.On("FindById", mock.Anything, mock.Anything, 222).Return(models.User{
		Id: 222, Name: "Ayu Lestari", Role: models.RoleHeadOfSales,
		JobTitle: "Head of Sales Jakarta", SignatureId: 41,
	}, nil)
	d.quotation.On("UpdatePricingAndStatus", mock.Anything, mock.Anything, mock.Anything).Return(nil)
	d.quotation.On("CreateApproval", mock.Anything, mock.Anything, mock.Anything).Return(nil)
	d.quotation.On("SetApprovalSignature", mock.Anything, mock.Anything, 5, models.QuotationApprovalSignature{
		UserId: 222, Name: "Ayu Lestari", JobTitle: "Head of Sales Jakarta", SignatureId: 41,
	}).Return(nil).Once()
	d.assignment.On("RenewExpiry", mock.Anything, mock.Anything, 1, 2, 7, mock.Anything, mock.Anything).Return(true, nil)

	svc.Approve(context.Background(), 5, service.Actor{UserId: 222, Role: models.RoleHeadOfSales})

	d.quotation.AssertExpectations(t)
	assertMock()
}

func approvedQuotation() models.Quotation {
	q := draftQuotation(5, 7)
	q.Status = service.StatusApproved
	q.ApprovedByUserId, q.ApprovedByName, q.ApprovedByJobTitle, q.ApprovedSignatureId = 222, "Ayu", "Head of Sales", 41

	return q
}

func TestFindById_CarriesTheApprovalSignature(t *testing.T) {
	svc, d, assertMock := newQuotationService(t, true)

	d.quotation.On("FindById", mock.Anything, mock.Anything, 5).Return(approvedQuotation(), nil)
	d.quotation.On("FindApprovals", mock.Anything, mock.Anything, 5).Return([]models.QuotationApproval{}, nil)

	response := svc.FindById(context.Background(), 5, service.Actor{UserId: 7, Role: models.RoleSales})

	if assert.NotNil(t, response.ApprovalSignature) {
		assert.Equal(t, "Ayu", response.ApprovalSignature.Name)
		assert.Equal(t, "Head of Sales", response.ApprovalSignature.JobTitle)
		assert.True(t, response.ApprovalSignature.HasSignature)
	}
	assertMock()
}

// Quotations approved before signatures existed have nothing to print.
func TestFindById_NoApprovalSignatureBeforeApproval(t *testing.T) {
	svc, d, assertMock := newQuotationService(t, true)

	d.quotation.On("FindById", mock.Anything, mock.Anything, 5).Return(pendingForHeadOfSales(), nil)
	d.quotation.On("FindApprovals", mock.Anything, mock.Anything, 5).Return([]models.QuotationApproval{}, nil)

	response := svc.FindById(context.Background(), 5, service.Actor{UserId: 7, Role: models.RoleSales})

	assert.Nil(t, response.ApprovalSignature)
	assertMock()
}

// The image is served from the signature the quotation was approved with, not the
// approver's current one.
func TestApprovalSignatureImage_ServesTheSnapshot(t *testing.T) {
	svc, d, assertMock := newQuotationService(t, true)

	d.quotation.On("FindById", mock.Anything, mock.Anything, 5).Return(approvedQuotation(), nil)
	d.quotation.On("FindApprovals", mock.Anything, mock.Anything, 5).Return([]models.QuotationApproval{}, nil)
	d.user.On("FindSignatureById", mock.Anything, mock.Anything, 41).
		Return(models.UserSignature{Id: 41, Content: []byte("png-bytes"), ContentType: "image/png"}, nil)

	content := svc.ApprovalSignatureImage(context.Background(), 5, service.Actor{UserId: 7, Role: models.RoleSales})

	assert.Equal(t, []byte("png-bytes"), content)
	assertMock()
}

// Someone who may not read the quotation may not read its signature either.
func TestApprovalSignatureImage_FollowsReadAccess(t *testing.T) {
	svc, d, assertMock := newQuotationService(t, false)

	d.quotation.On("FindById", mock.Anything, mock.Anything, 5).Return(approvedQuotation(), nil)
	d.quotation.On("FindApprovals", mock.Anything, mock.Anything, 5).Return([]models.QuotationApproval{}, nil)

	assert.PanicsWithValue(t,
		exceptions.NewForbidden("this quotation belongs to someone else"),
		func() {
			svc.ApprovalSignatureImage(context.Background(), 5, service.Actor{UserId: 999, Role: models.RoleSales})
		})

	d.user.AssertNotCalled(t, "FindSignatureById", mock.Anything, mock.Anything, mock.Anything)
	assertMock()
}

func TestApprovalSignatureImage_NotFoundBeforeApproval(t *testing.T) {
	svc, d, assertMock := newQuotationService(t, false)

	d.quotation.On("FindById", mock.Anything, mock.Anything, 5).Return(pendingForHeadOfSales(), nil)
	d.quotation.On("FindApprovals", mock.Anything, mock.Anything, 5).Return([]models.QuotationApproval{}, nil)

	assert.PanicsWithValue(t,
		exceptions.NewNotFoundError("this quotation has no approval signature"),
		func() {
			svc.ApprovalSignatureImage(context.Background(), 5, service.Actor{UserId: 7, Role: models.RoleSales})
		})
	assertMock()
}
