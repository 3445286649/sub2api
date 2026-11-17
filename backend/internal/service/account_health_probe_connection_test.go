//go:build unit

package service

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

type healthProbeConnectionRepo struct {
	openAIAccountTestRepo
	account *Account
}

func TestAccountProbeMatchesUpstreamConnectionTest(t *testing.T) {
	for _, platform := range []string{PlatformAnthropic, PlatformOpenAI} {
		for _, status := range []int{400, 401, 402, 403, 429, 500, 502, 503} {
			t.Run(fmt.Sprintf("%s/%d", platform, status), func(t *testing.T) {
				makeService := func() (*AccountTestService, *healthProbeConnectionRepo) {
					a := &Account{ID: 7, Platform: platform, Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: true,
						Credentials: map[string]any{"api_key": "fixture", "base_url": "https://api.example.com"}}
					r := &healthProbeConnectionRepo{account: a}
					return &AccountTestService{accountRepo: r, cfg: &config.Config{}, httpUpstream: &queuedHTTPUpstream{responses: []*http.Response{
						newJSONResponse(status, `{"error":{"message":"fixture rejected","type":"api_error"}}`),
					}}}, r
				}
				upstreamTest, baseline := makeService()
				original, err := upstreamTest.RunTestBackground(context.Background(), 7, "")
				require.NoError(t, err)
				require.Equal(t, "failed", original.Status)
				probe, repo := makeService()
				outcome := probe.RunHealthProbe(context.Background(), repo.account)
				require.Equal(t, baseline.setErrorID != 0, outcome.Hard, "probe must preserve the upstream test's stop decision")
				require.Zero(t, repo.setErrorID, "writes must wait for the lease check")
			})
		}
	}
}

func (r *healthProbeConnectionRepo) GetByID(context.Context, int64) (*Account, error) {
	return r.account, nil
}

func TestAccountProbeConnectionDefersAccountMutations(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
		hard   bool
	}{
		{"503", 503, `{"error":{"code":"overloaded"}}`, false},
		{"401", 401, `{"error":{"code":"invalid_api_key"}}`, true},
		{"402", 402, `{"error":{"code":"insufficient_balance"}}`, false},
		{"403", 403, `{"error":{"code":"forbidden"}}`, false},
		{"429", 429, `{"error":{"code":"insufficient_quota"}}`, false},
		{"SSE billing error", 200, "data: {\"type\":\"error\",\"error\":{\"code\":\"insufficient_quota\",\"message\":\"fixture exhausted\"}}\n\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			account := &Account{ID: 7, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: true, Credentials: map[string]any{"api_key": "fixture", "base_url": "https://api.openai.com"}}
			response := newJSONResponse(tc.status, tc.body)
			response.Header.Set("Retry-After", "120")
			repo := &healthProbeConnectionRepo{account: account}
			upstream := &queuedHTTPUpstream{responses: []*http.Response{response}}
			svc := &AccountTestService{accountRepo: repo, httpUpstream: upstream, cfg: &config.Config{}}
			outcome := svc.RunHealthProbe(context.Background(), account)
			require.False(t, outcome.Success)
			require.Equal(t, tc.hard, outcome.Hard, outcome.Message)
			require.Zero(t, repo.setErrorID, "no early account disable before policy applies")
			require.Len(t, upstream.requests, 1)
			if tc.status == 503 {
				require.NotNil(t, outcome.RetryAt)
			}
		})
	}
}
