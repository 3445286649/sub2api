package service

import (
	"context"
	"fmt"
	"slices"
	"strings"
)

type VedioTaskFilter struct {
	Limit                int
	Before, Status, Kind string
}

func (f VedioTaskFilter) Validate() error {
	if f.Limit < 1 || f.Limit > 100 || len(f.Before) > 128 || f.Before != "" && !strings.HasPrefix(f.Before, "vedio_") {
		return fmt.Errorf("invalid media task pagination")
	}
	if f.Status != "" && !slices.Contains([]string{"created", "preparing", "submitting", "processing", "settling", "completed", "failed", "uncertain", "manual_required"}, f.Status) {
		return fmt.Errorf("invalid media task status")
	}
	if f.Kind != "" && !slices.Contains([]string{"image", "video", "audio"}, f.Kind) {
		return fmt.Errorf("invalid media type")
	}
	return nil
}

func (s *VedioService) List(ctx context.Context, key *APIKey, filter VedioTaskFilter) ([]*VedioTask, bool, error) {
	if key == nil {
		return nil, false, ErrVedioNotFound
	}
	if err := filter.Validate(); err != nil {
		return nil, false, err
	}
	return s.store.List(ctx, key.UserID, key.ID, filter)
}

func (s *VedioService) Lookup(ctx context.Context, key *APIKey, idempotency string) (*VedioTask, error) {
	if key == nil || idempotency == "" || len(idempotency) > 128 {
		return nil, ErrVedioNotFound
	}
	return s.store.FindByIdempotency(ctx, key.UserID, key.ID, idempotency)
}
