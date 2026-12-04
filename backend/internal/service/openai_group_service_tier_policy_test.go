//go:build unit

package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	coderws "github.com/coder/websocket"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestOpenAIGroupServiceTierPolicy_OutboundAndBilling(t *testing.T) {
	for _, policy := range []string{"upstream_default", "standard"} {
		for _, tier := range []string{"", "fast", "priority", "ultrafast", "default", "auto", "flex", "scale"} {
			t.Run(policy+"/"+tier, func(t *testing.T) {
				group := &Group{ID: 77, Platform: PlatformOpenAI, Status: StatusActive, Hydrated: true, OpenAIServiceTierPolicy: policy, UsageAccelerationBadge: "free_ultrafast"}
				account := &Account{Platform: PlatformOpenAI, Type: AccountTypeAPIKey}
				ctx := context.WithValue(context.Background(), ctxkey.Group, group)
				ctx, snapshot := freezeOpenAIGroupTier(ctx, account, "test-model")
				body := []byte(`{"type":"response.create","model":"test-model","input":"fast"}`)
				if tier != "" {
					body = []byte(fmt.Sprintf(`{"type":"response.create","model":"test-model","input":"fast","service_tier":%q}`, tier))
				}
				svc := &OpenAIGatewayService{}
				out, err := svc.applyOpenAIFastPolicyToBody(ctx, account, "test-model", body)
				require.NoError(t, err)
				if policy == "upstream_default" {
					require.False(t, gjson.GetBytes(out, "service_tier").Exists())
				} else {
					require.Equal(t, "default", gjson.GetBytes(out, "service_tier").String())
				}
				require.Equal(t, "fast", gjson.GetBytes(out, "input").String())
				frame, blocked, err := svc.applyOpenAIFastPolicyToWSResponseCreate(ctx, account, "test-model", body)
				require.NoError(t, err)
				require.Nil(t, blocked)
				require.JSONEq(t, string(out), string(frame))
				// A changed config after forwarding must not alter this request's bill.
				group.OpenAIServiceTierPolicy = ""
				group.ForceOpenAIFast = true
				result := &OpenAIForwardResult{ServiceTier: extractOpenAIServiceTierFromBody(out), UpstreamResponseServiceTier: "priority"}
				stampOpenAIGroupTier(result, snapshot)
				details, free, err := resolveOpenAIRecordServiceTier(&APIKey{GroupID: &group.ID, Group: group}, account, result, "test-model")
				require.NoError(t, err)
				require.False(t, free)
				require.Equal(t, "standard", details.BillingTier)
				require.Equal(t, "free_ultrafast", details.UsageAccelerationBadge)
				require.Equal(t, "priority", details.UpstreamTier)
			})
		}
	}
}

func TestOpenAIGroupServiceTierPolicy_AdminAndCache(t *testing.T) {
	ctx := context.Background()
	for _, policy := range []string{"upstream_default", "standard"} {
		t.Run(policy, func(t *testing.T) {
			repo := &groupRepoStubForAdmin{}
			invalidator := &authCacheInvalidatorStub{}
			svc := &adminServiceImpl{groupRepo: repo, authCacheInvalidator: invalidator}
			group, err := svc.CreateGroup(ctx, &CreateGroupInput{Name: "policy", Platform: PlatformOpenAI, RateMultiplier: 1, OpenAIServiceTierPolicy: policy, UsageAccelerationBadge: "free_ultrafast"})
			require.NoError(t, err)
			require.Equal(t, policy, group.OpenAIServiceTierPolicy)
			group.ID = 77
			repo.getByID = group
			enabled := true
			_, err = svc.UpdateGroup(ctx, 77, &UpdateGroupInput{ForceOpenAIFast: &enabled})
			require.Error(t, err)
			require.Nil(t, repo.updated)
			group.ForceOpenAIFast = false // stub returns the same in-memory pointer
			legacy := ""
			_, err = svc.UpdateGroup(ctx, 77, &UpdateGroupInput{OpenAIServiceTierPolicy: &legacy})
			require.NoError(t, err)
			require.Equal(t, []int64{77}, invalidator.groupIDs)
			_, err = svc.UpdateGroup(ctx, 77, &UpdateGroupInput{OpenAIServiceTierPolicy: &policy})
			require.NoError(t, err)
			key := &APIKey{ID: 12, Key: "test", GroupID: &group.ID, Group: group, User: &User{ID: 1, Status: StatusActive}, Status: StatusActive}
			keySvc := &APIKeyService{}
			encoded, err := json.Marshal(&APIKeyAuthCacheEntry{Snapshot: keySvc.snapshotFromAPIKey(ctx, key)})
			require.NoError(t, err)
			var entry APIKeyAuthCacheEntry
			require.NoError(t, json.Unmarshal(encoded, &entry))
			restored, used, err := keySvc.applyAuthCacheEntry(key.Key, &entry)
			require.NoError(t, err)
			require.True(t, used)
			require.Equal(t, policy, restored.Group.OpenAIServiceTierPolicy)
		})
	}
	for _, input := range []*CreateGroupInput{
		{Name: "invalid", Platform: PlatformOpenAI, OpenAIServiceTierPolicy: "bad"},
		{Name: "conflict", Platform: PlatformOpenAI, OpenAIServiceTierPolicy: "upstream_default", ForceOpenAIFast: true},
		{Name: "conflict", Platform: PlatformOpenAI, OpenAIServiceTierPolicy: "upstream_default", ForceOpenAIUltrafast: true},
		{Name: "conflict", Platform: PlatformOpenAI, OpenAIServiceTierPolicy: "standard", FreeOpenAIFast: true},
		{Name: "conflict", Platform: PlatformOpenAI, OpenAIServiceTierPolicy: "upstream_default", OpenAIModelTiers: map[string]string{"model": "default"}},
	} {
		repo := &groupRepoStubForAdmin{}
		input.RateMultiplier = 1
		_, err := (&adminServiceImpl{groupRepo: repo}).CreateGroup(ctx, input)
		require.Error(t, err)
		require.Nil(t, repo.created)
	}
	repo := &groupRepoStubForAdmin{}
	created, err := (&adminServiceImpl{groupRepo: repo}).CreateGroup(ctx, &CreateGroupInput{Name: "inactive", Platform: PlatformOpenAI, RateMultiplier: 1, OpenAIServiceTierPolicy: "upstream_default", OpenAIModelTiers: map[string]string{"model": "ultrafast"}})
	require.NoError(t, err)
	require.Equal(t, "ultrafast", created.OpenAIModelTiers["model"])
}

func TestOpenAIGroupServiceTierPolicy_GlobalSafetyAndInvalidInput(t *testing.T) {
	account := &Account{Platform: PlatformOpenAI, Type: AccountTypeAPIKey}
	for _, policy := range []string{"upstream_default", "standard"} {
		group := &Group{ID: 7, Platform: PlatformOpenAI, Status: StatusActive, Hydrated: true, OpenAIServiceTierPolicy: policy, UsageAccelerationBadge: "free_ultrafast"}
		ctx := context.WithValue(context.Background(), ctxkey.Group, group)
		for _, rule := range []OpenAIFastPolicyRule{
			{ServiceTier: "priority", Action: BetaPolicyActionBlock, Scope: BetaPolicyScopeAll},
			{ServiceTier: OpenAIFastTierAny, Action: OpenAIFastPolicyActionForcePriority, Scope: BetaPolicyScopeAll},
			{ServiceTier: OpenAIFastTierMissing, Action: OpenAIFastPolicyActionForcePriority, Scope: BetaPolicyScopeAll},
		} {
			svc := newOpenAIGatewayServiceWithSettings(t, &OpenAIFastPolicySettings{Rules: []OpenAIFastPolicyRule{rule}})
			body := []byte(`{"type":"response.create","model":"m","service_tier":"fast"}`)
			if rule.ServiceTier == OpenAIFastTierMissing {
				body = []byte(`{"type":"response.create","model":"m"}`)
			}
			_, err := svc.applyOpenAIFastPolicyToBody(ctx, account, "m", body)
			var blocked *OpenAIFastBlockedError
			require.ErrorAs(t, err, &blocked)
			_, wsBlocked, err := svc.applyOpenAIFastPolicyToWSResponseCreate(ctx, account, "m", body)
			require.NoError(t, err)
			require.NotNil(t, wsBlocked)
		}
		svc := &OpenAIGatewayService{}
		for _, invalid := range []string{`123`, `{}`, `""`, `"invalid"`} {
			body := []byte(`{"service_tier":` + invalid + `}`)
			_, err := svc.applyOpenAIFastPolicyToBody(ctx, account, "m", body)
			var invalidTier *ErrInvalidOpenAIServiceTier
			require.ErrorAs(t, err, &invalidTier)
		}
		cancel := []byte(`{"type":"response.cancel","service_tier":"priority"}`)
		out, blocked, err := svc.applyOpenAIFastPolicyToWSResponseCreate(ctx, account, "m", cancel)
		require.NoError(t, err)
		require.Nil(t, blocked)
		require.Equal(t, cancel, out)
	}
}

func TestOpenAIGroupServiceTierPolicy_ForwardCapture(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, policy := range []string{"upstream_default", "standard"} {
		for _, route := range []string{"/responses", "/v1/responses", "/v1/responses/compact", "passthrough", "chat", "chat_raw", "messages", "messages_raw"} {
			for _, clientTier := range []string{"fast", "ultrafast", ""} {
				t.Run(policy+route+clientTier, func(t *testing.T) {
					repo := &openAIRecordUsageLogRepoStub{inserted: true}
					svc := newOpenAIRecordUsageServiceForTest(repo, &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{}, nil)
					svc.settingService = NewSettingService(&openAIFastPolicyRepoStub{values: map[string]string{}}, svc.cfg)
					response := `{"id":"resp_policy","object":"response","status":"completed","model":"gpt-6-astra","service_tier":"priority","output":[{"type":"message","content":[{"type":"output_text","text":"OK"}]}],"usage":{"input_tokens":100,"output_tokens":5,"total_tokens":105}}`
					account := &Account{ID: 7, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Credentials: map[string]any{"api_key": "test"}, Extra: map[string]any{"openai_responses_supported": true, "openai_passthrough": route == "passthrough"}, Concurrency: 1}
					if strings.HasSuffix(route, "_raw") {
						account = forceChatMessagesFallbackAccount()
						account.Credentials["base_url"] = "https://upstream.example.com"
						response = `{"id":"chatcmpl_policy","object":"chat.completion","model":"gpt-6-astra","service_tier":"priority","choices":[{"index":0,"message":{"role":"assistant","content":"OK"},"finish_reason":"stop"}],"usage":{"prompt_tokens":100,"completion_tokens":5,"total_tokens":105}}`
					}
					contentType := "application/json"
					if route == "chat" || route == "messages" {
						response = "data: {\"type\":\"response.completed\",\"response\":" + response + "}\n\n"
						contentType = "text/event-stream"
					}
					upstream := &httpUpstreamRecorder{resp: &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {contentType}}, Body: io.NopCloser(strings.NewReader(response))}}
					svc.httpUpstream = upstream
					group := &Group{ID: 77, Platform: PlatformOpenAI, Status: StatusActive, Hydrated: true, RateMultiplier: 0.5, OpenAIServiceTierPolicy: policy, UsageAccelerationBadge: "free_ultrafast"}
					ctx := context.WithValue(context.Background(), ctxkey.Group, group)
					payload := map[string]any{"model": "gpt-6-astra", "input": "hi", "stream": false}
					if clientTier != "" {
						payload["service_tier"] = clientTier
					}
					if strings.HasPrefix(route, "chat") || strings.HasPrefix(route, "messages") {
						delete(payload, "input")
						payload["messages"] = []map[string]string{{"role": "user", "content": "hi"}}
						payload["max_tokens"] = 100
					}
					body, err := json.Marshal(payload)
					require.NoError(t, err)
					path := route
					if !strings.HasPrefix(path, "/") {
						path = "/v1/responses"
					}
					rec := httptest.NewRecorder()
					c, _ := gin.CreateTestContext(rec)
					c.Request = httptest.NewRequest("POST", path, bytes.NewReader(body)).WithContext(ctx)
					var result *OpenAIForwardResult
					switch {
					case strings.HasPrefix(route, "chat"):
						result, err = svc.ForwardAsChatCompletions(ctx, c, account, body, "", "")
					case strings.HasPrefix(route, "messages"):
						result, err = svc.ForwardAsAnthropic(ctx, c, account, body, "", "")
					default:
						result, err = svc.Forward(ctx, c, account, body)
					}
					require.NoError(t, err, rec.Body.String())
					require.NotNil(t, result)
					sentTier := gjson.GetBytes(upstream.lastBody, "service_tier")
					require.Equal(t, policy == "standard", sentTier.Exists(), string(upstream.lastBody))
					if policy == "standard" {
						require.Equal(t, "default", sentTier.String())
					}
					key := &APIKey{ID: 101, GroupID: &group.ID, Group: group}
					require.NoError(t, svc.RecordUsage(ctx, &OpenAIRecordUsageInput{Result: result, APIKey: key, User: &User{ID: 201}, Account: account}))
					receipt := repo.lastLog.ServiceTierDetails
					require.Equal(t, "standard", receipt.BillingTier)
					require.Equal(t, policy, receipt.Policy)
					require.Equal(t, clientTier, receipt.ClientTier)
					require.Equal(t, clientTier != "", *receipt.ClientTierPresent)
					require.Equal(t, policy == "standard", *receipt.OutboundTierPresent)
					require.Equal(t, sentTier.String(), receipt.RequestedTier)
					standard, err := svc.billingService.CalculateCostWithServiceTier("gpt-6-astra", UsageTokens{InputTokens: 100, OutputTokens: 5}, 0.5, "")
					require.NoError(t, err)
					require.InDelta(t, standard.ActualCost, repo.lastLog.ActualCost, 1e-10)
				})
			}
		}
	}
}

func TestOpenAIGroupServiceTierPolicy_WebSocketTurns(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, mode := range []string{OpenAIWSIngressModePassthrough, OpenAIWSIngressModeCtxPool} {
		t.Run(mode, func(t *testing.T) {
			group := &Group{ID: 77, Platform: PlatformOpenAI, Status: StatusActive, Hydrated: true, RateMultiplier: 1, OpenAIServiceTierPolicy: "upstream_default", UsageAccelerationBadge: "free_ultrafast"}
			standard := *group
			standard.OpenAIServiceTierPolicy = "standard"
			ctx, cancel := context.WithCancel(context.WithValue(context.Background(), ctxkey.Group, group))
			defer cancel()
			upstream := newStagedPassthroughConn()
			cfg := passthroughLifecycleConfig()
			cfg.Gateway.OpenAIWS.ReadTimeoutSeconds = 5
			cfg.Gateway.OpenAIWS.IngressInterTurnIdleTimeoutSeconds = 5
			cfg.Gateway.OpenAIWS.MaxConnsPerAccount = 1
			cfg.Gateway.OpenAIWS.QueueLimitPerConn = 8
			svc := newPassthroughLifecycleService(cfg, upstream)
			account := passthroughLifecycleAccount()
			account.Extra["openai_apikey_responses_websockets_v2_mode"] = mode
			if mode == OpenAIWSIngressModeCtxPool {
				svc.openaiWSPool = newOpenAIWSConnPool(cfg)
				svc.openaiWSPool.setClientDialerForTest(&stagedPassthroughDialer{conn: &groupTierCaptureConn{upstream}})
			}
			results := make(chan *OpenAIForwardResult, 4)
			hooks := &OpenAIWSIngressHooks{InitialRequestModel: "gpt-6-astra", TierPolicyGroup: func(turn int) *Group {
				if turn >= 3 {
					return &standard
				}
				return group
			}, AfterTurn: func(_ int, r *OpenAIForwardResult, e error) {
				if e == nil && r != nil {
					results <- r
				}
			}}
			server, _ := startPassthroughHookRecordingServer(t, ctx, svc, account, hooks)
			defer server.Close()
			client := dialPassthroughLifecycleClientWithPayload(t, server, `{"type":"response.create","model":"gpt-6-astra","input":[],"service_tier":"fast"}`)
			defer client.CloseNow()
			for i, tier := range []string{"fast", "ultrafast", "fast"} {
				if i > 0 {
					require.NoError(t, client.Write(ctx, coderws.MessageText, []byte(fmt.Sprintf(`{"type":"response.create","model":"gpt-6-astra","input":[],"service_tier":%q}`, tier))))
				}
				outbound := requirePassthroughUpstreamWrite(t, upstream, 3*time.Second)
				require.Equal(t, i == 2, gjson.GetBytes(outbound, "service_tier").Exists(), string(outbound))
				if i == 2 {
					require.Equal(t, "default", gjson.GetBytes(outbound, "service_tier").String())
				}
				upstream.Send(fmt.Sprintf(`{"type":"response.completed","response":{"id":"resp_policy_%d","model":"gpt-6-astra","service_tier":"priority","usage":{"input_tokens":1000,"output_tokens":500}}}`, i))
				_, err := readPassthroughLifecycleFrame(t, client, 3*time.Second)
				require.NoError(t, err)
				var result *OpenAIForwardResult
				select {
				case result = <-results:
				case <-time.After(3 * time.Second):
					t.Fatal("missing turn receipt")
				}
				current := group
				if i == 2 {
					current = &standard
				}
				details, _, err := resolveOpenAIRecordServiceTier(&APIKey{GroupID: &current.ID, Group: current}, account, result, "gpt-6-astra")
				require.NoError(t, err)
				require.Equal(t, "standard", details.BillingTier)
				require.Equal(t, tier, details.ClientTier)
				require.Equal(t, i == 2, *details.OutboundTierPresent)
			}
			require.NoError(t, client.Close(coderws.StatusNormalClosure, "done"))
		})
	}
}
