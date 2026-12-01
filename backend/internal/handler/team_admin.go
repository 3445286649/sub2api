package handler

import (
	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"strconv"
)

func (h *TeamHandler) FeatureStatus(c *gin.Context) {
	enabled, err := h.settings.IsTeamsEnabled(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"enabled": enabled})
}
func (h *TeamHandler) SetFeatureStatus(c *gin.Context) {
	var req struct {
		Enabled  bool   `json:"enabled"`
		Password string `json:"password"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid setting")
		return
	}
	user, ok := h.requireInteractiveUser(c)
	if !ok {
		return
	}
	if !h.requireSensitiveVerification(c, user, nil, req.Password) {
		return
	}
	if err := h.settings.SetTeamsEnabled(c.Request.Context(), req.Enabled); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"enabled": req.Enabled})
}
func (h *TeamHandler) AdminList(c *gin.Context) {
	page, size := response.ParsePagination(c)
	items, total, err := h.teamService.AdminListTeams(c.Request.Context(), service.TeamAdminListFilters{Pagination: pagination.PaginationParams{Page: page, PageSize: size}, Search: c.Query("search"), Status: c.Query("status")})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"items": items, "pagination": total})
}
func (h *TeamHandler) AdminDetail(c *gin.Context) {
	id, ok := parseTeamPathID(c, "id")
	if !ok {
		return
	}
	item, err := h.teamService.AdminGetTeamDetail(c.Request.Context(), id)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, item)
}
func (h *TeamHandler) AdminUpdate(c *gin.Context) {
	id, ok := parseTeamPathID(c, "id")
	if !ok {
		return
	}
	var req struct {
		service.UpdateTeamRequest
		Password string `json:"password"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request")
		return
	}
	user, ok := h.requireInteractiveUser(c)
	if !ok {
		return
	}
	if !h.requireSensitiveVerification(c, user, nil, req.Password) {
		return
	}
	team, err := h.teamService.AdminUpdateTeam(c.Request.Context(), id, req.UpdateTeamRequest)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, team)
}
func (h *TeamHandler) AdminLedger(c *gin.Context) {
	id, ok := parseTeamPathID(c, "id")
	if !ok {
		return
	}
	page, size := response.ParsePagination(c)
	items, total, err := h.teamService.AdminListWalletLedger(c.Request.Context(), id, pagination.PaginationParams{Page: page, PageSize: size})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"items": items, "pagination": total})
}
func (h *TeamHandler) AdminUsage(c *gin.Context) {
	id, ok := parseTeamPathID(c, "id")
	if !ok {
		return
	}
	start, end, ok := parseTeamUsageDates(c)
	if !ok {
		return
	}
	result, err := h.teamService.AdminGetTeamUsageSummary(c.Request.Context(), id, start, end)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, result)
}
func (h *TeamHandler) AdminAdjust(c *gin.Context) {
	id, ok := parseTeamPathID(c, "id")
	if !ok {
		return
	}
	var req struct {
		Amount   float64 `json:"amount"`
		RefID    string  `json:"ref_id"`
		Note     string  `json:"note"`
		Password string  `json:"password"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request")
		return
	}
	user, ok := h.requireInteractiveUser(c)
	if !ok {
		return
	}
	if !h.requireSensitiveVerification(c, user, nil, req.Password) {
		return
	}
	result, err := h.teamService.AdminAdjustTeamBalance(c.Request.Context(), id, user, req.Amount, req.RefID, req.Note)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, result)
}
func (h *TeamHandler) AdminRemove(c *gin.Context) {
	id, ok := parseTeamPathID(c, "id")
	if !ok {
		return
	}
	target, err := strconv.ParseInt(c.Param("user_id"), 10, 64)
	if err != nil || target <= 0 {
		response.BadRequest(c, "Invalid member")
		return
	}
	var req struct {
		Password string `json:"password"`
	}
	if err = c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request")
		return
	}
	user, ok := h.requireInteractiveUser(c)
	if !ok {
		return
	}
	if !h.requireSensitiveVerification(c, user, nil, req.Password) {
		return
	}
	if err = h.teamService.AdminRemoveMember(c.Request.Context(), id, target); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"removed": true})
}
func (h *TeamHandler) AdminDissolve(c *gin.Context) {
	id, ok := parseTeamPathID(c, "id")
	if !ok {
		return
	}
	var req struct {
		Password string `json:"password"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request")
		return
	}
	user, ok := h.requireInteractiveUser(c)
	if !ok {
		return
	}
	if !h.requireSensitiveVerification(c, user, nil, req.Password) {
		return
	}
	result, err := h.teamService.AdminDissolveTeam(c.Request.Context(), id)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, result)
}

func (h *TeamHandler) AdminHolds(c *gin.Context) {
	id, ok := parseTeamPathID(c, "id")
	if !ok {
		return
	}
	items, err := h.teamService.AdminListRequestHolds(c.Request.Context(), id)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, items)
}
func (h *TeamHandler) AdminResolveHold(c *gin.Context) {
	id, ok := parseTeamPathID(c, "id")
	if !ok {
		return
	}
	var req struct {
		Password string `json:"password"`
		Note     string `json:"note"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request")
		return
	}
	user, ok := h.requireInteractiveUser(c)
	if !ok {
		return
	}
	if !h.requireSensitiveVerification(c, user, nil, req.Password) {
		return
	}
	if err := h.teamService.AdminResolveRequestHold(c.Request.Context(), id, user, c.Param("hold_id"), req.Note); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"released": true})
}
