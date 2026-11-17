package service

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

type ChannelMonitorOrderItem struct {
	ID              int64  `json:"id"`
	Name            string `json:"name"`
	Provider        string `json:"provider"`
	DisplayCategory string `json:"display_category"`
	DisplayOrder    int    `json:"display_order"`
	Enabled         bool   `json:"enabled"`
}
type ChannelMonitorOrder struct {
	Items   []ChannelMonitorOrderItem `json:"items"`
	Version string                    `json:"version"`
}
type ChannelMonitorOrderRepository interface {
	GetMonitorOrder(context.Context) (*ChannelMonitorOrder, error)
	SaveMonitorOrder(context.Context, []int64, string) error
}

var ErrMonitorOrderChanged = infraerrors.Conflict("MONITOR_ORDER_CHANGED", "monitor list or order changed; reload and try again")

func MonitorOrderVersion(items []ChannelMonitorOrderItem) string {
	keys := make([][2]int64, 0, len(items))
	for _, item := range items {
		keys = append(keys, [2]int64{item.ID, int64(item.DisplayOrder)})
	}
	data, _ := json.Marshal(keys)
	return fmt.Sprintf("%x", sha256.Sum256(data))
}
func (s *ChannelMonitorService) GetMonitorOrder(ctx context.Context) (*ChannelMonitorOrder, error) {
	repo, ok := s.repo.(ChannelMonitorOrderRepository)
	if !ok {
		return nil, fmt.Errorf("monitor ordering unavailable")
	}
	return repo.GetMonitorOrder(ctx)
}
func (s *ChannelMonitorService) SaveMonitorOrder(ctx context.Context, ids []int64, version string) error {
	if len(ids) == 0 || len(ids) > 10000 || len(version) != 64 {
		return infraerrors.BadRequest("INVALID_MONITOR_ORDER", "invalid monitor order")
	}
	seen := make(map[int64]bool, len(ids))
	for _, id := range ids {
		if id <= 0 || seen[id] {
			return infraerrors.BadRequest("INVALID_MONITOR_ORDER", "invalid or duplicate monitor id")
		}
		seen[id] = true
	}
	repo, ok := s.repo.(ChannelMonitorOrderRepository)
	if !ok {
		return fmt.Errorf("monitor ordering unavailable")
	}
	return repo.SaveMonitorOrder(ctx, ids, version)
}
