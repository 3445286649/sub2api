package service

import (
	"context"
	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"log/slog"
	"math"
	"sync"
)

type teamRequestContextKey struct{}
type teamScopeContextKey struct{}

type TeamRequestRepository interface {
	BeginTeamRequest(context.Context, int64, int64, int64, string, string, bool) error
	FinishTeamRequest(context.Context, string) error
	ReserveTeamRequest(context.Context, string, float64) error
}

// TeamRequest tracks ownership across the HTTP handler and billing workers.
// Uncertain billing outcomes retain the durable hold for reconciliation.
type TeamRequest struct {
	mu       sync.Mutex
	refs     int
	failed   bool
	reserved float64
	id       string
	repo     TeamRequestRepository
}

func TeamRequestFromContext(ctx context.Context) *TeamRequest {
	if ctx == nil {
		return nil
	}
	r, _ := ctx.Value(teamRequestContextKey{}).(*TeamRequest)
	return r
}
func TeamScopeFromContext(ctx context.Context) bool {
	return ctx != nil && ctx.Value(teamScopeContextKey{}) == true
}
func CopyTeamRequestContext(parent, base context.Context) context.Context {
	if parent == nil {
		return base
	}
	if TeamScopeFromContext(parent) {
		base = context.WithValue(base, teamScopeContextKey{}, true)
	}
	if r := TeamRequestFromContext(parent); r != nil {
		base = context.WithValue(base, teamRequestContextKey{}, r)
	}
	return base
}
func (r *TeamRequest) Acquire() func() {
	if r == nil {
		return func() {}
	}
	r.mu.Lock()
	r.refs++
	r.mu.Unlock()
	var once sync.Once
	return func() { once.Do(func() { r.done(false) }) }
}
func (r *TeamRequest) MarkFailed() {
	if r != nil {
		r.mu.Lock()
		r.failed = true
		r.mu.Unlock()
	}
}
func (r *TeamRequest) done(handlerFailed bool) {
	if r == nil {
		return
	}
	r.mu.Lock()
	r.refs--
	r.failed = r.failed || handlerFailed
	release := r.refs == 0 && !r.failed
	r.mu.Unlock()
	if release {
		ctx, cancel := detachedBillingContext(context.Background())
		defer cancel()
		if err := r.repo.FinishTeamRequest(ctx, r.id); err != nil {
			slog.Error("team.request_hold_release_failed", "hold_id", r.id, "error", err)
		}
	}
}
func (r *TeamRequest) HandlerDone(status int) { r.done(status >= 500) }
func (r *TeamRequest) Reserve(ctx context.Context, amount float64) error {
	if r == nil {
		return ErrBillingServiceUnavailable
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if amount < r.reserved {
		amount = r.reserved
	}
	if err := r.repo.ReserveTeamRequest(ctx, r.id, amount); err != nil {
		return NormalizeTeamBillingError(err)
	}
	r.reserved = amount
	return nil
}
func (s *APIKeyService) BeginTeamRequest(ctx context.Context, key *APIKey, readOnly bool) (context.Context, *TeamRequest, error) {
	if key == nil || key.TeamID == nil {
		return ctx, nil, nil
	}
	if !readOnly {
		enabled, err := s.teamSettings.IsTeamsEnabled(ctx)
		if err != nil {
			return ctx, nil, NormalizeTeamBillingError(err)
		}
		if !enabled {
			return ctx, nil, ErrTeamsDisabled
		}
	}
	repo, ok := s.teamRepo.(TeamRequestRepository)
	if !ok {
		return ctx, nil, ErrServiceUnavailable
	}
	id, err := generateTeamRandomHex(24)
	if err != nil {
		return ctx, nil, NormalizeTeamBillingError(err)
	}
	requestID, _ := ctx.Value(ctxkey.RequestID).(string)
	if err = repo.BeginTeamRequest(ctx, *key.TeamID, key.UserID, key.ID, id, requestID, readOnly); err != nil {
		return ctx, nil, NormalizeTeamBillingError(err)
	}
	r := &TeamRequest{refs: 1, id: id, repo: repo}
	ctx = context.WithValue(ctx, teamScopeContextKey{}, true)
	return context.WithValue(ctx, teamRequestContextKey{}, r), r, nil
}

// Long-lived connections retain a conservative sum until all turns settle.
func (r *TeamRequest) ReserveAdditional(ctx context.Context, amount float64) error {
	if amount < 0 || math.IsNaN(amount) || math.IsInf(amount, 0) {
		return ErrTeamInvalidAmount
	}
	if r == nil {
		return ErrBillingServiceUnavailable
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.repo.ReserveTeamRequest(ctx, r.id, r.reserved+amount); err != nil {
		return NormalizeTeamBillingError(err)
	}
	r.reserved += amount
	return nil
}
