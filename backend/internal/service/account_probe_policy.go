package service

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

var ErrAccountProbeBusy = infraerrors.Conflict("ACCOUNT_PROBE_BUSY", "account probe already running")
var ErrAccountProbeNotDue = infraerrors.Conflict("ACCOUNT_PROBE_NOT_DUE", "account probe is not due or is disabled")

type AccountProbeOutcome struct {
	Success         bool
	Hard            bool
	Ignore          bool
	Category        string
	Message         string
	LatencyMs       int64
	RetryAt         *time.Time
	RateLimitUntil  *time.Time
	TempUntil       *time.Time
	TempReason      string
	OverloadUntil   *time.Time
	ModelRateLimits map[string]AccountProbeModelRateLimit
}

type AccountProbeModelRateLimit struct {
	Until  time.Time
	Reason string
}

type AccountProbePolicyState struct {
	Failures    int       `json:"consecutive_failures"`
	Status      string    `json:"probe_status"`
	NextProbeAt time.Time `json:"-"`
}

type AccountProbeLease struct {
	Token   string
	Account *Account
}

// The repository serializes claims and applies the result, event, account state
// and scheduler outbox in one transaction. A stale lease cannot change an account.
type AccountProbePolicyRepository interface {
	BeginHealthProbe(context.Context, int64, bool, time.Time) (*AccountProbeLease, error)
	FinishHealthProbe(context.Context, *AccountProbeLease, AccountProbeOutcome, string, *int64, time.Time) error
	GetHealthProbePolicy(context.Context, []int64) (map[int64]AccountProbePolicyState, error)
}

func NextAccountProbePolicy(state AccountProbePolicyState, result AccountProbeOutcome, now time.Time, interval time.Duration) AccountProbePolicyState {
	if result.Ignore {
		state.NextProbeAt = now.Add(time.Minute)
		return state
	}
	if result.Success {
		return AccountProbePolicyState{Status: "healthy", NextProbeAt: now.Add(interval)}
	}
	if result.Hard {
		return AccountProbePolicyState{Failures: state.Failures + 1, Status: "probe_hard_error"}
	}
	if result.Category == "rate_limited" {
		state.Status = "rate_limited"
		state.Failures = 0
		state.NextProbeAt = now.Add(time.Minute)
	} else {
		state.Failures++
		state.Status = "suspect"
		state.NextProbeAt = now.Add(interval)
	}
	if result.RetryAt != nil && result.RetryAt.After(state.NextProbeAt) {
		state.NextProbeAt = *result.RetryAt
	}
	return state
}

// Do not fingerprint volatile quota/usage snapshots. Credentials, routing and
// probe configuration changes start a fresh sequence and invalidate old results.
func AccountProbeConfigHash(a *Account) string {
	data, _ := json.Marshal([]any{a.Platform, a.Type, a.Credentials, a.ProxyID, a.HealthProbeModel, a.HealthProbeEnabled, a.HealthProbeIntervalMinutes, a.Extra["api_protocol"], a.Extra["openai_api_mode"], a.Extra["health_probe_when_unschedulable"]})
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

func AccountProbeInterval(a *Account) time.Duration { return accountProbeInterval(a) }

func (s *AccountHealthService) ExecuteProbe(ctx context.Context, tests *AccountTestService, id int64, manual bool, actor *int64) error {
	if id <= 0 {
		return infraerrors.BadRequest("INVALID_ACCOUNT_ID", "invalid account id")
	}
	repo, ok := s.accountRepo.(AccountProbePolicyRepository)
	if !ok {
		return fmt.Errorf("account probe policy repository unavailable")
	}
	lease, err := repo.BeginHealthProbe(ctx, id, manual, s.nowTime())
	if err != nil {
		return err
	}
	result := tests.RunHealthProbe(ctx, lease.Account)
	source := AccountHealthEventSourceBackgroundProbe
	if manual {
		source = AccountHealthEventSourceManualProbe
	}
	result.Message = truncateAccountProbeString(redactAccountProbeMessage(result.Message), 2000)
	result.TempReason = truncateAccountProbeString(redactAccountProbeMessage(result.TempReason), 2000)
	// Persist cancellation as an observation and release the lease even when the
	// request/runner was canceled. It never counts as an upstream failure.
	saveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	return repo.FinishHealthProbe(saveCtx, lease, result, source, actor, s.nowTime())
}
