package middleware

import (
	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"net/http"
)

func prepareTeamRequest(c *gin.Context, keys *service.APIKeyService, key *service.APIKey, cfg *config.Config) bool {
	if key == nil || key.TeamID == nil {
		return true
	}
	if cfg != nil && cfg.RunMode == config.RunModeSimple {
		AbortWithError(c, 403, "TEAM_SIMPLE_MODE_UNSUPPORTED", "Teams require standard billing mode")
		return false
	}
	if key.Group == nil || key.Group.IsSubscriptionType() {
		AbortWithError(c, 403, "TEAM_SUBSCRIPTION_NOT_SUPPORTED", "Team keys require a standard group")
		return false
	}
	ctx, request, err := keys.BeginTeamRequest(c.Request.Context(), key, c.Request.Method == http.MethodGet)
	if err != nil {
		AbortWithError(c, http.StatusForbidden, "TEAM_UNAVAILABLE", "Team wallet or membership is unavailable")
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
