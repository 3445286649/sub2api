package handler

import (
	"errors"
	"net/http"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

func vedioMaterialAuth(c *gin.Context) (*service.APIKey, bool) {
	key, ok := middleware.GetAPIKeyFromContext(c)
	if !ok || key == nil {
		vedioError(c, 401, "authentication_required", "请使用有效的 API Key。")
		return nil, false
	}
	if key.Group == nil || key.Group.Platform != service.PlatformVedio {
		vedioError(c, 403, "permission_denied", "该接口需要 Video 分组授权。")
		return nil, false
	}
	return key, true
}

// Raw binary body avoids parsing multipart filenames or writing user files to disk.
func (h *VedioHandler) UploadMaterial(c *gin.Context) {
	key, ok := vedioMaterialAuth(c)
	if !ok {
		return
	}
	// Bound slow binary uploads as well as their byte size. Gin exposes the
	// underlying ResponseWriter through Unwrap for Go's ResponseController.
	controller := http.NewResponseController(c.Writer)
	_ = controller.SetReadDeadline(time.Now().Add(2 * time.Minute))
	defer func() { _ = controller.SetReadDeadline(time.Time{}) }()
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, service.VedioMaterialMaxBytes)
	m, err := h.service.UploadMaterial(c.Request.Context(), key, c.Request.Body)
	if err != nil {
		if errors.Is(err, service.ErrVedioUploadBusy) {
			vedioError(c, 429, "material_capacity_exceeded", "素材上传繁忙或已达到容量限制，请稍后重试。")
			return
		}
		vedioError(c, 400, "material_upload_failed", "无法上传素材，请检查格式、大小、时长及站点存储配置。")
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusCreated, m.Public())
}

func (h *VedioHandler) GetMaterial(c *gin.Context) {
	key, ok := vedioMaterialAuth(c)
	if !ok {
		return
	}
	m, err := h.service.Material(c.Request.Context(), key, c.Param("material_id"))
	if err != nil {
		if !errors.Is(err, service.ErrVedioNotFound) {
			vedioError(c, 503, "material_temporarily_unavailable", "暂时无法查询素材，请稍后重试。")
			return
		}
		vedioError(c, 404, "material_not_found", "素材不存在、已过期或无权访问。")
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(200, m.Public())
}

func (h *VedioHandler) DeleteMaterial(c *gin.Context) {
	key, ok := vedioMaterialAuth(c)
	if !ok {
		return
	}
	err := h.service.DeleteMaterial(c.Request.Context(), key, c.Param("material_id"))
	if errors.Is(err, service.ErrVedioConflict) {
		vedioError(c, 409, "material_in_use", "素材正用于未结束的任务，暂时无法删除。")
		return
	}
	if err != nil {
		if !errors.Is(err, service.ErrVedioNotFound) {
			vedioError(c, 503, "material_temporarily_unavailable", "暂时无法删除素材，请稍后重试。")
			return
		}
		vedioError(c, 404, "material_not_found", "素材不存在、已过期或无权访问。")
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(200, gin.H{"status": "deleting"})
}
