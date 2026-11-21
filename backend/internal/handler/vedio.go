package handler

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

type VedioHandler struct {
	service *service.VedioService
	openAI  *OpenAIGatewayHandler
}

func NewVedioHandler(s *service.VedioService, openAI *OpenAIGatewayHandler) *VedioHandler {
	return &VedioHandler{service: s, openAI: openAI}
}

// Errors are built from local constants. Never write upstream bodies, headers or errors here.
func vedioError(c *gin.Context, status int, code, message string) {
	c.Header("Cache-Control", "no-store")
	c.JSON(status, gin.H{"error": gin.H{"code": code, "message": message, "retryable": status >= 500 || status == 429, "request_id": "req_" + uuid.NewString()}})
}

func (h *VedioHandler) EndpointGuard(c *gin.Context) {
	key, ok := middleware.GetAPIKeyFromContext(c)
	if ok && key != nil && key.Group != nil && key.Group.Platform == service.PlatformComposite {
		if platform, resolved := service.ResolvedTargetPlatformFromContext(c.Request.Context()); resolved && platform == service.PlatformVedio {
			vedioError(c, 403, "dedicated_media_group_required", "媒体生成请使用独立的 Video 分组。")
			c.Abort()
			return
		}
	}
	if !ok || key == nil || key.Group == nil || key.Group.Platform != service.PlatformVedio {
		return
	}
	path := strings.TrimPrefix(c.Request.URL.Path, "/v1")
	if path == "/media/materials" || strings.HasPrefix(path, "/media/materials/") {
		return
	}
	allowed := path == "/models" || path == "/video-capabilities" || path == "/sub2api/billing" || path == "/media/quote" || path == "/media/tasks" || path == "/images/generations" || path == "/images/generations/async" || path == "/videos" || path == "/videos/generations" || path == "/music/generations" || strings.HasPrefix(path, "/media/tasks/") || strings.HasPrefix(path, "/music/tasks/") || strings.HasPrefix(path, "/images/tasks/") || strings.HasPrefix(path, "/videos/vedio_")
	if !allowed {
		vedioError(c, 404, "endpoint_not_supported", "该分组仅提供媒体生成、任务查询和模型列表接口。")
		c.Abort()
	}
}

func (h *VedioHandler) Models(c *gin.Context) {
	key, ok := middleware.GetAPIKeyFromContext(c)
	if !ok || key == nil {
		vedioError(c, 401, "authentication_required", "请使用有效的 API Key。")
		return
	}
	models := []map[string]any{}
	available, err := h.service.Models(c.Request.Context(), key)
	if err != nil {
		vedioError(c, 503, "models_unavailable", "暂时无法读取模型列表。")
		return
	}
	for _, model := range available {
		if key.Group != nil && key.Group.ModelAllowlistEnabled() && !key.Group.ModelAllowlist.Allows(model.ID) {
			continue
		}
		models = append(models, service.VedioPublicModel(model))
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(200, gin.H{"object": "list", "data": models})
}

func (h *VedioHandler) Submit(kind string, quote bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		key, ok := middleware.GetAPIKeyFromContext(c)
		if !ok || key == nil || key.Group == nil || key.Group.Platform != service.PlatformVedio {
			vedioError(c, 403, "permission_denied", "该接口需要 Video 分组授权。")
			return
		}
		body, err := c.GetRawData()
		if err != nil {
			vedioError(c, 400, "invalid_request", "无法读取请求。")
			return
		}
		if _, _, err = service.ParseVedioRequest(body, kind); err != nil {
			vedioError(c, 400, "invalid_request", "模型、素材或生成参数不符合要求，请检查模型规格。")
			return
		}
		if quote {
			_, _, q, err := h.service.Quote(c.Request.Context(), key, body, kind)
			if err != nil {
				vedioError(c, 400, "price_unavailable", "当前模型规格尚未配置价格或未获授权。")
				return
			}
			c.Header("Cache-Control", "no-store")
			c.JSON(200, q)
			return
		}
		expected := c.GetHeader("X-Media-Quote-Hash")
		if expected != "" {
			if decoded, err := hex.DecodeString(expected); err != nil || len(decoded) != 32 {
				vedioError(c, 400, "invalid_quote", "请重新获取并确认报价。")
				return
			}
		}
		if !h.checkSecurityAudit(c, key, body) {
			return
		}
		t, err := h.service.Submit(c.Request.Context(), key, body, kind, c.GetHeader("Idempotency-Key"), expected)
		if err != nil {
			if errors.Is(err, service.ErrVedioQuoteChanged) {
				vedioError(c, 409, "quote_changed", "价格或生成规格已变化，请重新确认报价。")
				return
			}
			if errors.Is(err, service.ErrVedioConflict) {
				vedioError(c, 409, "idempotency_conflict", "请求编号已用于不同的生成参数。")
				return
			}
			vedioError(c, 400, "generation_unavailable", "当前无法创建任务，请检查模型授权、价格、存储和可用额度。")
			return
		}
		c.Header("Cache-Control", "no-store")
		c.Header("Retry-After", "8")
		c.JSON(http.StatusAccepted, t.Public())
	}
}

func (h *VedioHandler) List(c *gin.Context) {
	key, ok := middleware.GetAPIKeyFromContext(c)
	if !ok || key == nil {
		vedioError(c, 401, "authentication_required", "请使用有效的 API Key。")
		return
	}
	for field, values := range c.Request.URL.Query() {
		if len(values) != 1 || field != "limit" && field != "before" && field != "status" && field != "media_type" {
			vedioError(c, 400, "invalid_request", "任务查询参数不符合要求。")
			return
		}
	}
	limit, err := strconv.Atoi(c.DefaultQuery("limit", "20"))
	filter := service.VedioTaskFilter{Limit: limit, Before: c.Query("before"), Status: c.Query("status"), Kind: c.Query("media_type")}
	if err != nil || filter.Validate() != nil {
		vedioError(c, 400, "invalid_request", "任务查询参数不符合要求。")
		return
	}
	tasks, more, err := h.service.List(c.Request.Context(), key, filter)
	if err != nil {
		if errors.Is(err, service.ErrVedioNotFound) {
			vedioError(c, 404, "task_not_found", "任务不存在或无权访问。")
		} else {
			vedioError(c, 503, "task_temporarily_unavailable", "暂时无法查询任务，请稍后重试。")
		}
		return
	}
	data := []map[string]any{}
	for _, task := range tasks {
		data = append(data, h.service.PublicTask(c.Request.Context(), task))
	}
	cursor := ""
	if more && len(tasks) > 0 {
		cursor = tasks[len(tasks)-1].ID
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(200, gin.H{"object": "list", "data": data, "has_more": more, "next_cursor": cursor})
}

func (h *VedioHandler) Lookup(c *gin.Context) {
	key, ok := middleware.GetAPIKeyFromContext(c)
	if !ok || key == nil {
		vedioError(c, 401, "authentication_required", "请使用有效的 API Key。")
		return
	}
	var input struct {
		Key string `json:"idempotency_key"`
	}
	if c.ShouldBindJSON(&input) != nil || input.Key == "" || len(input.Key) > 128 {
		vedioError(c, 400, "invalid_request", "请提供原请求编号。")
		return
	}
	task, err := h.service.Lookup(c.Request.Context(), key, input.Key)
	if err != nil {
		if errors.Is(err, service.ErrVedioNotFound) {
			vedioError(c, 404, "task_not_found", "任务不存在或无权访问。")
		} else {
			vedioError(c, 503, "task_temporarily_unavailable", "暂时无法查询任务，请稍后重试。")
		}
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(200, h.service.PublicTask(c.Request.Context(), task))
}

func (h *VedioHandler) VideoCapabilities(c *gin.Context) {
	key, ok := middleware.GetAPIKeyFromContext(c)
	if !ok || key == nil {
		vedioError(c, 401, "authentication_required", "请使用有效的 API Key。")
		return
	}
	model := strings.TrimSpace(c.Query("model"))
	if model == "" || len(model) > 256 {
		vedioError(c, 400, "invalid_request", "请指定有效的模型。")
		return
	}
	models, err := h.service.Models(c.Request.Context(), key)
	if err != nil {
		vedioError(c, 503, "models_unavailable", "暂时无法读取模型能力。")
		return
	}
	for _, m := range models {
		if m.ID == model && m.Kind == "video" {
			data := service.VedioPublicModel(m)
			data["model"], data["profiles"] = model, service.VedioVideoProfiles(model)
			c.Header("Cache-Control", "no-store")
			c.JSON(200, data)
			return
		}
	}
	vedioError(c, 404, "model_unavailable", "模型不存在或当前分组不可用。")
}

func (h *VedioHandler) checkSecurityAudit(c *gin.Context, key *service.APIKey, body []byte) bool {
	if h.openAI == nil {
		return true
	}
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok {
		vedioError(c, 401, "authentication_required", "请使用有效的 API Key。")
		return false
	}
	r, _, err := service.ParseVedioRequest(body, "")
	if err != nil {
		return false
	}
	moderationBody, _ := json.Marshal(map[string]string{"model": r.Model, "prompt": r.Prompt + " " + r.Description})
	log := requestLogger(c, "handler.vedio.security_audit", zap.Int64("user_id", key.UserID), zap.Int64("api_key_id", key.ID))
	decision := h.openAI.checkSecurityAudit(c, log, key, subject, service.ContentModerationProtocolOpenAIImages, r.Model, moderationBody)
	if decision != nil && !decision.AllowNextStage {
		h.openAI.openAISecurityAuditError(c, decision)
		return false
	}
	return true
}

func (h *VedioHandler) Get(c *gin.Context) {
	key, ok := middleware.GetAPIKeyFromContext(c)
	if !ok || key == nil {
		vedioError(c, 401, "authentication_required", "请使用有效的 API Key。")
		return
	}
	id := c.Param("request_id")
	if id == "" {
		id = c.Param("task_id")
	}
	if id == "" {
		id = c.Param("id")
	}
	t, err := h.service.Get(c.Request.Context(), key, id)
	if err != nil {
		if !errors.Is(err, service.ErrVedioNotFound) {
			vedioError(c, 503, "task_temporarily_unavailable", "暂时无法查询任务，请使用原任务编号重试。")
			return
		}
		vedioError(c, 404, "task_not_found", "任务不存在或无权访问。")
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(200, h.service.PublicTask(c.Request.Context(), t))
}

func (h *VedioHandler) Content(c *gin.Context) {
	key, ok := middleware.GetAPIKeyFromContext(c)
	if !ok || key == nil {
		vedioError(c, 401, "authentication_required", "请使用有效的 API Key。")
		return
	}
	part := c.DefaultQuery("part", "media")
	if part != "media" && part != "cover" && part != "last_frame" {
		vedioError(c, 400, "invalid_request", "结果类型不符合要求。")
		return
	}
	for name, values := range c.Request.URL.Query() {
		if name != "part" || len(values) != 1 {
			vedioError(c, 400, "invalid_request", "下载参数不符合要求。")
			return
		}
	}
	byteRange := c.GetHeader("Range")
	if !validVedioRange(byteRange) {
		vedioError(c, 416, "invalid_range", "下载范围不符合要求。")
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), time.Minute)
	defer cancel()
	reader, err := h.service.ResultContent(ctx, key, c.Param("task_id"), c.Param("result_id"), part, byteRange)
	if err != nil {
		if errors.Is(err, service.ErrVedioInvalidRange) {
			vedioError(c, 416, "invalid_range", "下载范围不符合要求。")
			return
		}
		if errors.Is(err, service.ErrVedioNotFound) {
			vedioError(c, 404, "task_not_found", "任务或结果不存在，或无权访问。")
		} else {
			vedioError(c, 503, "result_temporarily_unavailable", "暂时无法下载结果，请保留任务编号后重试。")
		}
		return
	}
	defer reader.Body.Close()
	const maxBytes = 256 << 20
	if reader.Length > maxBytes {
		vedioError(c, 503, "result_temporarily_unavailable", "暂时无法下载结果，请保留任务编号后重试。")
		return
	}
	contentType, _, _ := mime.ParseMediaType(reader.ContentType)
	if !strings.HasPrefix(contentType, "image/") && !strings.HasPrefix(contentType, "video/") && !strings.HasPrefix(contentType, "audio/") {
		contentType = "application/octet-stream"
	}
	c.Header("Cache-Control", "no-store")
	c.Header("Content-Type", contentType)
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Content-Security-Policy", "default-src 'none'; sandbox")
	c.Header("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": c.Param("result_id")}))
	c.Header("Accept-Ranges", "bytes")
	if reader.Length >= 0 {
		c.Header("Content-Length", strconv.FormatInt(reader.Length, 10))
	}
	if reader.ContentRange != "" {
		c.Header("Content-Range", reader.ContentRange)
		c.Status(http.StatusPartialContent)
	} else {
		c.Status(http.StatusOK)
	}
	_, _ = io.Copy(c.Writer, io.LimitReader(reader.Body, maxBytes))
}

func validVedioRange(value string) bool {
	if value == "" {
		return true
	}
	if !strings.HasPrefix(value, "bytes=") {
		return false
	}
	parts := strings.Split(strings.TrimPrefix(value, "bytes="), "-")
	if len(parts) != 2 || parts[0] == "" && parts[1] == "" {
		return false
	}
	values := [2]int64{}
	for i, part := range parts {
		if part == "" {
			continue
		}
		for _, digit := range part {
			if digit < '0' || digit > '9' {
				return false
			}
		}
		n, err := strconv.ParseInt(part, 10, 64)
		if err != nil {
			return false
		}
		values[i] = n
	}
	return (parts[0] != "" || values[1] > 0) && (parts[0] == "" || parts[1] == "" || values[0] <= values[1])
}

// These methods are mounted exclusively behind admin authentication and audit.
func (h *VedioHandler) ReviewList(c *gin.Context) {
	tasks, err := h.service.ListReview(c.Request.Context())
	if err != nil {
		vedioError(c, 500, "review_unavailable", "暂时无法读取待核查任务。")
		return
	}
	result := []map[string]any{}
	for _, task := range tasks {
		row := task.Public()
		row["user_id"] = task.UserID
		row["account_id"] = task.AccountID
		ids := []string{}
		for _, item := range task.Items {
			ids = append(ids, item.UpstreamID)
		}
		row["upstream_task_ids"] = ids
		result = append(result, row)
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(200, gin.H{"tasks": result})
}

func (h *VedioHandler) ReviewResolve(c *gin.Context) {
	var input struct {
		Action  string   `json:"action"`
		TaskIDs []string `json:"task_ids"`
		Confirm bool     `json:"confirmed"`
	}
	if c.ShouldBindJSON(&input) != nil || !input.Confirm || len(input.TaskIDs) > 2 {
		vedioError(c, 400, "invalid_recovery", "请核对任务后确认处理。")
		return
	}
	if err := h.service.ResolveReview(c.Request.Context(), c.Param("task_id"), input.Action, input.TaskIDs); err != nil {
		vedioError(c, 409, "recovery_conflict", "任务状态或恢复参数不允许此次处理，请刷新后检查。")
		return
	}
	c.JSON(200, gin.H{"status": "accepted"})
}
