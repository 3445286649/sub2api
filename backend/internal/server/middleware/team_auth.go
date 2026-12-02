package middleware

import (
	"github.com/Wei-Shaw/sub2api/internal/config"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/googleapi"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"log/slog"
	"net/http"
	"strings"
)

func prepareTeamRequest(c *gin.Context, keys *service.APIKeyService, key *service.APIKey, cfg *config.Config) bool {
	if key == nil || key.TeamID == nil {
		return true
	}
	if cfg != nil && cfg.RunMode == config.RunModeSimple {
		abortTeamError(c, infraerrors.Forbidden("TEAM_SIMPLE_MODE_UNSUPPORTED", "Teams require standard billing mode"))
		return false
	}
	if key.Group == nil || key.Group.IsSubscriptionType() {
		abortTeamError(c, infraerrors.Forbidden("TEAM_SUBSCRIPTION_NOT_SUPPORTED", "Team keys require a standard group"))
		return false
	}
	ctx, request, err := keys.BeginTeamRequest(c.Request.Context(), key, c.Request.Method == http.MethodGet)
	if err != nil {
		abortTeamError(c, service.NormalizeTeamBillingError(err))
		return false
	}
	c.Request = c.Request.WithContext(ctx)
	// gin runs this middleware around the handler chain.
	c.Set("team_request", request)
	return true
}
func finishTeamRequest(c *gin.Context) {
	if value, ok := c.Get("team_request"); ok {
		if r, ok := value.(*service.TeamRequest); ok {
			r.HandlerDone(c.Writer.Status())
		}
	}
}

// Preserve each public gateway protocol while returning an actionable, stable reason.
func abortTeamError(c *gin.Context, err error) {
	status, code, message, ok := service.TeamErrorDetails(err, c.GetHeader("Accept-Language"))
	if !ok {
		status, code, message, _ = service.TeamErrorDetails(service.ErrTeamServiceUnavailable, c.GetHeader("Accept-Language"))
	}
	if status >= 500 {
		slog.ErrorContext(c.Request.Context(), "team.request_rejected", "error", err)
	}
	path := c.Request.URL.Path
	errorType := "permission_error"
	if status == 401 {
		errorType = "authentication_error"
	} else if status == 429 {
		errorType = "rate_limit_error"
	} else if status >= 500 {
		errorType = "api_error"
	}
	switch {
	case strings.HasPrefix(path, "/v1beta") || strings.HasPrefix(path, "/antigravity/v1beta"):
		c.JSON(status, gin.H{"error": gin.H{
			"code": status, "message": message, "status": googleapi.HTTPStatusToGoogleStatus(status),
			"details": []gin.H{{"@type": "type.googleapis.com/google.rpc.ErrorInfo", "reason": code, "domain": "subapi"}},
		}})
	case strings.Contains(path, "/messages"):
		c.JSON(status, gin.H{"type": "error", "error": gin.H{"type": errorType, "message": message, "code": code}})
	default:
		if status >= 500 {
			errorType = "server_error"
		}
		c.JSON(status, gin.H{"error": gin.H{"type": errorType, "message": message, "code": code, "param": nil}})
	}
	c.Abort()
}
