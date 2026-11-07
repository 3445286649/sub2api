package repository

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
)

func (r *userAccountRestrictionRepository) GetActiveByUserID(ctx context.Context, userID int64) (service.UserAccountRestrictions, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT r.group_id, r.account_id
		FROM user_group_account_restrictions r
		JOIN accounts a ON a.id = r.account_id AND a.deleted_at IS NULL
		JOIN account_groups ag ON ag.account_id = r.account_id AND ag.group_id = r.group_id
		WHERE r.user_id = $1
		ORDER BY r.group_id, r.account_id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make(service.UserAccountRestrictions)
	for rows.Next() {
		var groupID, accountID int64
		if err := rows.Scan(&groupID, &accountID); err != nil {
			return nil, err
		}
		result[groupID] = append(result[groupID], accountID)
	}
	return result, rows.Err()
}

func escapeRestrictionLike(value string) string {
	return strings.NewReplacer("\\", "\\\\", "%", "\\%", "_", "\\_").Replace(value)
}

func (r *userAccountRestrictionRepository) List(ctx context.Context, f service.UserAccountRestrictionFilter) ([]service.UserAccountRestrictionEntry, int64, error) {
	page, size := f.Page, f.PageSize
	if page < 1 {
		page = 1
	}
	if size < 1 {
		size = 50
	}
	if size > service.UserAccountRestrictionListMaxPageSize {
		size = service.UserAccountRestrictionListMaxPageSize
	}
	search := escapeRestrictionLike(strings.TrimSpace(f.Search))
	rows, err := r.db.QueryContext(ctx, `
		SELECT r.user_id, u.email, u.status, r.group_id, g.name, g.platform,
			r.account_id, a.name, a.platform, a.status, a.schedulable, r.created_at,
			(a.deleted_at IS NOT NULL OR g.deleted_at IS NOT NULL OR ag.account_id IS NULL) AS stale,
			COUNT(*) OVER() AS total
		FROM user_group_account_restrictions r
		JOIN users u ON u.id = r.user_id AND u.deleted_at IS NULL
		JOIN groups g ON g.id = r.group_id
		JOIN accounts a ON a.id = r.account_id
		LEFT JOIN account_groups ag ON ag.account_id = r.account_id AND ag.group_id = r.group_id
		WHERE ($1::bigint = 0 OR r.user_id = $1)
		  AND ($2::bigint = 0 OR r.group_id = $2)
		  AND ($3::bigint = 0 OR r.account_id = $3)
		  AND ($4::text = '' OR u.email ILIKE '%' || $4::text || '%' ESCAPE E'\\' OR a.name ILIKE '%' || $4::text || '%' ESCAPE E'\\' OR g.name ILIKE '%' || $4::text || '%' ESCAPE E'\\')
		  AND ($5::boolean = FALSE OR (a.deleted_at IS NOT NULL OR g.deleted_at IS NOT NULL OR ag.account_id IS NULL))
		ORDER BY r.created_at DESC, r.user_id, r.group_id, r.account_id
		LIMIT $6 OFFSET $7`, f.UserID, f.GroupID, f.AccountID, search, f.StaleOnly, size, (page-1)*size)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var (
		items []service.UserAccountRestrictionEntry
		total int64
	)
	for rows.Next() {
		var (
			e           service.UserAccountRestrictionEntry
			schedulable sql.NullBool
		)
		if err := rows.Scan(&e.UserID, &e.UserEmail, &e.UserStatus, &e.GroupID, &e.GroupName, &e.GroupPlatform,
			&e.AccountID, &e.AccountName, &e.AccountPlatform, &e.AccountStatus, &schedulable, &e.CreatedAt, &e.Stale, &total); err != nil {
			return nil, 0, err
		}
		e.AccountSchedulable = schedulable.Valid && schedulable.Bool
		items = append(items, e)
	}
	return items, total, rows.Err()
}

func (r *userAccountRestrictionRepository) Remove(ctx context.Context, keys []service.UserAccountRestrictionKey) ([]int64, int64, error) {
	if len(keys) == 0 || len(keys) > service.UserAccountRestrictionRemoveMaxKeys {
		return nil, 0, service.ErrInvalidAccountRestriction
	}
	users := make([]int64, 0, len(keys))
	groups := make([]int64, 0, len(keys))
	accounts := make([]int64, 0, len(keys))
	for _, k := range keys {
		if k.UserID <= 0 || k.GroupID <= 0 || k.AccountID <= 0 {
			return nil, 0, service.ErrInvalidAccountRestriction
		}
		users = append(users, k.UserID)
		groups = append(groups, k.GroupID)
		accounts = append(accounts, k.AccountID)
	}
	rows, err := r.db.QueryContext(ctx, `
		DELETE FROM user_group_account_restrictions r
		USING unnest($1::bigint[], $2::bigint[], $3::bigint[]) AS k(user_id, group_id, account_id)
		WHERE r.user_id = k.user_id AND r.group_id = k.group_id AND r.account_id = k.account_id
		RETURNING r.user_id`, pq.Array(users), pq.Array(groups), pq.Array(accounts))
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	seen := make(map[int64]bool)
	var affected []int64
	var removed int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, 0, err
		}
		removed++
		if !seen[id] {
			seen[id] = true
			affected = append(affected, id)
		}
	}
	return affected, removed, rows.Err()
}

func (r *userAccountRestrictionRepository) AddBatch(ctx context.Context, userIDs []int64, groupID int64, accountIDs []int64) ([]int64, error) {
	if groupID <= 0 || len(userIDs) == 0 || len(userIDs) > service.UserAccountRestrictionBatchMaxUsers ||
		len(accountIDs) == 0 || len(accountIDs) > service.UserAccountRestrictionBatchMaxAccounts {
		return nil, service.ErrInvalidAccountRestriction
	}
	users, err := uniquePositiveIDs(userIDs)
	if err != nil {
		return nil, err
	}
	accounts, err := uniquePositiveIDs(accountIDs)
	if err != nil {
		return nil, err
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	// 按 ID 顺序加锁，避免两个批量请求互相等待。
	urows, err := tx.QueryContext(ctx, `SELECT id FROM users WHERE id = ANY($1) AND deleted_at IS NULL ORDER BY id FOR UPDATE`, pq.Array(users))
	if err != nil {
		return nil, err
	}
	userCount := 0
	for urows.Next() {
		userCount++
	}
	userErr := urows.Err()
	urows.Close()
	if userErr != nil {
		return nil, userErr
	}
	if userCount != len(users) {
		return nil, service.ErrUserNotFound
	}

	var id int64
	err = tx.QueryRowContext(ctx, `SELECT id FROM groups WHERE id = $1 AND deleted_at IS NULL FOR SHARE`, groupID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, service.ErrGroupNotFound
	}
	if err != nil {
		return nil, err
	}

	arows, err := tx.QueryContext(ctx, `SELECT a.id FROM accounts a JOIN account_groups ag ON ag.account_id = a.id WHERE ag.group_id = $1 AND a.id = ANY($2) AND a.deleted_at IS NULL FOR SHARE OF a, ag`, groupID, pq.Array(accounts))
	if err != nil {
		return nil, err
	}
	accountCount := 0
	for arows.Next() {
		accountCount++
	}
	accountErr := arows.Err()
	arows.Close()
	if accountErr != nil {
		return nil, accountErr
	}
	if accountCount != len(accounts) {
		return nil, service.ErrInvalidAccountRestriction
	}

	ins, err := tx.QueryContext(ctx, `
		INSERT INTO user_group_account_restrictions (user_id, group_id, account_id)
		SELECT u, $2, a FROM unnest($1::bigint[]) AS u CROSS JOIN unnest($3::bigint[]) AS a
		ON CONFLICT DO NOTHING
		RETURNING user_id`, pq.Array(users), groupID, pq.Array(accounts))
	if err != nil {
		return nil, err
	}
	seen := make(map[int64]bool)
	var affected []int64
	for ins.Next() {
		var uid int64
		if err := ins.Scan(&uid); err != nil {
			ins.Close()
			return nil, err
		}
		if !seen[uid] {
			seen[uid] = true
			affected = append(affected, uid)
		}
	}
	insErr := ins.Err()
	ins.Close()
	if insErr != nil {
		return nil, insErr
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return affected, nil
}

func uniquePositiveIDs(ids []int64) ([]int64, error) {
	seen := make(map[int64]bool, len(ids))
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id <= 0 {
			return nil, service.ErrInvalidAccountRestriction
		}
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out, nil
}
