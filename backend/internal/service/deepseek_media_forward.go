package service

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

// ForwardDeepSeekMediaTool drains accepted work even after the client disconnects,
// so OCR completion and its money event retain the same lifetime.
func (s *OpenAIGatewayService) ForwardDeepSeekMediaTool(ctx context.Context, c *gin.Context, account *Account, tool DeepSeekTool, body []byte, contentType string) (*OpenAIForwardResult, error) {
	if s == nil || c == nil || account == nil {
		return nil, errors.New("service, context and account are required")
	}
	if account.Platform != PlatformDeepseek || account.Type != AccountTypeAPIKey || !account.IsMultiProtocolAPIKey() {
		return nil, errors.New("DeepSeek API key account is required")
	}
	requestUsage, err := ValidateDeepSeekMediaRequest(tool, contentType, body)
	if err != nil {
		return nil, err
	}
	baseURL, err := s.validateUpstreamBaseURL(account.GetOpenAIBaseURL())
	if err != nil {
		return nil, err
	}
	key := strings.TrimSpace(account.GetOpenAIProtocolAPIKey())
	if key == "" {
		return nil, errors.New("DeepSeek API key is missing")
	}
	endpoint := "/v1/tools/" + string(tool)
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, buildOpenAIEndpointURL(baseURL, endpoint), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Authorization", "Bearer "+key)
	request.Header.Set("Content-Type", contentType)
	request.Header.Set("Accept", "application/json, audio/*")
	SetActualOpenAIUpstreamEndpoint(c, endpoint)
	proxyURL := ""
	if account.ProxyID != nil && account.Proxy != nil {
		proxyURL = account.Proxy.URL()
	}
	started := time.Now()
	response, err := s.doOpenAIUpstream(request, proxyURL, account)
	SetOpsLatencyMs(c, OpsUpstreamLatencyMsKey, time.Since(started).Milliseconds())
	if err != nil {
		return nil, fmt.Errorf("DeepSeek media upstream transport failed: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		data, err := ReadUpstreamResponseBody(response.Body, s.cfg, c, openAITooLargeError)
		if err != nil {
			return nil, err
		}
		switch response.StatusCode {
		case http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound, http.StatusTooManyRequests:
			return nil, &UpstreamFailoverError{StatusCode: response.StatusCode, ResponseBody: data}
		}
		writeOpenAIPassthroughResponseHeaders(c.Writer.Header(), response.Header, s.responseHeaderFilter)
		c.Data(response.StatusCode, "application/json", data)
		return nil, nil
	}
	responseType := response.Header.Get("Content-Type")
	if tool == DeepSeekToolTTS && !strings.HasPrefix(responseType, "audio/") && !strings.HasPrefix(responseType, "application/octet-stream") {
		return nil, errors.New("DeepSeek TTS returned an invalid audio content type")
	}
	writeOpenAIPassthroughResponseHeaders(c.Writer.Header(), response.Header, s.responseHeaderFilter)
	c.Header("Content-Length", "")
	c.Header("X-Accel-Buffering", "no")
	if tool != DeepSeekToolTTS {
		responseType = "application/json"
	}
	c.Header("Content-Type", responseType)
	var responseBody bytes.Buffer
	var total int64
	clientConnected := true
	buffer := make([]byte, 32<<10)
	limit := resolveUpstreamResponseReadLimit(s.cfg)
	if tool == DeepSeekToolTTS {
		limit = min(limit, 90<<20)
	}
	for {
		n, readErr := response.Body.Read(buffer)
		total += int64(n)
		if total > limit {
			return nil, errors.New("DeepSeek media response exceeds size limit")
		}
		if n > 0 {
			chunk := buffer[:n]
			if tool != DeepSeekToolTTS {
				_, _ = responseBody.Write(chunk)
			}
			if clientConnected {
				if _, err := c.Writer.Write(chunk); err != nil {
					clientConnected = false
				} else {
					c.Writer.Flush()
				}
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return nil, fmt.Errorf("DeepSeek media response interrupted: %w", readErr)
		}
	}
	if total == 0 {
		return nil, errors.New("DeepSeek media response is empty")
	}
	if response.ContentLength > 0 && response.ContentLength != total {
		return nil, errors.New("DeepSeek media response is truncated")
	}
	upstreamID := strings.TrimSpace(response.Header.Get("x-request-id"))
	if tool != DeepSeekToolTTS {
		data := responseBody.Bytes()
		if !gjson.ValidBytes(data) || !gjson.ParseBytes(data).IsObject() {
			return nil, errors.New("DeepSeek media returned invalid JSON")
		}
		if value := gjson.GetBytes(data, "error"); value.Exists() && value.Type != gjson.Null {
			return nil, nil
		}
		if tool == DeepSeekToolASR {
			duration := gjson.GetBytes(data, "duration_ms")
			if duration.Type != gjson.Number || duration.Int() <= 0 || duration.Int() > 120000 || duration.Float() != float64(duration.Int()) || gjson.GetBytes(data, "text").Type != gjson.String {
				return nil, errors.New("invalid ASR result")
			}
			requestUsage.DurationMS = duration.Int()
			requestUsage.Quantity = (duration.Int() + 999) / 1000
			upstreamID = firstNonEmpty(upstreamID, gjson.GetBytes(data, "request_id").String())
		} else {
			pages := gjson.GetBytes(data, "page_count")
			pageResults := gjson.GetBytes(data, "pages")
			if pages.Type != gjson.Number || pages.Int() < 0 || pages.Int() > 1000 || pages.Float() != float64(pages.Int()) || !pageResults.IsArray() || int64(len(pageResults.Array())) != pages.Int() {
				return nil, errors.New("invalid OCR page count")
			}
			requestUsage.Quantity = pages.Int()
			upstreamID = firstNonEmpty(upstreamID, gjson.GetBytes(data, "id").String())
		}
	}
	if upstreamID == "" {
		upstreamID = generateRequestID()
	}
	model := "deepseek-tool-" + string(tool)
	return &OpenAIForwardResult{
		RequestID:       "deepseek_tool:" + string(tool) + ":" + upstreamID,
		UpstreamHeaders: response.Header, Model: model, UpstreamModel: model,
		Duration: time.Since(started), ToolUsage: requestUsage,
	}, nil
}
