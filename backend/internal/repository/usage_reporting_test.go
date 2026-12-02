package repository

import (
	"context"
	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
	"regexp"
	"testing"
	"time"
)

func TestReportingUserAllDoesNotExcludeTeamRows(t *testing.T) {
	db, mock := newSQLMock(t)
	r := &usageLogRepository{sql: db}
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM usage_logs WHERE user_id = $1")).WithArgs(int64(42)).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	mock.ExpectQuery(`SELECT .* FROM usage_logs WHERE user_id = \$1 ORDER BY`).WithArgs(int64(42), 20, 0).WillReturnRows(sqlmock.NewRows([]string{"id"}))
	_, _, err := r.ListWithFilters(context.Background(), pagination.PaginationParams{Page: 1, PageSize: 20}, UsageLogFilters{UserID: 42, Payer: "all"})
	require.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}
func TestReportingTeamFiltersReachEveryChart(t *testing.T) {
	db, mock := newSQLMock(t)
	r := &usageLogRepository{sql: db}
	team := int64(7)
	start := time.Now()
	end := start.Add(time.Hour)
	f := UsageLogFilters{UserID: 42, Payer: "team", TeamID: &team}
	for _, run := range []func() error{
		func() error {
			_, e := r.GetUsageTrendWithUsageFilters(context.Background(), start, end, "hour", f)
			return e
		},
		func() error {
			_, e := r.GetModelStatsWithUsageFiltersBySource(context.Background(), start, end, f, "requested")
			return e
		},
		func() error { _, e := r.GetGroupStatsWithUsageFilters(context.Background(), start, end, f); return e },
	} {
		mock.ExpectQuery(`(?s)team_id = \$3.*user_id = \$4`).WithArgs(start, end, team, int64(42)).WillReturnRows(sqlmock.NewRows([]string{"empty"}))
		require.NoError(t, run())
	}
	require.NoError(t, mock.ExpectationsWereMet())
}
func TestCleanupPayerAndTeamAreHonored(t *testing.T) {
	team := int64(7)
	clause, args := buildUsageCleanupWhere(service.UsageCleanupFilters{TeamID: &team, Payer: "team"})
	require.Equal(t, "team_id = $1", clause)
	require.Equal(t, []any{team}, args)
}
