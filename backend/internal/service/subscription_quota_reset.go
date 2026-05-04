package service

import (
	"context"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

var ErrInvalidQuotaResetScope = infraerrors.BadRequest("INVALID_QUOTA_RESET_SCOPE", "invalid quota reset scope")

func IsValidQuotaResetScope(scope string) bool {
	switch scope {
	case QuotaResetScopeDaily, QuotaResetScopeWeekly, QuotaResetScopeMonthly, QuotaResetScopeAll:
		return true
	default:
		return false
	}
}

func (s *SubscriptionService) ResetQuotaUsage(ctx context.Context, subscriptionID int64, scope string, now time.Time) (*UserSubscription, error) {
	if !IsValidQuotaResetScope(scope) {
		return nil, ErrInvalidQuotaResetScope
	}
	if now.IsZero() {
		now = time.Now()
	}

	sub, err := s.userSubRepo.GetByID(ctx, subscriptionID)
	if err != nil {
		return nil, err
	}

	switch scope {
	case QuotaResetScopeDaily:
		deduct := sub.DailyUsageUSD
		sub.DailyUsageUSD = 0
		sub.DailyWindowStart = &now
		sub.WeeklyUsageUSD = clampUsageFloor(sub.WeeklyUsageUSD - deduct)
		sub.MonthlyUsageUSD = clampUsageFloor(sub.MonthlyUsageUSD - deduct)
	case QuotaResetScopeWeekly:
		sub.WeeklyUsageUSD = 0
		sub.WeeklyWindowStart = &now
	case QuotaResetScopeMonthly:
		sub.MonthlyUsageUSD = 0
		sub.MonthlyWindowStart = &now
	case QuotaResetScopeAll:
		sub.DailyUsageUSD = 0
		sub.WeeklyUsageUSD = 0
		sub.MonthlyUsageUSD = 0
		sub.DailyWindowStart = &now
		sub.WeeklyWindowStart = &now
		sub.MonthlyWindowStart = &now
	}

	if err := s.userSubRepo.Update(ctx, sub); err != nil {
		return nil, err
	}

	s.InvalidateSubCache(sub.UserID, sub.GroupID)
	if s.subCacheL1 != nil {
		s.subCacheL1.Wait()
	}
	if s.billingCacheService != nil {
		_ = s.billingCacheService.InvalidateSubscription(ctx, sub.UserID, sub.GroupID)
	}

	return s.userSubRepo.GetByID(ctx, subscriptionID)
}

func clampUsageFloor(v float64) float64 {
	if v < 0 {
		return 0
	}
	return v
}
