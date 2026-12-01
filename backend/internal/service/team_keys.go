package service

import (
	"context"
	"time"
)

type TeamKeyView struct {
	ID        int64     `json:"id"`
	UserID    int64     `json:"user_id"`
	Name      string    `json:"name"`
	GroupID   *int64    `json:"group_id"`
	Status    string    `json:"status"`
	Quota     float64   `json:"quota"`
	QuotaUsed float64   `json:"quota_used"`
	CreatedAt time.Time `json:"created_at"`
}

type TeamKeyRepository interface {
	ListTeamKeys(context.Context, int64, int64) ([]TeamKeyView, error)
	MutateTeamKey(context.Context, int64, int64, int64, *UpdateAPIKeyRequest) error
}

func (s *TeamService) ListTeamKeys(ctx context.Context, teamID, userID int64) ([]TeamKeyView, error) {
	if err := s.ensureEnabled(ctx); err != nil {
		return nil, err
	}
	repo, ok := s.teamRepo.(TeamKeyRepository)
	if !ok {
		return nil, ErrServiceUnavailable
	}
	return repo.ListTeamKeys(ctx, teamID, userID)
}
func (s *TeamService) MutateTeamKey(ctx context.Context, teamID, userID, keyID int64, req *UpdateAPIKeyRequest) error {
	if err := s.ensureEnabled(ctx); err != nil {
		return err
	}
	if req != nil {
		if err := validateUpdateAPIKeyRequest(*req); err != nil {
			return err
		}
		if req.Status != nil && *req.Status != StatusAPIKeyActive && *req.Status != StatusAPIKeyDisabled {
			return ErrTeamInvalidInput
		}
		if req.Name != nil && (*req.Name == "" || len(*req.Name) > 100) {
			return ErrTeamInvalidInput
		}
	}
	repo, ok := s.teamRepo.(TeamKeyRepository)
	if !ok {
		return ErrServiceUnavailable
	}
	return repo.MutateTeamKey(ctx, teamID, userID, keyID, req)
}
