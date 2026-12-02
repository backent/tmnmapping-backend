package salesassignment

import (
	"context"
	"time"

	"github.com/malikabdulaziz/tmn-backend/helpers"
	"github.com/sirupsen/logrus"
)

// expiryRunAt is when the daily expiry check runs, in WIB: just after midnight, so a
// term whose last day was yesterday is marked before anyone starts work.
const expiryRunHour, expiryRunMinute = 0, 5

// NextExpiryRun is the first 00:05 WIB strictly after `now`.
func NextExpiryRun(now time.Time) time.Time {
	local := now.In(helpers.BusinessLocation)
	next := time.Date(local.Year(), local.Month(), local.Day(),
		expiryRunHour, expiryRunMinute, 0, 0, helpers.BusinessLocation)
	if !next.After(local) {
		next = next.AddDate(0, 0, 1)
	}

	return next
}

// StartAssignmentExpiryScheduler marks ended terms as expired once at startup, then
// every day at 00:05 WIB. Missing a run costs nothing permanent: quotation checks read
// the expiry date directly, and the next run marks whatever is overdue.
func StartAssignmentExpiryScheduler(service ServiceSalesAssignmentInterface, logger *logrus.Logger) {
	run := func(label string) {
		count, err := service.ExpireDue(context.Background())
		if err != nil {
			logger.WithError(err).Error(label + " sales assignment expiry failed")
			return
		}
		logger.WithField("expired", count).Info(label + " sales assignment expiry done")
	}

	logger.Info("Starting sales assignment expiry scheduler (daily at 00:05 WIB)")

	go func() {
		run("Initial")

		for {
			time.Sleep(time.Until(NextExpiryRun(time.Now())))
			run("Scheduled")
		}
	}()
}
