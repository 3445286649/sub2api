package repository

import (
	"context"
	"database/sql"
	"errors"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"math"
)

func (r *teamRepository) BeginTeamRequest(ctx context.Context, teamID, userID, keyID int64, id, requestID string, readOnly bool) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var available float64
	if err = tx.QueryRowContext(ctx, `SELECT balance FROM teams WHERE id=$1 AND status='active' AND deleted_at IS NULL FOR UPDATE`, teamID).Scan(&available); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return service.ErrTeamDisabled
		}
		return err
	}
	if available <= 0 && !readOnly {
		return service.ErrTeamInsufficientBalance
	}
	var allowed bool
	if err = tx.QueryRowContext(ctx, `SELECT (quota_limit=0 OR quota_used<quota_limit) FROM team_members WHERE team_id=$1 AND user_id=$2 AND status='active' AND deleted_at IS NULL FOR UPDATE`, teamID, userID).Scan(&allowed); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return service.ErrTeamNotMember
		}
		return err
	}
	if !allowed && !readOnly {
		return service.ErrTeamMemberQuotaExceeded
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO team_request_holds(id,team_id,user_id,api_key_id,request_id)VALUES($1,$2,$3,$4,$5)`, id, teamID, userID, keyID, requestID)
	if err != nil {
		return err
	}
	return tx.Commit()
}
func (r *teamRepository) FinishTeamRequest(ctx context.Context, id string) error {
	_, err := r.db.ExecContext(ctx, `UPDATE team_request_holds SET released_at=NOW() WHERE id=$1 AND released_at IS NULL`, id)
	return err
}
func (r *teamRepository) ReserveTeamRequest(ctx context.Context, id string, amount float64) error {
	var enabled bool
	if err := r.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM settings WHERE key='teams_enabled' AND value='true')`).Scan(&enabled); err != nil {
		return err
	}
	if !enabled {
		return service.ErrTeamsDisabled
	}

	if amount < 0 || math.IsNaN(amount) || math.IsInf(amount, 0) {
		return service.ErrTeamInvalidAmount
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var teamID, userID int64
	if err = tx.QueryRowContext(ctx, `SELECT team_id,user_id FROM team_request_holds WHERE id=$1 AND released_at IS NULL`, id).Scan(&teamID, &userID); err != nil {
		return err
	}
	var available float64
	if err = tx.QueryRowContext(ctx, `SELECT balance FROM teams WHERE id=$1 AND status='active' AND deleted_at IS NULL FOR UPDATE`, teamID).Scan(&available); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return service.ErrTeamDisabled
		}
		return err
	}
	var pending float64
	if err = tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(amount),0) FROM team_request_holds WHERE team_id=$1 AND id<>$2 AND released_at IS NULL`, teamID, id).Scan(&pending); err != nil {
		return err
	}
	if amount > available-pending {
		return service.ErrTeamInsufficientBalance
	}
	var dailyOK, monthlyOK bool
	if err = tx.QueryRowContext(ctx, `SELECT
 (daily_limit_usd IS NULL OR daily_limit_usd=0 OR (CASE WHEN daily_window_start>NOW()-INTERVAL '24 hours' THEN daily_usage_usd ELSE 0 END)+$2+$3+COALESCE((SELECT SUM(amount)FROM team_batch_holds WHERE team_id=$1 AND state='reserved'),0)<=daily_limit_usd)
 , (monthly_limit_usd IS NULL OR monthly_limit_usd=0 OR (CASE WHEN monthly_window_start>NOW()-INTERVAL '30 days' THEN monthly_usage_usd ELSE 0 END)+$2+$3+COALESCE((SELECT SUM(amount)FROM team_batch_holds WHERE team_id=$1 AND state='reserved'),0)<=monthly_limit_usd)
 FROM teams WHERE id=$1`, teamID, amount, pending).Scan(&dailyOK, &monthlyOK); err != nil {
		return err
	}
	if !dailyOK {
		return service.ErrTeamDailyBudgetExceeded
	}
	if !monthlyOK {
		return service.ErrTeamMonthlyBudgetExceeded
	}
	var budgetOK bool
	if err = tx.QueryRowContext(ctx, `SELECT quota_limit=0 OR quota_used+$3+COALESCE((SELECT SUM(amount) FROM team_request_holds WHERE team_id=$1 AND user_id=$2 AND id<>$4 AND released_at IS NULL),0)+COALESCE((SELECT SUM(amount)FROM team_batch_holds WHERE team_id=$1 AND user_id=$2 AND state='reserved'),0)<=quota_limit
 FROM team_members WHERE team_id=$1 AND user_id=$2 AND status='active' AND deleted_at IS NULL FOR UPDATE`, teamID, userID, amount, id).Scan(&budgetOK); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return service.ErrTeamNotMember
		}
		return err
	}
	if !budgetOK {
		return service.ErrTeamMemberQuotaExceeded
	}
	var keyID int64
	if err = tx.QueryRowContext(ctx, `SELECT api_key_id FROM team_request_holds WHERE id=$1`, id).Scan(&keyID); err != nil {
		return err
	}
	if err = checkTeamKeyReservation(ctx, tx, keyID, amount, id); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE team_request_holds SET amount=GREATEST(amount,$2) WHERE id=$1`, id, amount)
	if err != nil {
		return err
	}
	return tx.Commit()
}

var _ service.TeamRequestRepository = (*teamRepository)(nil)
