package service

import (
	"context"
	"log/slog"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

type TeamKeyView struct {
	ID         int64      `json:"id"`
	UserID     int64      `json:"user_id"`
	Username   string     `json:"username"`
	Name       string     `json:"name"`
	GroupID    *int64     `json:"group_id"`
	GroupName  string     `json:"group_name"`
	Status     string     `json:"status"`
	Quota      float64    `json:"quota"`
	QuotaUsed  float64    `json:"quota_used"`
	KeyHint    string     `json:"key_hint"`
	Revealable bool       `json:"revealable"`
	LastUsedAt *time.Time `json:"last_used_at"`
	CreatedAt  time.Time  `json:"created_at"`
}

type TeamKeyRepository interface {
	ListTeamKeys(context.Context, int64, int64) ([]TeamKeyView, error)
	MutateTeamKey(context.Context, int64, int64, int64, *UpdateAPIKeyRequest) error
}

// TeamKeySecretRepository stores the encrypted copy of team keys. Every method
// enforces team membership and the owner > admin > member hierarchy itself.
type TeamKeySecretRepository interface {
	SaveTeamKeySecret(ctx context.Context, teamID, keyID int64, ciphertext, hint string) error
	GetTeamKeySecret(ctx context.Context, teamID, actorID, keyID int64) (string, error)
	RotateTeamKey(ctx context.Context, teamID, actorID, keyID int64, storedCredential, ciphertext, hint string) error
}

var (
	ErrTeamKeyNotRevealable = infraerrors.Conflict("TEAM_KEY_NOT_REVEALABLE", "this team key was created before key viewing was available; rotate it to get a viewable key")
	ErrTeamKeySecretBroken  = infraerrors.Conflict("TEAM_KEY_SECRET_UNAVAILABLE", "the stored team key can no longer be decrypted; rotate it to get a new key")
)

// SetKeyEncryptor attaches the AES-256-GCM encryptor used for viewable team keys.
func (s *TeamService) SetKeyEncryptor(enc SecretEncryptor) {
	if s == nil {
		return
	}
	s.keyEncryptor = enc
}

func teamKeyHint(key string) string {
	if len(key) <= len(TeamKeyPrefix)+8 {
		return TeamKeyPrefix + "…"
	}
	return key[:len(TeamKeyPrefix)+4] + "…" + key[len(key)-4:]
}

func (s *TeamService) secretRepo() (TeamKeySecretRepository, bool) {
	repo, ok := s.teamRepo.(TeamKeySecretRepository)
	return repo, ok && s.keyEncryptor != nil
}

// StoreTeamKeySecret saves an encrypted copy of a freshly created key. Failure
// is logged but not fatal: the key works and is still returned once.
func (s *TeamService) StoreTeamKeySecret(ctx context.Context, teamID, keyID int64, key string) bool {
	repo, ok := s.secretRepo()
	if !ok {
		return false
	}
	ciphertext, err := s.keyEncryptor.Encrypt(key)
	if err == nil {
		err = repo.SaveTeamKeySecret(ctx, teamID, keyID, ciphertext, teamKeyHint(key))
	}
	if err != nil {
		slog.Warn("store team key secret failed", "team_id", teamID, "key_id", keyID, "error", err)
		return false
	}
	return true
}

// RevealTeamKey returns the plaintext of a team key. Allowed for the key's own
// holder, the team owner, and admins for keys held by regular members.
func (s *TeamService) RevealTeamKey(ctx context.Context, teamID, actorID, keyID int64) (string, error) {
	if err := s.ensureEnabled(ctx); err != nil {
		return "", err
	}
	repo, ok := s.secretRepo()
	if !ok {
		return "", ErrServiceUnavailable
	}
	ciphertext, err := repo.GetTeamKeySecret(ctx, teamID, actorID, keyID)
	if err != nil {
		return "", err
	}
	key, err := s.keyEncryptor.Decrypt(ciphertext)
	if err != nil {
		slog.Warn("decrypt team key secret failed", "team_id", teamID, "key_id", keyID, "error", err)
		return "", ErrTeamKeySecretBroken
	}
	return key, nil
}

// RotateTeamKey replaces a key's credential in place. The old value stops
// authenticating immediately because team keys are looked up in PostgreSQL.
func (s *TeamService) RotateTeamKey(ctx context.Context, teamID, actorID, keyID int64) (string, error) {
	if err := s.ensureEnabled(ctx); err != nil {
		return "", err
	}
	repo, ok := s.secretRepo()
	if !ok {
		return "", ErrServiceUnavailable
	}
	random, err := generateTeamRandomHex(32)
	if err != nil {
		return "", err
	}
	key := TeamKeyPrefix + random
	ciphertext, err := s.keyEncryptor.Encrypt(key)
	if err != nil {
		return "", err
	}
	if err := repo.RotateTeamKey(ctx, teamID, actorID, keyID, teamStoredCredential(key), ciphertext, teamKeyHint(key)); err != nil {
		return "", err
	}
	return key, nil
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
