package repository

import (
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestUsageScopeSeparatesUserFromPayer(t *testing.T) {
	team := int64(7)
	for _, tc := range []struct {
		name    string
		filters UsageLogFilters
		want    string
		args    []any
	}{
		{"legacy personal", UsageLogFilters{UserID: 9}, " AND ul.team_id IS NULL", nil},
		{"all user calls", UsageLogFilters{UserID: 9, Payer: "all"}, "", nil},
		{"personal", UsageLogFilters{Payer: "personal"}, " AND ul.team_id IS NULL", nil},
		{"teams", UsageLogFilters{Payer: "team"}, " AND ul.team_id IS NOT NULL", nil},
		{"specific team", UsageLogFilters{Payer: "team", TeamID: &team}, " AND ul.team_id = $1", []any{team}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			query, args := appendUsagePayerFilter("", nil, tc.filters, "ul.")
			require.Equal(t, tc.want, query)
			require.Equal(t, tc.args, args)
		})
	}
	require.True(t, usagestats.ValidPayer("all"))
	require.False(t, usagestats.ValidPayer("other"))
}
