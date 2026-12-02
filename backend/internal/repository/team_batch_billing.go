package repository

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

// The per-job hold records bind funding scope and guarantee that a later release
// cannot refund a captured job from another job's frozen balance.
func teamBatchBalance(ctx context.Context, tx *sql.Tx, cmd *service.BatchImageBalanceHoldCommand, operation string) (result *service.BatchImageBalanceHoldResult, err error) {
	defer func() {
		// Normalize only reservation failures. Settlement retains its original retry semantics.
		if operation == "reserve" && err != nil {
			err = service.NormalizeTeamBillingError(err)
		}
	}()
	if cmd.HoldAmount < 0 || cmd.ActualAmount < 0 || math.IsNaN(cmd.HoldAmount) || math.IsInf(cmd.HoldAmount, 0) || math.IsNaN(cmd.ActualAmount) || math.IsInf(cmd.ActualAmount, 0) {
		return nil, service.ErrTeamInvalidAmount
	}
	if cmd.ActualAmount-cmd.HoldAmount > 0.00000001 {
		return nil, service.ErrBatchImageSettlementCostExceedsHold
	}
	var balance, frozen float64
	if err := tx.QueryRowContext(ctx, `SELECT balance,frozen_balance FROM teams WHERE id=$1 AND deleted_at IS NULL FOR UPDATE`, *cmd.TeamID).Scan(&balance, &frozen); err != nil {
		if operation == "reserve" && errors.Is(err, sql.ErrNoRows) {
			return nil, service.ErrTeamDisabled
		}
		return nil, err
	}
	if operation == "reserve" {
		var enabled bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM settings WHERE key='teams_enabled' AND value='true')`).Scan(&enabled); err != nil {
			return nil, err
		}
		if !enabled {
			return nil, service.ErrTeamsDisabled
		}

		var teamActive, memberActive, memberQuotaOK, dailyOK, monthlyOK bool
		err := tx.QueryRowContext(ctx, `SELECT t.status='active', (m.status='active' AND m.deleted_at IS NULL)
   , (m.quota_limit=0 OR m.quota_used+$3+COALESCE((SELECT SUM(amount)FROM team_batch_holds h WHERE h.team_id=t.id AND h.user_id=m.user_id AND h.state='reserved'),0)+COALESCE((SELECT SUM(amount)FROM team_request_holds q WHERE q.team_id=t.id AND q.user_id=m.user_id AND q.released_at IS NULL),0)<=m.quota_limit)
   , (t.daily_limit_usd IS NULL OR t.daily_limit_usd=0 OR (CASE WHEN t.daily_window_start>NOW()-INTERVAL '24 hours' THEN t.daily_usage_usd ELSE 0 END)+$3+COALESCE((SELECT SUM(amount)FROM team_batch_holds h WHERE h.team_id=t.id AND h.state='reserved'),0)+COALESCE((SELECT SUM(amount)FROM team_request_holds q WHERE q.team_id=t.id AND q.released_at IS NULL),0)<=t.daily_limit_usd)
   , (t.monthly_limit_usd IS NULL OR t.monthly_limit_usd=0 OR (CASE WHEN t.monthly_window_start>NOW()-INTERVAL '30 days' THEN t.monthly_usage_usd ELSE 0 END)+$3+COALESCE((SELECT SUM(amount)FROM team_batch_holds h WHERE h.team_id=t.id AND h.state='reserved'),0)+COALESCE((SELECT SUM(amount)FROM team_request_holds q WHERE q.team_id=t.id AND q.released_at IS NULL),0)<=t.monthly_limit_usd)
   FROM teams t JOIN team_members m ON m.team_id=t.id WHERE t.id=$1 AND m.user_id=$2 AND m.deleted_at IS NULL FOR UPDATE OF m`, *cmd.TeamID, cmd.UserID, cmd.HoldAmount).Scan(&teamActive, &memberActive, &memberQuotaOK, &dailyOK, &monthlyOK)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, service.ErrTeamNotMember
		}
		if err != nil {
			return nil, err
		}
		if !teamActive {
			return nil, service.ErrTeamDisabled
		}
		if !memberActive {
			return nil, service.ErrTeamNotMember
		}
		if !memberQuotaOK {
			return nil, service.ErrTeamMemberQuotaExceeded
		}
		if !dailyOK {
			return nil, service.ErrTeamDailyBudgetExceeded
		}
		if !monthlyOK {
			return nil, service.ErrTeamMonthlyBudgetExceeded
		}
		if err = checkTeamKeyReservation(ctx, tx, cmd.APIKeyID, cmd.HoldAmount, ""); err != nil {
			return nil, err
		}
		var pending float64
		if err := tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(amount),0) FROM team_request_holds WHERE team_id=$1 AND released_at IS NULL`, *cmd.TeamID).Scan(&pending); err != nil {
			return nil, err
		}
		if balance-pending < cmd.HoldAmount {
			return nil, service.ErrTeamInsufficientBalance
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO team_batch_holds(batch_id,api_key_id,team_id,user_id,amount)VALUES($1,$2,$3,$4,$5)`, cmd.BatchID, cmd.APIKeyID, *cmd.TeamID, cmd.UserID, cmd.HoldAmount); err != nil {
			return nil, err
		}
		err = tx.QueryRowContext(ctx, `UPDATE teams SET balance=balance-$1,frozen_balance=frozen_balance+$1,updated_at=NOW() WHERE id=$2 RETURNING balance,frozen_balance`, cmd.HoldAmount, *cmd.TeamID).Scan(&balance, &frozen)
		if err != nil {
			return nil, err
		}
	} else {
		var held float64
		var state string
		err := tx.QueryRowContext(ctx, `SELECT amount,state FROM team_batch_holds WHERE batch_id=$1 AND api_key_id=$2 AND team_id=$3 FOR UPDATE`, cmd.BatchID, cmd.APIKeyID, *cmd.TeamID).Scan(&held, &state)
		if errors.Is(err, sql.ErrNoRows) && operation == "release" {
			return &service.BatchImageBalanceHoldResult{}, nil
		}
		if err != nil {
			return nil, err
		}
		if held != cmd.HoldAmount {
			return nil, service.ErrUsageBillingRequestConflict
		}
		if state != "reserved" {
			return &service.BatchImageBalanceHoldResult{NewBalance: &balance, FrozenBalance: &frozen}, nil
		}
		actual := 0.0
		next := "released"
		if operation == "capture" {
			actual = cmd.ActualAmount
			next = "captured"
		}
		err = tx.QueryRowContext(ctx, `UPDATE teams SET balance=balance+$1-$2,frozen_balance=frozen_balance-$1,updated_at=NOW() WHERE id=$3 AND frozen_balance >= $1 RETURNING balance,frozen_balance`, held, actual, *cmd.TeamID).Scan(&balance, &frozen)
		if err != nil {
			return nil, err
		}
		if _, err = tx.ExecContext(ctx, `UPDATE team_batch_holds SET state=$3,actual_amount=$4,updated_at=NOW()WHERE batch_id=$1 AND api_key_id=$2`, cmd.BatchID, cmd.APIKeyID, next, actual); err != nil {
			return nil, err
		}
		if operation == "capture" {
			if _, _, _, _, err = deductTeamUsageBillingBalance(ctx, tx, *cmd.TeamID, cmd.UserID, actual, false); err != nil {
				return nil, err
			}
			// Batch images have no separate Apply call. Their exactly-once rollup belongs
			// to this capture transaction; video tasks roll up in their later Apply.
			var exists bool
			if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM batch_image_jobs WHERE batch_id=$1)`, cmd.BatchID).Scan(&exists); err != nil {
				return nil, err
			}
			if exists {
				if _, err = incrementUsageBillingAPIKeyQuota(ctx, tx, cmd.APIKeyID, actual); err != nil {
					return nil, err
				}
				if err = incrementUsageBillingAPIKeyRateLimit(ctx, tx, cmd.APIKeyID, actual); err != nil {
					return nil, err
				}
				err = upsertTeamUsageDailyTx(ctx, tx, &service.UsageBillingCommand{TeamID: cmd.TeamID, UserID: cmd.UserID, TeamUsageBucketDate: time.Now().UTC().Format("2006-01-02"), TeamUsageTotalCost: actual, TeamUsageActualCost: actual})
				if err != nil {
					return nil, err
				}
			}
		}
	}
	return &service.BatchImageBalanceHoldResult{NewBalance: &balance, FrozenBalance: &frozen}, nil
}
