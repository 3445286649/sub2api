package repository

import (
	"context"
	"database/sql"
	"github.com/Wei-Shaw/sub2api/internal/service"
)

// Called under the team row lock; outstanding normal and batch work share caps.
func checkTeamKeyReservation(ctx context.Context, tx *sql.Tx, keyID int64, amount float64, excludeHold string) error {
	var allowed bool
	err := tx.QueryRowContext(ctx, `WITH pending AS (
 SELECT $2::numeric + COALESCE((SELECT SUM(amount) FROM team_request_holds WHERE api_key_id=$1 AND id<>$3 AND released_at IS NULL),0)
 +COALESCE((SELECT SUM(amount) FROM team_batch_holds WHERE api_key_id=$1 AND state='reserved'),0) AS cost)
 SELECT status='active' AND deleted_at IS NULL AND (expires_at IS NULL OR expires_at>NOW())
 AND (quota=0 OR quota_used+pending.cost<=quota)
 AND (rate_limit_5h=0 OR (CASE WHEN window_5h_start>NOW()-INTERVAL '5 hours' THEN usage_5h ELSE 0 END)+pending.cost<=rate_limit_5h)
 AND (rate_limit_1d=0 OR (CASE WHEN window_1d_start>NOW()-INTERVAL '24 hours' THEN usage_1d ELSE 0 END)+pending.cost<=rate_limit_1d)
 AND (rate_limit_7d=0 OR (CASE WHEN window_7d_start>NOW()-INTERVAL '7 days' THEN usage_7d ELSE 0 END)+pending.cost<=rate_limit_7d)
 FROM api_keys CROSS JOIN pending WHERE id=$1 FOR UPDATE OF api_keys`, keyID, amount, excludeHold).Scan(&allowed)
	if err != nil {
		return err
	}
	if !allowed {
		return service.ErrTeamForbidden
	}
	return nil
}
