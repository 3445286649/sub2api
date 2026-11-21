package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// Snapshot private cost pricing at admission so edits cannot change a retry's cost.
// Older tasks acquire the snapshot before their first settlement attempt.
func (s *VedioService) snapshotAccountStatsPricing(ctx context.Context, task *VedioTask, account *Account) error {
	if task.AccountStatsPricingResolved {
		return nil
	}
	var prices []VedioPrice
	if s.resolver != nil && s.resolver.channelService != nil {
		channel, err := s.resolver.channelService.GetChannelForGroup(ctx, task.GroupID)
		if err != nil {
			return fmt.Errorf("load media account statistics pricing: %w", err)
		}
		if channel != nil {
			for _, rule := range channel.AccountStatsPricingRules {
				if !matchAccountStatsRule(&rule, task.AccountID, task.GroupID) {
					continue
				}
				pricing := findPricingForModel(rule.Pricing, PlatformVedio, strings.ToLower(task.Model))
				if pricing != nil {
					prices = pricing.MediaPrices
					break
				}
			}
			if len(prices) == 0 && channel.ApplyPricingToAccountStats {
				prices = []VedioPrice{task.Quote.Tariff}
			}
		}
	}
	if len(prices) > 0 {
		var videos []string
		var version string
		_ = json.Unmarshal(task.Body["reference_videos"], &videos)
		_ = json.Unmarshal(task.Body["mv"], &version)
		quote, err := QuoteVedio(prices, task.Resolution, task.Duration, max(task.Outputs, 1), len(videos) > 0, version, 1)
		if err != nil {
			return fmt.Errorf("quote media account statistics pricing: %w", err)
		}
		task.AccountStatsQuote = &quote
	}
	multiplier := account.BillingRateMultiplier()
	task.AccountRateMultiplier = &multiplier
	task.AccountStatsPricingResolved = true
	return nil
}
