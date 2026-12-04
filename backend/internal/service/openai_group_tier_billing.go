package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
)

// ServiceTierDetails is an immutable receipt of this request's tier decision.
// Nil on historical rows: never infer their customer tier from today's group.
type ServiceTierDetails struct {
	ClientTier             string                    `json:"client_tier,omitempty"`
	ClientTierPresent      *bool                     `json:"client_tier_present,omitempty"`
	OutboundTierPresent    *bool                     `json:"outbound_tier_present,omitempty"`
	Policy                 string                    `json:"policy,omitempty"`
	PolicyVersion          int                       `json:"policy_version,omitempty"`
	UsageAccelerationBadge string                    `json:"usage_acceleration_badge,omitempty"`
	GroupTier              string                    `json:"group_tier,omitempty"`
	RequestedTier          string                    `json:"requested_tier,omitempty"`
	UpstreamTier           string                    `json:"upstream_tier,omitempty"`
	BillingTier            string                    `json:"billing_tier"`
	Source                 string                    `json:"source"`
	CustomerCosts          *ServiceTierCustomerCosts `json:"customer_costs,omitempty"`
}

type openAIGroupTierSnapshot struct {
	Policy                 string
	ClientTier             string
	ClientTierPresent      *bool
	ClientTierError        error
	UsageAccelerationBadge string
	GroupID                int64
	Tier                   string
	Source                 string
	FreeFast               bool
	Multiplier             float64
}

type openAIGroupTierSnapshotKey struct{}

// The public model selects the local price rule; the resolved upstream model
// decides whether that request can actually use Ultrafast. Do not map twice.
func freezeOpenAIGroupTierForRequest(ctx context.Context, account *Account, requestedModel, upstreamModel string) (context.Context, *openAIGroupTierSnapshot) {
	if ctx != nil && openAIGroupRequestedModel(ctx, "") == "" {
		ctx = context.WithValue(ctx, ctxkey.RequestedPublicModel, requestedModel)
	}
	return freezeOpenAIGroupTier(ctx, account, upstreamModel)
}

func openAIGroupRequestedModel(ctx context.Context, fallback string) string {
	if model, _ := ctx.Value(ctxkey.RequestedPublicModel).(string); model != "" {
		return model
	}
	if model, _ := ctx.Value(ctxkey.Model).(string); model != "" {
		return model
	}
	return fallback
}

func freezeOpenAIGroupTier(ctx context.Context, account *Account, model string) (context.Context, *openAIGroupTierSnapshot) {
	if ctx == nil || account == nil || !account.IsOpenAI() {
		return ctx, nil
	}
	group, _ := ctx.Value(ctxkey.Group).(*Group)
	if !IsGroupContextValid(group) || !groupSupportsOpenAIFast(group.Platform) {
		return ctx, nil
	}
	// Each forward attempt / WS turn gets its own scalar snapshot, including
	// the no-override case. Never retain the mutable per-model map for billing.
	tier := openAIGroupForcedTier(ctx, account, model)
	snapshot := &openAIGroupTierSnapshot{Policy: openAIGroupServiceTierPolicy(ctx, account), GroupID: group.ID, UsageAccelerationBadge: group.UsageAccelerationBadge, Tier: tier, FreeFast: group.FreeOpenAIFast, Source: "existing_policy"}
	if tier != "" {
		snapshot.Source = "group_default"
		if tier == "default" && group.UsageAccelerationBadge != "" {
			snapshot.Source = "group_display_standard"
		}
		requestedModel := openAIGroupRequestedModel(ctx, model)
		if group.OpenAIModelTiers[requestedModel] == tier {
			snapshot.Source = "group_model"
			if tier == OpenAIFastTierPriority || tier == OpenAIFastTierUltrafast {
				snapshot.Multiplier = group.OpenAIModelTierMultipliers[requestedModel]
			}
		}
	}
	if snapshot.Policy != "" {
		snapshot.Tier = "default" // Internal customer billing tier; omission is decided separately.
		snapshot.FreeFast = false
		snapshot.Multiplier = 0
		snapshot.Source = "group_" + snapshot.Policy
	}
	return context.WithValue(ctx, openAIGroupTierSnapshotKey{}, snapshot), snapshot
}

func stampOpenAIGroupTier(result *OpenAIForwardResult, snapshot *openAIGroupTierSnapshot) {
	if result != nil && result.groupTierSnapshot == nil {
		result.groupTierSnapshot = snapshot
	}
}

func customerServiceTier(tier string) string {
	switch normalizeBillingServiceTier(tier) {
	case "priority", "fast":
		return "priority"
	case "ultrafast":
		return "ultrafast"
	case "flex":
		return "flex"
	default:
		return "standard"
	}
}

func resolveOpenAIRecordServiceTier(apiKey *APIKey, account *Account, result *OpenAIForwardResult, requestedModel string) (*ServiceTierDetails, bool, error) {
	snapshot := result.groupTierSnapshot
	if snapshot == nil && apiKey != nil && apiKey.Group != nil {
		// Non-forwarding internal callers and legacy fixtures use their supplied
		// authenticated group. Normal HTTP/WS forwarding freezes before sending.
		ctx := context.WithValue(context.Background(), ctxkey.Group, apiKey.Group)
		if requestedModel == "" {
			requestedModel = result.Model
		}
		upstreamModel := result.UpstreamModel
		if upstreamModel == "" {
			_, upstreamModel = resolveOpenAIForwardMappedModels(account, requestedModel, false)
		}
		_, snapshot = freezeOpenAIGroupTierForRequest(ctx, account, requestedModel, upstreamModel)
		result.groupTierSnapshot = snapshot
	}
	if snapshot != nil && (apiKey == nil || apiKey.GroupID == nil || apiKey.Group == nil || apiKey.Group.ID != snapshot.GroupID || *apiKey.GroupID != snapshot.GroupID) {
		return nil, false, fmt.Errorf("OpenAI billing group does not match request tier snapshot")
	}
	details := &ServiceTierDetails{RequestedTier: optionalStringValue(result.ServiceTier), UpstreamTier: result.UpstreamResponseServiceTier, Source: "existing_policy"}
	if snapshot != nil && snapshot.Tier != "" {
		details.GroupTier, details.Source = snapshot.Tier, snapshot.Source
		tier := snapshot.Tier
		result.ServiceTier = &tier
	} else {
		logServiceTierBillingDowngrade("service.openai_gateway", account, result.RequestID, ApplyOpenAIServiceTierBillingResolution(account, result))
	}
	if snapshot != nil {
		details.ClientTier = snapshot.ClientTier
		details.ClientTierPresent = snapshot.ClientTierPresent
		if snapshot.Policy != "" {
			present := details.RequestedTier != ""
			details.OutboundTierPresent = &present
			details.Policy = snapshot.Policy
			details.PolicyVersion = 1
		}
		details.UsageAccelerationBadge = snapshot.UsageAccelerationBadge
	}
	details.BillingTier = customerServiceTier(optionalStringValue(result.ServiceTier))
	free := groupBillsOpenAIFastAtStandard(apiKey, account, optionalStringValue(result.ServiceTier))
	if snapshot != nil {
		free = snapshot.FreeFast && (details.BillingTier == "priority" || details.BillingTier == "ultrafast")
	}
	return details, free, nil
}

func openAIGroupTierPolicyConflict(ctx context.Context, account *Account, model, action string) string {
	policy := openAIGroupServiceTierPolicy(ctx, account)
	if policy == OpenAIServiceTierPolicyUpstreamDefault {
		if action == OpenAIFastPolicyActionForcePriority {
			return "Group upstream_default service tier policy conflicts with force_priority"
		}
		return ""
	}
	tier := openAIGroupForcedTier(ctx, account, model)
	if tier != "" && (action == BetaPolicyActionFilter || (action == OpenAIFastPolicyActionForcePriority && tier != OpenAIFastTierPriority)) {
		return fmt.Sprintf("Group service_tier=%s conflicts with the OpenAI service tier policy (%s) for model %s; update the group or policy before retrying", tier, action, strings.TrimSpace(model))
	}
	return ""
}

func openAIWSTierPolicyContext(ctx context.Context, hooks *OpenAIWSIngressHooks, turn int, model string) context.Context {
	if hooks != nil && hooks.TierPolicyGroup != nil {
		group := hooks.TierPolicyGroup(turn)
		current, _ := ctx.Value(ctxkey.Group).(*Group)
		if IsGroupContextValid(group) && current != nil && group.ID == current.ID {
			ctx = context.WithValue(ctx, ctxkey.Group, group)
		}
	}
	return context.WithValue(ctx, ctxkey.RequestedPublicModel, model)
}

// Only populated when the customer's price basis differs from the cost basis.
type ServiceTierCustomerCosts struct {
	InputCost         float64 `json:"input_cost"`
	OutputCost        float64 `json:"output_cost"`
	CacheCreationCost float64 `json:"cache_creation_cost"`
	CacheReadCost     float64 `json:"cache_read_cost"`
	TotalCost         float64 `json:"total_cost"`
}
