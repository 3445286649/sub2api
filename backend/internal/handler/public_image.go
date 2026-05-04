package handler

import (
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

var loucerImageProxyHTTPClient = &http.Client{Timeout: 30 * time.Second}

func ServePublicImage(c *gin.Context) {
	imageID := strings.TrimSpace(c.Param("image_id"))
	index, err := strconv.Atoi(strings.TrimSpace(c.Param("index")))
	if imageID == "" || err != nil || index < 0 {
		c.Status(http.StatusNotFound)
		return
	}

	entry, ok := service.DefaultPublicImageStore().Get(imageID, index)
	if !ok {
		c.Status(http.StatusNotFound)
		return
	}

	if match := strings.TrimSpace(c.GetHeader("If-None-Match")); match != "" && match == entry.ETag {
		c.Status(http.StatusNotModified)
		return
	}

	c.Header("Cache-Control", "private, max-age=86400")
	c.Header("ETag", entry.ETag)
	c.Data(http.StatusOK, entry.MimeType, entry.Data)
}

func ServeLoucerImageProxy(c *gin.Context) {
	imagePath := strings.TrimSpace(c.Param("image_path"))
	if imagePath == "" || imagePath == "/" {
		c.Status(http.StatusNotFound)
		return
	}
	if !strings.HasPrefix(imagePath, "/") {
		imagePath = "/" + imagePath
	}

	target := url.URL{
		Scheme:   "https",
		Host:     "image.loucer.cn",
		Path:     imagePath,
		RawQuery: c.Request.URL.RawQuery,
	}
	req, err := http.NewRequestWithContext(c.Request.Context(), http.MethodGet, target.String(), nil)
	if err != nil {
		c.Status(http.StatusBadRequest)
		return
	}
	req.Header.Set("User-Agent", "sub2api-image-proxy")

	resp, err := loucerImageProxyHTTPClient.Do(req)
	if err != nil {
		c.Status(http.StatusBadGateway)
		return
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		c.Status(resp.StatusCode)
		return
	}

	contentType := strings.TrimSpace(resp.Header.Get("Content-Type"))
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	c.Header("Cache-Control", "private, max-age=86400")
	c.Header("Content-Type", contentType)
	if length := strings.TrimSpace(resp.Header.Get("Content-Length")); length != "" {
		c.Header("Content-Length", length)
	}
	c.Status(http.StatusOK)
	_, _ = io.Copy(c.Writer, resp.Body)
}
