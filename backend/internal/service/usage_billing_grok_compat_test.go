//go:build unit

package service

import (
	"context"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestUsageBillingProviderPreservesGrokRejections(t *testing.T) {
	normal := newLaneTestRepo()
	normal.balances[7] = 10
	rejections := &rejectionRepoFake{}
	underlying := &struct {
		UsageBillingBatchRepository
		GrokRejectionBillingRepository
	}{normal, rejections}
	lanes := NewUsageBillingLaneCombiner(underlying)
	defer lanes.Stop()
	repo, err := ProvideUsageBillingRepository(lanes, underlying)
	require.NoError(t, err)
	ctx := context.Background()
	out, err := repo.Apply(ctx, &UsageBillingCommand{UserID: 7, APIKeyID: 3, RequestID: "compat", BalanceCost: 2})
	require.NoError(t, err)
	require.Equal(t, 8.0, *out.NewBalance)
	require.EqualValues(t, 1, lanes.Stats().SingleApplies, "normal billing must use the combiner")
	r, ok := repo.(GrokRejectionBillingRepository)
	require.True(t, ok)
	command := &GrokRejectionCommand{SourceID: "fixture"}
	require.NoError(t, r.EnqueueGrokRejection(ctx, command))
	require.Same(t, command, rejections.commands[0])
	require.NoError(t, r.BindGrokRejectionTask(ctx, "fixture", "task", 7, 3))
	owns, err := r.OwnsGrokRejectionTask(ctx, "fixture", "task", 7)
	require.NoError(t, err)
	require.True(t, owns)
	first, err := r.SettleGrokRejection(ctx, "receipt")
	require.NoError(t, err)
	require.True(t, first.Applied)
	second, err := r.SettleGrokRejection(ctx, "receipt")
	require.NoError(t, err)
	require.False(t, second.Applied)
	rejections.failEnqueue = true
	require.Error(t, r.EnqueueGrokRejection(ctx, command))
	require.NoError(t, r.ReplaceGrokTaskNormalBilling(ctx, "fixture", "task", 7))
	_, err = r.GrokTaskNormalBillingReplaced(ctx, "fixture", "task", 7)
	require.NoError(t, err)
	_, err = r.PendingGrokRejections(ctx, 50)
	require.NoError(t, err)
}

func TestUsageBillingProviderRejectsMissingGrokLedger(t *testing.T) {
	repo := newLaneTestRepo()
	lanes := NewUsageBillingLaneCombiner(repo)
	defer lanes.Stop()
	_, err := ProvideUsageBillingRepository(lanes, repo)
	require.ErrorContains(t, err, "Grok rejection recovery")
}
