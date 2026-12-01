//go:build integration

package repository

import (
	"context"
	"fmt"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
	"testing"
	"time"
)

func TestTeamsWalletAndBillingIsolation(t *testing.T) {
	ctx := context.Background()
	client := testEntClient(t)
	owner := mustCreateUser(t, client, &service.User{Email: fmt.Sprintf("team-owner-%d@example.com", time.Now().UnixNano()), PasswordHash: "hash", Balance: 100})
	member := mustCreateUser(t, client, &service.User{Email: fmt.Sprintf("team-member-%d@example.com", time.Now().UnixNano()), PasswordHash: "hash", Balance: 25})
	repo := NewTeamRepository(integrationDB)
	team, _, err := repo.CreateTeamAtomic(ctx, service.TeamCreateInput{OwnerUserID: owner.ID, Name: "Test team", MaxMembers: 20, MaxAPIKeys: 50, AllowMemberKeyCreation: true})
	require.NoError(t, err)
	_, err = integrationDB.Exec(`INSERT INTO team_members(team_id,user_id,role,status)VALUES($1,$2,'member','active')`, team.ID, member.ID)
	require.NoError(t, err)
	_, err = integrationDB.Exec(`UPDATE teams SET balance=10 WHERE id=$1`, team.ID)
	require.NoError(t, err)
	key := mustCreateApiKey(t, client, &service.APIKey{UserID: member.ID, Key: fmt.Sprintf("sk-team-billing-%d", time.Now().UnixNano()), Name: "billing"})
	// Create a scoped key fixture directly; the trigger still enforces its storage domain.
	group, err := client.Group.Create().SetName("team-standard").SetPlatform("openai").Save(ctx)
	require.NoError(t, err)
	var keyID int64
	err = integrationDB.QueryRow(`INSERT INTO api_keys(user_id,key,name,group_id,team_id,status)VALUES($1,$2,'team',$3,$4,'active')RETURNING id`, member.ID, "team-key-sha256:"+fmt.Sprintf("%0200d", key.ID), group.ID, team.ID).Scan(&keyID)
	require.NoError(t, err)
	billing := NewUsageBillingRepository(client, integrationDB)
	cmd := &service.UsageBillingCommand{RequestID: "team-isolation", APIKeyID: keyID, UserID: member.ID, TeamID: &team.ID, BalanceCost: 2, TeamUsageBucketDate: "2026-12-01", TeamUsageTotalCost: 2, TeamUsageActualCost: 2}
	result, err := billing.Apply(ctx, cmd)
	require.NoError(t, err)
	require.True(t, result.Applied)
	again, err := billing.Apply(ctx, cmd)
	require.NoError(t, err)
	require.False(t, again.Applied)
	var teamBalance, personalBalance, used float64
	require.NoError(t, integrationDB.QueryRow(`SELECT balance FROM teams WHERE id=$1`, team.ID).Scan(&teamBalance))
	require.Equal(t, 8.0, teamBalance)
	require.NoError(t, integrationDB.QueryRow(`SELECT balance FROM users WHERE id=$1`, member.ID).Scan(&personalBalance))
	require.Equal(t, 25.0, personalBalance)
	require.NoError(t, integrationDB.QueryRow(`SELECT quota_used FROM team_members WHERE team_id=$1 AND user_id=$2`, team.ID, member.ID).Scan(&used))
	require.Equal(t, 2.0, used)
	var requests int
	require.NoError(t, integrationDB.QueryRow(`SELECT requests FROM team_usage_daily WHERE team_id=$1`, team.ID).Scan(&requests))
	require.Equal(t, 1, requests)
}
