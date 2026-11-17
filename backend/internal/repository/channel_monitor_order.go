package repository

import (
	"context"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

func readMonitorOrder(ctx context.Context, exec sqlExecutor) (*service.ChannelMonitorOrder, error) {
	rows, err := exec.QueryContext(ctx, `SELECT id,name,provider,display_category,display_order,enabled FROM channel_monitors ORDER BY display_order,id LIMIT 10001`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := &service.ChannelMonitorOrder{Items: []service.ChannelMonitorOrderItem{}}
	for rows.Next() {
		var item service.ChannelMonitorOrderItem
		if err = rows.Scan(&item.ID, &item.Name, &item.Provider, &item.DisplayCategory, &item.DisplayOrder, &item.Enabled); err != nil {
			return nil, err
		}
		result.Items = append(result.Items, item)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	if len(result.Items) > 10000 {
		return nil, service.ErrMonitorOrderChanged
	}
	result.Version = service.MonitorOrderVersion(result.Items)
	return result, nil
}
func (r *channelMonitorRepository) GetMonitorOrder(ctx context.Context) (*service.ChannelMonitorOrder, error) {
	return readMonitorOrder(ctx, r.db)
}
func (r *channelMonitorRepository) SaveMonitorOrder(ctx context.Context, ids []int64, version string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Serialize with creates/deletes and single-row order edits. The bounded
	// transaction only writes display_order, never credentials or probe settings.
	if _, err = tx.ExecContext(ctx, `LOCK TABLE channel_monitors IN SHARE ROW EXCLUSIVE MODE`); err != nil {
		return err
	}
	current, err := readMonitorOrder(ctx, tx)
	if err != nil {
		return err
	}
	if version != current.Version || len(ids) != len(current.Items) {
		return service.ErrMonitorOrderChanged
	}
	allowed := make(map[int64]bool, len(ids))
	for _, item := range current.Items {
		allowed[item.ID] = true
	}
	for index, id := range ids {
		if !allowed[id] {
			return service.ErrMonitorOrderChanged
		}
		delete(allowed, id)
		if _, err = tx.ExecContext(ctx, `UPDATE channel_monitors SET display_order=$2,updated_at=NOW() WHERE id=$1`, id, index*10); err != nil {
			return err
		}
	}
	return tx.Commit()
}
