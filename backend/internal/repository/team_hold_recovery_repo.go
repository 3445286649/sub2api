package repository

import (
	"context"
	"github.com/Wei-Shaw/sub2api/internal/service"
)

func (r *teamRepository) ListTeamRequestHolds(ctx context.Context, teamID int64) ([]service.TeamRequestHold, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id,user_id,api_key_id,request_id,amount,created_at FROM team_request_holds WHERE team_id=$1 AND released_at IS NULL ORDER BY created_at LIMIT 200`, teamID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []service.TeamRequestHold{}
	for rows.Next() {
		var h service.TeamRequestHold
		if err = rows.Scan(&h.ID, &h.UserID, &h.APIKeyID, &h.RequestID, &h.Amount, &h.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, h)
	}
	return items, rows.Err()
}

// Resolving an uncertain request is an audited administrative reconciliation.
// This does not credit/debit money; the administrator must verify upstream and
// usage records before releasing the withdrawal guard.
func (r *teamRepository) ResolveTeamRequestHold(ctx context.Context, teamID, adminID int64, id, note string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var balance float64
	if err = tx.QueryRowContext(ctx, `SELECT balance FROM teams WHERE id=$1 AND deleted_at IS NULL FOR UPDATE`, teamID).Scan(&balance); err != nil {
		return service.ErrTeamNotFound
	}
	result, err := tx.ExecContext(ctx, `UPDATE team_request_holds SET released_at=NOW() WHERE id=$1 AND team_id=$2 AND released_at IS NULL`, id, teamID)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return tx.Commit()
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO team_wallet_ledger(team_id,actor_user_id,action,amount,team_balance_after,ref_id,note)VALUES($1,$2,'hold_release',0,$3,$4,$5)`, teamID, adminID, balance, "hold-release:"+id, note)
	if err != nil {
		return err
	}
	return tx.Commit()
}
