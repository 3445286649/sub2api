package service

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestAccountProbePolicyTransitions(t *testing.T) {
	now := time.Date(2026, 11, 15, 0, 0, 0, 0, time.UTC)
	state := AccountProbePolicyState{}
	failure := AccountProbeOutcome{Category: "upstream_5xx"}
	state = NextAccountProbePolicy(state, failure, now, 6*time.Hour)
	require.Equal(t, 1, state.Failures)
	require.Equal(t, "suspect", state.Status)
	require.Equal(t, now.Add(6*time.Hour), state.NextProbeAt)
	state = NextAccountProbePolicy(state, failure, now, 6*time.Hour)
	require.Equal(t, "suspect", state.Status)
	for range 4 {
		state = NextAccountProbePolicy(state, failure, now, 6*time.Hour)
		require.Equal(t, "suspect", state.Status)
		require.Equal(t, now.Add(6*time.Hour), state.NextProbeAt)
	}
	state = NextAccountProbePolicy(state, AccountProbeOutcome{Success: true}, now, 6*time.Hour)
	require.Zero(t, state.Failures)
	require.Equal(t, "healthy", state.Status)
	require.Equal(t, now.Add(6*time.Hour), state.NextProbeAt)
}

func TestAccountProbePolicyHardErrorsAndRetryAfter(t *testing.T) {
	now := time.Now()
	hard := NextAccountProbePolicy(AccountProbePolicyState{}, AccountProbeOutcome{Hard: true, Category: "auth_error"}, now, time.Hour)
	require.Equal(t, "probe_hard_error", hard.Status)
	require.True(t, hard.NextProbeAt.IsZero())
	retry := now.Add(3 * time.Hour)
	first := NextAccountProbePolicy(AccountProbePolicyState{}, AccountProbeOutcome{Category: "upstream_5xx", RetryAt: &retry}, now, time.Hour)
	require.Equal(t, retry, first.NextProbeAt)
	success := NextAccountProbePolicy(first, AccountProbeOutcome{Success: true}, now, time.Hour)
	again := NextAccountProbePolicy(success, AccountProbeOutcome{Category: "upstream_5xx"}, now, time.Hour)
	require.Equal(t, 1, again.Failures)
	ignored := NextAccountProbePolicy(first, AccountProbeOutcome{Ignore: true}, now, time.Hour)
	require.Equal(t, first.Failures, ignored.Failures)
	limited := NextAccountProbePolicy(first, AccountProbeOutcome{Category: "rate_limited", RetryAt: &retry}, now, time.Hour)
	require.Equal(t, "rate_limited", limited.Status)
	require.Zero(t, limited.Failures)
}
