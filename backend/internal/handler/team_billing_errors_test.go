package handler

import (
	"errors"
	"net/http/httptest"
	"testing"
	"unicode/utf8"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/coder/websocket"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestTeamBillingErrorDetailsLanguage(t *testing.T) {
	for _, tc := range []struct {
		err          error
		status       int
		code, zh, en string
	}{
		{service.ErrTeamInsufficientBalance, 403, "TEAM_INSUFFICIENT_BALANCE", "团队可用余额不足", "Insufficient available team balance"},
		{service.ErrTeamMemberQuotaExceeded, 403, "TEAM_MEMBER_QUOTA_EXCEEDED", "团队成员额度", "team member quota"},
		{service.ErrTeamDailyBudgetExceeded, 403, "TEAM_DAILY_BUDGET_EXCEEDED", "24 小时预算", "24-hour budget"},
		{service.ErrTeamMonthlyBudgetExceeded, 403, "TEAM_MONTHLY_BUDGET_EXCEEDED", "30 天预算", "30-day budget"},
		{service.ErrTeamServiceUnavailable, 503, "TEAM_SERVICE_UNAVAILABLE", "暂时不可用", "temporarily unavailable"},
	} {
		for _, lang := range []string{"zh", "en"} {
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest("POST", "/v1/responses", nil)
			c.Request.Header.Set("Accept-Language", lang)
			status, code, message, _ := billingErrorDetailsForRequest(c, tc.err)
			require.Equal(t, tc.status, status)
			require.Equal(t, tc.code, code)
			if lang == "zh" {
				require.Contains(t, message, tc.zh)
			} else {
				require.Contains(t, message, tc.en)
			}
		}
	}
}

func TestTeamWSBillingCloseReason(t *testing.T) {
	for _, lang := range []string{"zh", "en"} {
		for _, original := range []error{service.ErrTeamInsufficientBalance, service.ErrTeamMemberQuotaExceeded, service.ErrAPIKeyExpired, service.ErrAPIKeyQuotaExhausted, errors.New("private database details")} {
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest("GET", "/v1/responses", nil)
			c.Request.Header.Set("Accept-Language", lang)
			err := teamWSBillingError(c, original)
			var closeErr *service.OpenAIWSClientCloseError
			require.ErrorAs(t, err, &closeErr)
			require.LessOrEqual(t, len(closeErr.Reason()), 123)
			require.True(t, utf8.ValidString(closeErr.Reason()))
			require.NotContains(t, closeErr.Reason(), "private database")
			if original == service.ErrTeamInsufficientBalance {
				require.Contains(t, closeErr.Reason(), "TEAM_INSUFFICIENT_BALANCE")
				require.Equal(t, websocket.StatusPolicyViolation, closeErr.StatusCode())
			}
		}
	}
}
