//go:build integration

package repository

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestBalanceForecastRepositoryEpisodeLifecycle(t *testing.T) {
	ctx := context.Background()
	user, err := testEntClient(t).User.Create().
		SetEmail(fmt.Sprintf("forecast-%d@example.com", time.Now().UnixNano())).
		SetPasswordHash("test-only").SetBalance(10).SetBalanceNotifyEnabled(true).Save(ctx)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, err := integrationDB.ExecContext(ctx, "DELETE FROM users WHERE id = $1", user.ID)
		require.NoError(t, err)
	})
	repo := NewBalanceForecastRepository(integrationDB)
	now := time.Now().UTC().Truncate(time.Second)
	input := service.BalanceForecastEpisodeInput{UserID: user.ID, Balance: 10, DailyBurn: 20, HoursRemaining: 12, OpenedAt: now}
	first, err := repo.OpenEpisode(ctx, input)
	require.NoError(t, err)
	require.NotNil(t, first)
	second, err := repo.OpenEpisode(ctx, input)
	require.NoError(t, err)
	require.Equal(t, first.ID, second.ID, "one open episode per user")
	require.NoError(t, repo.MarkEpisodeNotified(ctx, first.ID, now))
	second, err = repo.OpenEpisode(ctx, input)
	require.NoError(t, err)
	require.NotNil(t, second.NotifiedAt)
	require.True(t, second.NotifiedAt.Equal(now))
	_, err = integrationDB.ExecContext(ctx, "UPDATE users SET balance = 20 WHERE id = $1", user.ID)
	require.NoError(t, err)
	closed, err := repo.CloseRecoveredEpisodes(ctx, now.Add(time.Minute))
	require.NoError(t, err)
	require.GreaterOrEqual(t, closed, int64(1))
	input.Balance = 20
	third, err := repo.OpenEpisode(ctx, input)
	require.NoError(t, err)
	require.NotEqual(t, first.ID, third.ID, "a top-up permits a new reminder episode")
	_, err = repo.ListCandidates(ctx, now.Add(-7*24*time.Hour), 0.07)
	require.NoError(t, err)
}
