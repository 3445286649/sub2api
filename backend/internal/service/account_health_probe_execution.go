package service

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/tlsfingerprint"
)

// Connection tests retain their existing behavior. Health probes collect the
// response first and let the durable policy own scheduling/error mutations.
type healthProbeAccountRepository struct {
	AccountRepository
	observer *healthProbeHTTP
}
type healthProbeExecutionKey struct{}
type healthProbeExecution struct {
	upstream HTTPUpstream
	accounts AccountRepository
}

func (r healthProbeAccountRepository) SetModelRateLimit(_ context.Context, _ int64, model string, until time.Time, reason ...string) error {
	r.captureRateLimit(until)
	if r.observer.outcome.ModelRateLimits == nil {
		r.observer.outcome.ModelRateLimits = make(map[string]AccountProbeModelRateLimit)
	}
	limit := AccountProbeModelRateLimit{Until: until}
	if len(reason) > 0 {
		limit.Reason = truncateAccountProbeString(redactAccountProbeMessage(reason[0]), 2000)
	}
	r.observer.outcome.ModelRateLimits[model] = limit
	return nil
}
func (r healthProbeAccountRepository) SetOverloaded(_ context.Context, _ int64, until time.Time) error {
	r.observer.outcome.OverloadUntil = &until
	return nil
}

// Retain the upstream connection test's decision, but persist it only after
// checking the lease and configuration. HTTP error text alone never disables.
func (r healthProbeAccountRepository) SetError(_ context.Context, _ int64, message string) error {
	r.observer.outcome.Hard = true
	r.observer.outcome.Message = message
	return nil
}
func (r healthProbeAccountRepository) ClearError(context.Context, int64) error           { return nil }
func (r healthProbeAccountRepository) SetSchedulable(context.Context, int64, bool) error { return nil }
func (r healthProbeAccountRepository) SetTempUnschedulable(_ context.Context, _ int64, until time.Time, reason string) error {
	r.captureRateLimit(until)
	r.observer.outcome.TempUntil = &until
	r.observer.outcome.TempReason = reason
	return nil
}
func (r healthProbeAccountRepository) ClearTempUnschedulable(context.Context, int64) error {
	return nil
}
func (r healthProbeAccountRepository) SetRateLimited(_ context.Context, _ int64, until time.Time) error {
	r.captureRateLimit(until)
	r.observer.outcome.RateLimitUntil = &until
	return nil
}
func (r healthProbeAccountRepository) captureRateLimit(until time.Time) {
	if r.observer == nil || r.observer.outcome.Hard {
		return
	}
	r.observer.outcome.Category = "rate_limited"
	if r.observer.outcome.RetryAt == nil || until.After(*r.observer.outcome.RetryAt) {
		r.observer.outcome.RetryAt = &until
	}
}
func (r healthProbeAccountRepository) ClearRateLimit(context.Context, int64) error { return nil }

type healthProbeHTTP struct {
	HTTPUpstream
	outcome AccountProbeOutcome
}

func (p *healthProbeHTTP) observe(resp *http.Response, err error) (*http.Response, error) {
	if resp == nil {
		return resp, err
	}
	// A later retry response must not erase cooldowns already requested by the
	// upstream tester for another model or an exhausted quota window.
	classified := classifyAccountProbeHTTP(resp.StatusCode, nil, resp.Header, time.Now())
	p.outcome.Category = classified.Category
	if classified.RetryAt != nil && (p.outcome.RetryAt == nil || classified.RetryAt.After(*p.outcome.RetryAt)) {
		p.outcome.RetryAt = classified.RetryAt
	}
	return resp, err
}
func (p *healthProbeHTTP) Do(req *http.Request, proxy string, id int64, concurrency int) (*http.Response, error) {
	return p.observe(p.HTTPUpstream.Do(req, proxy, id, concurrency))
}
func (p *healthProbeHTTP) DoWithTLS(req *http.Request, proxy string, id int64, concurrency int, profile *tlsfingerprint.Profile) (*http.Response, error) {
	return p.observe(p.HTTPUpstream.DoWithTLS(req, proxy, id, concurrency, profile))
}

func classifyAccountProbeHTTP(status int, _ []byte, headers http.Header, now time.Time) AccountProbeOutcome {
	result := AccountProbeOutcome{Category: "probe_failed"}
	// Classification is display-only. Account state changes come exclusively
	// from the upstream test implementation through the repository above.
	switch {
	case status == 401 || status == 403:
		result.Category = "auth_error"
	case status == 402:
		result.Category = "quota_exceeded"
	case status == 429:
		result.Category = "rate_limited"
	case status >= 500:
		result.Category = "upstream_5xx"
	}
	if value := strings.TrimSpace(headers.Get("Retry-After")); value != "" {
		var at time.Time
		if seconds, e := strconv.ParseInt(value, 10, 64); e == nil && seconds >= 0 && seconds <= 86400 {
			at = now.Add(time.Duration(seconds) * time.Second)
		} else if parsed, e := http.ParseTime(value); e == nil {
			at = parsed
		}
		if at.After(now) && !at.After(now.Add(24*time.Hour)) {
			result.RetryAt = &at
		}
	}
	return result
}

func (s *AccountTestService) RunHealthProbe(ctx context.Context, account *Account) AccountProbeOutcome {
	observer := &healthProbeHTTP{HTTPUpstream: s.httpUpstream}
	// Construct a separate executor rather than copying mutexes or changing the
	// shared service while ordinary account tests are running.
	executor := &AccountTestService{
		accountRepo: healthProbeAccountRepository{AccountRepository: s.accountRepo, observer: observer}, httpUpstream: observer,
		geminiTokenProvider: s.geminiTokenProvider, claudeTokenProvider: s.claudeTokenProvider, grokTokenProvider: s.grokTokenProvider,
		antigravityGatewayService: s.antigravityGatewayService, cfg: s.cfg, settingService: s.settingService,
		tlsFPProfileService: s.tlsFPProfileService, pluginManager: s.pluginManager, openaiGatewayService: s.openaiGatewayService,
		agentIdentityWS: s.agentIdentityWS, grokWSDialer: s.grokWSDialer,
	}
	model := ""
	if account.HealthProbeModel != nil {
		model = *account.HealthProbeModel
	}
	probeCtx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	probeCtx = context.WithValue(probeCtx, healthProbeExecutionKey{}, healthProbeExecution{upstream: observer, accounts: executor.accountRepo})
	test, err := executor.RunTestBackground(probeCtx, account.ID, model)
	result := observer.outcome
	if test != nil {
		result.Success = test.Status == "success"
		result.Message = test.ErrorMessage
		result.LatencyMs = test.LatencyMs
	}
	if err != nil {
		result.Message = err.Error()
	}
	if result.Category == "" {
		result.Category = "probe_failed"
	}
	if !result.Success {
		for _, prefix := range []string{"Account not found", "Failed to create request", "Failed to create Chat Completions request", "Failed to build Agent Identity authentication", "Antigravity gateway service not configured", "gemini token provider not configured", "Claude token provider not configured"} {
			if strings.HasPrefix(result.Message, prefix) {
				result.Ignore = true
				result.Category = "probe_error"
				break
			}
		}
	}
	if ctx.Err() != nil {
		result.Success = false
		result.Ignore = true
		result.Category = "probe_canceled"
	}
	return result
}
