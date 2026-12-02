package repository

import (
	"context"
	"fmt"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"strings"
)

// Payer is explicit for usage reporting; legacy personal dashboards keep their
// existing semantics until the caller opts in. The alias is a code constant.
func appendUsagePayerFilter(query string, args []any, f UsageLogFilters, alias string) (string, []any) {
	if f.TeamID != nil {
		return query + fmt.Sprintf(" AND %steam_id = $%d", alias, len(args)+1), append(args, *f.TeamID)
	}
	if f.PersonalOnly || f.Payer == "personal" || (f.Payer == "" && f.UserID > 0) {
		query += " AND " + alias + "team_id IS NULL"
	} else if f.Payer == "team" {
		query += " AND " + alias + "team_id IS NOT NULL"
	}
	return query, args
}

func (r *usageLogRepository) hydrateUsageTeamNames(ctx context.Context, logs []service.UsageLog) error {
	ids := map[int64]bool{}
	args := []any{}
	slots := []string{}
	for _, l := range logs {
		if l.TeamID != nil && !ids[*l.TeamID] {
			ids[*l.TeamID] = true
			args = append(args, *l.TeamID)
			slots = append(slots, fmt.Sprintf("$%d", len(args)))
		}
	}
	if len(args) == 0 {
		return nil
	}
	rows, err := r.sql.QueryContext(ctx, "SELECT id,name FROM teams WHERE id IN ("+strings.Join(slots, ",")+")", args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	names := map[int64]string{}
	for rows.Next() {
		var id int64
		var name string
		if err = rows.Scan(&id, &name); err != nil {
			return err
		}
		names[id] = name
	}
	if err = rows.Err(); err != nil {
		return err
	}
	for i := range logs {
		if logs[i].TeamID != nil {
			logs[i].TeamName = names[*logs[i].TeamID]
		}
	}
	return nil
}
