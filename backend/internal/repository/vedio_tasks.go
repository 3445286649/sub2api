package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/google/uuid"
)

type vedioTaskStore struct{ db *sql.DB }

func NewVedioTaskStore(db *sql.DB) service.VedioTaskStore { return &vedioTaskStore{db: db} }

func (s *vedioTaskStore) Create(ctx context.Context, t *service.VedioTask, capacity int) (*service.VedioTask, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	// Match the billing lock order (user before key) and serialize idempotent
	// admissions across all accounts belonging to this user.
	var userID int64
	if err = tx.QueryRowContext(ctx, "SELECT id FROM users WHERE id=$1 AND deleted_at IS NULL AND status='active' FOR UPDATE", t.UserID).Scan(&userID); err != nil {
		return nil, err
	}
	// Serialize admissions for one account; this counts asynchronous jobs, not HTTP connections.
	if _, err = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock($1)", t.AccountID); err != nil {
		return nil, err
	}
	var existing []byte
	err = tx.QueryRowContext(ctx, "SELECT document FROM vedio_tasks WHERE api_key_id=$1 AND idempotency_key=$2", t.APIKeyID, t.IdempotencyKey).Scan(&existing)
	if err == nil {
		var old service.VedioTask
		if json.Unmarshal(existing, &old) != nil {
			return nil, fmt.Errorf("invalid stored media task")
		}
		if old.RequestHash != t.RequestHash {
			return nil, service.ErrVedioConflict
		}
		return &old, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	// Replaying an admitted request returns its snapshot even if an input has
	// since expired. Only new admissions require live, owned material.
	for _, id := range t.MaterialIDs {
		var found string
		if err = tx.QueryRowContext(ctx, `SELECT id FROM vedio_materials WHERE id=$1 AND user_id=$2 AND api_key_id=$3 AND group_id=$4 AND state='ready' AND expires_at>NOW()+INTERVAL '1 hour' FOR UPDATE`, id, t.UserID, t.APIKeyID, t.GroupID).Scan(&found); err != nil {
			return nil, service.ErrVedioMaterialUnavailable
		}
	}
	if err = checkVedioPlatformQuota(ctx, tx, t); err != nil {
		return nil, err
	}
	// Lock the key before checking both settled and outstanding usage.
	var keyQuota, keyUsed, pending float64
	var limit5h, limit1d, limit7d, used5h, used1d, used7d float64
	if err = tx.QueryRowContext(ctx, `SELECT quota,quota_used,rate_limit_5h,rate_limit_1d,rate_limit_7d,
 CASE WHEN window_5h_start > NOW()-INTERVAL '5 hours' THEN usage_5h ELSE 0 END,
 CASE WHEN window_1d_start > NOW()-INTERVAL '1 day' THEN usage_1d ELSE 0 END,
 CASE WHEN window_7d_start > NOW()-INTERVAL '7 days' THEN usage_7d ELSE 0 END
 FROM api_keys WHERE id=$1 AND user_id=$2 AND (group_id=$3 OR EXISTS (SELECT 1 FROM api_key_groups WHERE api_key_id=$1 AND group_id=$3)) AND deleted_at IS NULL AND status='active'
 AND (expires_at IS NULL OR expires_at>NOW()) FOR UPDATE`, t.APIKeyID, t.UserID, t.GroupID).Scan(&keyQuota, &keyUsed, &limit5h, &limit1d, &limit7d, &used5h, &used1d, &used7d); err != nil {
		return nil, err
	}
	if err = tx.QueryRowContext(ctx, "SELECT COALESCE(sum((document->'Quote'->>'amount')::numeric),0) FROM vedio_tasks WHERE api_key_id=$1 AND state NOT IN ('completed','failed')", t.APIKeyID).Scan(&pending); err != nil {
		return nil, err
	}
	if keyQuota > 0 && keyUsed+pending+t.Quote.Amount > keyQuota {
		return nil, fmt.Errorf("media key quota exceeded")
	}
	for _, window := range [][2]float64{{limit5h, used5h}, {limit1d, used1d}, {limit7d, used7d}} {
		if window[0] > 0 && window[1]+pending+t.Quote.Amount > window[0] {
			return nil, fmt.Errorf("media key spending window exceeded")
		}
	}
	var active int
	if err = tx.QueryRowContext(ctx, "SELECT count(*) FROM vedio_tasks WHERE account_id=$1 AND state NOT IN ('completed','failed')", t.AccountID).Scan(&active); err != nil {
		return nil, err
	}
	if capacity < 1 {
		capacity = 1
	}
	if active >= capacity {
		return nil, fmt.Errorf("media capacity exhausted")
	}
	hold := &service.BatchImageBalanceHoldCommand{RequestID: service.BatchImageHoldRequestID(t.ID), APIKeyID: t.APIKeyID, UserID: t.UserID, BatchID: t.ID, HoldAmount: t.Quote.Amount, RequestPayloadHash: t.RequestHash}
	hold.Normalize()
	applied, err := (&usageBillingRepository{db: s.db}).claimUsageBillingRequest(ctx, tx, hold.RequestID, hold.APIKeyID, hold.RequestFingerprint)
	if err != nil {
		return nil, err
	}
	if !applied {
		return nil, fmt.Errorf("unexpected media hold conflict")
	}
	if _, err = reserveUsageBillingBatchImageBalance(ctx, tx, hold); err != nil {
		return nil, err
	}
	data, err := json.Marshal(t)
	if err != nil {
		return nil, err
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO vedio_tasks(id,user_id,api_key_id,account_id,idempotency_key,state,document) VALUES($1,$2,$3,$4,$5,$6,$7)", t.ID, t.UserID, t.APIKeyID, t.AccountID, t.IdempotencyKey, t.State, data)
	if err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return t, nil
}

func (s *vedioTaskStore) Get(ctx context.Context, id string, user, key int64) (*service.VedioTask, error) {
	var data []byte
	err := s.db.QueryRowContext(ctx, "SELECT document FROM vedio_tasks WHERE id=$1 AND user_id=$2 AND api_key_id=$3", id, user, key).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, service.ErrVedioNotFound
	}
	if err != nil {
		return nil, err
	}
	var t service.VedioTask
	err = json.Unmarshal(data, &t)
	return &t, err
}

func (s *vedioTaskStore) FindByIdempotency(ctx context.Context, user, key int64, idempotency string) (*service.VedioTask, error) {
	var id string
	err := s.db.QueryRowContext(ctx, "SELECT id FROM vedio_tasks WHERE user_id=$1 AND api_key_id=$2 AND idempotency_key=$3", user, key, idempotency).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, service.ErrVedioNotFound
	}
	if err != nil {
		return nil, err
	}
	return s.Get(ctx, id, user, key)
}

func (s *vedioTaskStore) List(ctx context.Context, user, key int64, f service.VedioTaskFilter) ([]*service.VedioTask, bool, error) {
	if err := f.Validate(); err != nil {
		return nil, false, err
	}
	query := "SELECT document FROM vedio_tasks WHERE user_id=$1 AND api_key_id=$2"
	args := []any{user, key}
	if f.Before != "" {
		if _, err := s.Get(ctx, f.Before, user, key); err != nil {
			return nil, false, err
		}
		args = append(args, f.Before)
		query += fmt.Sprintf(" AND (created_at,id)<(SELECT created_at,id FROM vedio_tasks WHERE id=$%d AND user_id=$1 AND api_key_id=$2)", len(args))
	}
	if f.Status != "" {
		args = append(args, f.Status)
		query += fmt.Sprintf(" AND state=$%d", len(args))
	}
	if f.Kind != "" {
		args = append(args, f.Kind)
		query += fmt.Sprintf(" AND document->>'Kind'=$%d", len(args))
	}
	args = append(args, f.Limit+1)
	query += fmt.Sprintf(" ORDER BY created_at DESC,id DESC LIMIT $%d", len(args))
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	result := []*service.VedioTask{}
	for rows.Next() {
		var data []byte
		var task service.VedioTask
		if err := rows.Scan(&data); err != nil {
			return nil, false, err
		}
		if err := json.Unmarshal(data, &task); err != nil {
			return nil, false, err
		}
		result = append(result, &task)
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}
	more := len(result) > f.Limit
	if more {
		result = result[:f.Limit]
	}
	return result, more, nil
}

func (s *vedioTaskStore) ListReview(ctx context.Context) ([]*service.VedioTask, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT document FROM vedio_tasks WHERE state IN ('uncertain','manual_required') ORDER BY created_at LIMIT 100")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []*service.VedioTask{}
	for rows.Next() {
		var data []byte
		if err = rows.Scan(&data); err != nil {
			return nil, err
		}
		var t service.VedioTask
		if err = json.Unmarshal(data, &t); err != nil {
			return nil, err
		}
		result = append(result, &t)
	}
	return result, rows.Err()
}

// Operators can resume known upstream tasks or settle confirmed failed items.
// Neither operation ever submits another generation request.
func (s *vedioTaskStore) ResolveReview(ctx context.Context, id, action string, ids []string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var data []byte
	if err = tx.QueryRowContext(ctx, "SELECT document FROM vedio_tasks WHERE id=$1 AND state IN ('uncertain','manual_required') FOR UPDATE", id).Scan(&data); err != nil {
		return service.ErrVedioNotFound
	}
	var t service.VedioTask
	if err = json.Unmarshal(data, &t); err != nil {
		return err
	}
	switch action {
	case "resume":
		if len(ids) > 0 {
			if len(ids) != max(t.Outputs, 1) {
				return fmt.Errorf("incorrect recovery item count")
			}
			for _, item := range t.Items {
				if item.State == "completed" {
					return fmt.Errorf("cannot replace delivered items")
				}
			}
			seen := map[string]bool{}
			t.Items = nil
			for _, upstream := range ids {
				if seen[upstream] || len(upstream) > 256 || len(upstream) == 0 {
					return fmt.Errorf("invalid recovery task ID")
				}
				seen[upstream] = true
				t.Items = append(t.Items, service.VedioItem{UpstreamID: upstream, State: "processing"})
			}
		}
		if len(t.Items) != max(t.Outputs, 1) {
			return fmt.Errorf("task IDs required")
		}
		t.State = "processing"
		t.ResumedAt = time.Now().UTC()
	case "settle":
		for i := range t.Items {
			if t.Items[i].State != "completed" {
				t.Items[i].State = "failed"
			}
		}
		t.State = "settling"
	default:
		return fmt.Errorf("invalid recovery action")
	}
	t.ErrorCode = ""
	t.LeaseToken = ""
	data, err = json.Marshal(&t)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "UPDATE vedio_tasks SET state=$1,document=$2,lease_token='',lease_until=NOW(),updated_at=NOW() WHERE id=$3", t.State, data, id)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (s *vedioTaskStore) Claim(ctx context.Context) (*service.VedioTask, error) {
	var data []byte
	token := uuid.NewString()
	err := s.db.QueryRowContext(ctx, `UPDATE vedio_tasks SET lease_token=$1, lease_until=NOW()+INTERVAL '4 minutes'
 WHERE id=(SELECT id FROM vedio_tasks WHERE state NOT IN ('completed','failed','uncertain','manual_required') AND lease_until<=NOW() ORDER BY lease_until,created_at FOR UPDATE SKIP LOCKED LIMIT 1) RETURNING document`, token).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var t service.VedioTask
	if err = json.Unmarshal(data, &t); err != nil {
		return nil, err
	}
	t.LeaseToken = token
	return &t, nil
}

func (s *vedioTaskStore) Save(ctx context.Context, t *service.VedioTask, delay time.Duration) error {
	data, err := json.Marshal(t)
	if err != nil {
		return err
	}
	// Keep a submission lease until its result is known. A crashed submit becomes uncertain.
	if t.State == "submitting" {
		delay = 4 * time.Minute
	}
	if t.State == "completed" || t.State == "failed" {
		return s.finish(ctx, t, data)
	}
	result, err := s.db.ExecContext(ctx, `UPDATE vedio_tasks SET state=$1,document=$2,lease_until=$3,updated_at=NOW() WHERE id=$4 AND lease_token=$5`, t.State, data, time.Now().Add(delay), t.ID, t.LeaseToken)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err == nil && count != 1 {
		return fmt.Errorf("media task lease lost")
	}
	return err
}

// Vedio counters are committed with the terminal task state, so a crash or a
// duplicate worker cannot lose or double-count platform usage. Pending tasks
// consume their full quote until this transaction replaces it with actual cost.
func checkVedioPlatformQuota(ctx context.Context, tx *sql.Tx, t *service.VedioTask) error {
	var limits [3]sql.NullFloat64
	var usage [3]float64
	var starts [3]sql.NullTime
	err := tx.QueryRowContext(ctx, `SELECT daily_limit_usd,weekly_limit_usd,monthly_limit_usd,daily_usage_usd,weekly_usage_usd,monthly_usage_usd,daily_window_start,weekly_window_start,monthly_window_start FROM user_platform_quotas WHERE user_id=$1 AND platform='vedio' AND deleted_at IS NULL FOR UPDATE`, t.UserID).Scan(&limits[0], &limits[1], &limits[2], &usage[0], &usage[1], &usage[2], &starts[0], &starts[1], &starts[2])
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	now := time.Now()
	daily, weekly := timezone.StartOfDay(now), timezone.StartOfWeek(now)
	if !starts[0].Valid || !starts[0].Time.Equal(daily) {
		usage[0] = 0
	}
	if !starts[1].Valid || !starts[1].Time.Equal(weekly) {
		usage[1] = 0
	}
	if !starts[2].Valid || now.Sub(starts[2].Time) >= 30*24*time.Hour {
		usage[2] = 0
	}
	var pending float64
	if err = tx.QueryRowContext(ctx, "SELECT COALESCE(sum((document->'Quote'->>'amount')::numeric),0) FROM vedio_tasks WHERE user_id=$1 AND state NOT IN ('completed','failed')", t.UserID).Scan(&pending); err != nil {
		return err
	}
	for i, limit := range limits {
		if limit.Valid && (limit.Float64 == 0 || usage[i]+pending+t.Quote.Amount > limit.Float64) {
			return fmt.Errorf("media platform quota exceeded")
		}
	}
	return nil
}

func (s *vedioTaskStore) finish(ctx context.Context, t *service.VedioTask, data []byte) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var user int64
	if err = tx.QueryRowContext(ctx, "SELECT id FROM users WHERE id=$1 FOR UPDATE", t.UserID).Scan(&user); err != nil {
		return err
	}
	var old string
	if err = tx.QueryRowContext(ctx, "SELECT state FROM vedio_tasks WHERE id=$1 AND lease_token=$2 FOR UPDATE", t.ID, t.LeaseToken).Scan(&old); err != nil {
		return fmt.Errorf("media task lease lost")
	}
	if old == "completed" || old == "failed" {
		return nil
	}
	now := time.Now()
	daily, weekly := timezone.StartOfDay(now), timezone.StartOfWeek(now)
	_, err = tx.ExecContext(ctx, `UPDATE user_platform_quotas SET
 daily_usage_usd=CASE WHEN daily_window_start=$1 THEN daily_usage_usd+$3 ELSE $3 END,
 weekly_usage_usd=CASE WHEN weekly_window_start=$2 THEN weekly_usage_usd+$3 ELSE $3 END,
 monthly_usage_usd=CASE WHEN monthly_window_start>$4::timestamptz-INTERVAL '30 days' THEN monthly_usage_usd+$3 ELSE $3 END,
 daily_window_start=$1,weekly_window_start=$2,
 monthly_window_start=CASE WHEN monthly_window_start>$4::timestamptz-INTERVAL '30 days' THEN monthly_window_start ELSE $4 END,
 updated_at=$4 WHERE user_id=$5 AND platform='vedio' AND deleted_at IS NULL`, daily, weekly, t.ActualCost, now, t.UserID)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "UPDATE vedio_tasks SET state=$1,document=$2,lease_until=NOW(),updated_at=NOW() WHERE id=$3 AND lease_token=$4", t.State, data, t.ID, t.LeaseToken)
	if err != nil {
		return err
	}
	return tx.Commit()
}
