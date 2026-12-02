package repository

import (
	"context"
	"database/sql"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	_ "modernc.org/sqlite"
)

// Execute the real options queries against fixtures without a database service.
// These queries use portable SQL except for PostgreSQL's parameter type casts.
type usageOptionsSQLite struct{ *sql.DB }

func (db usageOptionsSQLite) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	return db.DB.QueryContext(ctx, strings.ReplaceAll(query, "::bigint", ""), args...)
}

func TestUsageOptionsTeamVisibility(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	db.SetMaxOpenConns(1)
	_, err = db.Exec(`
CREATE TABLE teams(id INTEGER PRIMARY KEY, name TEXT, deleted_at TEXT);
CREATE TABLE team_members(id INTEGER PRIMARY KEY, team_id INTEGER, user_id INTEGER, status TEXT, deleted_at TEXT);
CREATE TABLE api_keys(id INTEGER PRIMARY KEY, name TEXT, team_id INTEGER, user_id INTEGER, deleted_at TEXT);
CREATE TABLE usage_logs(team_id INTEGER, user_id INTEGER);
INSERT INTO teams VALUES
 (1,'Current',NULL), (2,'Dissolved history','2026-12-01'),
 (3,'Former history',NULL), (4,'Stale unused key',NULL),
 (5,'Unrelated',NULL), (6,'Dissolved unused','2026-12-01'),
 (7,'Former unused',NULL), (8,'Removed key history',NULL);
INSERT INTO team_members VALUES
 (1,1,42,'active',NULL), (2,2,42,'removed','2026-12-01'),
 (3,3,42,'removed','2026-12-01'), (4,4,42,'removed','2026-12-01'),
 (5,5,99,'active',NULL), (6,6,42,'removed','2026-12-01'),
 (7,7,42,'removed',NULL);
INSERT INTO api_keys VALUES
 (1,'current key',1,42,NULL), (2,'deleted key',2,42,'2026-12-01'),
 (4,'unused key',4,42,'2026-12-01'), (5,'other key',5,99,NULL),
 (6,'dissolved unused key',6,42,'2026-12-01'), (7,'former unused key',7,42,NULL);
INSERT INTO usage_logs VALUES (2,42),(3,42),(8,42),(5,99),(4,99);
`)
	require.NoError(t, err)
	repo := &usageLogRepository{sql: usageOptionsSQLite{db}}
	t.Run("only current membership or own historical calls", func(t *testing.T) {
		out, err := repo.UsageOptions(context.Background(), UsageLogFilters{UserID: 42, Payer: "all"})
		require.NoError(t, err)
		ids := []int64{}
		for _, team := range out.Teams {
			ids = append(ids, team.ID)
		}
		require.Equal(t, []int64{8, 3, 2, 1}, ids)
		require.Equal(t, "former", out.Teams[0].HistoryStatus)
		require.Equal(t, "former", out.Teams[1].HistoryStatus)
		require.Equal(t, "dissolved", out.Teams[2].HistoryStatus)
		require.Empty(t, out.Teams[3].HistoryStatus)
		require.Empty(t, out.Members)
		for _, key := range out.Keys {
			require.Equal(t, int64(42), key.UserID)
		}
	})
	t.Run("explicit unrelated team cannot reveal its name", func(t *testing.T) {
		id := int64(5)
		out, err := repo.UsageOptions(context.Background(), UsageLogFilters{UserID: 42, Payer: "team", TeamID: &id})
		require.NoError(t, err)
		require.Empty(t, out.Teams)
		require.Empty(t, out.Keys)
		require.Empty(t, out.Members)
	})
	t.Run("administrator retains all teams for historical reporting", func(t *testing.T) {
		out, err := repo.UsageOptions(context.Background(), UsageLogFilters{Payer: "all"})
		require.NoError(t, err)
		require.Len(t, out.Teams, 8)
		require.Empty(t, out.Keys)
	})
}
