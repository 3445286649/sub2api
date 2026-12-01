package handler

import (
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

func (h *TeamHandler) ListKeys(c *gin.Context) {
	userID, ok := h.requireInteractiveUser(c)
	if !ok {
		return
	}
	teamID, ok := parseTeamPathID(c, "id")
	if !ok {
		return
	}
	items, err := h.teamService.ListTeamKeys(c.Request.Context(), teamID, userID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, items)
}
func (h *TeamHandler) CreateKey(c *gin.Context) {
	userID, ok := h.requireInteractiveUser(c)
	if !ok {
		return
	}
	teamID, ok := parseTeamPathID(c, "id")
	if !ok {
		return
	}
	var req service.CreateAPIKeyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid team API key request")
		return
	}
	key, err := h.keys.CreateTeamAPIKey(c.Request.Context(), teamID, userID, req)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"id": key.ID, "key": key.Key, "name": key.Name, "team_id": teamID})
}
func (h *TeamHandler) UpdateKey(c *gin.Context) {
	userID, ok := h.requireInteractiveUser(c)
	if !ok {
		return
	}
	teamID, ok := parseTeamPathID(c, "id")
	if !ok {
		return
	}
	keyID, ok := parseTeamPathID(c, "key_id")
	if !ok {
		return
	}
	var req struct {
		Name   *string  `json:"name"`
		Status *string  `json:"status"`
		Quota  *float64 `json:"quota"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid team API key request")
		return
	}
	err := h.teamService.MutateTeamKey(c.Request.Context(), teamID, userID, keyID, &service.UpdateAPIKeyRequest{Name: req.Name, Status: req.Status, Quota: req.Quota})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"updated": true})
}
func (h *TeamHandler) DeleteKey(c *gin.Context) {
	userID, ok := h.requireInteractiveUser(c)
	if !ok {
		return
	}
	teamID, ok := parseTeamPathID(c, "id")
	if !ok {
		return
	}
	keyID, ok := parseTeamPathID(c, "key_id")
	if !ok {
		return
	}
	if err := h.teamService.MutateTeamKey(c.Request.Context(), teamID, userID, keyID, nil); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"deleted": true})
}
