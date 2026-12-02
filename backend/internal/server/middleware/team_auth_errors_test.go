package middleware

import (
	"encoding/json"
	"errors"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTeamAuthErrorProtocols(t *testing.T) {
	for _, path := range []string{"/v1/chat/completions", "/v1/messages", "/v1beta/models/test:generateContent"} {
		for _, lang := range []string{"en", "zh-CN"} {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest("POST", path, nil)
			c.Request.Header.Set("Accept-Language", lang)
			abortTeamError(c, service.ErrTeamInsufficientBalance)
			require.Equal(t, 403, w.Code)
			require.True(t, c.IsAborted())
			var response map[string]any
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &response))
			detail, ok := response["error"].(map[string]any)
			require.True(t, ok)
			if lang == "en" {
				require.Contains(t, detail["message"], "Insufficient available team balance")
			} else {
				require.Contains(t, detail["message"], "团队可用余额不足")
			}
			if strings.Contains(path, "messages") {
				require.Equal(t, "error", response["type"])
				require.Equal(t, "permission_error", detail["type"])
			}
			if strings.Contains(path, "v1beta") {
				require.Equal(t, float64(403), detail["code"])
			} else {
				require.Equal(t, "TEAM_INSUFFICIENT_BALANCE", detail["code"])
			}
		}
	}
}

func TestTeamAuthInfrastructureFailureIs503(t *testing.T) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("POST", "/v1/responses", nil)
	abortTeamError(c, service.NormalizeTeamBillingError(errors.New("private SQL failure")))
	require.Equal(t, 503, w.Code)
	require.NotContains(t, w.Body.String(), "private SQL")
}
