package service

import (
	"context"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
)

type UsageChoice struct {
	ID            int64  `json:"id"`
	Name          string `json:"name"`
	TeamID        *int64 `json:"team_id,omitempty"`
	TeamName      string `json:"team_name,omitempty"`
	UserID        int64  `json:"user_id,omitempty"`
	HistoryStatus string `json:"history_status,omitempty"`
}
type UsageOptions struct {
	Keys    []UsageChoice `json:"keys"`
	Teams   []UsageChoice `json:"teams"`
	Members []UsageChoice `json:"members"`
}
type UsageMemberTotals struct {
	AccountCost  float64 `json:"account_cost"`
	UserID       int64   `json:"user_id"`
	Email        string  `json:"email"`
	Username     string  `json:"username"`
	Requests     int64   `json:"requests"`
	InputTokens  int64   `json:"input_tokens"`
	OutputTokens int64   `json:"output_tokens"`
	CacheTokens  int64   `json:"cache_tokens"`
	TotalTokens  int64   `json:"total_tokens"`
	Cost         float64 `json:"cost"`
	ActualCost   float64 `json:"actual_cost"`
}
type usageReportingRepository interface {
	UsageOptions(context.Context, usagestats.UsageLogFilters) (*UsageOptions, error)
	UsageMembers(context.Context, usagestats.UsageLogFilters) ([]UsageMemberTotals, error)
}

func (s *UsageService) HistoricalReportingKey(ctx context.Context, id int64) (*APIKey, error) {
	r, ok := s.usageRepo.(interface {
		HistoricalReportingKey(context.Context, int64) (*APIKey, error)
	})
	if !ok {
		return nil, ErrAPIKeyNotFound
	}
	return r.HistoricalReportingKey(ctx, id)
}

func (s *UsageService) ReportingOptions(ctx context.Context, f usagestats.UsageLogFilters) (*UsageOptions, error) {
	r, ok := s.usageRepo.(usageReportingRepository)
	if !ok {
		return nil, ErrServiceUnavailable
	}
	return r.UsageOptions(ctx, f)
}
func (s *UsageService) ReportingMembers(ctx context.Context, f usagestats.UsageLogFilters) ([]UsageMemberTotals, error) {
	r, ok := s.usageRepo.(usageReportingRepository)
	if !ok {
		return nil, ErrServiceUnavailable
	}
	return r.UsageMembers(ctx, f)
}
