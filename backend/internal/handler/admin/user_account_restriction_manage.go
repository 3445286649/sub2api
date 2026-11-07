package admin

import (
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/adminaccess"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

const restrictionBodyLimit = 64 << 10

func (h *UserHandler) requireRestrictionAdmin(c *gin.Context) bool {
	// Account restrictions are full administrator operations, not delegated-key operations.
	if adminaccess.FromContext(c.Request.Context()) != nil {
		response.Error(c, http.StatusForbidden, "Full administrator access required")
		return false
	}
	if h.accountRestrictionRepo == nil || h.authCacheInvalidator == nil {
		response.Error(c, http.StatusServiceUnavailable, "Account restriction service unavailable")
		return false
	}
	return true
}

func restrictionQueryID(c *gin.Context, name string) (int64, bool) {
	raw := strings.TrimSpace(c.Query(name))
	if raw == "" {
		return 0, true
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "Invalid "+name)
		return 0, false
	}
	return id, true
}

func formatRestrictionIDs(ids []int64) string {
	sorted := slices.Clone(ids)
	slices.Sort(sorted)
	parts := make([]string, 0, len(sorted))
	for _, id := range sorted {
		parts = append(parts, strconv.FormatInt(id, 10))
	}
	return strings.Join(parts, ",")
}

func (h *UserHandler) invalidateRestrictedUsers(c *gin.Context, userIDs []int64) {
	for _, id := range userIDs {
		h.authCacheInvalidator.InvalidateAuthCacheByUserID(c.Request.Context(), id)
	}
}

// ListAccountRestrictionOverview 总览：哪些用户在哪个分组屏蔽了哪个账号。
// 传 account_id 即为账号的反向视图；stale_only=true 只看已失效的残留规则。
func (h *UserHandler) ListAccountRestrictionOverview(c *gin.Context) {
	if !h.requireRestrictionAdmin(c) {
		return
	}
	filter := service.UserAccountRestrictionFilter{
		Search:    strings.TrimSpace(c.Query("search")),
		StaleOnly: c.Query("stale_only") == "true",
	}
	var ok bool
	if filter.UserID, ok = restrictionQueryID(c, "user_id"); !ok {
		return
	}
	if filter.GroupID, ok = restrictionQueryID(c, "group_id"); !ok {
		return
	}
	if filter.AccountID, ok = restrictionQueryID(c, "account_id"); !ok {
		return
	}
	filter.Page, _ = strconv.Atoi(c.DefaultQuery("page", "1"))
	filter.PageSize, _ = strconv.Atoi(c.DefaultQuery("page_size", "50"))
	if filter.Page < 1 {
		filter.Page = 1
	}
	if filter.PageSize < 1 {
		filter.PageSize = 50
	}
	if filter.PageSize > service.UserAccountRestrictionListMaxPageSize {
		filter.PageSize = service.UserAccountRestrictionListMaxPageSize
	}
	items, total, err := h.accountRestrictionRepo.List(c.Request.Context(), filter)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	if items == nil {
		items = []service.UserAccountRestrictionEntry{}
	}
	response.Success(c, gin.H{"items": items, "total": total, "page": filter.Page, "page_size": filter.PageSize})
}

// RemoveAccountRestrictions 按 (用户, 分组, 账号) 精确恢复，可一次恢复多条。
func (h *UserHandler) RemoveAccountRestrictions(c *gin.Context) {
	if !h.requireRestrictionAdmin(c) {
		return
	}
	var req struct {
		Keys []service.UserAccountRestrictionKey `json:"keys"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, restrictionBodyLimit)
	if err := c.ShouldBindJSON(&req); err != nil || len(req.Keys) == 0 || len(req.Keys) > service.UserAccountRestrictionRemoveMaxKeys {
		response.BadRequest(c, "keys must contain 1 to 500 {user_id, group_id, account_id} entries")
		return
	}
	affected, removed, err := h.accountRestrictionRepo.Remove(c.Request.Context(), req.Keys)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	h.invalidateRestrictedUsers(c, affected)
	middleware.SetAuditExtra(c, map[string]any{"requested_count": len(req.Keys), "removed_count": removed, "affected_user_count": len(affected)})
	response.Success(c, gin.H{"removed": removed, "affected_user_ids": affected})
}

// BatchAddAccountRestrictions 给一批用户在同一分组屏蔽同一批账号，已存在的规则忽略。
func (h *UserHandler) BatchAddAccountRestrictions(c *gin.Context) {
	if !h.requireRestrictionAdmin(c) {
		return
	}
	var req struct {
		UserIDs    []int64 `json:"user_ids"`
		GroupID    int64   `json:"group_id"`
		AccountIDs []int64 `json:"account_ids"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, restrictionBodyLimit)
	if err := c.ShouldBindJSON(&req); err != nil || req.GroupID <= 0 ||
		len(req.UserIDs) == 0 || len(req.UserIDs) > service.UserAccountRestrictionBatchMaxUsers ||
		len(req.AccountIDs) == 0 || len(req.AccountIDs) > service.UserAccountRestrictionBatchMaxAccounts {
		response.BadRequest(c, "user_ids (1-200), group_id and account_ids (1-200) are required")
		return
	}
	affected, err := h.accountRestrictionRepo.AddBatch(c.Request.Context(), req.UserIDs, req.GroupID, req.AccountIDs)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	h.invalidateRestrictedUsers(c, affected)
	middleware.SetAuditExtra(c, map[string]any{"requested_count": len(req.UserIDs), "account_count": len(req.AccountIDs), "affected_user_count": len(affected)})
	response.Success(c, gin.H{"affected_user_ids": affected})
}
