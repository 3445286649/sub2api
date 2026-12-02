package handler

import (
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

func (h *TeamHandler) SendInvitationEmail(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	actor, ok := h.requireInteractiveUser(c)
	if !ok {
		return
	}
	team, ok := parseTeamPathID(c, "id")
	if !ok {
		return
	}
	id, ok := parseTeamPathID(c, "invite_id")
	if !ok {
		return
	}
	if err := h.teamService.SendInvitationEmail(c.Request.Context(), team, actor, id); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"sent": true})
}
