package service

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/stretchr/testify/require"
)

func TestVedioAccountStatsRejectsNegativePricesAsBadRequest(t *testing.T) {
	err := validateAccountStatsPricingRules([]AccountStatsPricingRule{{Pricing: []ChannelModelPricing{{
		Platform: PlatformVedio, Models: []string{"video-720p"}, BillingMode: BillingModePerRequest,
		MediaPrices: []VedioPrice{{Unit: "request", Price: -1}},
	}}}})
	require.Error(t, err)
	require.True(t, infraerrors.IsBadRequest(err))
}

func TestVedioSettlementUsesOriginalMediaPriceForAccountStats(t *testing.T) {
	s, task, _, billing, _, _ := vedioPipeline(t, "video")
	task.State = "settling"
	task.Duration = 5
	task.Resolution = "720p"
	task.Items = []VedioItem{{State: "completed"}}
	var err error
	task.Quote, err = QuoteVedio([]VedioPrice{{Unit: "second", Price: .9}}, "720p", 5, 1, false, "", 2)
	require.NoError(t, err)
	channel := &Channel{Status: StatusActive, AccountStatsPricingRules: []AccountStatsPricingRule{{
		GroupIDs: []int64{task.GroupID},
		Pricing: []ChannelModelPricing{{Platform: PlatformVedio, Models: []string{task.Model},
			MediaPrices: []VedioPrice{{Unit: "second", Price: .7}},
		}},
	}}}
	channels := &ChannelService{}
	channels.cache.Store(&channelCache{loadedAt: time.Now(), channelByGroupID: map[int64]*Channel{task.GroupID: channel}})
	s.resolver = NewModelPricingResolver(channels, nil)
	account := &Account{ID: task.AccountID, Type: AccountTypeAPIKey, RateMultiplier: float64Ptr(.8)}
	s.settle(context.Background(), task, account)
	require.Equal(t, "completed", task.State)
	require.Equal(t, 9.0, billing.cost)
	logs := s.usage.(*vedioUsage).logs
	require.Len(t, logs, 1)
	require.NotNil(t, logs[0].AccountStatsCost)
	require.InDelta(t, 3.5, *logs[0].AccountStatsCost, 1e-8)
	require.NotNil(t, logs[0].AccountRateMultiplier)
	require.Equal(t, .8, *logs[0].AccountRateMultiplier)
	public, err := json.Marshal(task.Public())
	require.NoError(t, err)
	require.NotContains(t, string(public), "AccountStats")
}

func TestVedioAccountStatsPricingUnitsAndSnapshots(t *testing.T) {
	tests := []struct {
		name                          string
		price                         VedioPrice
		success, total, input, output int
		want                          float64
	}{
		{"request partial", VedioPrice{Unit: "request", Price: 3}, 1, 2, 0, 0, 1.5},
		{"second partial", VedioPrice{Unit: "second", Price: .7}, 1, 2, 0, 0, 1.75},
		{"item partial", VedioPrice{Unit: "item", Price: .25}, 1, 2, 0, 0, .25},
		{"token beyond cost reservation", VedioPrice{Unit: "token", Price: 56, OutputPrice: 28, MaxCost: 1}, 1, 1, 100000, 200000, 11.2},
		{"free original price", VedioPrice{Unit: "request", Price: 0}, 1, 1, 0, 0, 0},
		{"all failed", VedioPrice{Unit: "request", Price: 3}, 0, 2, 0, 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, task, _, _, _, _ := vedioPipeline(t, "video")
			task.Duration, task.Resolution, task.Outputs = 5, "720p", 2
			channel := &Channel{Status: StatusActive, AccountStatsPricingRules: []AccountStatsPricingRule{
				{AccountIDs: []int64{999}, Pricing: []ChannelModelPricing{{Platform: PlatformVedio, Models: []string{task.Model}, MediaPrices: []VedioPrice{{Unit: "request", Price: 99}}}}},
				{GroupIDs: []int64{task.GroupID}, Pricing: []ChannelModelPricing{{Platform: PlatformVedio, Models: []string{task.Model}, MediaPrices: []VedioPrice{tt.price}}}},
			}}
			channels := &ChannelService{}
			channels.cache.Store(&channelCache{loadedAt: time.Now(), channelByGroupID: map[int64]*Channel{task.GroupID: channel}})
			s.resolver = NewModelPricingResolver(channels, nil)
			require.NoError(t, s.snapshotAccountStatsPricing(context.Background(), task, &Account{}))
			require.NotNil(t, task.AccountStatsQuote)
			cost, err := task.AccountStatsQuote.settlementCost(tt.success, tt.total, tt.input, tt.output)
			require.NoError(t, err)
			require.InDelta(t, tt.want, cost, 1e-8)
			data, err := json.Marshal(task)
			require.NoError(t, err)
			var restored VedioTask
			require.NoError(t, json.Unmarshal(data, &restored))
			channel.AccountStatsPricingRules = nil
			require.NoError(t, s.snapshotAccountStatsPricing(context.Background(), &restored, &Account{RateMultiplier: float64Ptr(9)}))
			require.Equal(t, task.AccountStatsQuote, restored.AccountStatsQuote)
			require.Equal(t, 1.0, *restored.AccountRateMultiplier)
		})
	}
}

func TestVedioAccountStatsSpecificationAndFallback(t *testing.T) {
	s, task, _, _, _, _ := vedioPipeline(t, "video")
	task.Duration, task.Resolution = 5, "720p"
	task.Body["reference_videos"] = json.RawMessage(`["https://example.com/ref.mp4"]`)
	task.Body["mv"] = json.RawMessage(`"v1"`)
	channel := &Channel{Status: StatusActive, ApplyPricingToAccountStats: true, AccountStatsPricingRules: []AccountStatsPricingRule{{
		AccountIDs: []int64{task.AccountID}, Pricing: []ChannelModelPricing{{Platform: PlatformVedio, Models: []string{"video-*"}, MediaPrices: []VedioPrice{
			{Unit: "second", Price: .1, Resolution: "480p"},
			{Unit: "second", Price: .7, Resolution: "720p", ReferenceVideo: boolPtr(true), Version: "v1"},
		}}},
	}}}
	channels := &ChannelService{}
	channels.cache.Store(&channelCache{loadedAt: time.Now(), channelByGroupID: map[int64]*Channel{task.GroupID: channel}})
	s.resolver = NewModelPricingResolver(channels, nil)
	require.NoError(t, s.snapshotAccountStatsPricing(context.Background(), task, &Account{}))
	require.Equal(t, 3.5, task.AccountStatsQuote.Amount)

	// Matching rules with missing specifications fail before billing side effects.
	task.AccountStatsPricingResolved = false
	task.Resolution = "1080p"
	s.settle(context.Background(), task, &Account{})
	require.Zero(t, s.billing.(*vedioBilling).captures)
	require.False(t, task.AccountStatsPricingResolved)

	channel.AccountStatsPricingRules = nil
	task.Resolution = "720p"
	task.Quote.Multiplier = 2
	task.Quote.Amount *= 2
	require.NoError(t, s.snapshotAccountStatsPricing(context.Background(), task, &Account{}))
	require.Equal(t, 1.0, task.AccountStatsQuote.Multiplier)
	require.Equal(t, .25, task.AccountStatsQuote.Amount)
}

func TestVedioAccountStatsSnapshotSurvivesBillingRetry(t *testing.T) {
	s, task, _, billing, store, _ := vedioPipeline(t, "video")
	task.State = "settling"
	task.Items = []VedioItem{{State: "completed"}}
	channel := &Channel{Status: StatusActive, ApplyPricingToAccountStats: true}
	channels := &ChannelService{}
	channels.cache.Store(&channelCache{loadedAt: time.Now(), channelByGroupID: map[int64]*Channel{task.GroupID: channel}})
	s.resolver = NewModelPricingResolver(channels, nil)
	billing.failCapture = true
	s.settle(context.Background(), task, &Account{ID: task.AccountID})
	require.True(t, store.saved.AccountStatsPricingResolved)
	channel.ApplyPricingToAccountStats = false
	s.process(context.Background(), store.saved)
	require.Equal(t, "completed", store.saved.State)
	require.Len(t, s.usage.(*vedioUsage).logs, 1)
	require.Equal(t, .25, *s.usage.(*vedioUsage).logs[0].AccountStatsCost)
}
