//go:build unit

package service

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type quotaResetUserSubRepoStub struct {
	userSubRepoNoop

	sub         *UserSubscription
	updateCalls int
	updateErr   error
}

func (r *quotaResetUserSubRepoStub) GetByID(_ context.Context, id int64) (*UserSubscription, error) {
	if r.sub == nil || r.sub.ID != id {
		return nil, ErrSubscriptionNotFound
	}
	cp := *r.sub
	return &cp, nil
}

func (r *quotaResetUserSubRepoStub) Update(_ context.Context, sub *UserSubscription) error {
	r.updateCalls++
	if r.updateErr != nil {
		return r.updateErr
	}
	cp := *sub
	r.sub = &cp
	return nil
}

func TestResetQuotaUsageDailyRewindsWeeklyAndMonthly(t *testing.T) {
	now := time.Date(2026, 4, 18, 12, 34, 56, 0, time.UTC)
	repo := &quotaResetUserSubRepoStub{
		sub: &UserSubscription{
			ID:               1,
			UserID:           10,
			GroupID:          20,
			DailyUsageUSD:    35,
			WeeklyUsageUSD:   140,
			MonthlyUsageUSD:  520,
			DailyWindowStart: quotaResetPtrTime(time.Date(2026, 4, 18, 0, 0, 0, 0, time.UTC)),
		},
	}
	svc := NewSubscriptionService(groupRepoNoop{}, repo, nil, nil, nil)

	sub, err := svc.ResetQuotaUsage(context.Background(), 1, QuotaResetScopeDaily, now)

	require.NoError(t, err)
	require.Equal(t, 1, repo.updateCalls)
	require.Equal(t, float64(0), sub.DailyUsageUSD)
	require.Equal(t, float64(105), sub.WeeklyUsageUSD)
	require.Equal(t, float64(485), sub.MonthlyUsageUSD)
	require.NotNil(t, sub.DailyWindowStart)
	require.True(t, sub.DailyWindowStart.Equal(now))
}

func TestResetQuotaUsageDailyDoesNotGoNegative(t *testing.T) {
	now := time.Date(2026, 4, 18, 13, 0, 0, 0, time.UTC)
	repo := &quotaResetUserSubRepoStub{
		sub: &UserSubscription{
			ID:              2,
			UserID:          10,
			GroupID:         20,
			DailyUsageUSD:   100,
			WeeklyUsageUSD:  60,
			MonthlyUsageUSD: 20,
		},
	}
	svc := NewSubscriptionService(groupRepoNoop{}, repo, nil, nil, nil)

	sub, err := svc.ResetQuotaUsage(context.Background(), 2, QuotaResetScopeDaily, now)

	require.NoError(t, err)
	require.Equal(t, float64(0), sub.DailyUsageUSD)
	require.Equal(t, float64(0), sub.WeeklyUsageUSD)
	require.Equal(t, float64(0), sub.MonthlyUsageUSD)
}

func TestResetQuotaUsageAllResetsAllWindows(t *testing.T) {
	now := time.Date(2026, 4, 18, 14, 15, 0, 0, time.UTC)
	repo := &quotaResetUserSubRepoStub{
		sub: &UserSubscription{
			ID:                3,
			UserID:            10,
			GroupID:           20,
			DailyUsageUSD:     5,
			WeeklyUsageUSD:    80,
			MonthlyUsageUSD:   300,
			DailyWindowStart:  quotaResetPtrTime(time.Date(2026, 4, 18, 0, 0, 0, 0, time.UTC)),
			WeeklyWindowStart: quotaResetPtrTime(time.Date(2026, 4, 14, 0, 0, 0, 0, time.UTC)),
		},
	}
	svc := NewSubscriptionService(groupRepoNoop{}, repo, nil, nil, nil)

	sub, err := svc.ResetQuotaUsage(context.Background(), 3, QuotaResetScopeAll, now)

	require.NoError(t, err)
	require.Equal(t, float64(0), sub.DailyUsageUSD)
	require.Equal(t, float64(0), sub.WeeklyUsageUSD)
	require.Equal(t, float64(0), sub.MonthlyUsageUSD)
	require.NotNil(t, sub.DailyWindowStart)
	require.NotNil(t, sub.WeeklyWindowStart)
	require.NotNil(t, sub.MonthlyWindowStart)
	require.True(t, sub.DailyWindowStart.Equal(now))
	require.True(t, sub.WeeklyWindowStart.Equal(now))
	require.True(t, sub.MonthlyWindowStart.Equal(now))
}

func TestResetQuotaUsageRejectsInvalidScope(t *testing.T) {
	repo := &quotaResetUserSubRepoStub{
		sub: &UserSubscription{ID: 4, UserID: 10, GroupID: 20},
	}
	svc := NewSubscriptionService(groupRepoNoop{}, repo, nil, nil, nil)

	_, err := svc.ResetQuotaUsage(context.Background(), 4, "invalid", time.Now())

	require.ErrorIs(t, err, ErrInvalidQuotaResetScope)
	require.Equal(t, 0, repo.updateCalls)
}

func quotaResetPtrTime(v time.Time) *time.Time {
	return &v
}
