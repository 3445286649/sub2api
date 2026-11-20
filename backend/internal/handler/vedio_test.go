package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type vedioHandlerStore struct {
	service.VedioTaskStore
	task *service.VedioTask
}

func (s *vedioHandlerStore) Get(_ context.Context, id string, user, key int64) (*service.VedioTask, error) {
	if s.task == nil || id != s.task.ID || user != s.task.UserID || key != s.task.APIKeyID {
		return nil, service.ErrVedioNotFound
	}
	return s.task, nil
}
func TestVedioHandlerOwnershipAndSanitizedErrors(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store := &vedioHandlerStore{task: &service.VedioTask{ID: "vedio_own", UserID: 1, APIKeyID: 2, Kind: "video", State: "failed", ErrorCode: "generation_failed", Items: []service.VedioItem{{State: "failed", UpstreamID: "secret-task", URL: "https://secret-provider.example/file"}}}}
	h := NewVedioHandler(service.NewVedioService(store, nil, nil, nil, nil, nil, nil, nil), nil)
	for _, tc := range []struct {
		name string
		key  *service.APIKey
		code int
	}{{"owner", &service.APIKey{ID: 2, UserID: 1}, 200}, {"another-key", &service.APIKey{ID: 3, UserID: 1}, 404}, {"another-user", &service.APIKey{ID: 2, UserID: 3}, 404}, {"no-auth", nil, 401}} {
		t.Run(tc.name, func(t *testing.T) {
			r := gin.New()
			r.Use(func(c *gin.Context) {
				if tc.key != nil {
					c.Set(string(middleware.ContextKeyAPIKey), tc.key)
				}
			})
			r.GET("/v1/media/tasks/:task_id", h.Get)
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/v1/media/tasks/vedio_own", nil))
			require.Equal(t, tc.code, w.Code)
			require.NotContains(t, w.Body.String(), "secret-provider")
			require.NotContains(t, w.Body.String(), "secret-task")
		})
	}
}
func TestVedioEndpointGuardRejectsChatAndUnsafeParameters(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewVedioHandler(nil, nil)
	for _, endpoint := range []string{"/v1/chat/completions", "/v1/responses", "/images/edits", "/backend-api/codex/responses"} {
		r := gin.New()
		r.Use(func(c *gin.Context) {
			c.Set(string(middleware.ContextKeyAPIKey), &service.APIKey{Group: &service.Group{Platform: service.PlatformVedio}})
		}, h.EndpointGuard)
		r.POST(endpoint, func(c *gin.Context) { t.Error("unsupported media endpoint forwarded") })
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("POST", endpoint, strings.NewReader(`{}`)))
		require.Equal(t, 404, w.Code)
	}
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set(string(middleware.ContextKeyAPIKey), &service.APIKey{Group: &service.Group{Platform: service.PlatformVedio}})
	})
	r.POST("/v1/videos", h.Submit("video", false))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("POST", "/v1/videos", strings.NewReader(`{"model":"video-720p","prompt":"https://private-provider.example","duration":5,"callback_url":"https://private-provider.example"}`)))
	require.Equal(t, 400, w.Code)
	require.NotContains(t, w.Body.String(), "private-provider")
}
