package service

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/tlsfingerprint"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"
)

type deepSeekLiveUpstream struct{ client *http.Client }

func (u deepSeekLiveUpstream) Do(req *http.Request, _ string, _ int64, _ int) (*http.Response, error) {
	return u.client.Do(req)
}
func (u deepSeekLiveUpstream) DoWithTLS(req *http.Request, proxy string, accountID int64, concurrency int, _ *tlsfingerprint.Profile) (*http.Response, error) {
	return u.Do(req, proxy, accountID, concurrency)
}

// TestDeepSeekMediaLive is opt-in because it consumes real upstream quota.
// Supply DEEPSEEK_TEST_URL and DEEPSEEK_TEST_KEY only in the test process environment.
func TestDeepSeekMediaLive(t *testing.T) {
	key, baseURL := os.Getenv("DEEPSEEK_TEST_KEY"), os.Getenv("DEEPSEEK_TEST_URL")
	if key == "" || baseURL == "" {
		t.Skip("live upstream credentials were not supplied")
	}
	gin.SetMode(gin.TestMode)
	svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: deepSeekLiveUpstream{client: &http.Client{Timeout: 190 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}}
	account := &Account{ID: 1, Platform: PlatformDeepseek, Type: AccountTypeAPIKey, Credentials: map[string]any{"api_key": key, "base_url": baseURL}}
	forward := func(tool DeepSeekTool, body []byte, contentType string) ([]byte, *DeepSeekToolUsage) {
		t.Helper()
		recorder := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(recorder)
		c.Request = httptest.NewRequest("POST", "/v1/tools/"+string(tool), bytes.NewReader(body))
		ctx, cancel := context.WithTimeout(context.Background(), 190*time.Second)
		defer cancel()
		result, err := svc.ForwardDeepSeekMediaTool(ctx, c, account, tool, body, contentType)
		require.NoError(t, err, "tool %s", tool)
		require.Equal(t, 200, recorder.Code, "tool %s", tool)
		require.NotNil(t, result, "tool %s returned no billable result", tool)
		t.Logf("tool=%s status=%d response_bytes=%d quantity=%d unit=%s", tool, recorder.Code, recorder.Body.Len(), result.ToolUsage.Quantity, result.ToolUsage.Unit)
		if dir := os.Getenv("DEEPSEEK_TEST_OUTPUT_DIR"); dir != "" {
			require.NoError(t, os.MkdirAll(dir, 0700))
			extension := ".json"
			if tool == DeepSeekToolTTS {
				extension = ".wav"
			}
			require.NoError(t, os.WriteFile(filepath.Join(dir, string(tool)+extension), recorder.Body.Bytes(), 0600))
		}
		return recorder.Body.Bytes(), result.ToolUsage
	}
	wav, ttsUsage := forward(DeepSeekToolTTS, []byte(`{"text":"本地测试","voice_id":"stella","format":"wav"}`), "application/json")
	require.Equal(t, int64(8), ttsUsage.Quantity)
	asrBody, asrContentType := deepSeekTestMultipart(t, DeepSeekToolASR, wav, nil)
	_, asrUsage := forward(DeepSeekToolASR, asrBody, asrContentType)
	require.Positive(t, asrUsage.Quantity)
	picture := image.NewRGBA(image.Rect(0, 0, 300, 100))
	draw.Draw(picture, picture.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	(&font.Drawer{Dst: picture, Src: image.NewUniform(color.Black), Face: basicfont.Face7x13, Dot: fixed.P(30, 50)}).DrawString("LOCAL TEST 123")
	var pngData bytes.Buffer
	require.NoError(t, png.Encode(&pngData, picture))
	ocrBody, ocrContentType := deepSeekTestMultipart(t, DeepSeekToolOCR, pngData.Bytes(), nil)
	_, ocrUsage := forward(DeepSeekToolOCR, ocrBody, ocrContentType)
	require.Equal(t, int64(1), ocrUsage.Quantity)
}
