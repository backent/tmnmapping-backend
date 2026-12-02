package salesassignment

import (
	"regexp"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
)

// Every combination must number its placeholders $1..$n with no gaps, or Postgres
// rejects the statement (42P18), and FindAll appends LIMIT/OFFSET after them.
func TestBuildWhere_NumbersEveryArgumentContiguously(t *testing.T) {
	placeholder := regexp.MustCompile(`\$(\d+)`)
	cases := map[string]ListFilter{
		"none":       {},
		"search":     {Search: "acme"},
		"pic":        {SalesUserId: 5},
		"usable":     {UsableOn: "2026-11-09"},
		"status":     {Status: "expired"},
		"wizard":     {SalesUserId: 5, UsableOn: "2026-11-09"},
		"everything": {Search: "acme", Status: "active", SalesUserId: 5, UsableOn: "2026-11-09"},
	}

	for name, filter := range cases {
		where, args := buildWhere(filter)

		seen := map[int]bool{}
		for _, m := range placeholder.FindAllStringSubmatch(where, -1) {
			n, _ := strconv.Atoi(m[1])
			seen[n] = true
		}
		assert.Len(t, seen, len(args), name)
		for i := 1; i <= len(args); i++ {
			assert.True(t, seen[i], "%s: $%d missing", name, i)
		}
		if len(args) == 0 {
			assert.Empty(t, where, name)
		}
	}
}

func TestBuildWhere_UsableMeansActiveAndNotPastExpiry(t *testing.T) {
	where, args := buildWhere(ListFilter{UsableOn: "2026-11-09"})

	assert.Equal(t, " WHERE a.status = 'active' AND a.expiry_date >= $1::date", where)
	assert.Equal(t, []interface{}{"2026-11-09"}, args)
}
