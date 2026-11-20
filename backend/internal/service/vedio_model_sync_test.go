package service

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

func TestVedioCatalogAndTasksUseServiceBase(t *testing.T) {
	for _, tc := range []struct{ base, endpoint string }{
		{"https://www.globalaiopc.com/v1", "https://zcbservice.aizfw.cn/kyyReactApiServer"},
		{"https://www.globalaiopc.com", "https://zcbservice.aizfw.cn/kyyReactApiServer"},
		{"https://api.globalaiopc.com/v1/", "https://zcbservice.aizfw.cn/kyyReactApiServer"},
		{"https://zcbservice.aizfw.cn/kyyReactApiServer/", "https://zcbservice.aizfw.cn/kyyReactApiServer"},
		{"https://proxy.example/media/v1", "https://proxy.example/media"},
		{"https://proxy.example/api", "https://proxy.example/api"},
	} {
		t.Run(tc.base, func(t *testing.T) {
			a := &Account{Platform: PlatformVedio, Type: AccountTypeAPIKey, Credentials: map[string]any{"base_url": tc.base, "api_key": "test-key"}}
			up := &vedioUpstream{call: func(r *http.Request) (*http.Response, error) {
				require.Equal(t, "Bearer test-key", r.Header.Get("Authorization"))
				require.Equal(t, tc.endpoint+"/account/opc/user/model-price/trees", r.URL.String())
				return vedioJSON(200, `{"code":0,"data":{"pages":1,"records":[{"models":[{"modelKey":"videos_900_720p"},{"modelKey":"suno_music"}]}]}}`), nil
			}}
			svc := &AccountTestService{cfg: &config.Config{}, httpUpstream: up}
			catalog, err := svc.SyncUpstreamModelCatalog(context.Background(), a)
			require.NoError(t, err)
			require.Equal(t, []string{"video-720p", "suno-music"}, catalog.Models)
			up.call = func(r *http.Request) (*http.Response, error) {
				require.Equal(t, tc.endpoint+"/v2/model-center/tasks/task-id", r.URL.String())
				return vedioJSON(200, `{"status":"processing"}`), nil
			}
			s := &VedioService{gateway: &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: up}}
			_, err = s.request(context.Background(), a, http.MethodGet, "task-id", nil)
			require.NoError(t, err)
		})
	}
}

func TestVedioCatalogFailuresAreSafeAndActionable(t *testing.T) {
	for _, tc := range []struct {
		name    string
		status  int
		body    string
		failure error
		kind    UpstreamModelSyncErrorKind
	}{
		{"authentication", 401, `{"message":"https://secret.example test-key"}`, nil, UpstreamModelSyncErrorConfiguration},
		{"forbidden", 403, `secret`, nil, UpstreamModelSyncErrorConfiguration},
		{"wrong endpoint", 404, `<html>https://secret.example</html>`, nil, UpstreamModelSyncErrorConfiguration},
		{"unavailable", 503, `secret`, nil, UpstreamModelSyncErrorUpstream},
		{"malformed", 200, `not json`, nil, UpstreamModelSyncErrorUpstream},
		{"business error", 200, `{"code":500,"msg":"https://secret.example test-key"}`, nil, UpstreamModelSyncErrorUpstream},
		{"connection", 0, "", errors.New("https://secret.example test-key"), UpstreamModelSyncErrorUpstream},
	} {
		t.Run(tc.name, func(t *testing.T) {
			up := &vedioUpstream{call: func(*http.Request) (*http.Response, error) {
				if tc.failure != nil {
					return nil, tc.failure
				}
				return vedioJSON(tc.status, tc.body), nil
			}}
			svc := &AccountTestService{cfg: &config.Config{}, httpUpstream: up}
			_, err := svc.SyncUpstreamModelCatalog(context.Background(), &Account{Platform: PlatformVedio, Type: AccountTypeAPIKey, Credentials: map[string]any{"base_url": "https://media.example", "api_key": "test-key"}})
			var syncErr *UpstreamModelSyncError
			require.ErrorAs(t, err, &syncErr)
			require.Equal(t, tc.kind, syncErr.Kind)
			require.NotEmpty(t, syncErr.SafeMessage())
			require.False(t, strings.Contains(syncErr.SafeMessage(), "https://"))
			require.NotContains(t, syncErr.SafeMessage(), "test-key")
		})
	}
}

func TestVedioCatalogChecksAllowlistAfterAdaptingServiceAddress(t *testing.T) {
	cfg := &config.Config{}
	cfg.Security.URLAllowlist.Enabled = true
	cfg.Security.URLAllowlist.UpstreamHosts = []string{"www.globalaiopc.com"}
	up := &vedioUpstream{call: func(*http.Request) (*http.Response, error) {
		t.Fatal("adaptation must not bypass the destination allowlist")
		return nil, nil
	}}
	svc := &AccountTestService{cfg: cfg, httpUpstream: up}
	_, err := svc.SyncUpstreamModelCatalog(context.Background(), &Account{Platform: PlatformVedio, Type: AccountTypeAPIKey, Credentials: map[string]any{"base_url": "https://www.globalaiopc.com/v1", "api_key": "test-key"}})
	var syncErr *UpstreamModelSyncError
	require.ErrorAs(t, err, &syncErr)
	require.Equal(t, UpstreamModelSyncErrorConfiguration, syncErr.Kind)
	require.NotContains(t, syncErr.SafeMessage(), "aizfw.cn")
}
