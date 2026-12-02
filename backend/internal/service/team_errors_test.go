package service

import (
	"errors"
	"fmt"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestTeamErrorDetailsLanguageAndSafety(t *testing.T) {
	for _, tc := range []struct {
		language string
		chinese  bool
	}{
		{"", false}, {"en-US,en;q=0.9,zh;q=0.8", false}, {"zh-CN,zh;q=0.9,en;q=0.8", true}, {"fr,zh;q=0.8", true}, {"en;q=0,zh;q=0.8", true},
	} {
		status, code, message, ok := TeamErrorDetails(fmt.Errorf("wrapped: %w", ErrTeamInsufficientBalance), tc.language)
		require.True(t, ok)
		require.Equal(t, 403, status)
		require.Equal(t, "TEAM_INSUFFICIENT_BALANCE", code)
		if tc.chinese {
			require.Contains(t, message, "团队可用余额不足")
		} else {
			require.Contains(t, message, "Insufficient available team balance")
		}
	}
	raw := errors.New("SQL password private database detail")
	normalized := NormalizeTeamBillingError(raw)
	require.ErrorIs(t, normalized, raw)
	status, _, message, ok := TeamErrorDetails(normalized, "")
	require.True(t, ok)
	require.Equal(t, 503, status)
	require.NotContains(t, message, "SQL")
	require.NotContains(t, message, "password")
	for _, err := range []error{ErrTeamInsufficientBalance, ErrTeamMemberQuotaExceeded, ErrTeamDailyBudgetExceeded, ErrAPIKeyExpired, ErrAPIKeyQuotaExhausted, ErrAPIKeyRateLimit5hExceeded} {
		require.ErrorIs(t, NormalizeTeamBillingError(err), err)
	}
	require.Equal(t, "TEAM_SERVICE_UNAVAILABLE", infraerrors.Reason(normalized))
}
