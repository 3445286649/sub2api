package service

import (
	"fmt"
	"math"

	"github.com/Wei-Shaw/sub2api/internal/domain"
)

const (
	DeepSeekToolRateGroup       = "group"
	DeepSeekToolRateFixed       = "fixed"
	DeepSeekToolRateIndependent = "independent"
)

func NormalizeDeepSeekToolPricing(pricing map[string]domain.DeepSeekToolPricing) (map[string]domain.DeepSeekToolPricing, error) {
	if len(pricing) == 0 {
		return nil, nil
	}
	pricing = CloneDeepSeekToolPricing(pricing)
	result := make(map[string]domain.DeepSeekToolPricing, len(pricing))
	for tool, entry := range pricing {
		if tool != string(DeepSeekToolSearch) && tool != string(DeepSeekToolFetch) && !IsDeepSeekMediaTool(DeepSeekTool(tool)) {
			return nil, fmt.Errorf("unsupported DeepSeek tool pricing key %q", tool)
		}
		if entry.Mode != DeepSeekToolRateGroup && entry.Mode != DeepSeekToolRateFixed && entry.Mode != DeepSeekToolRateIndependent {
			return nil, fmt.Errorf("invalid DeepSeek %s pricing mode", tool)
		}
		pricePointer := deepSeekToolPrice(DeepSeekTool(tool), entry)
		if pricePointer == nil || math.IsNaN(*pricePointer) || math.IsInf(*pricePointer, 0) || *pricePointer < 0 || *pricePointer > 1e6 {
			return nil, fmt.Errorf("DeepSeek %s unit price must be between 0 and 1000000", tool)
		}
		if entry.Mode == DeepSeekToolRateIndependent && (entry.RateMultiplier == nil || math.IsNaN(*entry.RateMultiplier) || math.IsInf(*entry.RateMultiplier, 0) || *entry.RateMultiplier <= 0 || *entry.RateMultiplier > 1e6) {
			return nil, fmt.Errorf("DeepSeek %s rate_multiplier must be between 0 and 1000000", tool)
		}
		if entry.Mode == DeepSeekToolRateIndependent {
			rate := *entry.RateMultiplier
			entry.RateMultiplier = &rate
		} else {
			entry.RateMultiplier = nil
		}
		result[tool] = entry
	}
	return result, nil
}

func CloneDeepSeekToolPricing(pricing map[string]domain.DeepSeekToolPricing) map[string]domain.DeepSeekToolPricing {
	if len(pricing) == 0 {
		return nil
	}
	result := make(map[string]domain.DeepSeekToolPricing, len(pricing))
	for tool, entry := range pricing {
		for _, price := range []**float64{&entry.PricePerCall, &entry.PricePerHour, &entry.PricePerMillionChars, &entry.PricePerThousandPages} {
			if *price != nil {
				value := **price
				*price = &value
			}
		}
		if entry.RateMultiplier != nil {
			rate := *entry.RateMultiplier
			entry.RateMultiplier = &rate
		}
		result[tool] = entry
	}
	return result
}

func deepSeekToolPrice(tool DeepSeekTool, entry domain.DeepSeekToolPricing) *float64 {
	switch tool {
	case DeepSeekToolASR:
		return entry.PricePerHour
	case DeepSeekToolTTS:
		return entry.PricePerMillionChars
	case DeepSeekToolOCR:
		return entry.PricePerThousandPages
	default:
		return entry.PricePerCall
	}
}

func deepSeekMediaBillingTerms(apiKey *APIKey, tool DeepSeekTool, groupRate float64) (float64, float64, error) {
	if apiKey == nil || apiKey.Group == nil || apiKey.Group.Platform != PlatformDeepseek {
		return 0, 0, fmt.Errorf("DeepSeek group is required")
	}
	entry, ok := apiKey.Group.DeepSeekToolPricing[string(tool)]
	price := deepSeekToolPrice(tool, entry)
	if !ok || price == nil || math.IsNaN(*price) || math.IsInf(*price, 0) || *price < 0 {
		return 0, 0, fmt.Errorf("DeepSeek %s pricing is not configured", tool)
	}
	rate := groupRate
	switch entry.Mode {
	case DeepSeekToolRateGroup:
	case DeepSeekToolRateFixed:
		rate = 1
	case DeepSeekToolRateIndependent:
		if entry.RateMultiplier == nil {
			return 0, 0, fmt.Errorf("DeepSeek tool multiplier is missing")
		}
		rate = *entry.RateMultiplier
	default:
		return 0, 0, fmt.Errorf("invalid DeepSeek tool pricing mode")
	}
	if math.IsNaN(rate) || math.IsInf(rate, 0) || rate < 0 {
		return 0, 0, fmt.Errorf("invalid DeepSeek tool multiplier")
	}
	divisor := float64(1000)
	if tool == DeepSeekToolASR {
		divisor = 3600
	}
	if tool == DeepSeekToolTTS {
		divisor = 1_000_000
	}
	return *price / divisor, rate, nil
}

func deepSeekMediaCost(apiKey *APIKey, usage *DeepSeekToolUsage, groupRate float64) (*CostBreakdown, error) {
	price, rate, err := deepSeekMediaBillingTerms(apiKey, usage.Tool, groupRate)
	if err != nil {
		return nil, err
	}
	if usage.Quantity < 0 {
		return nil, fmt.Errorf("invalid DeepSeek tool quantity")
	}
	usage.PricePerUnit = price
	usage.RateMultiplier = rate
	total := float64(usage.Quantity) * price
	return &CostBreakdown{TotalCost: total, ActualCost: total * rate, BillingMode: string(BillingModePerRequest)}, nil
}

// ValidateDeepSeekMediaPricing prevents enabling a metered tool without a price.
func ValidateDeepSeekMediaPricing(group *Group) error {
	if group == nil || group.Platform != PlatformDeepseek {
		return nil
	}
	for tool, enabled := range map[DeepSeekTool]bool{DeepSeekToolASR: group.AllowDeepSeekASR, DeepSeekToolTTS: group.AllowDeepSeekTTS, DeepSeekToolOCR: group.AllowDeepSeekOCR} {
		if enabled {
			if _, _, err := deepSeekMediaBillingTerms(&APIKey{Group: group}, tool, group.RateMultiplier); err != nil {
				return err
			}
		}
	}
	return nil
}

func webSearchBillingTerms(apiKey *APIKey, model string, groupRate float64) (*float64, float64) {
	price := webSearchPricePerCallFromAPIKey(apiKey)
	if apiKey == nil || apiKey.Group == nil || apiKey.Group.Platform != PlatformDeepseek {
		return price, groupRate
	}
	var tool string
	switch model {
	case "deepseek-tool-search":
		tool = string(DeepSeekToolSearch)
	case "deepseek-tool-fetch":
		tool = string(DeepSeekToolFetch)
	default:
		return price, groupRate
	}
	entry, ok := apiKey.Group.DeepSeekToolPricing[tool]
	if !ok || entry.PricePerCall == nil {
		return price, groupRate
	}
	switch entry.Mode {
	case DeepSeekToolRateGroup:
		return entry.PricePerCall, groupRate
	case DeepSeekToolRateFixed:
		return entry.PricePerCall, 1
	case DeepSeekToolRateIndependent:
		if entry.RateMultiplier != nil {
			return entry.PricePerCall, *entry.RateMultiplier
		}
	}
	return price, groupRate
}
