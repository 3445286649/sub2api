package service

import (
	"context"
	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestLocalUltrafastRequiresExplicitModelAndUpstreamCapability(t *testing.T) {
	a := &Account{Platform: PlatformOpenAI, Type: AccountTypeAPIKey}
	g := &Group{ID: 7, Platform: PlatformOpenAI, Status: StatusActive, Hydrated: true, ForceOpenAIUltrafast: true}
	ctx := context.WithValue(context.Background(), ctxkey.Group, g)
	require.Empty(t, openAIGroupForcedTier(ctx, a, "gpt-6.1-sol"), "an existing empty map must not suddenly force every model")
	g.OpenAIModelTiers = map[string]string{"public-sol": "ultrafast"}
	g.OpenAIModelTierMultipliers = map[string]float64{"public-sol": 2.5}
	_, supported := freezeOpenAIGroupTierForRequest(ctx, a, "public-sol", "gpt-6.1-sol")
	require.Equal(t, "ultrafast", supported.Tier)
	require.Equal(t, 2.5, supported.Multiplier)
	_, unsupported := freezeOpenAIGroupTierForRequest(ctx, a, "public-sol", "gpt-5.6-sol")
	require.Empty(t, unsupported.Tier)
	g.ForceOpenAIFast = true
	_, fallback := freezeOpenAIGroupTierForRequest(ctx, a, "public-sol", "gpt-5.6-sol")
	require.Equal(t, "priority", fallback.Tier)
	require.Zero(t, fallback.Multiplier, "a rejected Ultrafast rule must not supply the Fast multiplier")
	g.OpenAIModelTiers["public-sol"] = "default"
	_, standard := freezeOpenAIGroupTierForRequest(ctx, a, "public-sol", "gpt-6.1-sol")
	require.Equal(t, "default", standard.Tier)
	require.Equal(t, "ultrafast", supported.Tier, "a saved request snapshot cannot change with the group")
}
