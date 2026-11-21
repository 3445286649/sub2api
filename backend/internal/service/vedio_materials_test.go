package service

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

type vedioMaterialMemory struct {
	*vedioMemoryStore
	materials  map[string]*VedioMaterial
	reserveErr error
	reserved   int
}

func (s *vedioMaterialMemory) ReserveMaterial(_ context.Context, m *VedioMaterial) error {
	s.reserved++
	if s.reserveErr != nil {
		return s.reserveErr
	}
	c := *m
	s.materials[m.ID] = &c
	return nil
}
func (s *vedioMaterialMemory) CompleteMaterial(_ context.Context, m *VedioMaterial) error {
	c := *m
	s.materials[m.ID] = &c
	return nil
}
func (s *vedioMaterialMemory) GetMaterial(_ context.Context, id string, user, key, group int64) (*VedioMaterial, error) {
	m := s.materials[id]
	if m == nil || m.UserID != user || m.APIKeyID != key || m.GroupID != group || m.State == "deleting" || time.Until(m.Expires) <= 0 {
		return nil, ErrVedioNotFound
	}
	return m, nil
}
func (s *vedioMaterialMemory) DeleteMaterial(ctx context.Context, id string, user, key, group int64) error {
	m, err := s.GetMaterial(ctx, id, user, key, group)
	if err != nil {
		return err
	}
	m.State = "deleting"
	return nil
}
func (s *vedioMaterialMemory) ExpiredMaterials(context.Context) ([]*VedioMaterial, error) {
	result := []*VedioMaterial{}
	for _, m := range s.materials {
		if m.State == "deleting" || time.Until(m.Expires) <= 0 {
			result = append(result, m)
		}
	}
	return result, nil
}
func (s *vedioMaterialMemory) PurgeMaterial(_ context.Context, id string) error {
	delete(s.materials, id)
	return nil
}

type vedioInputStorage struct {
	vedioMediaStorage
	deletes    int
	failDelete bool
}

func (s *vedioInputStorage) Delete(context.Context, string) error {
	s.deletes++
	if s.failDelete {
		return errors.New("private provider error")
	}
	return nil
}

func vedioMaterialFixture(t *testing.T) (*VedioService, *vedioMaterialMemory, *APIKey, *vedioInputStorage) {
	t.Helper()
	s, _, _, _, _, _ := vedioPipeline(t, "video")
	store := &vedioMaterialMemory{vedioMemoryStore: &vedioMemoryStore{}, materials: map[string]*VedioMaterial{}}
	s.store = store
	media := &vedioInputStorage{}
	s.storage.uploader.storage = media
	key := &APIKey{ID: 2, UserID: 1, User: &User{ID: 1}, Group: &Group{ID: 3, Platform: PlatformVedio}}
	return s, store, key, media
}

func materialPNG(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 300, 300))))
	return buf.Bytes()
}

func TestVedioMaterialUploadOwnershipAndLifecycle(t *testing.T) {
	ctx := context.Background()
	s, store, key, media := vedioMaterialFixture(t)
	m, err := s.UploadMaterial(ctx, key, bytes.NewReader(materialPNG(t)))
	require.NoError(t, err)
	require.True(t, isVedioMaterialID(m.ID))
	require.Equal(t, "ready", m.State)
	require.Equal(t, 1, media.saves)
	for _, mutate := range []func(*APIKey){func(k *APIKey) { k.UserID++ }, func(k *APIKey) { k.ID++ }, func(k *APIKey) { g := *k.Group; g.ID++; k.Group = &g }} {
		other := *key
		mutate(&other)
		_, err = s.Material(ctx, &other, m.ID)
		require.ErrorIs(t, err, ErrVedioNotFound)
	}
	encoded, _ := json.Marshal(m.Public())
	require.NotContains(t, string(encoded), "our-cdn")
	require.NotContains(t, string(encoded), "ObjectKey")
	require.NoError(t, s.DeleteMaterial(ctx, key, m.ID))
	_, err = s.Material(ctx, key, m.ID)
	require.ErrorIs(t, err, ErrVedioNotFound)
	media.failDelete = true
	s.cleanupMaterials(ctx)
	require.Len(t, store.materials, 1)
	media.failDelete = false
	s.cleanupMaterials(ctx)
	require.Empty(t, store.materials)
}

func TestVedioMaterialRejectsBadInputsBeforeStorage(t *testing.T) {
	s, store, key, media := vedioMaterialFixture(t)
	for _, data := range [][]byte{nil, []byte("<html>https://private-provider.example</html>"), bytes.Repeat([]byte{0}, VedioMaterialMaxBytes+1)} {
		_, err := s.UploadMaterial(context.Background(), key, bytes.NewReader(data))
		require.ErrorIs(t, err, ErrVedioMaterialUnavailable)
	}
	require.Zero(t, store.reserved)
	require.Zero(t, media.saves)
	store.reserveErr = ErrVedioUploadBusy
	_, err := s.UploadMaterial(context.Background(), key, bytes.NewReader(materialPNG(t)))
	require.Error(t, err)
	require.Zero(t, media.saves)
	_, err = s.UploadMaterial(context.Background(), nil, bytes.NewReader(materialPNG(t)))
	require.Error(t, err)
}

func TestVedioMaterialResolutionTypeExpiryAndPricingSignal(t *testing.T) {
	s, store, key, _ := vedioMaterialFixture(t)
	id := "material_" + uuid.NewString()
	m := &VedioMaterial{ID: id, UserID: 1, APIKeyID: 2, GroupID: 3, Kind: "video", Duration: 5, State: "ready", URL: "https://our-cdn.example/ref.mp4", Expires: time.Now().Add(24 * time.Hour)}
	store.materials[id] = m
	body := []byte(`{"model":"seedance-2.5","prompt":"test","duration":5,"resolution":"720p","reference_videos":["` + id + `"]}`)
	r, _, err := ParseVedioRequest(body, "video")
	require.NoError(t, err)
	ids, err := s.resolveMaterials(context.Background(), key, &r)
	require.NoError(t, err)
	require.Equal(t, []string{id}, ids)
	var refs []string
	require.NoError(t, json.Unmarshal(r.Body["reference_videos"], &refs))
	require.Equal(t, []string{m.URL}, refs)
	prices := []VedioPrice{{Unit: "second", Price: 2, ReferenceVideo: boolPointer(true)}, {Unit: "second", Price: 1, ReferenceVideo: boolPointer(false)}}
	q, err := QuoteVedio(prices, "720p", 5, 1, len(refs) > 0, "", 1)
	require.NoError(t, err)
	require.Equal(t, 10.0, q.Amount)
	for _, mutation := range []func(){func() { m.Kind = "audio" }, func() { m.Kind = "video"; m.Expires = time.Now().Add(10 * time.Minute) }, func() { m.Expires = time.Now().Add(time.Hour * 24); m.State = "uploading" }, func() { m.State = "ready"; m.APIKeyID++ }} {
		mutation()
		r, _, err = ParseVedioRequest(body, "video")
		require.NoError(t, err)
		_, err = s.resolveMaterials(context.Background(), key, &r)
		require.Error(t, err)
	}
	for _, ref := range []string{"material_bad", "assetId://asset-secret", "file:///x", "http://127.0.0.1/x"} {
		_, _, err := ParseVedioRequest([]byte(strings.ReplaceAll(string(body), id, ref)), "video")
		require.Error(t, err)
	}
}

func boolPointer(v bool) *bool { return &v }

func TestVedioAssetsWaitForReviewThenSubmitOnSameAccount(t *testing.T) {
	s, task, up, _, store, _ := vedioPipeline(t, "video")
	task.Model = "seedance-2.5"
	task.Body = map[string]json.RawMessage{"model": json.RawMessage(`"sd_2.5_discount_v1"`), "reference_videos": json.RawMessage(`["https://our-cdn.example/ref.mp4"]`)}
	uploads, details, generations := 0, 0, 0
	up.call = func(req *http.Request) (*http.Response, error) {
		require.Equal(t, "Bearer secret-upstream-key", req.Header.Get("Authorization"))
		var input map[string]any
		require.NoError(t, json.NewDecoder(req.Body).Decode(&input))
		switch {
		case strings.HasSuffix(req.URL.Path, "assetUpload"):
			uploads++
			require.Equal(t, "Video", input["assetType"])
			require.Equal(t, "sd_2.5", input["model"])
			return vedioJSON(200, `{"assetId":"asset-test","status":"PROCESSING"}`), nil
		case strings.HasSuffix(req.URL.Path, "assetDetail"):
			details++
			require.Equal(t, "asset-test", input["assetId"])
			if details == 1 {
				return vedioJSON(200, `{"assetId":"asset-test","status":"PROCESSING"}`), nil
			}
			return vedioJSON(200, `{"assetId":"asset-test","status":"ACTIVE"}`), nil
		default:
			generations++
			require.Equal(t, []any{"assetId://asset-test"}, input["reference_videos"])
			return vedioJSON(202, `{"id":"generation-once"}`), nil
		}
	}
	s.process(context.Background(), task)
	require.Equal(t, "preparing", store.saved.State)
	require.Zero(t, generations)
	s.process(context.Background(), store.saved)
	require.Equal(t, "preparing", store.saved.State)
	require.Zero(t, generations)
	s.process(context.Background(), store.saved)
	require.Equal(t, "processing", store.saved.State)
	require.Equal(t, 1, uploads)
	require.Equal(t, 2, details)
	require.Equal(t, 1, generations)
	public, _ := json.Marshal(store.saved.Public())
	for _, private := range []string{"asset-test", "private-provider", "our-cdn", "secret-upstream"} {
		require.NotContains(t, string(public), private)
	}
}

func TestVedioAssetsUnwrapProviderResponse(t *testing.T) {
	s, task, up, _, store, _ := vedioPipeline(t, "video")
	task.Model = "seedance-2.5-fast"
	task.Body = map[string]json.RawMessage{"model": json.RawMessage(`"sd_2.5_flash_discount"`), "first_image": json.RawMessage(`"https://our-cdn.example/ref.png"`)}
	generations := 0
	up.call = func(req *http.Request) (*http.Response, error) {
		switch {
		case strings.HasSuffix(req.URL.Path, "assetUpload"):
			return vedioJSON(200, `{"code":0,"msg":null,"data":{"assetId":"asset-test","status":"NONE","materialStatus":"PROCESSING"}}`), nil
		case strings.HasSuffix(req.URL.Path, "assetDetail"):
			return vedioJSON(200, `{"code":0,"msg":null,"data":{"assetId":"asset-test","status":"ACTIVE","materialStatus":"READY"}}`), nil
		default:
			generations++
			var input map[string]any
			require.NoError(t, json.NewDecoder(req.Body).Decode(&input))
			require.Equal(t, "assetId://asset-test", input["first_image"])
			return vedioJSON(202, `{"id":"generation-once"}`), nil
		}
	}
	s.process(context.Background(), task)
	require.Equal(t, "preparing", store.saved.State)
	require.Zero(t, generations)
	s.process(context.Background(), store.saved)
	require.Equal(t, "processing", store.saved.State)
	require.Equal(t, 1, generations)
}

func TestVedioAssetEnvelopeRejectsErrorsAndInvalidData(t *testing.T) {
	for _, response := range []string{
		`{"code":403,"msg":"secret https://private-provider.example","data":{"assetId":"asset-test","status":"ACTIVE"}}`,
		`{"code":0,"data":null}`,
		`{"code":0,"data":[]}`,
		`{"code":"invalid","data":{}}`,
		`{"code":null,"data":{"assetId":"asset-test","status":"ACTIVE"}}`,
	} {
		t.Run(response, func(t *testing.T) {
			s, _, up, _, _, _ := vedioPipeline(t, "video")
			up.call = func(req *http.Request) (*http.Response, error) {
				return vedioJSON(200, response), nil
			}
			result, err := s.assetRequest(context.Background(), &Account{Credentials: map[string]any{"base_url": "https://upstream.example", "api_key": "secret"}}, "assetUpload", nil)
			require.Error(t, err)
			require.Nil(t, result)
			require.NotContains(t, err.Error(), "secret")
			require.NotContains(t, err.Error(), "private-provider")
		})
	}
}

func TestVedioAssetsFailBeforeGenerationAndReleaseHold(t *testing.T) {
	for _, scenario := range []string{"review-failed", "lost-response", "crashed-upload", "expired-review", "save-failed"} {
		t.Run(scenario, func(t *testing.T) {
			s, task, up, billing, store, _ := vedioPipeline(t, "video")
			task.Model = "seedance-2.5"
			task.Body = map[string]json.RawMessage{"model": json.RawMessage(`"sd_2.5_discount_v1"`), "reference_images": json.RawMessage(`["https://our-cdn.example/ref.png"]`)}
			switch scenario {
			case "crashed-upload":
				task.State = "preparing"
				task.Assets = []VedioAsset{{Field: "reference_images", State: "uploading"}}
			case "expired-review":
				task.Created = time.Now().Add(-31 * time.Minute)
			case "save-failed":
				store.fail = true
			}
			calls := 0
			up.call = func(req *http.Request) (*http.Response, error) {
				calls++
				require.Contains(t, req.URL.Path, "assetUpload")
				if scenario == "lost-response" {
					return nil, context.DeadlineExceeded
				}
				return vedioJSON(200, `{"assetId":"asset-test","status":"FAILED","errorMessage":"https://private-provider.example secret"}`), nil
			}
			s.process(context.Background(), task)
			if scenario == "save-failed" {
				require.Zero(t, calls)
				return
			}
			require.Equal(t, "settling", store.saved.State)
			s.process(context.Background(), store.saved)
			require.Equal(t, 0.0, billing.cost)
			require.Equal(t, "failed", store.saved.State)
			require.Equal(t, "material_preparation_failed", store.saved.ErrorCode)
			raw, _ := json.Marshal(store.saved.Public())
			require.NotContains(t, string(raw), "private-provider")
		})
	}
}

func TestVedioRelayUsesPublicURLWithoutAssetLibrary(t *testing.T) {
	s, task, up, _, store, _ := vedioPipeline(t, "video")
	task.Model = "seedance-2.5-relay"
	task.Body = map[string]json.RawMessage{"model": json.RawMessage(`"sd_2.5_ORelay"`), "reference_videos": json.RawMessage(`["https://our-cdn.example/ref.mp4"]`)}
	up.call = func(r *http.Request) (*http.Response, error) {
		require.True(t, strings.HasSuffix(r.URL.Path, "/v2/model-center/tasks"))
		data, _ := io.ReadAll(r.Body)
		require.Contains(t, string(data), "https://our-cdn.example/ref.mp4")
		return vedioJSON(202, `{"id":"relay-once"}`), nil
	}
	s.process(context.Background(), task)
	require.Equal(t, 1, up.posts)
	require.Equal(t, "processing", store.saved.State)
}

func materialAtom(kind string, body ...[]byte) []byte {
	data := bytes.Join(body, nil)
	out := make([]byte, 8+len(data))
	binary.BigEndian.PutUint32(out[:4], uint32(len(out)))
	copy(out[4:8], kind)
	copy(out[8:], data)
	return out
}
func materialMP4(seconds, samples uint32) []byte {
	mdhd := make([]byte, 24)
	binary.BigEndian.PutUint32(mdhd[12:16], 1000)
	binary.BigEndian.PutUint32(mdhd[16:20], seconds*1000)
	hdlr := make([]byte, 24)
	copy(hdlr[8:12], "vide")
	stts := make([]byte, 16)
	binary.BigEndian.PutUint32(stts[4:8], 1)
	binary.BigEndian.PutUint32(stts[8:12], samples)
	binary.BigEndian.PutUint32(stts[12:16], 33)
	return bytes.Join([][]byte{materialAtom("ftyp", []byte("isom0000isom")), materialAtom("moov", materialAtom("trak", materialAtom("mdia", materialAtom("mdhd", mdhd), materialAtom("hdlr", hdlr), materialAtom("minf", materialAtom("stbl", materialAtom("stts", stts)))))), materialAtom("mdat", []byte("fixture"))}, nil)
}

func TestVedioMaterialContainerLimits(t *testing.T) {
	for _, tc := range []struct {
		seconds, samples uint32
		valid            bool
	}{{5, 150, true}, {1, 30, false}, {16, 480, false}, {5, 30, false}, {5, 600, false}} {
		kind, mime, duration, err := validateVedioMaterial(materialMP4(tc.seconds, tc.samples))
		if !tc.valid {
			require.Error(t, err)
			continue
		}
		require.NoError(t, err)
		require.Equal(t, "video", kind)
		require.Equal(t, "video/mp4", mime)
		require.Equal(t, float64(tc.seconds), duration)
	}
	require.NotPanics(t, func() {
		for _, data := range [][]byte{materialMP4(5, 150)[:25], append([]byte{255, 255, 255, 255}, []byte("ftypbad")...), materialAtom("ftyp", []byte("isom"))} {
			_, _, _, err := validateVedioMaterial(data)
			require.Error(t, err)
		}
	})
}

func TestVedioMaterialWAVValidatesDurationAndHeader(t *testing.T) {
	fmtChunk := make([]byte, 24)
	copy(fmtChunk[:4], "fmt ")
	binary.LittleEndian.PutUint32(fmtChunk[4:8], 16)
	binary.LittleEndian.PutUint16(fmtChunk[8:10], 1)
	binary.LittleEndian.PutUint16(fmtChunk[10:12], 1)
	binary.LittleEndian.PutUint32(fmtChunk[12:16], 8000)
	binary.LittleEndian.PutUint32(fmtChunk[16:20], 16000)
	binary.LittleEndian.PutUint16(fmtChunk[20:22], 2)
	binary.LittleEndian.PutUint16(fmtChunk[22:24], 16)
	for _, seconds := range []int{1, 2, 5, 15, 16} {
		dataChunk := make([]byte, 8+seconds*16000)
		copy(dataChunk[:4], "data")
		binary.LittleEndian.PutUint32(dataChunk[4:8], uint32(seconds*16000))
		data := append([]byte("RIFF0000WAVE"), fmtChunk...)
		data = append(data, dataChunk...)
		binary.LittleEndian.PutUint32(data[4:8], uint32(len(data)-8))
		kind, mime, duration, err := validateVedioMaterial(data)
		if seconds < 2 || seconds > 15 {
			require.Error(t, err)
			continue
		}
		require.NoError(t, err)
		require.Equal(t, "audio", kind)
		require.Equal(t, "audio/wav", mime)
		require.Equal(t, float64(seconds), duration)
		data[4] = 0
		_, _, _, err = validateVedioMaterial(data)
		require.Error(t, err)
	}
}

type vedioAssetCleanupMemory struct {
	*vedioMemoryStore
	task     *VedioTask
	complete bool
}

func (s *vedioAssetCleanupMemory) AssetCleanupTasks(context.Context) ([]*VedioTask, error) {
	return []*VedioTask{s.task}, nil
}
func (s *vedioAssetCleanupMemory) CompleteAssetCleanup(context.Context, string) error {
	s.complete = true
	return nil
}

func TestVedioAssetCleanupRetriesUnconfirmedDeletion(t *testing.T) {
	s, task, up, _, store, _ := vedioPipeline(t, "video")
	task.State = "failed"
	task.Assets = []VedioAsset{{ID: "asset-test", State: "active"}}
	cleanup := &vedioAssetCleanupMemory{vedioMemoryStore: store, task: task}
	s.store = cleanup
	for _, response := range []string{`{"error":"https://private-provider.example/denied"}`, `{"assetId":"asset-test","status":"DISABLED"}`, `{"code":0,"data":{"assetId":"asset-test","status":"DISABLED"}}`} {
		cleanup.complete = false
		up.call = func(req *http.Request) (*http.Response, error) {
			require.True(t, strings.HasSuffix(req.URL.Path, "/asset/seedance2/assetDelete"))
			return vedioJSON(200, response), nil
		}
		s.cleanupAssets(context.Background())
		if strings.Contains(response, "error") {
			require.False(t, cleanup.complete)
		} else {
			require.True(t, cleanup.complete)
		}
	}
}

func FuzzVedioMaterialContainers(f *testing.F) {
	f.Add(materialMP4(5, 150))
	f.Add([]byte("RIFF0000WAVE"))
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 1<<20 {
			t.Skip()
		}
		_, _, _, _ = validateVedioMaterial(data)
	})
}
