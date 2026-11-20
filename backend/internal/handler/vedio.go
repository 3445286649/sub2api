package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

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
			vedioError(c, 403, "dedicated_media_group_required", "媒体生成请使用独立的 Vedio 分组。")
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
	allowed := path == "/models" || path == "/video-capabilities" || path == "/sub2api/billing" || path == "/media/quote" || path == "/images/generations" || path == "/images/generations/async" || path == "/videos" || path == "/videos/generations" || path == "/music/generations" || strings.HasPrefix(path, "/media/tasks/") || strings.HasPrefix(path, "/music/tasks/") || strings.HasPrefix(path, "/images/tasks/") || strings.HasPrefix(path, "/videos/vedio_")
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
		models = append(models, map[string]any{"id": model.ID, "object": "model", "owned_by": "vedio", "media_type": model.Kind, "parameters": service.VedioParameters(model.ID)})
	}
	c.JSON(200, gin.H{"object": "list", "data": models})
}

func (h *VedioHandler) Submit(kind string, quote bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		key, ok := middleware.GetAPIKeyFromContext(c)
		if !ok || key == nil || key.Group == nil || key.Group.Platform != service.PlatformVedio {
			vedioError(c, 403, "permission_denied", "该接口需要 Vedio 分组授权。")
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
			c.JSON(200, q)
			return
		}
		if !h.checkSecurityAudit(c, key, body) {
			return
		}
		t, err := h.service.Submit(c.Request.Context(), key, body, kind, c.GetHeader("Idempotency-Key"))
		if err != nil {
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
	c.JSON(200, t.Public())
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
