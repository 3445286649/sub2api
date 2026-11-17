package service

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestAccountProbeHTTPClassification(t *testing.T) {
	for _, tc := range []struct {
		name     string
		status   int
		body     string
		hard     bool
		category string
	}{
		{"503 overload", 503, `{"error":{"code":"overloaded"}}`, false, "upstream_5xx"},
		{"503 revoked-shaped body", 503, `{"error":{"code":"token_revoked"}}`, false, "upstream_5xx"},
		{"503 balance-shaped body", 503, `{"error":{"code":"insufficient_balance"}}`, false, "upstream_5xx"},
		{"quoted message is not a code", 503, `{"error":{"message":"request contains invalid_api_key"}}`, false, "upstream_5xx"},
		{"403 model permission", 403, `{"error":{"code":"model_access_denied"}}`, false, "auth_error"},
		{"429 ordinary", 429, `{}`, false, "rate_limited"},
		{"429 insufficient quota", 429, `{"error":{"type":"insufficient_quota"}}`, false, "rate_limited"},
		{"401 classification cannot disable", 401, `{}`, false, "auth_error"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := classifyAccountProbeHTTP(tc.status, []byte(tc.body), http.Header{}, time.Now())
			require.Equal(t, tc.hard, r.Hard)
			require.Equal(t, tc.category, r.Category)
		})
	}
	now := time.Now().UTC().Truncate(time.Second)
	for _, value := range []string{"120", now.Add(2 * time.Minute).Format(http.TimeFormat)} {
		r := classifyAccountProbeHTTP(503, nil, http.Header{"Retry-After": []string{value}}, now)
		require.Equal(t, now.Add(2*time.Minute), *r.RetryAt)
	}
	for _, value := range []string{"-1", "invalid", "9999999999999999999"} {
		require.Nil(t, classifyAccountProbeHTTP(503, nil, http.Header{"Retry-After": []string{value}}, now).RetryAt)
	}
}

func TestAccountProbeObserverPreservesResponseAndRateReset(t *testing.T) {
	body := `{"error":{"code":"overloaded"}}` + strings.Repeat(" ", 70<<10)
	observer := &healthProbeHTTP{}
	response, err := observer.observe(&http.Response{StatusCode: 503, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}, nil)
	require.NoError(t, err)
	actual, err := io.ReadAll(response.Body)
	require.NoError(t, err)
	require.Equal(t, body, string(actual))
	repo := healthProbeAccountRepository{observer: observer}
	reset := time.Now().Add(time.Hour)
	require.NoError(t, repo.SetRateLimited(context.Background(), 1, reset))
	require.Equal(t, "rate_limited", observer.outcome.Category)
	require.Equal(t, reset, *observer.outcome.RetryAt)
	require.Equal(t, reset, *observer.outcome.RateLimitUntil)
	require.NoError(t, repo.SetError(context.Background(), 1, "temporary"))
	require.True(t, observer.outcome.Hard, "only the upstream test may request a permanent error")
	require.NoError(t, repo.SetSchedulable(context.Background(), 1, false))
}

func TestAccountProbeCooldownScopesSurviveRetry(t *testing.T) {
	observer := &healthProbeHTTP{}
	repo := healthProbeAccountRepository{observer: observer}
	until := time.Now().Add(time.Hour)
	require.NoError(t, repo.SetModelRateLimit(context.Background(), 7, "claude", until, "model quota"))
	require.Nil(t, observer.outcome.RateLimitUntil, "model cooldown must not become an account-wide rate limit")
	require.NoError(t, repo.SetTempUnschedulable(context.Background(), 7, until, "grok payment required"))
	require.NoError(t, repo.SetOverloaded(context.Background(), 7, until))
	_, err := observer.observe(&http.Response{StatusCode: 200}, nil)
	require.NoError(t, err)
	require.Equal(t, until, observer.outcome.ModelRateLimits["claude"].Until)
	require.Equal(t, "model quota", observer.outcome.ModelRateLimits["claude"].Reason)
	require.Equal(t, until, *observer.outcome.TempUntil)
	require.Equal(t, "grok payment required", observer.outcome.TempReason)
	require.Equal(t, until, *observer.outcome.OverloadUntil)
	require.Nil(t, observer.outcome.RateLimitUntil)
}
