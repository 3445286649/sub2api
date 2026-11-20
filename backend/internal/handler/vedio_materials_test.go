package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"github.com/Wei-Shaw/sub2api/internal/config"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

type materialHandlerStore struct {
	service.VedioTaskStore
	service.VedioMaterialStore
	material  *service.VedioMaterial
	deleting  bool
	deleteErr error
}

func (s *materialHandlerStore) ReserveMaterial(_ context.Context, m *service.VedioMaterial) error {
	c := *m
	s.material = &c
	return nil
}
func (s *materialHandlerStore) CompleteMaterial(_ context.Context, m *service.VedioMaterial) error {
	c := *m
	s.material = &c
	return nil
}

func (s *materialHandlerStore) GetMaterial(_ context.Context, id string, user, key, group int64) (*service.VedioMaterial, error) {
	m := s.material
	if id != m.ID || user != m.UserID || key != m.APIKeyID || group != m.GroupID {
		return nil, service.ErrVedioNotFound
	}
	return m, nil
}
func (s *materialHandlerStore) DeleteMaterial(ctx context.Context, id string, user, key, group int64) error {
	_, err := s.GetMaterial(ctx, id, user, key, group)
	if err != nil {
		return err
	}
	if s.deleting {
		return service.ErrVedioConflict
	}
	return s.deleteErr
}

func TestVedioMaterialHandlerOwnershipAndErrorBoundary(t *testing.T) {
	gin.SetMode(gin.TestMode)
	id := "material_" + uuid.NewString()
	store := &materialHandlerStore{deleteErr: errors.New("https://private-provider.example/secret"), material: &service.VedioMaterial{ID: id, UserID: 1, APIKeyID: 2, GroupID: 3, Kind: "video", State: "ready", URL: "https://private-provider.example/secret", Expires: time.Now().Add(time.Hour)}}
	h := NewVedioHandler(service.NewVedioService(store, nil, nil, nil, nil, nil, nil, nil), nil)
	for _, tc := range []struct {
		name   string
		key    *service.APIKey
		method string
		status int
	}{
		{"owner", &service.APIKey{ID: 2, UserID: 1, User: &service.User{ID: 1}, Group: &service.Group{ID: 3, Platform: service.PlatformVedio}}, "GET", 200},
		{"other-key", &service.APIKey{ID: 9, UserID: 1, User: &service.User{ID: 1}, Group: &service.Group{ID: 3, Platform: service.PlatformVedio}}, "GET", 404},
		{"other-user", &service.APIKey{ID: 2, UserID: 9, User: &service.User{ID: 9}, Group: &service.Group{ID: 3, Platform: service.PlatformVedio}}, "GET", 404},
		{"other-group", &service.APIKey{ID: 2, UserID: 1, User: &service.User{ID: 1}, Group: &service.Group{ID: 9, Platform: service.PlatformVedio}}, "GET", 404},
		{"other-platform", &service.APIKey{ID: 2, UserID: 1, Group: &service.Group{ID: 3, Platform: service.PlatformOpenAI}}, "GET", 403},
		{"no-auth", nil, "GET", 401},
		{"delete-failure", &service.APIKey{ID: 2, UserID: 1, User: &service.User{ID: 1}, Group: &service.Group{ID: 3, Platform: service.PlatformVedio}}, "DELETE", 503},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := gin.New()
			r.Use(func(c *gin.Context) {
				if tc.key != nil {
					c.Set(string(middleware.ContextKeyAPIKey), tc.key)
				}
			})
			r.GET("/v1/media/materials/:material_id", h.GetMaterial)
			r.DELETE("/v1/media/materials/:material_id", h.DeleteMaterial)
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest(tc.method, "/v1/media/materials/"+id, nil))
			require.Equal(t, tc.status, w.Code)
			require.NotContains(t, w.Body.String(), "private-provider")
			require.NotContains(t, w.Body.String(), "secret")
		})
	}
}

type materialSettings struct{ service.SettingRepository }

func (materialSettings) GetValue(context.Context, string) (string, error) { return "", nil }

type materialHTTPStorage struct{ bytes int }

func (s *materialHTTPStorage) Save(_ context.Context, key, mime string, data []byte) (string, error) {
	s.bytes = len(data)
	return "https://our-cdn.example/" + key, nil
}
func (s *materialHTTPStorage) Delete(context.Context, string) error { return nil }

func TestVedioMaterialHTTPUploadAndStatus(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store := &materialHandlerStore{}
	objects := &materialHTTPStorage{}
	storage := service.NewImageStorageSettingService(materialSettings{}, nil, nil, func(context.Context, *config.ImageStorageConfig) (service.ImageStorage, error) { return objects, nil }, config.ImageStorageConfig{Enabled: true, Bucket: "test", AccessKeyID: "fixture", SecretAccessKey: "fixture", Prefix: "references"})
	h := NewVedioHandler(service.NewVedioService(store, nil, nil, nil, nil, nil, nil, storage), nil)
	key := &service.APIKey{ID: 2, UserID: 1, User: &service.User{ID: 1}, Group: &service.Group{ID: 3, Platform: service.PlatformVedio}}
	r := gin.New()
	r.Use(func(c *gin.Context) { c.Set(string(middleware.ContextKeyAPIKey), key) }, h.EndpointGuard)
	r.POST("/v1/media/materials", h.UploadMaterial)
	r.GET("/v1/media/materials/:material_id", h.GetMaterial)
	var imageBytes bytes.Buffer
	require.NoError(t, png.Encode(&imageBytes, image.NewRGBA(image.Rect(0, 0, 300, 300))))
	upload := httptest.NewRecorder()
	r.ServeHTTP(upload, httptest.NewRequest("POST", "/v1/media/materials", bytes.NewReader(imageBytes.Bytes())))
	require.Equal(t, 201, upload.Code, upload.Body.String())
	require.Equal(t, imageBytes.Len(), objects.bytes)
	var response map[string]any
	require.NoError(t, json.Unmarshal(upload.Body.Bytes(), &response))
	require.Equal(t, "ready", response["status"])
	id := response["id"].(string)
	require.True(t, strings.HasPrefix(id, "material_"))
	require.NotContains(t, upload.Body.String(), "our-cdn")
	status := httptest.NewRecorder()
	r.ServeHTTP(status, httptest.NewRequest("GET", "/v1/media/materials/"+id, nil))
	require.Equal(t, 200, status.Code)
	require.NotContains(t, status.Body.String(), "our-cdn")
}

func TestVedioMaterialUploadRefusesWrongPlatform(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewVedioHandler(nil, nil)
	for _, platform := range []string{service.PlatformOpenAI, service.PlatformComposite} {
		r := gin.New()
		r.Use(func(c *gin.Context) {
			c.Set(string(middleware.ContextKeyAPIKey), &service.APIKey{Group: &service.Group{Platform: platform}})
		})
		r.POST("/v1/media/materials", h.UploadMaterial)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/v1/media/materials", strings.NewReader("binary")))
		require.Equal(t, 403, w.Code)
	}
}
