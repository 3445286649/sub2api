package routes

import (
	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/gin-gonic/gin"
)

func RegisterAdminTeamRoutes(v1 *gin.RouterGroup, h *handler.Handlers, admin middleware.AdminAuthMiddleware, audit middleware.AuditLogMiddleware, limiter *middleware.PanelRateLimiter) {
	if h == nil || h.Team == nil {
		return
	}
	group := v1.Group("/admin/teams")
	group.Use(gin.HandlerFunc(admin), gin.HandlerFunc(audit), limiter.Global(), limiter.Heavy())
	group.GET("/feature", h.Team.FeatureStatus)
	group.PUT("/feature", h.Team.SetFeatureStatus)
	group.GET("", h.Team.AdminList)
	group.GET("/:id", h.Team.AdminDetail)
	group.PATCH("/:id", h.Team.AdminUpdate)
	group.GET("/:id/holds", h.Team.AdminHolds)
	group.POST("/:id/holds/:hold_id/release", h.Team.AdminResolveHold)
	group.GET("/:id/ledger", h.Team.AdminLedger)
	group.GET("/:id/usage", h.Team.AdminUsage)
	group.POST("/:id/balance", h.Team.AdminAdjust)
	group.DELETE("/:id/members/:user_id", h.Team.AdminRemove)
	group.DELETE("/:id", h.Team.AdminDissolve)
}
