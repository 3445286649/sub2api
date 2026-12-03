//go:build unit

package service

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	coderws "github.com/coder/websocket"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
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

func TestOpenAIWSHTTPBridgeRejectsUnmappedImageModelBeforeUpstream(t *testing.T) {
	upstream := &httpUpstreamRecorder{}
	svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream}
	account := imageRoutingTestAccount(1, map[string]any{"gpt-5.1": "gpt-5.1"})
	ginCtx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ginCtx.Request = httptest.NewRequest(http.MethodGet, "/v1/responses", nil)
	payload := []byte(`{"type":"response.create","model":"gpt-5.1","tools":[{"type":"image_generation"}],"input":"draw"}`)

	_, err := svc.proxyOpenAIWSHTTPBridgeTurn(context.Background(), ginCtx, &account, "sk-test", payload, len(payload), "gpt-5.1", "", "", "", "", 1, nil, func([]byte) error { return nil })
	require.ErrorContains(t, err, "image model is not available")
	require.Nil(t, upstream.lastReq)
}

func TestOpenAIWSPassthroughDoesNotForwardUnmappedImageModelOnLaterTurn(t *testing.T) {
	controlCtx, cancel := context.WithCancelCause(context.Background())
	defer cancel(context.Canceled)
	upstream := newStagedPassthroughConn()
	account := passthroughLifecycleAccount()
	account.Credentials["model_mapping"] = map[string]any{"gpt-5.1": "gpt-5.1"}
	entered := make(chan struct{}, 1)
	hooks := &OpenAIWSIngressHooks{BeforeRequest: func(turn int, _ []byte, _ string) error {
		if turn > 1 {
			entered <- struct{}{}
		}
		return nil
	}}
	server, _ := startPassthroughLifecycleServerWithHooks(t, controlCtx, newPassthroughLifecycleService(passthroughLifecycleConfig(), upstream), account, func(*gin.Context) *OpenAIWSIngressHooks {
		return hooks
	})
	defer server.Close()
	client := dialPassthroughLifecycleClient(t, server)
	defer func() { _ = client.CloseNow() }()
	require.Equal(t, "response.create", strings.TrimSpace(gjson.GetBytes(requirePassthroughUpstreamWrite(t, upstream, time.Second), "type").String()))

	upstream.Send(`{"type":"response.completed","response":{"id":"resp_text","model":"gpt-5.1","usage":{"input_tokens":1,"output_tokens":1}}}`)
	_, err := readPassthroughLifecycleFrame(t, client, 3*time.Second)
	require.NoError(t, err)
	writeCtx, cancelWrite := context.WithTimeout(context.Background(), time.Second)
	err = client.Write(writeCtx, coderws.MessageText, []byte(`{"type":"response.create","model":"gpt-5.1","tools":[{"type":"image_generation"}],"input":"draw"}`))
	cancelWrite()
	require.NoError(t, err)
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("second turn did not reach the passthrough filter")
	}
	select {
	case payload := <-upstream.writes:
		t.Fatalf("rejected image turn reached upstream: %s", payload)
	case <-time.After(100 * time.Millisecond):
	}
	cancel(context.Canceled)
}
