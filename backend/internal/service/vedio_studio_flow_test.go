package service

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

type studioTaskStore struct {
	VedioTaskStore
	task    *VedioTask
	creates int
}

func (s *studioTaskStore) Get(_ context.Context, id string, user, key int64) (*VedioTask, error) {
	if s.task == nil || s.task.ID != id || s.task.UserID != user || s.task.APIKeyID != key {
		return nil, ErrVedioNotFound
	}
	return s.task, nil
}
func (s *studioTaskStore) FindByIdempotency(_ context.Context, user, key int64, id string) (*VedioTask, error) {
	if s.task == nil || s.task.IdempotencyKey != id {
		return nil, ErrVedioNotFound
	}
	return s.Get(context.Background(), s.task.ID, user, key)
}
func (s *studioTaskStore) Create(_ context.Context, t *VedioTask, _ int) (*VedioTask, error) {
	s.creates++
	s.task = t
	return t, nil
}

func TestVedioStudioQuoteConfirmationAndIdempotentRecovery(t *testing.T) {
	g := &Group{ID: 3, Platform: PlatformVedio, RateMultiplier: 1, ModelPricing: []ChannelModelPricing{{Platform: PlatformVedio, Models: []string{"video-720p"}, BillingMode: BillingModePerRequest, MediaPrices: []VedioPrice{{Unit: "request", Price: .2}}}}}
	key := &APIKey{ID: 2, UserID: 1, GroupID: &g.ID, Group: g, User: &User{ID: 1}}
	store := &studioTaskStore{}
	s := &VedioService{store: store, resolver: &ModelPricingResolver{}}
	body := []byte(`{"model":"video-720p","prompt":"river","duration":5}`)
	_, _, q, err := s.Quote(context.Background(), key, body, "video")
	require.NoError(t, err)
	require.Len(t, q.Hash, 64)
	require.Equal(t, q.Hash, VedioQuoteHash(key, body, q))
	other := *key
	other.ID++
	require.NotEqual(t, q.Hash, VedioQuoteHash(&other, body, q))
	g.ModelPricing[0].MediaPrices[0].Price = .3
	_, err = s.Submit(context.Background(), key, body, "video", "request-1", q.Hash)
	require.ErrorIs(t, err, ErrVedioQuoteChanged)
	require.Zero(t, store.creates, "stale quotes must not reserve or submit")
	store.task = &VedioTask{ID: "vedio_existing", UserID: 1, APIKeyID: 2, IdempotencyKey: "request-1", RequestHash: HashUsageRequestPayload(body), Quote: q}
	task, err := s.Submit(context.Background(), key, body, "video", "request-1", "stale")
	require.NoError(t, err)
	require.Equal(t, "vedio_existing", task.ID)
	require.Equal(t, .2, task.Quote.Amount)
	require.Zero(t, store.creates)
	_, err = s.Lookup(context.Background(), &other, "request-1")
	require.ErrorIs(t, err, ErrVedioNotFound)
}

type studioObjectStorage struct {
	key, byteRange string
	opens          int
}

func (s *studioObjectStorage) Save(context.Context, string, string, []byte) (string, error) {
	return "https://our-cdn.example/media", nil
}
func (s *studioObjectStorage) MediaStorageIdentity() string { return "our-bucket" }
func (s *studioObjectStorage) ObjectURL(_ context.Context, key string) (string, error) {
	return "https://our-cdn.example/" + key + "?signed=renewed", nil
}
func (s *studioObjectStorage) OpenMedia(_ context.Context, key, byteRange string) (*VedioObjectReader, error) {
	s.key, s.byteRange, s.opens = key, byteRange, s.opens+1
	return &VedioObjectReader{Body: io.NopCloser(strings.NewReader("media")), ContentType: "video/mp4", Length: 5}, nil
}

func TestVedioStudioStoredResultOwnershipAndNonMutatingURLRefresh(t *testing.T) {
	objects := &studioObjectStorage{}
	task := &VedioTask{ID: "vedio_one", UserID: 1, APIKeyID: 2, GroupID: 3, State: "completed", Kind: "video", Quote: VedioQuote{Amount: 1}, ActualCost: .5, Items: []VedioItem{{State: "completed", URL: "https://our-cdn.example/expired", ObjectKey: "assets/one", StorageID: "our-bucket", CoverObjectKey: "assets/cover", LastFrameObjectKey: "assets/last", InputTokens: 10, OutputTokens: 20, UsageKnown: true}}}
	s := &VedioService{store: &studioTaskStore{task: task}, storage: &ImageStorageSettingService{resolved: true, enabled: true, uploader: NewImageResultUploader(objects, "assets", 0, nil)}}
	public := s.PublicTask(context.Background(), task)
	data, err := json.Marshal(public)
	require.NoError(t, err)
	require.Contains(t, string(data), "signed=renewed")
	require.NotContains(t, string(data), "our-bucket")
	require.Equal(t, "https://our-cdn.example/expired", task.Items[0].URL)
	billing := public["billing"].(map[string]any)
	require.Equal(t, .5, billing["released"])
	require.Equal(t, true, billing["usage_confirmed"])
	partial := *task
	partial.Items = append(append([]VedioItem{}, task.Items...), VedioItem{State: "completed"})
	require.Equal(t, false, partial.Public()["billing"].(map[string]any)["usage_confirmed"], "one known result must not confirm the entire task's usage")
	for _, key := range []*APIKey{{UserID: 9, ID: 2}, {UserID: 1, ID: 9}} {
		_, err := s.ResultContent(context.Background(), key, task.ID, task.ID+"-1", "media", "")
		require.ErrorIs(t, err, ErrVedioNotFound)
	}
	require.Zero(t, objects.opens)
	key := &APIKey{UserID: 1, ID: 2}
	reader, err := s.ResultContent(context.Background(), key, task.ID, task.ID+"-1", "last_frame", "bytes=0-4")
	require.NoError(t, err)
	reader.Body.Close()
	require.Equal(t, "assets/last", objects.key)
	require.Equal(t, "bytes=0-4", objects.byteRange)
	task.Items[0].StorageID = "another-bucket"
	_, err = s.ResultContent(context.Background(), key, task.ID, task.ID+"-1", "media", "")
	require.ErrorIs(t, err, ErrVedioResultUnavailable)
	require.Equal(t, 1, objects.opens)
}

func TestVedioStudioLastFrameIsCopiedWithoutProviderLeak(t *testing.T) {
	for name, field := range map[string]string{
		"nested":     `"content":{"last_frame_url":"https://private-provider.example/frame"}`,
		"snake_case": `"last_frame_url":"https://private-provider.example/frame"`,
		"camel_case": `"lastFrameUrl":"https://private-provider.example/frame"`,
	} {
		t.Run(name, func(t *testing.T) {
			s, task, up, _, store, media := vedioPipeline(t, "video")
			task.State, task.Items = "processing", []VedioItem{{UpstreamID: "upstream-only", State: "processing"}}
			up.call = func(_ *http.Request) (*http.Response, error) {
				return vedioJSON(200, `{"status":"completed","video_url":"https://private-provider.example/movie",`+field+`}`), nil
			}
			s.http = &http.Client{Transport: vedioDownload(func(r *http.Request) (*http.Response, error) {
				resp := vedioJSON(200, "bytes")
				if strings.HasSuffix(r.URL.Path, "frame") {
					resp.Header.Set("Content-Type", "image/png")
				} else {
					resp.Header.Set("Content-Type", "video/mp4")
				}
				return resp, nil
			})}
			s.process(context.Background(), task)
			require.Equal(t, "completed", store.saved.State)
			require.Equal(t, 2, media.saves)
			data, _ := json.Marshal(store.saved.Public())
			require.Contains(t, string(data), "last_frame_url")
			require.NotContains(t, string(data), "private-provider")
			require.NotContains(t, string(data), "upstream-only")
			require.Zero(t, up.posts)
		})
	}
}

func TestVedioStudioLastFrameRetriesWithoutRegeneratingOrRecopyingVideo(t *testing.T) {
	s, task, up, billing, store, media := vedioPipeline(t, "video")
	task.State, task.Items = "processing", []VedioItem{{UpstreamID: "upstream-only", State: "processing"}}
	polls, videos, frames := 0, 0, 0
	up.call = func(_ *http.Request) (*http.Response, error) {
		polls++
		return vedioJSON(200, `{"status":"completed","video_url":"https://private-provider.example/movie","last_frame_url":"https://private-provider.example/frame"}`), nil
	}
	s.http = &http.Client{Transport: vedioDownload(func(r *http.Request) (*http.Response, error) {
		resp := vedioJSON(200, "bytes")
		if strings.HasSuffix(r.URL.Path, "frame") {
			frames++
			if frames == 1 {
				resp.StatusCode = 503
			}
			resp.Header.Set("Content-Type", "image/png")
		} else {
			videos++
			resp.Header.Set("Content-Type", "video/mp4")
		}
		return resp, nil
	})}
	s.process(context.Background(), task)
	require.Equal(t, "delivering", store.saved.Items[0].State)
	require.Zero(t, billing.captures)
	data, _ := json.Marshal(store.saved.Public())
	require.NotContains(t, string(data), "private-provider")
	s.process(context.Background(), store.saved)
	require.Equal(t, "completed", store.saved.State)
	require.Empty(t, store.saved.Items[0].LastFrameSource)
	require.NotEmpty(t, store.saved.Items[0].LastFrameURL)
	require.Equal(t, 1, videos)
	require.Equal(t, 2, frames)
	require.Equal(t, 1, polls)
	require.Equal(t, 2, media.saves)
	require.Equal(t, 1, billing.captures)
	require.Zero(t, up.posts)
}
