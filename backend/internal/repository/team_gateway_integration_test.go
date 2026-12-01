//go:build integration

package repository

import (
	"context"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
	"testing"
	"time"
)

func TestTeamsProductionPricingBillingAndStatistics(t *testing.T) {
	f := newTeamFixture(t)
	ctx := context.Background()
	client := testEntClient(t)
	_, err := integrationDB.Exec(`UPDATE groups SET rate_multiplier=2 WHERE id=$1`, f.groupID)
	require.NoError(t, err)
	created := f.createKey(t)
	key, err := f.keys.GetByKey(ctx, created.Key)
	require.NoError(t, err)
	account := mustCreateAccount(t, client, &service.Account{Name: "team-fixture-upstream", Platform: service.PlatformAnthropic, Type: service.AccountTypeAPIKey})
	logs := NewUsageLogRepository(client, integrationDB)
	billing := service.NewBillingService(f.cfg, nil)
	gateway := service.NewGatewayService(nil, NewGroupRepository(client, integrationDB), logs, NewUsageBillingRepository(client, integrationDB), NewUserRepository(client, integrationDB), nil, nil, nil, f.cfg, nil, nil, billing, nil, nil, nil, nil, &service.DeferredService{}, nil, nil, nil, nil, f.settings, nil, nil, service.NewModelPricingResolver(nil, billing), nil, nil, nil)
	reqctx, hold, err := f.keys.BeginTeamRequest(ctx, key, false)
	require.NoError(t, err)
	require.NoError(t, hold.Reserve(reqctx, 1))
	input := &service.RecordUsageInput{Result: &service.ForwardResult{RequestID: "team-priced-call", Model: "claude-sonnet-4", Usage: service.ClaudeUsage{InputTokens: 1000, OutputTokens: 100}}, APIKey: key, User: key.User, Account: account, APIKeyService: f.keys}
	// Run production pricing, command construction, atomic billing and usage persistence.
	require.NoError(t, gateway.RecordUsage(reqctx, input))
	require.NoError(t, gateway.RecordUsage(reqctx, input))
	hold.HandlerDone(200)
	var balance, personal, used float64
	require.NoError(t, integrationDB.QueryRow(`SELECT balance FROM teams WHERE id=$1`, f.teamID).Scan(&balance))
	require.InDelta(t, 19.991, balance, 1e-9)
	require.NoError(t, integrationDB.QueryRow(`SELECT balance FROM users WHERE id=$1`, f.memberID).Scan(&personal))
	require.Equal(t, 100.0, personal)
	require.NoError(t, integrationDB.QueryRow(`SELECT quota_used FROM team_members WHERE team_id=$1 AND user_id=$2`, f.teamID, f.memberID).Scan(&used))
	require.InDelta(t, .009, used, 1e-9)
	require.Eventually(t, func() bool {
		var count int
		err := integrationDB.QueryRow(`SELECT COUNT(*) FROM usage_logs WHERE api_key_id=$1 AND team_id=$2 AND actual_cost=0.009`, key.ID, f.teamID).Scan(&count)
		return err == nil && count == 1
	}, 5*time.Second, 20*time.Millisecond)
	stats, err := logs.GetUserDashboardStats(ctx, f.memberID)
	require.NoError(t, err)
	require.Zero(t, stats.TotalActualCost)
	trend, err := logs.GetUsageTrendWithFilters(ctx, time.Now().Add(-time.Hour), time.Now().Add(time.Hour), "day", f.memberID, key.ID, 0, 0, "", nil, nil, nil)
	require.NoError(t, err)
	require.Len(t, trend, 1)
	require.InDelta(t, .009, trend[0].ActualCost, 1e-9)
	position, err := NewUsageRebateRepository(integrationDB).GetUserPosition(ctx, time.Now().Add(-time.Hour), time.Now().Add(time.Hour), f.memberID)
	require.NoError(t, err)
	require.Zero(t, position.Requests)
	_, err = f.teams.WithdrawFromTeam(ctx, f.teamID, f.ownerID, 1, "after-priced-call", "")
	require.NoError(t, err)
}
