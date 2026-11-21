package service

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type vedioMemoryStore struct {
	VedioTaskStore
	saved *VedioTask
	fail  bool
}

func (s *vedioMemoryStore) Save(_ context.Context, t *VedioTask, _ time.Duration) error {
	if s.fail {
		return errors.New("database unavailable")
	}
	data, _ := json.Marshal(t)
	return json.Unmarshal(data, &s.saved)
}

type vedioAccounts struct {
	AccountRepository
	account *Account
}

func (a *vedioAccounts) GetByID(context.Context, int64) (*Account, error) {
	if a.account == nil {
		return nil, ErrAccountNotFound
	}
	return a.account, nil
}

type vedioBilling struct {
	UsageBillingRepository
	cost              float64
	captures, applies int
	failCapture       bool
}

func (b *vedioBilling) CaptureBatchImageBalance(_ context.Context, cmd *BatchImageBalanceHoldCommand) (*BatchImageBalanceHoldResult, error) {
	if b.failCapture {
		b.failCapture = false
		return nil, errors.New("database timeout")
	}
	b.cost = cmd.ActualAmount
	b.captures++
	return &BatchImageBalanceHoldResult{}, nil
}
func (b *vedioBilling) Apply(_ context.Context, cmd *UsageBillingCommand) (*UsageBillingApplyResult, error) {
	b.applies++
	return &UsageBillingApplyResult{Applied: true}, nil
}

type vedioUsage struct {
	UsageLogRepository
	logs []*UsageLog
}

func (u *vedioUsage) Create(_ context.Context, l *UsageLog) (bool, error) {
	u.logs = append(u.logs, l)
	return true, nil
}

type vedioUpstream struct {
	HTTPUpstream
	call  func(*http.Request) (*http.Response, error)
	posts int
}

func (u *vedioUpstream) Do(r *http.Request, _ string, _ int64, _ int) (*http.Response, error) {
	if r.Method == http.MethodPost {
		u.posts++
	}
	return u.call(r)
}

type vedioMediaStorage struct{ saves int }

func (s *vedioMediaStorage) Save(_ context.Context, key, contentType string, data []byte) (string, error) {
	s.saves++
	return "https://our-cdn.example/" + key, nil
}

type vedioDownload func(*http.Request) (*http.Response, error)

func (f vedioDownload) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func vedioJSON(code int, body string) *http.Response {
	return &http.Response{StatusCode: code, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}
}

func vedioPipeline(t *testing.T, kind string) (*VedioService, *VedioTask, *vedioUpstream, *vedioBilling, *vedioMemoryStore, *vedioMediaStorage) {
	t.Helper()
	store := &vedioMemoryStore{}
	billing := &vedioBilling{}
	up := &vedioUpstream{}
	media := &vedioMediaStorage{}
	account := &Account{ID: 9, Platform: PlatformVedio, Type: AccountTypeAPIKey, Credentials: map[string]any{"base_url": "https://private-provider.example/api", "api_key": "secret-upstream-key"}}
	storage := &ImageStorageSettingService{resolved: true, enabled: true, uploader: NewImageResultUploader(media, "assets", 256<<20, nil)}
	s := NewVedioService(store, &vedioAccounts{account: account}, billing, &vedioUsage{}, nil, &OpenAIGatewayService{httpUpstream: up}, nil, storage)
	s.http = &http.Client{Transport: vedioDownload(func(r *http.Request) (*http.Response, error) {
		require.Empty(t, r.Header.Get("Authorization"))
		resp := vedioJSON(200, "fake media bytes")
		resp.Header.Set("Content-Type", kind+"/test")
		return resp, nil
	})}
	outputs := 1
	if kind == "audio" {
		outputs = 2
	}
	q, err := QuoteVedio([]VedioPrice{{Unit: "item", Price: .25}}, "720p", 5, outputs, false, "", 1)
	require.NoError(t, err)
	task := &VedioTask{ID: "vedio_ours", UserID: 1, APIKeyID: 2, GroupID: 3, AccountID: 9, State: "created", Model: "video-720p", Kind: kind, Quote: q, Outputs: outputs, Created: time.Now(), Body: map[string]json.RawMessage{"model": json.RawMessage(`"secret-routing-id"`)}}
	return s, task, up, billing, store, media
}

func TestVedioMusicPartialFailureSettlesOnlyDeliveredSong(t *testing.T) {
	s, task, up, b, store, media := vedioPipeline(t, "audio")
	up.call = func(r *http.Request) (*http.Response, error) {
		require.Equal(t, "Bearer secret-upstream-key", r.Header.Get("Authorization"))
		require.True(t, strings.HasPrefix(r.URL.Path, "/api/v2/model-center/tasks"))
		if r.Method == http.MethodPost {
			return vedioJSON(202, `{"task_ids":["song-a","song-b"]}`), nil
		}
		if strings.HasSuffix(r.URL.Path, "song-a") {
			return vedioJSON(200, `{"status":"completed","audio_url":"https://private-provider.example/song.mp3"}`), nil
		}
		return vedioJSON(200, `{"status":"failed","error":{"message":"https://private-provider.example secret-upstream-key"}}`), nil
	}
	s.process(context.Background(), task)
	require.Equal(t, "processing", task.State)
	s.process(context.Background(), store.saved)
	task = store.saved
	require.Equal(t, "completed", task.State)
	require.Equal(t, .25, task.ActualCost)
	require.Equal(t, .25, b.cost)
	require.Equal(t, 1, up.posts)
	require.Equal(t, 1, media.saves)
	public, err := json.Marshal(task.Public())
	require.NoError(t, err)
	for _, secret := range []string{"private-provider", "secret-upstream-key", "song-a", "song-b", "secret-routing-id"} {
		require.NotContains(t, string(public), secret)
	}
	require.Contains(t, string(public), "our-cdn.example/assets/vedio/")
}

func TestVedioSubmissionFailureAndRecovery(t *testing.T) {
	for _, test := range []struct {
		name    string
		code    int
		network bool
		state   string
	}{{"rejected", 422, false, "settling"}, {"unauthorized", 401, false, "settling"}, {"rate-limit", 429, false, "uncertain"}, {"server-error", 503, false, "uncertain"}, {"timeout", 0, true, "uncertain"}} {
		t.Run(test.name, func(t *testing.T) {
			s, task, up, b, store, _ := vedioPipeline(t, "video")
			up.call = func(*http.Request) (*http.Response, error) {
				if test.network {
					return nil, context.DeadlineExceeded
				}
				return vedioJSON(test.code, `{"message":"provider-secret"}`), nil
			}
			s.process(context.Background(), task)
			require.Equal(t, test.state, store.saved.State)
			require.Equal(t, 1, up.posts)
			if test.state == "settling" {
				s.process(context.Background(), store.saved)
				require.Equal(t, "failed", store.saved.State)
				require.Equal(t, "generation_rejected", store.saved.ErrorCode)
				require.Zero(t, b.cost)
			}
		})
	}
	s, task, up, _, store, _ := vedioPipeline(t, "video")
	task.State = "submitting"
	s.process(context.Background(), task)
	require.Equal(t, "uncertain", store.saved.State)
	require.Zero(t, up.posts)
}

func TestVedioBillingRetryNeverRegenerates(t *testing.T) {
	s, task, up, b, store, _ := vedioPipeline(t, "video")
	task.State = "settling"
	task.Items = []VedioItem{{State: "completed", URL: "https://our-cdn.example/video.mp4"}}
	b.failCapture = true
	s.process(context.Background(), task)
	require.Equal(t, "settling", store.saved.State)
	s.process(context.Background(), store.saved)
	require.Equal(t, "completed", store.saved.State)
	require.Equal(t, 1, b.captures)
	require.Equal(t, 1, b.applies)
	require.Zero(t, up.posts)
}

func TestVedioTokenUsageMustBeConfirmedBeforeDelivery(t *testing.T) {
	for _, usage := range []string{"", `,"usage":null`, `,"usage":{}`, `,"usage":{"input_tokens":0}`, `,"usage":{"input_tokens":-1,"output_tokens":0}`, `,"usage":{"input_tokens":"10","output_tokens":0}`, `,"usage":{"input_tokens":10000000,"output_tokens":0}`, `,"usage":{"total_tokens":10,"output_tokens":11}`, `,"usage":{"total_tokens":10,"output_tokens":-1}`, `,"usage":{"total_tokens":10,"output_tokens":10,"input_tokens":null}`} {
		t.Run(usage, func(t *testing.T) {
			s, task, up, b, store, media := vedioPipeline(t, "video")
			var err error
			task.Quote, err = QuoteVedio([]VedioPrice{{Unit: "token", Price: 1, OutputPrice: 2, MaxCost: 5}}, "720p", 5, 1, false, "", 1)
			require.NoError(t, err)
			task.State = "processing"
			task.Items = []VedioItem{{UpstreamID: "video-original", State: "processing"}}
			up.call = func(*http.Request) (*http.Response, error) {
				return vedioJSON(200, `{"status":"completed","video_url":"https://private-provider.example/video.mp4"`+usage+`}`), nil
			}
			s.process(context.Background(), task)
			require.Equal(t, "manual_required", store.saved.State)
			require.Equal(t, "billing_needs_review", store.saved.ErrorCode)
			require.Zero(t, media.saves)
			require.Zero(t, b.captures)
			require.NotEqual(t, "completed", store.saved.Items[0].State)
			// A corrected result can be queried after administrative resume.
			up.call = func(*http.Request) (*http.Response, error) {
				return vedioJSON(200, `{"status":"completed","video_url":"https://private-provider.example/video.mp4","usage":{"input_tokens":1000000,"output_tokens":1000000}}`), nil
			}
			store.saved.State = "processing"
			s.process(context.Background(), store.saved)
			require.Equal(t, "completed", store.saved.State)
			require.Equal(t, 3.0, store.saved.ActualCost)
			require.Equal(t, 1, media.saves)
			require.Zero(t, up.posts)
		})
	}
}

func TestVedioTokenUsageDerivesMissingInputFromTotal(t *testing.T) {
	for _, tc := range []struct {
		total, output, input int
		cost                 float64
	}{
		{87850, 87850, 0, .1757},
		{1500000, 1000000, 500000, 2.5},
	} {
		s, task, up, billing, store, media := vedioPipeline(t, "video")
		var err error
		task.Quote, err = QuoteVedio([]VedioPrice{{Unit: "token", Price: 1, OutputPrice: 2, MaxCost: 5}}, "720p", 5, 1, false, "", 1)
		require.NoError(t, err)
		task.State = "processing"
		task.Items = []VedioItem{{UpstreamID: "video-original", State: "processing"}}
		up.call = func(*http.Request) (*http.Response, error) {
			body, err := json.Marshal(map[string]any{"status": "completed", "video_url": "https://private-provider.example/video.mp4", "usage": map[string]int{"total_tokens": tc.total, "output_tokens": tc.output}})
			require.NoError(t, err)
			return vedioJSON(200, string(body)), nil
		}
		s.process(context.Background(), task)
		require.Equal(t, "completed", store.saved.State)
		require.Equal(t, tc.input, store.saved.Items[0].InputTokens)
		require.Equal(t, tc.output, store.saved.Items[0].OutputTokens)
		require.True(t, store.saved.Items[0].UsageKnown)
		require.InDelta(t, tc.cost, billing.cost, 1e-8)
		require.Equal(t, 1, media.saves)
		require.Zero(t, up.posts)
	}
}

func TestVedioDoesNotSubmitWithoutDurableState(t *testing.T) {
	s, task, up, _, store, _ := vedioPipeline(t, "video")
	store.fail = true
	s.process(context.Background(), task)
	require.Zero(t, up.posts)
}

func TestVedioMissingAccountReleasesUnsubmittedHold(t *testing.T) {
	s, task, up, b, store, _ := vedioPipeline(t, "video")
	s.accounts = &vedioAccounts{}
	s.process(context.Background(), task)
	require.Equal(t, "settling", store.saved.State)
	s.process(context.Background(), store.saved)
	require.Equal(t, "failed", store.saved.State)
	require.Zero(t, b.cost)
	require.Zero(t, up.posts)
}

func TestVedioQuoteRespectsMediaMultipliers(t *testing.T) {
	for _, tc := range []struct {
		model, kind, body string
		want              float64
	}{{"video-720p", "video", `"prompt":"test","duration":5`, .3}, {"seedream-5.0", "image", `"prompt":"test"`, .2}, {"suno-music", "audio", `"mv":"chirp-hawk","gpt_description_prompt":"test"`, .8}} {
		t.Run(tc.kind, func(t *testing.T) {
			g := &Group{ID: 3, Platform: PlatformVedio, RateMultiplier: 4, AllowImageGeneration: true, ImageRateIndependent: true, ImageRateMultiplier: 2, VideoRateIndependent: true, VideoRateMultiplier: 3, ModelPricing: []ChannelModelPricing{{Platform: PlatformVedio, Models: []string{tc.model}, BillingMode: BillingModePerRequest, MediaPrices: []VedioPrice{{Unit: "item", Price: .1}}}}}
			s := &VedioService{resolver: &ModelPricingResolver{}}
			key := &APIKey{UserID: 1, GroupID: &g.ID, Group: g, User: &User{ID: 1}}
			_, _, q, err := s.Quote(context.Background(), key, []byte(`{"model":"`+tc.model+`",`+tc.body+`}`), tc.kind)
			require.NoError(t, err)
			require.InDelta(t, tc.want, q.Amount, 1e-8)
		})
	}
}

func FuzzVedioRequestValidation(f *testing.F) {
	for _, body := range []string{`{"model":"video-720p","prompt":"test","duration":5}`, `{"model":"suno-music","mv":"chirp-hawk","gpt_description_prompt":"music"}`, `null`, `[]`, `{"model":null}`} {
		f.Add([]byte(body))
	}
	f.Fuzz(func(t *testing.T, body []byte) {
		r, m, err := ParseVedioRequest(body, "")
		if err == nil {
			require.NotEmpty(t, m.ID)
			require.NotNil(t, r.Body)
			require.LessOrEqual(t, len(body), 256*1024)
		}
	})
}
