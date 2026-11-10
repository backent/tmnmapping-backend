package salesassignment_test

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/malikabdulaziz/tmn-backend/exceptions"
	"github.com/malikabdulaziz/tmn-backend/helpers"
	"github.com/malikabdulaziz/tmn-backend/models"
	repositoriesSalesAssignment "github.com/malikabdulaziz/tmn-backend/repositories/salesassignment"
	service "github.com/malikabdulaziz/tmn-backend/services/salesassignment"
	"github.com/malikabdulaziz/tmn-backend/testutil"
	"github.com/malikabdulaziz/tmn-backend/testutil/mocks"
	webSalesAssignment "github.com/malikabdulaziz/tmn-backend/web/salesassignment"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

// newRollbackService is newService for a call that is expected to refuse.
func newRollbackService(t *testing.T) (service.ServiceSalesAssignmentInterface, deps, func()) {
	t.Helper()

	db, sqlMock := testutil.NewMockDB(t)
	d := deps{
		assignment: &mocks.MockRepositorySalesAssignment{},
		customer:   &mocks.MockRepositoryCustomer{},
		brand:      &mocks.MockRepositoryBrand{},
		user:       &mocks.MockRepositoryUser{},
	}
	sqlMock.ExpectBegin()
	sqlMock.ExpectRollback()

	svc := service.NewServiceSalesAssignmentImpl(db, d.assignment, d.customer, d.brand, d.user)

	return svc, d, func() { assert.NoError(t, sqlMock.ExpectationsWereMet()) }
}

// stubReferences makes customer 1, its brand 10, and users 5 and 6 resolve.
func (d deps) stubReferences() {
	d.customer.On("FindById", mock.Anything, mock.Anything, 1).Return(models.Customer{Id: 1}, nil)
	d.brand.On("FindById", mock.Anything, mock.Anything, 10).Return(models.Brand{Id: 10, CustomerId: 1}, nil)
	d.user.On("FindById", mock.Anything, mock.Anything, 5).Return(models.User{Id: 5}, nil)
	d.user.On("FindById", mock.Anything, mock.Anything, 6).Return(models.User{Id: 6}, nil)
}

func liveAssignment() models.SalesAssignment {
	today := helpers.BusinessToday()
	return models.SalesAssignment{
		Id: 42, CustomerId: 1, BrandId: 10, SalesUserId: 5, Status: models.StatusActive,
		RegistrationDate: "2026-01-01", ExpiryDate: service.TermExpiry(today),
	}
}

func TestTermExpiry_RunsThreeMonthsAndClampsToTheMonthEnd(t *testing.T) {
	cases := map[string]string{
		"2026-11-09": "2027-02-09",
		"2026-11-30": "2027-02-28", // no 30 February
		"2027-11-30": "2028-02-29", // leap year
		"2026-01-31": "2026-04-30",
		"2026-12-15": "2027-03-15",
	}

	for start, want := range cases {
		assert.Equal(t, want, service.TermExpiry(start), start)
	}
}

func TestNextExpiryRun_IsTheNext0005WIB(t *testing.T) {
	wib := helpers.BusinessLocation
	cases := []struct {
		now  time.Time
		want time.Time
	}{
		{time.Date(2026, 11, 9, 23, 0, 0, 0, wib), time.Date(2026, 11, 10, 0, 5, 0, 0, wib)},
		{time.Date(2026, 11, 9, 0, 1, 0, 0, wib), time.Date(2026, 11, 9, 0, 5, 0, 0, wib)},
		{time.Date(2026, 11, 9, 0, 5, 0, 0, wib), time.Date(2026, 11, 10, 0, 5, 0, 0, wib)},
		// 17:30 UTC is 00:30 WIB the next day: the run is the day after that.
		{time.Date(2026, 11, 9, 17, 30, 0, 0, time.UTC), time.Date(2026, 11, 11, 0, 5, 0, 0, wib)},
		{time.Date(2026, 12, 31, 12, 0, 0, 0, wib), time.Date(2027, 1, 1, 0, 5, 0, 0, wib)},
	}

	for _, c := range cases {
		assert.True(t, c.want.Equal(service.NextExpiryRun(c.now)), "%s -> %s", c.now, service.NextExpiryRun(c.now))
	}
}

// A new assignment is registered today and runs 3 months from today, and a pair whose
// term ended is marked expired before the pair is checked, so it can be given out again.
func TestCreate_StartsATermFromToday(t *testing.T) {
	svc, d, assertMock := newService(t)
	d.stubReferences()
	today := helpers.BusinessToday()

	d.assignment.On("ExpireDue", mock.Anything, mock.Anything, today).Return(int64(1), nil).Once()
	d.assignment.On("FindByCustomerAndBrand", mock.Anything, mock.Anything, 1, 10).
		Return(models.SalesAssignment{}, sql.ErrNoRows)
	var captured models.SalesAssignment
	d.assignment.On("Create", mock.Anything, mock.Anything, mock.AnythingOfType("models.SalesAssignment")).
		Run(func(args mock.Arguments) { captured = args.Get(2).(models.SalesAssignment) }).
		Return(models.SalesAssignment{Id: 7}, nil)
	d.assignment.On("FindById", mock.Anything, mock.Anything, 7).Return(models.SalesAssignment{Id: 7}, nil)

	svc.Create(context.Background(), webSalesAssignment.CreateSalesAssignmentRequest{
		CustomerId: 1, BrandId: 10, SalesUserId: 5, Status: models.StatusActive,
	})

	assert.Equal(t, today, captured.RegistrationDate)
	assert.Equal(t, service.TermExpiry(today), captured.ExpiryDate)
	assertMock()
}

func TestCreate_RefusesAPairThatStillHasALiveAssignment(t *testing.T) {
	svc, d, assertMock := newRollbackService(t)
	d.stubReferences()

	d.assignment.On("ExpireDue", mock.Anything, mock.Anything, mock.Anything).Return(int64(0), nil)
	d.assignment.On("FindByCustomerAndBrand", mock.Anything, mock.Anything, 1, 10).Return(liveAssignment(), nil)

	assert.PanicsWithValue(t, exceptions.NewBadRequestError("that brand already has a sales PIC assigned"), func() {
		svc.Create(context.Background(), webSalesAssignment.CreateSalesAssignmentRequest{
			CustomerId: 1, BrandId: 10, SalesUserId: 6, Status: models.StatusActive,
		})
	})
	d.assignment.AssertNotCalled(t, "Create", mock.Anything, mock.Anything, mock.Anything)
	assertMock()
}

// Expired rows are history: no edit, no delete -- whether the job has marked them
// yet or their expiry date simply passed.
func TestUpdateAndDelete_RefuseAnExpiredAssignment(t *testing.T) {
	marked := liveAssignment()
	marked.Status = models.AssignmentStatusExpired
	marked.ExpiryDate = "2026-01-31"

	unmarked := liveAssignment()
	unmarked.ExpiryDate = "2020-01-01"

	for name, expired := range map[string]models.SalesAssignment{"marked": marked, "unmarked": unmarked} {
		t.Run(name+"/update", func(t *testing.T) {
			svc, d, assertMock := newRollbackService(t)
			d.assignment.On("FindById", mock.Anything, mock.Anything, 42).Return(expired, nil)

			assert.PanicsWithValue(t, exceptions.NewBadRequestError("this assignment expired on "+expired.ExpiryDate+
				" and is kept as history, so it cannot be changed or deleted. Create a new assignment for this brand instead"),
				func() {
					svc.Update(context.Background(), webSalesAssignment.UpdateSalesAssignmentRequest{
						CustomerId: 1, BrandId: 10, SalesUserId: 6, Status: models.StatusActive,
					}, 42)
				})
			d.assignment.AssertNotCalled(t, "Update", mock.Anything, mock.Anything, mock.Anything)
			assertMock()
		})

		t.Run(name+"/delete", func(t *testing.T) {
			svc, d, assertMock := newRollbackService(t)
			d.assignment.On("FindById", mock.Anything, mock.Anything, 42).Return(expired, nil)

			assert.Panics(t, func() { svc.Delete(context.Background(), 42) })
			d.assignment.AssertNotCalled(t, "Delete", mock.Anything, mock.Anything, mock.Anything)
			assertMock()
		})
	}
}

// No edit moves the term: not a status change, not a new PIC, not a registration date
// in the request body (the request has no such field; JSON decoding drops it). Only
// an approved quotation renews the expiry.
func TestUpdate_NeverChangesTheTerm(t *testing.T) {
	existing := liveAssignment() // registered 2026-01-01, renewed to TermExpiry(today)

	for name, picId := range map[string]int{"same PIC": 5, "new PIC takes over the remaining term": 6} {
		t.Run(name, func(t *testing.T) {
			svc, d, assertMock := newService(t)
			d.stubReferences()
			d.assignment.On("FindById", mock.Anything, mock.Anything, 42).Return(existing, nil)
			d.assignment.On("FindByCustomerAndBrand", mock.Anything, mock.Anything, 1, 10).Return(existing, nil)
			var captured models.SalesAssignment
			d.assignment.On("Update", mock.Anything, mock.Anything, mock.AnythingOfType("models.SalesAssignment")).
				Run(func(args mock.Arguments) { captured = args.Get(2).(models.SalesAssignment) }).
				Return(existing, nil)

			svc.Update(context.Background(), webSalesAssignment.UpdateSalesAssignmentRequest{
				CustomerId: 1, BrandId: 10, SalesUserId: picId, Status: models.StatusInactive,
			}, 42)

			assert.Equal(t, picId, captured.SalesUserId)
			assert.Equal(t, models.StatusInactive, captured.Status)
			assert.Equal(t, existing.RegistrationDate, captured.RegistrationDate)
			assert.Equal(t, existing.ExpiryDate, captured.ExpiryDate)
			assertMock()
		})
	}
}

// The quotation wizard asks for one PIC's usable assignments.
func TestFindAll_PassesTheWizardFilters(t *testing.T) {
	svc, d, assertMock := newService(t)
	today := helpers.BusinessToday()
	want := repositoriesSalesAssignment.ListFilter{SalesUserId: 5, UsableOn: today}

	d.assignment.On("FindAll", mock.Anything, mock.Anything, 1000, 0, "created_at", "DESC", want).
		Return([]models.SalesAssignment{liveAssignment()}, nil)
	d.assignment.On("CountAll", mock.Anything, mock.Anything, want).Return(1, nil)

	var request webSalesAssignment.SalesAssignmentRequestFindAll
	request.SetTake(1000)
	request.SetFilters(map[string][]string{"sales_user_id": {"5"}, "usable": {"true"}})

	list, total := svc.FindAll(context.Background(), request)

	assert.Equal(t, 1, total)
	assert.False(t, list[0].IsExpired)
	assertMock()
}

func TestResponse_FlagsAnEndedTermBeforeTheJobMarksIt(t *testing.T) {
	svc, d, assertMock := newService(t)
	ended := liveAssignment()
	ended.ExpiryDate = "2020-01-01"
	d.assignment.On("FindById", mock.Anything, mock.Anything, 42).Return(ended, nil)

	resp := svc.FindById(context.Background(), 42)

	assert.True(t, resp.IsExpired)
	assertMock()
}
