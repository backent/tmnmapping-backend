package quotation_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/malikabdulaziz/tmn-backend/models"
	service "github.com/malikabdulaziz/tmn-backend/services/quotation"
	webQuotation "github.com/malikabdulaziz/tmn-backend/web/quotation"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

// stopAtNumber makes Create pass its guards and then fail at NextQuoteNumber, so a
// test can inspect the time Create asked for a number at without wiring the rest.
func stopAtNumber(d svcDeps, matcher interface{}) {
	d.user.On("FindById", mock.Anything, mock.Anything, 7).
		Return(models.User{Id: 7, Role: models.RoleSales, CanCreateQuotations: true}, nil)
	d.customer.On("FindById", mock.Anything, mock.Anything, 1).Return(models.Customer{Id: 1}, nil)
	d.brand.On("FindById", mock.Anything, mock.Anything, 2).Return(models.Brand{Id: 2, CustomerId: 1}, nil)
	d.assignment.On("FindByCustomerAndBrand", mock.Anything, mock.Anything, 1, 2).
		Return(models.SalesAssignment{CustomerId: 1, SalesUserId: 7}, nil)
	d.quotation.On("NextQuoteNumber", mock.Anything, mock.Anything, matcher).
		Return("", errors.New("stop"))
}

// The number's month and year are the creation date in Jakarta time, whatever the
// campaign year: a quotation raised now for next year's campaign is still numbered
// for this month.
func TestCreate_NumbersByTheCreationDateInJakartaTime(t *testing.T) {
	svc, d, assertMock := newQuotationService(t, false)

	var asked time.Time
	stopAtNumber(d, mock.MatchedBy(func(at time.Time) bool { asked = at; return true }))

	before := time.Now().In(service.QuoteNumberLocation)
	assert.Panics(t, func() {
		svc.Create(context.Background(), webQuotation.CreateQuotationRequest{
			CustomerId: 1, BrandId: 2, CampaignYear: before.Year() + 1,
		}, service.Actor{UserId: 7, Role: models.RoleSales})
	})

	_, offset := asked.Zone()
	assert.Equal(t, 7*60*60, offset, "the number must be read on WIB, not the server's UTC")
	assert.WithinDuration(t, before, asked, time.Minute)
	assertMock()
}

// The case the zone exists for: 06:00 WIB on 1 December is still 30 November in
// UTC, and the quotation belongs to December.
func TestQuoteNumberLocation_PutsEarlyMorningInTheRightMonth(t *testing.T) {
	utc := time.Date(2026, time.November, 30, 23, 0, 0, 0, time.UTC)
	local := utc.In(service.QuoteNumberLocation)

	assert.Equal(t, time.December, local.Month())
	assert.Equal(t, 1, local.Day())
}
