package repository

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/shopspring/decimal"
)

func upsertTeamUsageDailyTx(ctx context.Context, tx *sql.Tx, cmd *service.UsageBillingCommand) error {
	if tx == nil || cmd == nil || cmd.TeamID == nil || *cmd.TeamID <= 0 || cmd.UserID <= 0 {
		return nil
	}
	bucketDate := strings.TrimSpace(cmd.TeamUsageBucketDate)
	if bucketDate == "" {
		return nil
	}
	totalCost := decimal.NewFromFloat(cmd.TeamUsageTotalCost).Round(8).StringFixed(8)
	actualCost := decimal.NewFromFloat(cmd.TeamUsageActualCost).Round(8).StringFixed(8)
	cacheTokens := int64(cmd.CacheCreationTokens + cmd.CacheReadTokens)
	_, err := tx.ExecContext(ctx, `
		INSERT INTO team_usage_daily (
			team_id, user_id, bucket_date,
			requests, input_tokens, output_tokens, cache_tokens,
			total_cost, actual_cost, updated_at
		) VALUES ($1, $2, $3::date, 1, $4, $5, $6, $7, $8, NOW())
		ON CONFLICT (team_id, user_id, bucket_date) DO UPDATE
		SET requests = team_usage_daily.requests + EXCLUDED.requests,
		    input_tokens = team_usage_daily.input_tokens + EXCLUDED.input_tokens,
		    output_tokens = team_usage_daily.output_tokens + EXCLUDED.output_tokens,
		    cache_tokens = team_usage_daily.cache_tokens + EXCLUDED.cache_tokens,
		    total_cost = team_usage_daily.total_cost + EXCLUDED.total_cost,
		    actual_cost = team_usage_daily.actual_cost + EXCLUDED.actual_cost,
		    updated_at = NOW()
	`, *cmd.TeamID, cmd.UserID, bucketDate,
		int64(cmd.InputTokens), int64(cmd.OutputTokens), cacheTokens,
		totalCost, actualCost,
	)
	return err
}

func deductTeamUsageBillingBalance(
	ctx context.Context,
	tx *sql.Tx,
	teamID, userID int64,
	amount float64,
	deductBalance bool,
) (newBalance float64, sufficient bool, budgetExhausted bool, memberQuotaExhausted bool, err error) {
	if deductBalance {
		err = tx.QueryRowContext(ctx, `
			UPDATE teams
			SET balance = balance - $1,
				daily_usage_usd = CASE
					WHEN daily_window_start IS NULL OR daily_window_start <= NOW() - INTERVAL '24 hours'
					THEN $1 ELSE daily_usage_usd + $1 END,
				daily_window_start = CASE
					WHEN daily_window_start IS NULL OR daily_window_start <= NOW() - INTERVAL '24 hours'
					THEN NOW() ELSE daily_window_start END,
				monthly_usage_usd = CASE
					WHEN monthly_window_start IS NULL OR monthly_window_start <= NOW() - INTERVAL '30 days'
					THEN $1 ELSE monthly_usage_usd + $1 END,
				monthly_window_start = CASE
					WHEN monthly_window_start IS NULL OR monthly_window_start <= NOW() - INTERVAL '30 days'
					THEN NOW() ELSE monthly_window_start END,
				updated_at = NOW()
			WHERE id = $2 AND deleted_at IS NULL
			RETURNING balance,
				(balance + $1 >= $1),
				(
					(daily_limit_usd IS NOT NULL AND daily_limit_usd > 0 AND daily_usage_usd >= daily_limit_usd)
					OR (monthly_limit_usd IS NOT NULL AND monthly_limit_usd > 0 AND monthly_usage_usd >= monthly_limit_usd)
				)
		`, amount, teamID).Scan(&newBalance, &sufficient, &budgetExhausted)
	} else {
		err = tx.QueryRowContext(ctx, `
			UPDATE teams
			SET daily_usage_usd = CASE
					WHEN daily_window_start IS NULL OR daily_window_start <= NOW() - INTERVAL '24 hours'
					THEN $1 ELSE daily_usage_usd + $1 END,
				daily_window_start = CASE
					WHEN daily_window_start IS NULL OR daily_window_start <= NOW() - INTERVAL '24 hours'
					THEN NOW() ELSE daily_window_start END,
				monthly_usage_usd = CASE
					WHEN monthly_window_start IS NULL OR monthly_window_start <= NOW() - INTERVAL '30 days'
					THEN $1 ELSE monthly_usage_usd + $1 END,
				monthly_window_start = CASE
					WHEN monthly_window_start IS NULL OR monthly_window_start <= NOW() - INTERVAL '30 days'
					THEN NOW() ELSE monthly_window_start END,
				updated_at = NOW()
			WHERE id = $2 AND deleted_at IS NULL
			RETURNING balance,
				TRUE,
				(
					(daily_limit_usd IS NOT NULL AND daily_limit_usd > 0 AND daily_usage_usd >= daily_limit_usd)
					OR (monthly_limit_usd IS NOT NULL AND monthly_limit_usd > 0 AND monthly_usage_usd >= monthly_limit_usd)
				)
		`, amount, teamID).Scan(&newBalance, &sufficient, &budgetExhausted)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, false, false, service.ErrTeamNotFound
	}
	if err != nil {
		return 0, false, false, false, err
	}

	if userID > 0 && amount > 0 {
		err = tx.QueryRowContext(ctx, `
			UPDATE team_members
			SET quota_used = quota_used + $1,
				updated_at = NOW()
			WHERE id = (SELECT id FROM team_members WHERE team_id=$2 AND user_id=$3 ORDER BY id DESC LIMIT 1)
			RETURNING (quota_limit > 0 AND quota_used >= quota_limit)
		`, amount, teamID, userID).Scan(&memberQuotaExhausted)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return 0, false, false, false, err
		}
	}

	return newBalance, sufficient, budgetExhausted, memberQuotaExhausted, nil
}
