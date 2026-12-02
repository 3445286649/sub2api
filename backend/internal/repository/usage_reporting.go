package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Wei-Shaw/sub2api/internal/service"
)

func (r *usageLogRepository) HistoricalReportingKey(ctx context.Context, id int64) (*service.APIKey, error) {
	key := &service.APIKey{}
	err := scanSingleRow(ctx, r.sql, `SELECT id,user_id,team_id,name FROM api_keys WHERE id=$1`, []any{id}, &key.ID, &key.UserID, &key.TeamID, &key.Name)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, service.ErrAPIKeyNotFound
	}
	return key, err
}

func (r *usageLogRepository) UsageOptions(ctx context.Context, f UsageLogFilters) (*service.UsageOptions, error) {
	// Only identifiers and labels, never credentials or personal balances.
	query := `SELECT k.id,k.name,k.team_id,COALESCE(t.name,''),k.user_id
 FROM api_keys k LEFT JOIN teams t ON t.id=k.team_id WHERE ($1::bigint=0 OR k.user_id=$1)`
	args := []any{f.UserID}
	query, args = appendUsagePayerFilter(query, args, f, "k.")
	if f.UserID == 0 && f.TeamID == nil && f.OptionsSearch == nil {
		query += " AND FALSE"
	} // global admin only needs team choices here
	if f.OptionsSearch != nil {
		args = append(args, *f.OptionsSearch)
		query += fmt.Sprintf(" AND POSITION(LOWER($%d) IN LOWER(k.name)) > 0", len(args))
	}
	query += ` ORDER BY k.id DESC`
	if f.OptionsSearch != nil {
		query += " LIMIT 50"
	}
	rows, err := r.sql.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := &service.UsageOptions{Keys: []service.UsageChoice{}, Teams: []service.UsageChoice{}, Members: []service.UsageChoice{}}

	for rows.Next() {
		var k service.UsageChoice
		if err = rows.Scan(&k.ID, &k.Name, &k.TeamID, &k.TeamName, &k.UserID); err != nil {
			return nil, err
		}
		result.Keys = append(result.Keys, k)

	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	var teamID int64
	if f.TeamID != nil {
		teamID = *f.TeamID
	}
	// Keep former teams only when this user has actual usage to inspect. An old
	// key alone must not expose a team name or imply a current membership.
	tr, e := r.sql.QueryContext(ctx, `SELECT t.id,t.name,
 CASE WHEN t.deleted_at IS NOT NULL THEN 'dissolved'
      WHEN $1::bigint>0 AND m.id IS NULL THEN 'former' ELSE '' END
 FROM teams t LEFT JOIN team_members m ON m.team_id=t.id AND m.user_id=$1
   AND m.status='active' AND m.deleted_at IS NULL
 WHERE ($1::bigint=0 OR (t.deleted_at IS NULL AND m.id IS NOT NULL)
   OR t.id IN (SELECT ul.team_id FROM usage_logs ul WHERE ul.user_id=$1 AND ul.team_id IS NOT NULL))
 AND ($2::bigint=0 OR t.id=$2) ORDER BY t.id DESC`, f.UserID, teamID)
	if e != nil {
		return nil, e
	}
	defer tr.Close()
	for tr.Next() {
		var t service.UsageChoice
		if e = tr.Scan(&t.ID, &t.Name, &t.HistoryStatus); e != nil {
			return nil, e
		}
		result.Teams = append(result.Teams, t)
	}
	if e = tr.Err(); e != nil {
		return nil, e
	}
	// A team manager can choose current and former members. A normal user only
	// needs their own key list and must not obtain other members' identities.
	if f.TeamID != nil && f.UserID == 0 {
		mr, e := r.sql.QueryContext(ctx, `SELECT DISTINCT u.id,COALESCE(NULLIF(u.username,''),u.email) FROM team_members m JOIN users u ON u.id=m.user_id WHERE m.team_id=$1 ORDER BY u.id`, *f.TeamID)
		if e != nil {
			return nil, e
		}
		defer mr.Close()
		for mr.Next() {
			var m service.UsageChoice
			if e = mr.Scan(&m.ID, &m.Name); e != nil {
				return nil, e
			}
			result.Members = append(result.Members, m)
		}
		if e = mr.Err(); e != nil {
			return nil, e
		}
	}
	return result, nil
}

func (r *usageLogRepository) UsageMembers(ctx context.Context, f UsageLogFilters) ([]service.UsageMemberTotals, error) {
	conditions, args := usageFilterConditions(f)
	sort := map[string]string{"requests": "requests", "input_tokens": "input_tokens", "output_tokens": "output_tokens", "cache_tokens": "cache_tokens", "total_tokens": "total_tokens", "actual_cost": "actual_cost", "cost": "cost"}[f.RankingSort]
	if sort == "" {
		sort = "total_tokens"
	}
	query := `WITH scoped AS (SELECT * FROM usage_logs ` + buildWhere(conditions) + `), totals AS (
 SELECT user_id,COUNT(*) requests,SUM(input_tokens) input_tokens,SUM(output_tokens) output_tokens,
 SUM(cache_creation_tokens::bigint+cache_read_tokens) cache_tokens,
 SUM(input_tokens::bigint+output_tokens+cache_creation_tokens+cache_read_tokens) total_tokens,
 SUM(COALESCE(account_stats_cost,total_cost)*COALESCE(account_rate_multiplier,1)) account_cost, SUM(total_cost) cost,SUM(actual_cost) actual_cost FROM scoped GROUP BY user_id
 ) SELECT COALESCE(json_agg(row_to_json(x)), '[]'::json) FROM (
 SELECT totals.*,COALESCE(u.email,'') email,COALESCE(u.username,'') username
 FROM totals LEFT JOIN users u ON u.id=totals.user_id ORDER BY ` + sort + ` DESC,user_id LIMIT 1000) x`
	var raw []byte
	if err := scanSingleRow(ctx, r.sql, query, args, &raw); err != nil {
		return nil, err
	}
	out := []service.UsageMemberTotals{}
	err := json.Unmarshal(raw, &out)
	return out, err
}
