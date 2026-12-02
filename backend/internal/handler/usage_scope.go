package handler

import (
	"github.com/Wei-Shaw/sub2api/internal/handler/dto"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	middleware "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"strconv"
	"strings"
)

func redactTeamUsageAssociations(item *dto.UsageLog) {
	if item.User != nil {
		item.User = &dto.User{ID: item.User.ID, Email: item.User.Email, Username: item.User.Username}
	}
	if item.APIKey != nil {
		item.APIKey = &dto.APIKey{ID: item.APIKey.ID, Name: item.APIKey.Name, UserID: item.APIKey.UserID, TeamID: item.TeamID}
	}
	item.Subscription = nil
}

func ProvideUsageHandler(usage *service.UsageService, keys *service.APIKeyService, ops *service.OpsService, settings *service.SettingService, channels *service.ChannelService, teams *service.TeamService) *UsageHandler {
	h := NewUsageHandler(usage, keys, ops, settings, channels)
	h.teamService = teams
	return h
}

func (h *UsageHandler) Options(c *gin.Context) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "Unauthorized")
		return
	}
	f, ok := h.resolveUsageScope(c, subject.UserID)
	if !ok {
		return
	}
	out, err := h.usageService.ReportingOptions(c.Request.Context(), f.UsageLogFilters)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, out)
}

type resolvedUsageScope struct{ usagestats.UsageLogFilters }

func (s resolvedUsageScope) AllowsKey(key *service.APIKey) bool {
	return key != nil && (s.UserID == 0 || key.UserID == s.UserID) &&
		(s.TeamID == nil || key.TeamID != nil && *key.TeamID == *s.TeamID)
}

func (h *UsageHandler) resolveUsageScope(c *gin.Context, userID int64) (resolvedUsageScope, bool) {
	defaultPayer := "all"
	if strings.Contains(c.FullPath(), "/usage/dashboard/") {
		defaultPayer = "personal"
	}
	s := resolvedUsageScope{usagestats.UsageLogFilters{UserID: userID, Payer: strings.TrimSpace(c.DefaultQuery("payer", defaultPayer))}}
	if !usagestats.ValidPayer(s.Payer) {
		response.BadRequest(c, "Invalid payer")
		return s, false
	}
	if raw := c.Query("team_id"); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 || s.Payer == "personal" {
			response.BadRequest(c, "Invalid team_id")
			return s, false
		}
		s.TeamID = &id
		s.Payer = "team"
	}
	mode := c.DefaultQuery("view", "mine")
	if mode != "mine" && mode != "team" {
		response.BadRequest(c, "Invalid usage view")
		return s, false
	}
	if mode == "team" {
		if s.TeamID == nil || h.teamService == nil {
			response.Forbidden(c, "Team scope is required")
			return s, false
		}
		only, err := h.teamService.ResolveTeamUsageScope(c.Request.Context(), *s.TeamID, userID)
		if err != nil {
			response.ErrorFrom(c, err)
			return s, false
		}
		if only == nil {
			s.UserID = 0
		}
	}
	if raw := c.Query("user_id"); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			response.BadRequest(c, "Invalid user_id")
			return s, false
		}
		if s.UserID != 0 && s.UserID != id {
			response.Forbidden(c, "Cannot view another user's usage")
			return s, false
		}
		s.UserID = id
	}
	return s, true
}
