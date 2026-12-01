package repository

import (
	"context"
	"database/sql"
	"errors"
	"github.com/Wei-Shaw/sub2api/internal/service"
)

func (r *teamRepository) ListTeamKeys(ctx context.Context, teamID, userID int64) ([]service.TeamKeyView, error) {
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var role string
	err = tx.QueryRowContext(ctx, `SELECT role FROM team_members WHERE team_id=$1 AND user_id=$2 AND status='active' AND deleted_at IS NULL`, teamID, userID).Scan(&role)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, service.ErrTeamNotMember
	}
	if err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT k.id,k.user_id,COALESCE(u.username,''),k.name,k.group_id,COALESCE(g.name,''),k.status,k.quota,k.quota_used,
 COALESCE(s.key_hint,''),s.api_key_id IS NOT NULL,k.last_used_at,k.created_at
 FROM api_keys k
 LEFT JOIN users u ON u.id=k.user_id
 LEFT JOIN groups g ON g.id=k.group_id
 LEFT JOIN team_api_key_secrets s ON s.api_key_id=k.id
 WHERE k.team_id=$1 AND k.deleted_at IS NULL AND ($3 OR k.user_id=$2) ORDER BY k.id DESC`, teamID, userID, role != service.TeamRoleMember)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []service.TeamKeyView{}
	for rows.Next() {
		var k service.TeamKeyView
		if err := rows.Scan(&k.ID, &k.UserID, &k.Username, &k.Name, &k.GroupID, &k.GroupName, &k.Status, &k.Quota, &k.QuotaUsed, &k.KeyHint, &k.Revealable, &k.LastUsedAt, &k.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, k)
	}
	return items, rows.Err()
}

func (r *teamRepository) MutateTeamKey(ctx context.Context, teamID, actorID, keyID int64, req *service.UpdateAPIKeyRequest) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var teamStatus string
	if err = tx.QueryRowContext(ctx, `SELECT status FROM teams WHERE id=$1 AND deleted_at IS NULL FOR UPDATE`, teamID).Scan(&teamStatus); err != nil {
		return service.ErrTeamNotFound
	}
	var role string
	var allow bool
	if err = tx.QueryRowContext(ctx, `SELECT m.role,t.allow_member_key_creation FROM team_members m JOIN teams t ON t.id=m.team_id WHERE m.team_id=$1 AND m.user_id=$2 AND m.status='active' AND m.deleted_at IS NULL FOR UPDATE OF m`, teamID, actorID).Scan(&role, &allow); err != nil {
		return service.ErrTeamNotMember
	}
	var ownerID int64
	var originalStatus string
	if err = tx.QueryRowContext(ctx, `SELECT user_id,status FROM api_keys WHERE id=$1 AND team_id=$2 AND deleted_at IS NULL FOR UPDATE`, keyID, teamID).Scan(&ownerID, &originalStatus); err != nil {
		return service.ErrAPIKeyNotFound
	}
	if role == service.TeamRoleMember && (ownerID != actorID || !allow) {
		return service.ErrTeamForbidden
	}
	if req != nil && role == service.TeamRoleMember && originalStatus == service.StatusAPIKeyDisabled && req.Status != nil && *req.Status == service.StatusAPIKeyActive {
		return service.ErrTeamForbidden
	}
	if req == nil {
		_, err = tx.ExecContext(ctx, `UPDATE api_keys SET status='disabled',deleted_at=NOW(),updated_at=NOW() WHERE id=$1`, keyID)
		if err == nil {
			_, err = tx.ExecContext(ctx, `DELETE FROM team_api_key_secrets WHERE api_key_id=$1`, keyID)
		}
	} else {
		if teamStatus != service.TeamStatusActive {
			return service.ErrTeamDisabled
		}
		_, err = tx.ExecContext(ctx, `UPDATE api_keys SET name=COALESCE($2,name), status=COALESCE($3,status),quota=COALESCE($4,quota),updated_at=NOW() WHERE id=$1`, keyID, req.Name, req.Status, req.Quota)
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}
