package helpers

import "time"

// BusinessLocation is the clock business dates are read on. The server runs on UTC,
// which would put anything done before 07:00 WIB on the previous day. Indonesia has
// no daylight saving, so a fixed UTC+7 zone is exact and needs no tzdata in the
// container image.
var BusinessLocation = time.FixedZone("WIB", 7*60*60)

// DateLayout is how every DATE column travels through the API: YYYY-MM-DD.
const DateLayout = "2006-01-02"

// BusinessNow is the current time in WIB.
func BusinessNow() time.Time {
	return time.Now().In(BusinessLocation)
}

// BusinessToday is today's date in WIB, as YYYY-MM-DD.
func BusinessToday() string {
	return BusinessNow().Format(DateLayout)
}

// AddMonthsClamped adds months to a date, landing on the last day of the target month
// when the day does not exist there: 30 Nov + 3 months is 28 Feb, not 2 Mar. This is
// what Postgres does for date + interval 'n months', so both sides agree.
func AddMonthsClamped(date time.Time, months int) time.Time {
	year, month, day := date.Date()
	firstOfTarget := time.Date(year, month+time.Month(months), 1, 0, 0, 0, 0, date.Location())
	lastDay := firstOfTarget.AddDate(0, 1, -1).Day()
	if day > lastDay {
		day = lastDay
	}

	return time.Date(firstOfTarget.Year(), firstOfTarget.Month(), day, 0, 0, 0, 0, date.Location())
}
