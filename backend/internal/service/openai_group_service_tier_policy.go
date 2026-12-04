package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

const (
	OpenAIServiceTierPolicyUpstreamDefault = "upstream_default"
	OpenAIServiceTierPolicyStandard        = "standard"
)

func normalizeOpenAIServiceTierPolicy(value string) (string, error) {
	value = strings.TrimSpace(value)
	switch value {
	case "", OpenAIServiceTierPolicyUpstreamDefault, OpenAIServiceTierPolicyStandard:
		return value, nil
	default:
		return "", infraerrors.BadRequest("INVALID_OPENAI_SERVICE_TIER_POLICY", "invalid OpenAI service tier policy")
	}
}

func validateGroupOpenAIServiceTierPolicy(group *Group) error {
	if group.OpenAIServiceTierPolicy == "" {
		return nil
	}
	if group.ForceOpenAIFast || group.ForceOpenAIUltrafast || group.FreeOpenAIFast {
		return infraerrors.BadRequest("CONFLICTING_OPENAI_SERVICE_TIER_POLICY", "上游默认/固定标准与强制 Fast、强制 Ultrafast、免费加速计费不能同时启用")
	}
	// Disabled historical accelerated model selections are inert. Standard
	// selections remain active in legacy mode and conflict with omission.
	if group.OpenAIServiceTierPolicy == OpenAIServiceTierPolicyUpstreamDefault {
		for _, tier := range group.OpenAIModelTiers {
			if tier == "default" {
				return infraerrors.BadRequest("CONFLICTING_OPENAI_SERVICE_TIER_POLICY", "上游默认与按模型固定标准档不能同时启用，请先清除该模型档位")
			}
		}
	}
	return nil
}

func openAIGroupServiceTierPolicy(ctx context.Context, account *Account) string {
	if ctx == nil || account == nil || !account.IsOpenAI() {
		return ""
	}
	group, _ := ctx.Value(ctxkey.Group).(*Group)
	if !IsGroupContextValid(group) || !groupSupportsOpenAIFast(group.Platform) {
		return ""
	}
	if snapshot, _ := ctx.Value(openAIGroupTierSnapshotKey{}).(*openAIGroupTierSnapshot); snapshot != nil && snapshot.GroupID == group.ID {
		return snapshot.Policy
	}
	return group.OpenAIServiceTierPolicy
}

// Explicit group policies apply after protocol conversion. Check both the
// client's original selection and the intended outbound tier, so removing a
// field cannot bypass a global block or silently undo a global forced tier.
func (s *OpenAIGatewayService) applyExplicitOpenAIServiceTierPolicy(ctx context.Context, account *Account, model string, body []byte) ([]byte, bool, error) {
	policy := openAIGroupServiceTierPolicy(ctx, account)
	if policy == "" {
		return body, false, nil
	}
	if _, err := normalizeOpenAIServiceTierPolicy(policy); err != nil {
		return body, true, err
	}
	clientTier, err := ValidateOpenAIServiceTierField(body)
	if err != nil {
		return body, true, err
	}
	if snapshot, _ := ctx.Value(openAIGroupTierSnapshotKey{}).(*openAIGroupTierSnapshot); snapshot != nil && snapshot.ClientTierPresent != nil {
		if snapshot.ClientTierError != nil {
			return body, true, snapshot.ClientTierError
		}
		clientTier = normalizedOpenAIServiceTierValue(snapshot.ClientTier)
	}
	if clientTier == "" {
		clientTier = OpenAIFastTierMissing
	}
	outboundTier := "default"
	if policy == OpenAIServiceTierPolicyUpstreamDefault {
		outboundTier = OpenAIFastTierMissing
	}
	currentTier, _ := ValidateOpenAIServiceTierField(body)
	if currentTier == "" {
		currentTier = OpenAIFastTierMissing
	}
	for _, tier := range []string{clientTier, currentTier, outboundTier} {
		action, message := s.evaluateOpenAIFastPolicy(ctx, account, model, tier)
		if action == BetaPolicyActionBlock || action == OpenAIFastPolicyActionForcePriority || (policy == OpenAIServiceTierPolicyStandard && action == BetaPolicyActionFilter) {
			if message == "" {
				message = fmt.Sprintf("Group service tier policy %s conflicts with OpenAI policy action %s for model %s", policy, action, model)
			}
			return body, true, &OpenAIFastBlockedError{Message: message}
		}
	}
	if policy == OpenAIServiceTierPolicyUpstreamDefault {
		updated, err := sjson.DeleteBytes(body, "service_tier")
		return updated, true, err
	}
	updated, err := sjson.SetBytes(body, "service_tier", "default")
	return updated, true, err
}

// Store only the validated scalar tier, never the request body or credentials.
func captureOpenAIClientTier(snapshot *openAIGroupTierSnapshot, body []byte) {
	if snapshot == nil || snapshot.ClientTierPresent != nil || len(body) == 0 {
		return
	}
	field := gjson.GetBytes(body, "service_tier")
	present := field.Exists()
	snapshot.ClientTierPresent = &present
	_, snapshot.ClientTierError = ValidateOpenAIServiceTierField(body)
	if snapshot.ClientTierError == nil && field.Type == gjson.String {
		snapshot.ClientTier = strings.TrimSpace(field.String())
	}
}
