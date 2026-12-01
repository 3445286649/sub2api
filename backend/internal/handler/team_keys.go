package handler

import (
	"context"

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
	revealable := h.teamService.StoreTeamKeySecret(c.Request.Context(), teamID, key.ID, key.Key)
	c.Header("Cache-Control", "no-store")
	response.Success(c, gin.H{"id": key.ID, "key": key.Key, "name": key.Name, "team_id": teamID, "revealable": revealable})
}

// RevealKey returns the plaintext of a team key to its holder, the owner, or an admin.
func (h *TeamHandler) RevealKey(c *gin.Context) {
	h.teamKeySecretAction(c, h.teamService.RevealTeamKey)
}

// RotateKey replaces a team key credential; the previous value stops working immediately.
func (h *TeamHandler) RotateKey(c *gin.Context) {
	h.teamKeySecretAction(c, h.teamService.RotateTeamKey)
}

func (h *TeamHandler) teamKeySecretAction(c *gin.Context, action func(ctx context.Context, teamID, userID, keyID int64) (string, error)) {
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
	key, err := action(c.Request.Context(), teamID, userID, keyID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	response.Success(c, gin.H{"id": keyID, "key": key})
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
