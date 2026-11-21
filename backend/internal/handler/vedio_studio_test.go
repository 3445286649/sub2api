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

type studioHandlerStore struct {
	vedioHandlerStore
	calls int
}

func (s *studioHandlerStore) FindByIdempotency(ctx context.Context, user, key int64, id string) (*service.VedioTask, error) {
	s.calls++
	if s.task == nil || s.task.IdempotencyKey != id {
		return nil, service.ErrVedioNotFound
	}
	return s.Get(ctx, s.task.ID, user, key)
}
func (s *studioHandlerStore) List(_ context.Context, user, key int64, _ service.VedioTaskFilter) ([]*service.VedioTask, bool, error) {
	s.calls++
	if s.task == nil || s.task.UserID != user || s.task.APIKeyID != key {
		return []*service.VedioTask{}, false, nil
	}
	return []*service.VedioTask{s.task}, true, nil
}

func TestVedioStudioRecoveryHTTPAndNoProviderDisclosure(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store := &studioHandlerStore{vedioHandlerStore: vedioHandlerStore{task: &service.VedioTask{ID: "vedio_ours", IdempotencyKey: "request-1", UserID: 1, APIKeyID: 2, Kind: "audio", State: "uncertain", Items: []service.VedioItem{{UpstreamID: "provider-task", URL: "https://provider-private.example/secret", State: "processing"}}}}}
	h := NewVedioHandler(service.NewVedioService(store, nil, nil, nil, nil, nil, nil, nil), nil)
	for _, tc := range []struct {
		name, method, path, body string
		key                      *service.APIKey
		status                   int
	}{
		{"list", "GET", "/v1/media/tasks?limit=1", "", &service.APIKey{UserID: 1, ID: 2}, 200},
		{"lookup", "POST", "/v1/media/tasks/lookup", `{"idempotency_key":"request-1"}`, &service.APIKey{UserID: 1, ID: 2}, 200},
		{"foreign-list", "GET", "/v1/media/tasks", "", &service.APIKey{UserID: 1, ID: 3}, 200},
		{"foreign-lookup", "POST", "/v1/media/tasks/lookup", `{"idempotency_key":"request-1"}`, &service.APIKey{UserID: 9, ID: 2}, 404},
		{"limit", "GET", "/v1/media/tasks?limit=101", "", &service.APIKey{UserID: 1, ID: 2}, 400},
		{"duplicate", "GET", "/v1/media/tasks?status=completed&status=failed", "", &service.APIKey{UserID: 1, ID: 2}, 400},
		{"filter-injection", "GET", "/v1/media/tasks?status=%27%20OR%201=1", "", &service.APIKey{UserID: 1, ID: 2}, 400},
		{"no-auth", "GET", "/v1/media/tasks", "", nil, 401},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := gin.New()
			r.Use(func(c *gin.Context) {
				if tc.key != nil {
					c.Set(string(middleware.ContextKeyAPIKey), tc.key)
				}
			})
			r.GET("/v1/media/tasks", h.List)
			r.POST("/v1/media/tasks/lookup", h.Lookup)
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body)))
			require.Equal(t, tc.status, w.Code, w.Body.String())
			require.NotContains(t, w.Body.String(), "provider-task")
			require.NotContains(t, w.Body.String(), "provider-private")
			if tc.name == "foreign-list" {
				require.Contains(t, w.Body.String(), `"data":[]`)
			}
		})
	}
}

func TestVedioStudioContentRangeValidation(t *testing.T) {
	for _, value := range []string{"", "bytes=0-9", "bytes=1-", "bytes=-10"} {
		require.True(t, validVedioRange(value), value)
	}
	for _, value := range []string{"bytes=-", "bytes=-0", "bytes=9-0", "bytes=0-1,2-3", "items=0-1", "bytes=+1-3", "bytes=0-999999999999999999999999", "bytes=0-1\r\nX-Test: yes"} {
		require.False(t, validVedioRange(value), value)
	}
}

func TestVedioStudioRejectsInvalidQuoteBeforeSubmission(t *testing.T) {
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set(string(middleware.ContextKeyAPIKey), &service.APIKey{UserID: 1, ID: 2, Group: &service.Group{Platform: service.PlatformVedio}})
	})
	r.POST("/v1/videos", NewVedioHandler(nil, nil).Submit("video", false))
	request := httptest.NewRequest(http.MethodPost, "/v1/videos", strings.NewReader(`{"model":"video-720p","prompt":"river","duration":5}`))
	request.Header.Set("X-Media-Quote-Hash", "https://private-provider.example/secret")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, request)
	require.Equal(t, 400, w.Code)
	require.Contains(t, w.Body.String(), "invalid_quote")
	require.NotContains(t, w.Body.String(), "private-provider")
}
