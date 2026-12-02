package routes

import (
	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

// RegisterTeamRoutes mounts user-facing team collaboration endpoints (`/api/v1/teams*`).
func RegisterTeamRoutes(
	v1 *gin.RouterGroup,
	h *handler.Handlers,
	jwtAuth middleware.JWTAuthMiddleware,
	optionalJWTAuth middleware.OptionalJWTAuthMiddleware,
	auditLog middleware.AuditLogMiddleware,
	settingService *service.SettingService,
	panelRateLimiter *middleware.PanelRateLimiter,
) {
	if v1 == nil || h == nil || h.Team == nil {
		return
	}

	// Optional-auth invitation preview for `/teams/invite/:token` landing UX.
	preview := v1.Group("/teams")
	if panelRateLimiter != nil {
		preview.Use(panelRateLimiter.PublicIP())
	}
	if optionalJWTAuth != nil {
		preview.Use(gin.HandlerFunc(optionalJWTAuth))
	}
	if settingService != nil {
		preview.Use(middleware.BackendModeUserGuard(settingService))
	}
	if panelRateLimiter != nil {
		preview.Use(panelRateLimiter.Global())
	}
	preview.GET("/invitations/preview", h.Team.GetInvitationPreview)

	// Authenticated team management routes (interactive JWT; uak_ rejected at middleware + handler).
	teams := v1.Group("/teams")
	if jwtAuth != nil {
		teams.Use(gin.HandlerFunc(jwtAuth))
	}
	if settingService != nil {
		teams.Use(middleware.BackendModeUserGuard(settingService))
	}
	if panelRateLimiter != nil {
		teams.Use(panelRateLimiter.Global())
	}
	if auditLog != nil {
		teams.Use(gin.HandlerFunc(auditLog))
	}

	keyVerifyLimit := gin.HandlerFunc(func(c *gin.Context) { c.Next() })
	heavyLimit := gin.HandlerFunc(func(c *gin.Context) { c.Next() })
	if panelRateLimiter != nil {
		keyVerifyLimit = panelRateLimiter.Heavy()
		heavyLimit = panelRateLimiter.Heavy()
	}

	// Team listing & creation
	teams.GET("/feature", h.Team.FeatureStatus)
	teams.GET("", h.Team.ListMyTeams)
	teams.POST("", h.Team.CreateTeam)

	// User's invitations
	teams.GET("/invitations/mine", h.Team.ListMyInvitations)
	teams.POST("/invitations/accept", h.Team.AcceptInvitation)
	teams.POST("/invitations/:invite_id/accept", h.Team.AcceptInvitationByID)
	teams.POST("/invitations/:invite_id/decline", h.Team.DeclineInvitation)

	// Team CRUD & lifecycle
	teams.GET("/:id", h.Team.GetTeamDetail)
	teams.PATCH("/:id", h.Team.UpdateTeam)
	teams.DELETE("/:id", keyVerifyLimit, h.Team.DissolveTeam)

	// Team wallet
	teams.POST("/:id/wallet/deposit", h.Team.DepositToTeam)
	teams.POST("/:id/wallet/withdraw", keyVerifyLimit, h.Team.WithdrawFromTeam)
	teams.GET("/:id/wallet/ledger", h.Team.ListWalletLedger)

	// Members & ownership
	teams.GET("/:id/members", h.Team.ListMembers)
	teams.PATCH("/:id/members/:user_id", h.Team.UpdateMember)
	teams.POST("/:id/members/:user_id/reset-quota", h.Team.ResetMemberQuota)
	teams.DELETE("/:id/members/:user_id", h.Team.RemoveMember)
	teams.POST("/:id/leave", h.Team.LeaveTeam)
	teams.POST("/:id/transfer-ownership", keyVerifyLimit, h.Team.TransferOwnership)

	// Team invitations management
	teams.GET("/:id/invitations", h.Team.ListTeamInvitations)
	teams.POST("/:id/invitations", h.Team.CreateInvitation)
	teams.POST("/:id/invitations/:invite_id/email", keyVerifyLimit, h.Team.SendInvitationEmail)
	teams.DELETE("/:id/invitations/:invite_id", h.Team.RevokeInvitation)

	// Team usage logs, summary & per-member breakdown
	teams.GET("/:id/usage", heavyLimit, h.Team.GetTeamUsage)
	teams.GET("/:id/usage/summary", heavyLimit, h.Team.GetTeamUsageSummary)
	teams.GET("/:id/usage/members", heavyLimit, h.Team.GetTeamMemberUsageBreakdown)

	teams.GET("/:id/api-keys", h.Team.ListKeys)
	teams.POST("/:id/api-keys", heavyLimit, h.Team.CreateKey)
	teams.PATCH("/:id/api-keys/:key_id", h.Team.UpdateKey)
	teams.DELETE("/:id/api-keys/:key_id", h.Team.DeleteKey)
	teams.POST("/:id/api-keys/:key_id/reveal", keyVerifyLimit, h.Team.RevealKey)
	teams.POST("/:id/api-keys/:key_id/rotate", keyVerifyLimit, h.Team.RotateKey)

}
