package service

import (
	"context"
	"strings"
	"time"
)

type TeamRequestHold struct {
	ID        string    `json:"id"`
	UserID    int64     `json:"user_id"`
	APIKeyID  int64     `json:"api_key_id"`
	RequestID string    `json:"request_id"`
	Amount    float64   `json:"amount"`
	CreatedAt time.Time `json:"created_at"`
}
type TeamHoldRecoveryRepository interface {
	ListTeamRequestHolds(context.Context, int64) ([]TeamRequestHold, error)
	ResolveTeamRequestHold(context.Context, int64, int64, string, string) error
}

func (s *TeamService) AdminListRequestHolds(ctx context.Context, teamID int64) ([]TeamRequestHold, error) {
	repo, ok := s.teamRepo.(TeamHoldRecoveryRepository)
	if !ok {
		return nil, ErrServiceUnavailable
	}
	return repo.ListTeamRequestHolds(ctx, teamID)
}
func (s *TeamService) AdminResolveRequestHold(ctx context.Context, teamID, adminID int64, id, note string) error {
	if len(strings.TrimSpace(note)) < 4 || len(note) > 500 || id == "" {
		return ErrTeamInvalidInput
	}
	repo, ok := s.teamRepo.(TeamHoldRecoveryRepository)
	if !ok {
		return ErrServiceUnavailable
	}
	return repo.ResolveTeamRequestHold(ctx, teamID, adminID, id, note)
}
