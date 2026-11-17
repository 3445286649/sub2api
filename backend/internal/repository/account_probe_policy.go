package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/google/uuid"
	"github.com/lib/pq"
)

func (r *accountRepository) BeginHealthProbe(ctx context.Context, id int64, manual bool, now time.Time) (*service.AccountProbeLease, error) {
	tx, err := r.client.Tx(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	exec := tx.Client()
	if _, err = exec.ExecContext(ctx, `SELECT set_config('subapi.probe_policy_write','on',true)`); err != nil {
		return nil, err
	}
	var lockedID int64
	if err = scanSingleRow(ctx, exec, `SELECT id FROM accounts WHERE id=$1 AND deleted_at IS NULL FOR UPDATE`, []any{id}, &lockedID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, service.ErrAccountNotFound
		}
		return nil, err
	}
	scoped := r.accountTransactionScope(dbent.NewTxContext(ctx, tx))
	account, err := scoped.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	_, err = exec.ExecContext(ctx, `INSERT INTO account_health_states(account_id) VALUES($1) ON CONFLICT DO NOTHING`, id)
	if err != nil {
		return nil, err
	}
	var status, hash string
	var leaseUntil, legacyUntil, next sql.NullTime
	err = scanSingleRow(ctx, exec, `SELECT status,probe_config_hash,probe_lease_until,next_probe_at,probe_legacy_lease_until FROM account_health_states WHERE account_id=$1 FOR UPDATE`, []any{id}, &status, &hash, &leaseUntil, &next, &legacyUntil)
	if err != nil {
		return nil, err
	}
	if (leaseUntil.Valid && leaseUntil.Time.After(now)) || (legacyUntil.Valid && legacyUntil.Time.After(now)) {
		return nil, service.ErrAccountProbeBusy
	}
	if !manual && (account.Status != service.StatusActive || !account.HealthProbeEnabled || (!account.Schedulable && !account.HealthProbeWhenUnschedulable() && status != "probe_paused") || (next.Valid && next.Time.After(now))) {
		return nil, service.ErrAccountProbeNotDue
	}
	fingerprint := service.AccountProbeConfigHash(account)
	if hash != fingerprint {
		_, err = exec.ExecContext(ctx, `UPDATE account_health_states SET consecutive_failures=0,status='healthy',probe_config_hash=$2 WHERE account_id=$1`, id, fingerprint)
		if err != nil {
			return nil, err
		}
	}
	token := uuid.NewString()
	// Legacy runners claim through next_probe_at. Mirror the lease so both
	// versions serialize on the same row, including manual probes.
	_, err = exec.ExecContext(ctx, `UPDATE account_health_states SET probe_token=$2,probe_lease_until=$3,next_probe_at=$3,updated_at=$4 WHERE account_id=$1`, id, token, now.Add(2*time.Minute), now)
	if err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return &service.AccountProbeLease{Token: token, Account: account}, nil
}

func (r *accountRepository) FinishHealthProbe(ctx context.Context, lease *service.AccountProbeLease, result service.AccountProbeOutcome, source string, actor *int64, now time.Time) error {
	tx, err := r.client.Tx(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	exec := tx.Client()
	if _, err = exec.ExecContext(ctx, `SELECT set_config('subapi.probe_policy_write','on',true)`); err != nil {
		return err
	}
	id := lease.Account.ID
	var lockedID int64
	if err = scanSingleRow(ctx, exec, `SELECT id FROM accounts WHERE id=$1 AND deleted_at IS NULL FOR UPDATE`, []any{id}, &lockedID); err != nil {
		return err
	}
	scoped := r.accountTransactionScope(dbent.NewTxContext(ctx, tx))
	account, err := scoped.GetByID(ctx, id)
	if err != nil {
		return err
	}
	var token, hash string
	var leaseUntil sql.NullTime
	var old service.AccountProbePolicyState
	err = scanSingleRow(ctx, exec, `SELECT probe_token,probe_config_hash,consecutive_failures,status,probe_lease_until FROM account_health_states WHERE account_id=$1 FOR UPDATE`, []any{id}, &token, &hash, &old.Failures, &old.Status, &leaseUntil)
	if err != nil {
		return err
	}
	if token != lease.Token || !leaseUntil.Valid || !leaseUntil.Time.After(now) {
		return nil
	} // Superseded or administratively canceled.
	valid := hash == service.AccountProbeConfigHash(account) && account.Status == lease.Account.Status && account.Schedulable == lease.Account.Schedulable
	if !valid {
		_, err = exec.ExecContext(ctx, `UPDATE account_health_states SET probe_token='',probe_lease_until=NULL,consecutive_failures=0,status='healthy',next_probe_at=NULL WHERE account_id=$1`, id)
		if err != nil {
			return err
		}
		return tx.Commit()
	}
	state := service.NextAccountProbePolicy(old, result, now, service.AccountProbeInterval(account))
	changed := false
	// A healthy probe cannot recover an unrelated hard error or a manual pause.
	if account.Status == service.StatusActive && !result.Ignore {
		switch {
		case result.Hard:
			_, err = exec.ExecContext(ctx, `UPDATE accounts SET status='error',schedulable=false,error_message=$2,updated_at=$3 WHERE id=$1`, id, result.Message, now)
			changed = true
		case result.Success && old.Status == "probe_paused" && !account.Schedulable:
			if account.ExpiresAt == nil || account.ExpiresAt.After(now) || !account.AutoPauseOnExpired {
				_, err = exec.ExecContext(ctx, `UPDATE accounts SET schedulable=true,updated_at=$2 WHERE id=$1`, id, now)
				changed = true
			}
		}
		if err != nil {
			return err
		}
		if result.RateLimitUntil != nil {
			resetAt := *result.RateLimitUntil
			_, err = exec.ExecContext(ctx, `UPDATE accounts SET rate_limited_at=$2,rate_limit_reset_at=GREATEST(COALESCE(rate_limit_reset_at,$3),$3),updated_at=$2 WHERE id=$1`, id, now, resetAt)
			if err != nil {
				return err
			}
			changed = true
		}
		if result.TempUntil != nil {
			_, err = exec.ExecContext(ctx, `UPDATE accounts SET temp_unschedulable_until=$2,temp_unschedulable_reason=$3,updated_at=$4 WHERE id=$1`, id, *result.TempUntil, result.TempReason, now)
			if err != nil {
				return err
			}
			changed = true
		}
		if result.OverloadUntil != nil {
			_, err = exec.ExecContext(ctx, `UPDATE accounts SET overload_until=$2,updated_at=$3 WHERE id=$1`, id, *result.OverloadUntil, now)
			if err != nil {
				return err
			}
			changed = true
		}
		for model, limit := range result.ModelRateLimits {
			if err = scoped.SetModelRateLimit(ctx, id, model, limit.Until, limit.Reason); err != nil {
				return err
			}
			changed = true
		}
	}
	var next any
	if !state.NextProbeAt.IsZero() {
		next = state.NextProbeAt
	}
	_, err = exec.ExecContext(ctx, `UPDATE account_health_states SET consecutive_failures=$2,status=$3,next_probe_at=$4,last_checked_at=$5,last_error_category=$6,last_error_message=$7,probe_token='',probe_lease_until=NULL,updated_at=$5,probe_config_hash=$8 WHERE account_id=$1`, id, state.Failures, state.Status, next, now, result.Category, result.Message, service.AccountProbeConfigHash(account))
	if err != nil {
		return err
	}
	event := &service.AccountHealthEvent{AccountID: id, Source: source, EventType: service.AccountHealthEventTypeFailure, ErrorCategory: result.Category, ErrorMessage: result.Message, ActorUserID: actor, CreatedAt: now}
	if result.Success {
		event.EventType = service.AccountHealthEventTypeSuccess
		event.ErrorCategory = ""
		event.ErrorMessage = ""
		event.LatencyMs = &result.LatencyMs
	}
	if err = (&accountHealthRepository{sql: exec}).InsertEvent(ctx, event); err != nil {
		return err
	}
	if changed {
		if err = enqueueSchedulerOutbox(ctx, exec, service.SchedulerOutboxEventAccountChanged, &id, nil, nil); err != nil {
			return err
		}
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	if changed {
		r.syncSchedulerAccountSnapshot(ctx, id)
	}
	return nil
}

func (r *accountRepository) GetHealthProbePolicy(ctx context.Context, ids []int64) (map[int64]service.AccountProbePolicyState, error) {
	rows, err := r.sql.QueryContext(ctx, `SELECT account_id,consecutive_failures,status FROM account_health_states WHERE account_id=ANY($1)`, pq.Array(ids))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[int64]service.AccountProbePolicyState)
	for rows.Next() {
		var id int64
		var state service.AccountProbePolicyState
		if err = rows.Scan(&id, &state.Failures, &state.Status); err != nil {
			return nil, err
		}
		out[id] = state
	}
	return out, rows.Err()
}
