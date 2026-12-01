package repository

import (
	"context"
	"database/sql"
	"errors"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

// canRevealTeamKey mirrors the team management hierarchy: holders see their
// own keys, the owner sees every key, admins see keys held by regular members
// (or by users who have since left the team).
func canRevealTeamKey(actorID int64, actorRole string, holderID int64, holderRole string) bool {
	if actorID == holderID {
		return true
	}
	switch actorRole {
	case service.TeamRoleOwner:
		return true
	case service.TeamRoleAdmin:
		return holderRole == "" || holderRole == service.TeamRoleMember
	}
	return false
}

func (r *teamRepository) SaveTeamKeySecret(ctx context.Context, teamID, keyID int64, ciphertext, hint string) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO team_api_key_secrets (api_key_id,team_id,ciphertext,key_hint)
 SELECT id,team_id,$3,$4 FROM api_keys WHERE id=$1 AND team_id=$2
 ON CONFLICT (api_key_id) DO UPDATE SET ciphertext=EXCLUDED.ciphertext,key_hint=EXCLUDED.key_hint,updated_at=NOW()`,
		keyID, teamID, ciphertext, hint)
	return err
}

type teamKeyAccess struct {
	actorRole  string
	holderID   int64
	holderRole string
	ciphertext sql.NullString
	allow      bool
	teamStatus string
}

func loadTeamKeyAccess(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, teamID, actorID, keyID int64, lock bool) (*teamKeyAccess, error) {
	a := &teamKeyAccess{}
	teamQuery := `SELECT status FROM teams WHERE id=$1 AND deleted_at IS NULL`
	if lock {
		teamQuery += ` FOR UPDATE`
	}
	if err := q.QueryRowContext(ctx, teamQuery, teamID).Scan(&a.teamStatus); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, service.ErrTeamNotFound
		}
		return nil, err
	}
	err := q.QueryRowContext(ctx, `SELECT m.role,t.allow_member_key_creation FROM team_members m JOIN teams t ON t.id=m.team_id
 WHERE m.team_id=$1 AND m.user_id=$2 AND m.status='active' AND m.deleted_at IS NULL`, teamID, actorID).Scan(&a.actorRole, &a.allow)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, service.ErrTeamNotMember
	}
	if err != nil {
		return nil, err
	}
	keyQuery := `SELECT k.user_id,COALESCE(hm.role,''),s.ciphertext FROM api_keys k
 LEFT JOIN team_members hm ON hm.team_id=k.team_id AND hm.user_id=k.user_id AND hm.deleted_at IS NULL
 LEFT JOIN team_api_key_secrets s ON s.api_key_id=k.id
 WHERE k.id=$1 AND k.team_id=$2 AND k.deleted_at IS NULL`
	if lock {
		keyQuery += ` FOR UPDATE OF k`
	}
	err = q.QueryRowContext(ctx, keyQuery, keyID, teamID).Scan(&a.holderID, &a.holderRole, &a.ciphertext)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, service.ErrAPIKeyNotFound
	}
	if err != nil {
		return nil, err
	}
	if !canRevealTeamKey(actorID, a.actorRole, a.holderID, a.holderRole) {
		return nil, service.ErrTeamForbidden
	}
	return a, nil
}

func (r *teamRepository) GetTeamKeySecret(ctx context.Context, teamID, actorID, keyID int64) (string, error) {
	a, err := loadTeamKeyAccess(ctx, r.db, teamID, actorID, keyID, false)
	if err != nil {
		return "", err
	}
	if !a.ciphertext.Valid || a.ciphertext.String == "" {
		return "", service.ErrTeamKeyNotRevealable
	}
	return a.ciphertext.String, nil
}

func (r *teamRepository) RotateTeamKey(ctx context.Context, teamID, actorID, keyID int64, storedCredential, ciphertext, hint string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	a, err := loadTeamKeyAccess(ctx, tx, teamID, actorID, keyID, true)
	if err != nil {
		return err
	}
	if a.teamStatus != service.TeamStatusActive {
		return service.ErrTeamDisabled
	}
	// Regular members may only manage their own keys while key creation is allowed,
	// matching MutateTeamKey.
	if a.actorRole == service.TeamRoleMember && !a.allow {
		return service.ErrTeamForbidden
	}
	if _, err = tx.ExecContext(ctx, `UPDATE api_keys SET key=$2,updated_at=NOW() WHERE id=$1`, keyID, storedCredential); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO team_api_key_secrets (api_key_id,team_id,ciphertext,key_hint) VALUES ($1,$2,$3,$4)
 ON CONFLICT (api_key_id) DO UPDATE SET ciphertext=EXCLUDED.ciphertext,key_hint=EXCLUDED.key_hint,updated_at=NOW()`,
		keyID, teamID, ciphertext, hint); err != nil {
		return err
	}
	return tx.Commit()
}
