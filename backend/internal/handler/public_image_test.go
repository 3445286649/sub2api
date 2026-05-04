package handler

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestServePublicImage(t *testing.T) {
	gin.SetMode(gin.TestMode)

	imageID := service.NewPublicImageResponseID()
	url, err := service.DefaultPublicImageStore().StoreBase64(imageID, 0, "aGVsbG8=", "png")
	require.NoError(t, err)
	require.Contains(t, url, imageID)

	req := httptest.NewRequest(http.MethodGet, url, nil)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Params = gin.Params{
		{Key: "image_id", Value: imageID},
		{Key: "index", Value: "0"},
	}
	c.Request = req

	ServePublicImage(c)

	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, "image/png", rec.Header().Get("Content-Type"))
	require.Equal(t, "hello", rec.Body.String())
	require.NotEmpty(t, rec.Header().Get("ETag"))
}

func TestServeLoucerImageProxy(t *testing.T) {
	gin.SetMode(gin.TestMode)

	originalClient := loucerImageProxyHTTPClient
	t.Cleanup(func() { loucerImageProxyHTTPClient = originalClient })

	loucerImageProxyHTTPClient = &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			require.Equal(t, "image.loucer.cn", r.Host)
			require.Equal(t, "/generated/test.png", r.URL.Path)
			require.Equal(t, "v=1", r.URL.RawQuery)
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"image/png"}},
				Body:       io.NopCloser(strings.NewReader("png-data")),
				Request:    r,
			}, nil
		}),
	}

	req := httptest.NewRequest(http.MethodGet, "/direct-image-loucer/generated/test.png?v=1", nil)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Params = gin.Params{{Key: "image_path", Value: "/generated/test.png"}}
	c.Request = req

	ServeLoucerImageProxy(c)

	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, "image/png", rec.Header().Get("Content-Type"))
	require.Equal(t, "png-data", rec.Body.String())
}
