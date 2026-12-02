package admin

import (
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/stretchr/testify/require"
	"net/http/httptest"
	"testing"
)

func TestAdminUsageIncludesTeamCallsWhenFilteringUser(t *testing.T) {
	repo := &adminUsageRepoCapture{}
	r := newAdminUsageRequestTypeTestRouter(repo)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", "/admin/usage?user_id=42&team_id=7", nil))
	require.Equal(t, 200, w.Code)
	require.Equal(t, int64(42), repo.listFilters.UserID)
	require.Equal(t, "team", repo.listFilters.Payer)
	require.Equal(t, int64(7), *repo.listFilters.TeamID)
	// The exact query builder must never infer personal-only from UserID.
}
func TestUsageStatsCacheSeparatesPayers(t *testing.T) {
	team := int64(7)
	all := usagestats.UsageLogFilters{UserID: 42, Payer: "all"}
	personal := all
	personal.Payer = "personal"
	scoped := all
	scoped.TeamID = &team
	require.NotEqual(t, usageStatsCacheKey(all), usageStatsCacheKey(personal))
	require.NotEqual(t, usageStatsCacheKey(all), usageStatsCacheKey(scoped))
}
