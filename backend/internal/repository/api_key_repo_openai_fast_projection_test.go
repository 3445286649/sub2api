package repository

import (
	"context"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestGetByKeyForAuth_OpenAIModelTiersStayInTheirGroup(t *testing.T) {
	repo, client := newAPIKeyRepoSQLite(t)
	ctx := context.Background()
	user := mustCreateAPIKeyRepoUser(t, ctx, client, "openai-tiers-auth@test.com")

	createKey := func(name string, ultrafast bool) string {
		builder := client.Group.Create().
			SetName(name).
			SetPlatform(service.PlatformOpenAI).
			SetStatus(service.StatusActive).
			SetSubscriptionType(service.SubscriptionTypeStandard).
			SetRateMultiplier(1)
		if ultrafast {
			builder.SetUsageAccelerationBadge("billed_fast")
			builder.SetForceOpenaiUltrafast(true).
				SetOpenaiModelTiers(map[string]string{"gpt-6.1-sol": "ultrafast"}).
				SetOpenaiModelTierMultipliers(map[string]float64{"gpt-6.1-sol": 3})
		}
		group, err := builder.Save(ctx)
		require.NoError(t, err)
		key := &service.APIKey{
			UserID: user.ID, Key: "sk-" + name, Name: name,
			GroupID: &group.ID, Status: service.StatusActive,
		}
		require.NoError(t, repo.Create(ctx, key))
		return key.Key
	}

	testKey := createKey("ultrafast-group", true)
	otherKey := createKey("standard-group", false)

	testAuth, err := repo.GetByKeyForAuth(ctx, testKey)
	require.NoError(t, err)
	require.True(t, testAuth.Group.ForceOpenAIUltrafast)
	require.Equal(t, "ultrafast", testAuth.Group.OpenAIModelTiers["gpt-6.1-sol"])
	require.Equal(t, 3.0, testAuth.Group.OpenAIModelTierMultipliers["gpt-6.1-sol"])
	require.Equal(t, "billed_fast", testAuth.Group.UsageAccelerationBadge)

	otherAuth, err := repo.GetByKeyForAuth(ctx, otherKey)
	require.NoError(t, err)
	require.False(t, otherAuth.Group.ForceOpenAIUltrafast)
	require.Empty(t, otherAuth.Group.OpenAIModelTiers)
	require.Empty(t, otherAuth.Group.OpenAIModelTierMultipliers)
	require.Empty(t, otherAuth.Group.UsageAccelerationBadge)
}

func TestGetByKeyForAuth_OpenAIServiceTierPolicyPersistence(t *testing.T) {
	repo, client := newAPIKeyRepoSQLite(t)
	ctx := context.Background()
	user := mustCreateAPIKeyRepoUser(t, ctx, client, "tier-policy@test.com")
	group, err := client.Group.Create().SetName("tier-policy").SetPlatform(service.PlatformOpenAI).SetOpenaiServiceTierPolicy("upstream_default").Save(ctx)
	require.NoError(t, err)
	key := &service.APIKey{UserID: user.ID, Key: "sk-tier-policy", Name: "tier-policy", GroupID: &group.ID, Status: service.StatusActive}
	require.NoError(t, repo.Create(ctx, key))
	auth, err := repo.GetByKeyForAuth(ctx, key.Key)
	require.NoError(t, err)
	require.Equal(t, "upstream_default", auth.Group.OpenAIServiceTierPolicy)
	_, err = client.Group.UpdateOneID(group.ID).SetOpenaiServiceTierPolicy("standard").Save(ctx)
	require.NoError(t, err)
	auth, err = repo.GetByKeyForAuth(ctx, key.Key)
	require.NoError(t, err)
	require.Equal(t, "standard", auth.Group.OpenAIServiceTierPolicy)
}
