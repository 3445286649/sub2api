package repository

import (
	"context"
	"database/sql"
	"errors"
	"github.com/Wei-Shaw/sub2api/internal/service"
)

// Called under the team row lock; outstanding normal and batch work share caps.
func checkTeamKeyReservation(ctx context.Context, tx *sql.Tx, keyID int64, amount float64, excludeHold string) error {
	var status string
	var present, unexpired, quotaOK, window5hOK, window1dOK, window7dOK bool
	err := tx.QueryRowContext(ctx, `WITH pending AS (
 SELECT $2::numeric + COALESCE((SELECT SUM(amount) FROM team_request_holds WHERE api_key_id=$1 AND id<>$3 AND released_at IS NULL),0)
 +COALESCE((SELECT SUM(amount) FROM team_batch_holds WHERE api_key_id=$1 AND state='reserved'),0) AS cost)
 SELECT status, deleted_at IS NULL, (expires_at IS NULL OR expires_at>NOW())
 , (quota=0 OR quota_used+pending.cost<=quota)
 , (rate_limit_5h=0 OR (CASE WHEN window_5h_start>NOW()-INTERVAL '5 hours' THEN usage_5h ELSE 0 END)+pending.cost<=rate_limit_5h)
 , (rate_limit_1d=0 OR (CASE WHEN window_1d_start>NOW()-INTERVAL '24 hours' THEN usage_1d ELSE 0 END)+pending.cost<=rate_limit_1d)
 , (rate_limit_7d=0 OR (CASE WHEN window_7d_start>NOW()-INTERVAL '7 days' THEN usage_7d ELSE 0 END)+pending.cost<=rate_limit_7d)
 FROM api_keys CROSS JOIN pending WHERE id=$1 FOR UPDATE OF api_keys`, keyID, amount, excludeHold).Scan(&status, &present, &unexpired, &quotaOK, &window5hOK, &window1dOK, &window7dOK)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return service.ErrAPIKeyNotFound
		}
		return err
	}
	if !present || (status != service.StatusAPIKeyActive && status != service.StatusAPIKeyExpired && status != service.StatusAPIKeyQuotaExhausted) {
		return service.ErrTeamKeyDisabled
	}
	if !unexpired || status == service.StatusAPIKeyExpired {
		return service.ErrAPIKeyExpired
	}
	if !quotaOK || status == service.StatusAPIKeyQuotaExhausted {
		return service.ErrAPIKeyQuotaExhausted
	}
	if !window5hOK {
		return service.ErrAPIKeyRateLimit5hExceeded
	}
	if !window1dOK {
		return service.ErrAPIKeyRateLimit1dExceeded
	}
	if !window7dOK {
		return service.ErrAPIKeyRateLimit7dExceeded
	}
	return nil
}
