package service

import (
	"strings"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"golang.org/x/text/language"
)

type teamClientError struct {
	status int
	en, zh string
}

var teamClientErrors = map[string]teamClientError{
	"TEAM_INSUFFICIENT_BALANCE":       {403, "Insufficient available team balance. Contact your team administrator to add funds.", "团队可用余额不足，请联系团队管理员转入余额。"},
	"TEAM_MEMBER_QUOTA_EXCEEDED":      {403, "Your team member quota is exhausted. Contact your team administrator.", "你的团队成员额度已用完，请联系团队管理员调整额度。"},
	"TEAM_DAILY_BUDGET_EXCEEDED":      {403, "The team 24-hour budget is exhausted. Wait for reset or contact your team administrator.", "团队 24 小时预算已用完，请等待重置或联系团队管理员。"},
	"TEAM_MONTHLY_BUDGET_EXCEEDED":    {403, "The team 30-day budget is exhausted. Wait for reset or contact your team administrator.", "团队 30 天预算已用完，请等待重置或联系团队管理员。"},
	"TEAM_DISABLED":                   {403, "This team is disabled. Contact your team administrator.", "团队已停用，请联系团队管理员。"},
	"TEAMS_DISABLED":                  {403, "Team collaboration is currently disabled.", "团队协作功能暂未开放。"},
	"TEAM_NOT_MEMBER":                 {403, "You are no longer an active member of this team.", "你已不是此团队的有效成员，无法使用团队密钥。"},
	"TEAM_FORBIDDEN":                  {403, "You do not have permission to perform this team operation.", "你没有执行此团队操作的权限。"},
	"TEAM_SERVICE_UNAVAILABLE":        {503, "Team billing is temporarily unavailable. Please retry later.", "团队计费服务暂时不可用，请稍后重试。"},
	"TEAM_SIMPLE_MODE_UNSUPPORTED":    {403, "Teams require standard billing mode.", "团队协作需要标准计费模式。"},
	"TEAM_SUBSCRIPTION_NOT_SUPPORTED": {403, "Team keys require a standard billing group.", "团队密钥仅支持普通计费分组。"},
	"API_KEY_DISABLED":                {401, "This API key is disabled.", "此 API 密钥已停用。"},
	"INVALID_API_KEY":                 {401, "Invalid API key.", "API 密钥无效。"},
	"API_KEY_NOT_FOUND":               {401, "Invalid API key.", "API 密钥无效。"},
	"API_KEY_EXPIRED":                 {403, "This API key has expired. Create a new key or extend its validity.", "此 API 密钥已过期，请创建新密钥或延长有效期。"},
	"API_KEY_QUOTA_EXHAUSTED":         {429, "This API key quota is exhausted. Contact your team administrator.", "此 API 密钥额度已用完，请联系团队管理员。"},
	"API_KEY_RATE_5H_EXCEEDED":        {429, "This API key 5-hour spending limit is exhausted.", "此 API 密钥的 5 小时消费限额已用完。"},
	"API_KEY_RATE_1D_EXCEEDED":        {429, "This API key 24-hour spending limit is exhausted.", "此 API 密钥的 24 小时消费限额已用完。"},
	"API_KEY_RATE_7D_EXCEEDED":        {429, "This API key 7-day spending limit is exhausted.", "此 API 密钥的 7 天消费限额已用完。"},
	"BILLING_SERVICE_ERROR":           {503, "Team billing is temporarily unavailable. Please retry later.", "团队计费服务暂时不可用，请稍后重试。"},
}

// NormalizeTeamBillingError preserves expected rejections while hiding infrastructure details.
func NormalizeTeamBillingError(err error) error {
	if err == nil {
		return nil
	}
	if _, ok := teamClientErrors[infraerrors.Reason(err)]; ok {
		return err
	}
	if infraerrors.Code(err) < 500 || strings.HasPrefix(infraerrors.Reason(err), "TEAM_") {
		return err
	}
	return ErrTeamServiceUnavailable.WithCause(err)
}

// TeamErrorDetails never includes balances, SQL, or another member's information.
// The first supported Accept-Language preference wins; unspecified clients receive English.
func TeamErrorDetails(err error, acceptLanguage string) (status int, code, message string, ok bool) {
	code = infraerrors.Reason(err)
	detail, ok := teamClientErrors[code]
	if !ok {
		return 0, "", "", false
	}
	message = detail.en
	tags, _, _ := language.ParseAcceptLanguage(acceptLanguage)
	for _, tag := range tags {
		base, _ := tag.Base()
		if base.String() == "zh" {
			message = detail.zh
			break
		}
		if base.String() == "en" {
			break
		}
	}
	return detail.status, code, message, true
}
