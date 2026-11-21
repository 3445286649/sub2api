package repository

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestVedioStudioS3ObjectDownloadAndRange(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/media/assets/result", r.URL.Path)
		if r.Method == http.MethodPut {
			w.WriteHeader(200)
			return
		}
		if r.Header.Get("Range") == "bytes=999-" {
			w.Header().Set("Content-Type", "application/xml")
			w.WriteHeader(416)
			_, _ = io.WriteString(w, "<Error><Code>InvalidRange</Code><Message>private details</Message></Error>")
			return
		}
		w.Header().Set("Content-Type", "video/mp4")
		if r.Header.Get("Range") == "bytes=0-2" {
			w.Header().Set("Content-Range", "bytes 0-2/5")
			w.WriteHeader(206)
			_, _ = io.WriteString(w, "med")
			return
		}
		_, _ = io.WriteString(w, "media")
	}))
	defer server.Close()
	storage, err := NewS3ImageStorage(context.Background(), &config.ImageStorageConfig{Endpoint: server.URL, Region: "test", Bucket: "media", AccessKeyID: "fixture", SecretAccessKey: "fixture", ForcePathStyle: true, PublicBaseURL: "https://our-cdn.example"})
	require.NoError(t, err)
	url, err := storage.Save(context.Background(), "assets/result", "video/mp4", []byte("media"))
	require.NoError(t, err)
	require.Equal(t, "https://our-cdn.example/assets/result", url)
	reader, err := storage.OpenMedia(context.Background(), "assets/result", "bytes=0-2")
	require.NoError(t, err)
	defer reader.Body.Close()
	data, err := io.ReadAll(reader.Body)
	require.NoError(t, err)
	require.Equal(t, "med", string(data))
	require.Equal(t, "bytes 0-2/5", reader.ContentRange)
	_, err = storage.OpenMedia(context.Background(), "assets/result", "bytes=999-")
	require.ErrorIs(t, err, service.ErrVedioInvalidRange)
}
