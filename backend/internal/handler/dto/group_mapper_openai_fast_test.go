package dto

import (
	"encoding/json"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestGroupMapperExposesForceOpenAIFastOnlyToAdmins(t *testing.T) {
	group := &service.Group{
		ID: 7, Name: "fast", Platform: service.PlatformOpenAI, Status: service.StatusActive,
		ForceOpenAIFast: true, ForceOpenAIUltrafast: true,
		UsageAccelerationBadge:  "free_fast",
		OpenAIServiceTierPolicy: "upstream_default",
		OpenAIModelTiers:        map[string]string{"gpt-6-astra": "ultrafast"}, FreeOpenAIFast: true,
	}

	userJSON, err := json.Marshal(GroupFromService(group))
	require.NoError(t, err)
	require.NotContains(t, string(userJSON), "force_openai_fast")
	require.NotContains(t, string(userJSON), "force_openai_ultrafast")
	require.NotContains(t, string(userJSON), "openai_model_tiers")
	require.NotContains(t, string(userJSON), "free_openai_fast")
	require.NotContains(t, string(userJSON), "usage_acceleration_badge")
	require.NotContains(t, string(userJSON), "openai_service_tier_policy")

	adminJSON, err := json.Marshal(GroupFromServiceAdmin(group))
	require.NoError(t, err)
	require.Contains(t, string(adminJSON), `"force_openai_fast":true`)
	require.Contains(t, string(adminJSON), `"force_openai_ultrafast":true`)
	require.Contains(t, string(adminJSON), `"openai_model_tiers":{"gpt-6-astra":"ultrafast"}`)
	require.Contains(t, string(adminJSON), `"free_openai_fast":true`)
	require.Contains(t, string(adminJSON), `"usage_acceleration_badge":"free_fast"`)
	require.Contains(t, string(adminJSON), `"openai_service_tier_policy":"upstream_default"`)
}

func TestGroupMapperExposesForceOpenAIUltrafastOnlyToAdmins(t *testing.T) {
	group := &service.Group{
		ID: 7, Name: "ultrafast", Platform: service.PlatformOpenAI, Status: service.StatusActive, ForceOpenAIUltrafast: true,
	}

	userJSON, err := json.Marshal(GroupFromService(group))
	require.NoError(t, err)
	require.NotContains(t, string(userJSON), "force_openai_ultrafast")

	adminJSON, err := json.Marshal(GroupFromServiceAdmin(group))
	require.NoError(t, err)
	require.Contains(t, string(adminJSON), `"force_openai_ultrafast":true`)
	require.Contains(t, string(adminJSON), `"force_openai_fast":false`)
}
