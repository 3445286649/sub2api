//go:build unit

package service

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

func imageRoutingTestAccount(id int64, models map[string]any) Account {
	return Account{ID: id, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Status: StatusActive,
		Schedulable: true, Concurrency: 1, Credentials: map[string]any{"model_mapping": models}}
}

func TestOpenAIImageRoutingModelAndAccountSelection(t *testing.T) {
	textModel := "gpt-6-astra"
	textOnly := imageRoutingTestAccount(1, map[string]any{textModel: textModel})
	imageCapable := imageRoutingTestAccount(2, map[string]any{textModel: textModel, "gpt-image-2": "gpt-image-2"})
	for _, tc := range []struct{ name, body, model string }{
		{"default", `{"tools":[{"type":"image_generation"}]}`, "gpt-image-2"},
		{"explicit", `{"tools":[{"type":"image_generation","model":"gpt-image-1"}]}`, "gpt-image-1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := WithOpenAIImageGenerationRequest(context.Background(), textModel, []byte(tc.body))
			require.Equal(t, tc.model, openAIImageRequestModel(ctx, textModel))
			require.Equal(t, "image_model_not_supported", openAIImageRequestRejection(ctx, &textOnly, textModel))
			if tc.model == "gpt-image-2" {
				require.Empty(t, openAIImageRequestRejection(ctx, &imageCapable, textModel))
			}
		})
	}
	ctx := WithOpenAIImageGenerationRequest(context.Background(), textModel, []byte(`{"input":"hello"}`))
	require.Empty(t, openAIImageRequestRejection(ctx, &textOnly, textModel))
	ctx = WithOpenAIImageGenerationRequest(context.Background(), textModel, []byte(`{"tools":[{"type":"namespace","name":"image_gen","tools":[]}]}`))
	require.Empty(t, openAIImageRequestRejection(ctx, &textOnly, textModel))

	groupID := int64(9)
	textOnly.GroupIDs, imageCapable.GroupIDs = []int64{groupID}, []int64{groupID}
	svc := &OpenAIGatewayService{accountRepo: schedulerTestOpenAIAccountRepo{accounts: []Account{textOnly, imageCapable}},
		concurrencyService: NewConcurrencyService(schedulerTestConcurrencyCache{})}
	ctx = WithOpenAIImageGenerationRequest(context.Background(), textModel, []byte(`{"tools":[{"type":"image_generation"}]}`))
	selection, _, err := svc.SelectAccountWithSchedulerForCapability(ctx, &groupID, "", "", textModel, nil, OpenAIUpstreamTransportAny, OpenAIEndpointCapabilityResponses, false, false, false)
	require.NoError(t, err)
	require.Equal(t, imageCapable.ID, selection.Account.ID)
	if selection.ReleaseFunc != nil {
		selection.ReleaseFunc()
	}
}

func TestOpenAIImageRoutingBridgeAndCooldown(t *testing.T) {
	cfg := &config.Config{}
	cfg.Gateway.CodexImageGenerationBridgeEnabled = true
	svc := &OpenAIGatewayService{cfg: cfg}
	account := imageRoutingTestAccount(1, map[string]any{"gpt-6-astra": "gpt-6-astra"})
	require.False(t, svc.isCodexImageGenerationBridgeEnabled(context.Background(), &account, nil))
	account.Credentials["model_mapping"] = map[string]any{"gpt-6-astra": "gpt-6-astra", "gpt-image-2": "gpt-image-2"}
	require.True(t, svc.isCodexImageGenerationBridgeEnabled(context.Background(), &account, nil))
	setAccountModelRateLimitSnapshot(&account, openAIImageGenerationRateLimitKey, time.Now().Add(time.Hour), openAIImageCapabilityLossReason, time.Now())
	require.False(t, svc.isCodexImageGenerationBridgeEnabled(context.Background(), &account, nil))
}

type imagePermissionTestRepo struct {
	rateLimitAccountRepoStub
	modelCalls int
}

func (r *imagePermissionTestRepo) SetModelRateLimit(_ context.Context, _ int64, scope string, _ time.Time, _ ...string) error {
	if scope == openAIImageGenerationRateLimitKey {
		r.modelCalls++
	}
	return nil
}

func TestOpenAIImagePermission403DoesNotDisableAccount(t *testing.T) {
	for _, fastpath := range []bool{false, true} {
		repo := &imagePermissionTestRepo{}
		limits := NewRateLimitService(repo, nil, &config.Config{}, nil, nil)
		gateway := &OpenAIGatewayService{rateLimitService: limits}
		account := imageRoutingTestAccount(1, nil)
		body := []byte(`{"error":{"type":"permission_error","message":"Image generation is not enabled for this group"}}`)
		for i := 0; i < 3; i++ {
			if fastpath {
				require.False(t, gateway.handleOpenAIAccountUpstreamError(context.Background(), &account, http.StatusForbidden, http.Header{}, body))
			} else {
				require.False(t, limits.HandleUpstreamError(context.Background(), &account, http.StatusForbidden, http.Header{}, body))
			}
		}
		require.Equal(t, 3, repo.modelCalls)
		require.Zero(t, repo.setErrorCalls)
	}
	require.False(t, isOpenAIImagePermissionError(http.StatusForbidden, []byte(`{"error":{"type":"permission_error","message":"Account disabled"}}`)))
}
