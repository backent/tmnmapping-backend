package quotation

import (
	"context"
	"errors"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFormatQuoteNumber(t *testing.T) {
	cases := []struct {
		seq   int
		month time.Month
		year  int
		want  string
	}{
		{1, time.November, 2026, "001/XI/2026/QT"},
		{16, time.December, 2026, "016/XII/2026/QT"},
		{1, time.January, 2027, "001/I/2027/QT"},
		{123, time.April, 2026, "123/IV/2026/QT"},
		// Past 999 the number just grows; it is never truncated.
		{1000, time.September, 2026, "1000/IX/2026/QT"},
	}

	for _, c := range cases {
		assert.Equal(t, c.want, FormatQuoteNumber(c.seq, c.month, c.year))
	}
}

func TestFormatQuoteNumber_EveryMonthIsRoman(t *testing.T) {
	want := []string{"I", "II", "III", "IV", "V", "VI", "VII", "VIII", "IX", "X", "XI", "XII"}

	for i, roman := range want {
		month := time.Month(i + 1)
		assert.Equal(t, "001/"+roman+"/2026/QT", FormatQuoteNumber(1, month, 2026), month.String())
	}
}

// The pattern decides which numbers count towards a year's sequence. Postgres runs
// the same POSIX regex; Go's engine agrees with it on this pattern.
func TestQuoteNumberPattern_SelectsOnlyThatYearsNewFormatNumbers(t *testing.T) {
	pattern := regexp.MustCompile(quoteNumberPattern(2026))

	for _, n := range []string{"001/I/2026/QT", "016/XII/2026/QT", "1000/VIII/2026/QT"} {
		assert.True(t, pattern.MatchString(n), n)
	}

	for _, n := range []string{
		"Q-2026-0001",     // the retired format keeps its own numbers
		"001/XI/2027/QT",  // another year
		"001/XI/20260/QT", // a year that only starts with 2026
		"001/XI/2026/QT2",
		"x001/XI/2026/QT",
		"/XI/2026/QT",
	} {
		assert.False(t, pattern.MatchString(n), n)
	}
}

func TestNextQuoteNumber_FollowsTheHighestNumberOfTheYear(t *testing.T) {
	db, sqlMock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	sqlMock.ExpectBegin()
	sqlMock.ExpectExec(regexp.QuoteMeta("SELECT pg_advisory_xact_lock($1, $2)")).
		WithArgs(quoteNumberLockKey, 2026).
		WillReturnResult(sqlmock.NewResult(0, 0))
	// MAX, not COUNT: with 001-015 issued and a draft in the middle deleted, a count
	// would hand out 015 again.
	sqlMock.ExpectQuery(regexp.QuoteMeta("SELECT COALESCE(MAX(split_part(quote_number, '/', 1)::int), 0)")).
		WithArgs(quoteNumberPattern(2026)).
		WillReturnRows(sqlmock.NewRows([]string{"max"}).AddRow(15))

	tx, err := db.Begin()
	require.NoError(t, err)

	at := time.Date(2026, time.December, 3, 10, 0, 0, 0, time.UTC)
	number, err := (&RepositoryQuotationImpl{}).NextQuoteNumber(context.Background(), tx, at)

	require.NoError(t, err)
	assert.Equal(t, "016/XII/2026/QT", number)
	assert.NoError(t, sqlMock.ExpectationsWereMet())
}

func TestNextQuoteNumber_StartsAYearAtOne(t *testing.T) {
	db, sqlMock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	sqlMock.ExpectBegin()
	sqlMock.ExpectExec(regexp.QuoteMeta("SELECT pg_advisory_xact_lock($1, $2)")).
		WithArgs(quoteNumberLockKey, 2027).
		WillReturnResult(sqlmock.NewResult(0, 0))
	sqlMock.ExpectQuery(regexp.QuoteMeta("SELECT COALESCE(MAX(")).
		WithArgs(quoteNumberPattern(2027)).
		WillReturnRows(sqlmock.NewRows([]string{"max"}).AddRow(0))

	tx, err := db.Begin()
	require.NoError(t, err)

	at := time.Date(2027, time.January, 1, 9, 0, 0, 0, time.UTC)
	number, err := (&RepositoryQuotationImpl{}).NextQuoteNumber(context.Background(), tx, at)

	require.NoError(t, err)
	assert.Equal(t, "001/I/2027/QT", number)
	assert.NoError(t, sqlMock.ExpectationsWereMet())
}

func TestNextQuoteNumber_ReturnsTheLockError(t *testing.T) {
	db, sqlMock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	sqlMock.ExpectBegin()
	sqlMock.ExpectExec(regexp.QuoteMeta("SELECT pg_advisory_xact_lock($1, $2)")).
		WillReturnError(errors.New("connection reset"))

	tx, err := db.Begin()
	require.NoError(t, err)

	number, err := (&RepositoryQuotationImpl{}).NextQuoteNumber(context.Background(), tx,
		time.Date(2026, time.November, 9, 0, 0, 0, 0, time.UTC))

	assert.EqualError(t, err, "connection reset")
	assert.Empty(t, number)
	assert.NoError(t, sqlMock.ExpectationsWereMet())
}
