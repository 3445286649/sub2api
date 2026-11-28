package service

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestDeepSeekTTSRequestAndBillableCharacters(t *testing.T) {
	usage, err := ValidateDeepSeekMediaRequest(DeepSeekToolTTS, "application/json", []byte(`{"text":"你好 A","voice_id":"stella","format":"wav"}`))
	require.NoError(t, err)
	require.Equal(t, int64(6), usage.Quantity)
	for _, body := range []string{
		`{"text":""}`, `{"text":"hello","text":"other"}`, `{"text":"hello","format":"mp3"}`,
		`{"text":"hello","voice_id":"unknown"}`, `{"text":"hello","filter_markdown":"true"}`,
		`{"text":"hello","stream":true}`, `{"text":"hello","model":"deepseek-chat"}`,
	} {
		_, err := ValidateDeepSeekMediaRequest(DeepSeekToolTTS, "application/json", []byte(body))
		require.Error(t, err, body)
	}
}

func TestDeepSeekMediaRequiresPriceBeforeEnabling(t *testing.T) {
	group := &Group{Platform: PlatformDeepseek, RateMultiplier: 1, AllowDeepSeekTTS: true}
	require.Error(t, ValidateDeepSeekMediaPricing(group))
	zero := float64(0)
	group.DeepSeekToolPricing = map[string]domain.DeepSeekToolPricing{"tts": {Mode: "fixed", PricePerMillionChars: &zero}}
	require.NoError(t, ValidateDeepSeekMediaPricing(group))
}

func deepSeekTestWAV(milliseconds int) []byte {
	data := make([]byte, 44+32*milliseconds)
	copy(data, "RIFF")
	binary.LittleEndian.PutUint32(data[4:8], uint32(len(data)-8))
	copy(data[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(data[16:20], 16)
	binary.LittleEndian.PutUint16(data[20:22], 1)
	binary.LittleEndian.PutUint16(data[22:24], 1)
	binary.LittleEndian.PutUint32(data[24:28], 16000)
	binary.LittleEndian.PutUint32(data[28:32], 32000)
	binary.LittleEndian.PutUint16(data[32:34], 2)
	binary.LittleEndian.PutUint16(data[34:36], 16)
	copy(data[36:], "data")
	binary.LittleEndian.PutUint32(data[40:44], uint32(len(data)-44))
	return data
}

func deepSeekTestMultipart(t *testing.T, tool DeepSeekTool, data []byte, extra map[string]string) ([]byte, string) {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	file, err := writer.CreateFormFile("file", "fixture.wav")
	require.NoError(t, err)
	_, err = file.Write(data)
	require.NoError(t, err)
	if tool == DeepSeekToolOCR {
		require.NoError(t, writer.WriteField("purpose", "text_recognition"))
	}
	for key, value := range extra {
		require.NoError(t, writer.WriteField(key, value))
	}
	require.NoError(t, writer.Close())
	return body.Bytes(), writer.FormDataContentType()
}

func TestDeepSeekMediaUploadValidation(t *testing.T) {
	data := deepSeekTestWAV(3200)
	body, contentType := deepSeekTestMultipart(t, DeepSeekToolASR, data, nil)
	usage, err := ValidateDeepSeekMediaRequest(DeepSeekToolASR, contentType, body)
	require.NoError(t, err)
	require.Equal(t, int64(4), usage.Quantity)
	streaming := deepSeekTestWAV(3200)
	binary.LittleEndian.PutUint32(streaming[4:8], ^uint32(0))
	binary.LittleEndian.PutUint32(streaming[40:44], ^uint32(0))
	seconds, err := deepSeekAudioReservationSeconds(streaming)
	require.NoError(t, err)
	require.Equal(t, int64(4), seconds)

	for _, data := range [][]byte{[]byte("invalid"), deepSeekTestWAV(120001), append(deepSeekTestWAV(1000), 1)} {
		body, contentType := deepSeekTestMultipart(t, DeepSeekToolASR, data, nil)
		_, err := ValidateDeepSeekMediaRequest(DeepSeekToolASR, contentType, body)
		require.Error(t, err)
	}
	body, contentType = deepSeekTestMultipart(t, DeepSeekToolOCR, []byte("%PDF-1.7 fixture"), nil)
	usage, err = ValidateDeepSeekMediaRequest(DeepSeekToolOCR, contentType, body)
	require.NoError(t, err)
	require.Equal(t, int64(1000), usage.Quantity)
	for _, tool := range []DeepSeekTool{DeepSeekToolASR, DeepSeekToolOCR} {
		body, contentType = deepSeekTestMultipart(t, tool, data, map[string]string{"stream": "false"})
		_, err := ValidateDeepSeekMediaRequest(tool, contentType, body)
		require.Error(t, err)
	}
}

func TestDeepSeekMediaPricingAndReservationMatch(t *testing.T) {
	price, independentRate := 3.6, 0.5
	for _, tool := range []DeepSeekTool{DeepSeekToolASR, DeepSeekToolTTS, DeepSeekToolOCR} {
		for _, mode := range []string{DeepSeekToolRateGroup, DeepSeekToolRateFixed, DeepSeekToolRateIndependent} {
			entry := domain.DeepSeekToolPricing{Mode: mode, RateMultiplier: &independentRate}
			switch tool {
			case DeepSeekToolASR:
				entry.PricePerHour = &price
			case DeepSeekToolTTS:
				entry.PricePerMillionChars = &price
			case DeepSeekToolOCR:
				entry.PricePerThousandPages = &price
			}
			pricing, err := NormalizeDeepSeekToolPricing(map[string]domain.DeepSeekToolPricing{string(tool): entry})
			require.NoError(t, err)
			key := &APIKey{Group: &Group{Platform: PlatformDeepseek, RateMultiplier: 3, DeepSeekToolPricing: pricing}}
			groupID := int64(1)
			key.GroupID = &groupID
			usage := &DeepSeekToolUsage{Tool: tool, Quantity: 4}
			d := inflightEstimateDeps{userGroupRate: func(context.Context, int64, int64, float64) float64 { return 3 }}
			key.User = &User{ID: 1}
			cost, err := deepSeekMediaCost(key, usage, d.baseRate(context.Background(), key))
			require.NoError(t, err)
			estimated, priced := d.estimate(context.Background(), key, InflightEstimateRequest{ToolUsage: usage})
			require.True(t, priced)
			require.Equal(t, cost.ActualCost, estimated)
			service := &OpenAIGatewayService{}
			actual, err := service.calculateOpenAIRecordUsageCost(context.Background(), &OpenAIForwardResult{ToolUsage: usage}, key, nil, 12, 1, 1, d.baseRate(context.Background(), key), UsageTokens{}, "", nil, false, time.Time{})
			require.NoError(t, err)
			require.Equal(t, cost, actual)
		}
	}
}

type deepSeekFlushWriter struct {
	*httptest.ResponseRecorder
	flushed    chan struct{}
	failWrites bool
}

func (w *deepSeekFlushWriter) Write(data []byte) (int, error) {
	if w.failWrites {
		return 0, errors.New("client disconnected")
	}
	return w.ResponseRecorder.Write(data)
}

func (w *deepSeekFlushWriter) Flush() {
	select {
	case <-w.flushed:
	default:
		close(w.flushed)
	}
	w.ResponseRecorder.Flush()
}

func TestDeepSeekMediaFlushesBeforeUpstreamCompletes(t *testing.T) {
	for _, tool := range []DeepSeekTool{DeepSeekToolTTS, DeepSeekToolOCR} {
		t.Run(string(tool), func(t *testing.T) {
			writer := &deepSeekFlushWriter{ResponseRecorder: httptest.NewRecorder(), flushed: make(chan struct{})}
			reader, pipeWriter := io.Pipe()
			defer reader.Close()
			finished := make(chan error, 1)
			go func() {
				defer pipeWriter.Close()
				_, err := pipeWriter.Write([]byte("\n"))
				if err != nil {
					finished <- err
					return
				}
				select {
				case <-writer.flushed:
				case <-time.After(2 * time.Second):
					finished <- errors.New("first chunk was buffered")
					return
				}
				data := "audio"
				if tool == DeepSeekToolOCR {
					data = `{"id":"ocr-id","page_count":1,"pages":[{"index":0}]}`
				}
				_, err = pipeWriter.Write([]byte(data))
				finished <- err
			}()
			contentType, responseType := "application/json", "audio/wav"
			body := []byte(`{"text":"hello"}`)
			if tool == DeepSeekToolOCR {
				body, contentType = deepSeekTestMultipart(t, tool, []byte("%PDF-1.7 fixture"), nil)
				responseType = "application/json"
			}
			upstream := &httpUpstreamRecorder{resp: &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{responseType}}, Body: reader}}
			svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream}
			account := &Account{ID: 1, Platform: PlatformDeepseek, Type: AccountTypeAPIKey, Credentials: map[string]any{"api_key": "sk-test", "base_url": "https://example.com/v1"}}
			c, _ := gin.CreateTestContext(writer)
			c.Request = httptest.NewRequest("POST", "/v1/tools/"+string(tool), bytes.NewReader(body))
			result, err := svc.ForwardDeepSeekMediaTool(context.Background(), c, account, tool, body, contentType)
			require.NoError(t, err)
			require.NotNil(t, result)
			require.NoError(t, <-finished)
		})
	}
}

func TestDeepSeekMediaDrainsOCRAfterClientWriteFailure(t *testing.T) {
	writer := &deepSeekFlushWriter{ResponseRecorder: httptest.NewRecorder(), flushed: make(chan struct{}), failWrites: true}
	body, contentType := deepSeekTestMultipart(t, DeepSeekToolOCR, []byte("%PDF-1.7 fixture"), nil)
	upstream := &httpUpstreamRecorder{resp: &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader("\n" + `{"id":"ocr-id","page_count":1,"pages":[{"index":0}]}`))}}
	svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream}
	account := &Account{ID: 1, Platform: PlatformDeepseek, Type: AccountTypeAPIKey, Credentials: map[string]any{"api_key": "sk-test", "base_url": "https://example.com/v1"}}
	c, _ := gin.CreateTestContext(writer)
	c.Request = httptest.NewRequest("POST", "/v1/tools/ocr", bytes.NewReader(body))
	result, err := svc.ForwardDeepSeekMediaTool(context.Background(), c, account, DeepSeekToolOCR, body, contentType)
	require.NoError(t, err)
	require.Equal(t, int64(1), result.ToolUsage.Quantity)
}

func TestDeepSeekTTSIncompleteResponseHasNoBillableResult(t *testing.T) {
	for _, length := range []int64{0, 100} {
		responseBody := io.NopCloser(strings.NewReader("audio"))
		if length == 0 {
			responseBody = &passthroughCloseTrackingReadCloser{Reader: io.MultiReader(strings.NewReader("audio"), passthroughErrReadCloser{})}
		}
		upstream := &httpUpstreamRecorder{resp: &http.Response{StatusCode: 200, ContentLength: length, Header: http.Header{"Content-Type": []string{"audio/wav"}}, Body: responseBody}}
		svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream}
		account := &Account{ID: 1, Platform: PlatformDeepseek, Type: AccountTypeAPIKey, Credentials: map[string]any{"api_key": "sk-test", "base_url": "https://example.com/v1"}}
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest("POST", "/v1/tools/tts", strings.NewReader(`{"text":"hello"}`))
		result, err := svc.ForwardDeepSeekMediaTool(context.Background(), c, account, DeepSeekToolTTS, []byte(`{"text":"hello"}`), "application/json")
		require.Error(t, err)
		require.Nil(t, result)
	}
}

func TestDeepSeekMediaForwardUnitsAndBusinessErrors(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		name     string
		tool     DeepSeekTool
		response string
		quantity int64
		billable bool
	}{
		{"asr", DeepSeekToolASR, `{"request_id":"asr-id","text":"hello","duration_ms":3200}`, 4, true},
		{"ocr", DeepSeekToolOCR, "\n\n" + `{"id":"ocr-id","page_count":2,"pages":[{"index":0},{"index":1}]}`, 2, true},
		{"ocr business error", DeepSeekToolOCR, "\n" + `{"error":{"message":"timeout"}}`, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			file := deepSeekTestWAV(3200)
			if tc.tool == DeepSeekToolOCR {
				file = []byte("%PDF-1.7 fixture")
			}
			body, contentType := deepSeekTestMultipart(t, tc.tool, file, nil)
			upstream := &httpUpstreamRecorder{resp: &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(tc.response))}}
			svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream}
			account := &Account{ID: 1, Platform: PlatformDeepseek, Type: AccountTypeAPIKey, Credentials: map[string]any{"api_key": "sk-test", "base_url": "https://example.com/v1"}}
			recorder := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(recorder)
			c.Request = httptest.NewRequest("POST", "/v1/tools/"+string(tc.tool), bytes.NewReader(body))
			result, err := svc.ForwardDeepSeekMediaTool(context.Background(), c, account, tc.tool, body, contentType)
			require.NoError(t, err)
			require.Equal(t, tc.response, recorder.Body.String())
			require.Equal(t, contentType, upstream.lastReq.Header.Get("Content-Type"))
			if tc.billable {
				require.Equal(t, tc.quantity, result.ToolUsage.Quantity)
				require.True(t, strings.HasPrefix(result.RequestID, "deepseek_tool:"))
			} else {
				require.Nil(t, result)
			}
		})
	}
}
