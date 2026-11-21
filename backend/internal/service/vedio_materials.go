package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

const VedioMaterialMaxBytes = 50 << 20

var ErrVedioMaterialUnavailable = errors.New("material unavailable")
var ErrVedioUploadBusy = errors.New("material upload capacity exhausted")

// Material URLs and storage keys are private. Clients only receive site-owned IDs.
type VedioMaterial struct {
	ID                        string
	UserID, APIKeyID, GroupID int64
	Kind                      string
	Size                      int64
	Duration                  float64
	ObjectKey, URL, State     string
	Expires                   time.Time
}

func (m *VedioMaterial) Public() map[string]any {
	return map[string]any{"id": m.ID, "object": "media.material", "media_type": m.Kind, "status": m.State, "bytes": m.Size, "duration": m.Duration, "expires_at": m.Expires.Unix()}
}

type VedioMaterialStore interface {
	ReserveMaterial(context.Context, *VedioMaterial) error
	CompleteMaterial(context.Context, *VedioMaterial) error
	GetMaterial(context.Context, string, int64, int64, int64) (*VedioMaterial, error)
	DeleteMaterial(context.Context, string, int64, int64, int64) error
	ExpiredMaterials(context.Context) ([]*VedioMaterial, error)
	PurgeMaterial(context.Context, string) error
}

type materialObjectDeleter interface {
	Delete(context.Context, string) error
}

// Bound concurrent in-memory reads before reading any uploaded bytes.
var vedioUploadSlots = make(chan struct{}, 4)

func (s *VedioService) UploadMaterial(ctx context.Context, key *APIKey, input io.Reader) (*VedioMaterial, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	if !vedioMaterialKeyAllowed(key) {
		return nil, ErrVedioMaterialUnavailable
	}
	select {
	case vedioUploadSlots <- struct{}{}:
		defer func() { <-vedioUploadSlots }()
	default:
		return nil, ErrVedioUploadBusy
	}
	uploader, enabled := s.storage.resolve()
	store, ok := s.store.(VedioMaterialStore)
	if !ok || !enabled || uploader == nil || uploader.storage == nil {
		return nil, ErrVedioMaterialUnavailable
	}
	// Require deletion support so expiration never silently leaves unbounded objects.
	if _, ok := uploader.storage.(materialObjectDeleter); !ok {
		return nil, ErrVedioMaterialUnavailable
	}
	data, err := io.ReadAll(io.LimitReader(input, VedioMaterialMaxBytes+1))
	if err != nil || len(data) == 0 || len(data) > VedioMaterialMaxBytes {
		return nil, ErrVedioMaterialUnavailable
	}
	kind, mime, duration, err := validateVedioMaterial(data)
	if err != nil {
		return nil, ErrVedioMaterialUnavailable
	}
	m := &VedioMaterial{ID: "material_" + uuid.NewString(), UserID: key.UserID, APIKeyID: key.ID, GroupID: key.Group.ID, Kind: kind, Size: int64(len(data)), Duration: duration, State: "uploading", Expires: time.Now().UTC().Add(24 * time.Hour)}
	ext := map[string]string{"image/png": ".png", "image/jpeg": ".jpg", "image/webp": ".webp", "video/mp4": ".mp4", "audio/wav": ".wav"}[mime]
	m.ObjectKey = path.Join(uploader.prefix, "vedio-materials", m.ID+ext)
	if err = store.ReserveMaterial(ctx, m); err != nil {
		if errors.Is(err, ErrVedioUploadBusy) {
			return nil, ErrVedioUploadBusy
		}
		return nil, ErrVedioMaterialUnavailable
	}
	m.URL, err = uploader.storage.Save(ctx, m.ObjectKey, mime, data)
	if err != nil || !isPublicVideoReferenceURL(m.URL) {
		return nil, ErrVedioMaterialUnavailable
	}
	if u, e := url.Parse(m.URL); e == nil {
		q := u.Query()
		if q.Get("X-Amz-Date") != "" {
			start, e := time.Parse("20060102T150405Z", q.Get("X-Amz-Date"))
			seconds, n := strconv.ParseInt(q.Get("X-Amz-Expires"), 10, 32)
			if e != nil || n != nil || seconds < 1 {
				return nil, ErrVedioMaterialUnavailable
			}
			expires := start.Add(time.Duration(seconds) * time.Second)
			if expires.Before(m.Expires) {
				m.Expires = expires
			}
		}
	}
	if time.Until(m.Expires) < 2*time.Hour {
		return nil, ErrVedioMaterialUnavailable
	}
	m.State = "ready"
	if err = store.CompleteMaterial(ctx, m); err != nil {
		return nil, ErrVedioMaterialUnavailable
	}
	return m, nil
}

func vedioMaterialKeyAllowed(key *APIKey) bool {
	return key != nil && key.User != nil && key.Group != nil && key.Group.Platform == PlatformVedio && !key.Group.IsSubscriptionType()
}

func isVedioMaterialID(id string) bool {
	if !strings.HasPrefix(id, "material_") {
		return false
	}
	parsed, err := uuid.Parse(strings.TrimPrefix(id, "material_"))
	return err == nil && "material_"+parsed.String() == id
}

func isVedioResource(ref string) bool {
	return isVedioMaterialID(ref) || isPublicVideoReferenceURL(ref)
}

func (s *VedioService) Material(ctx context.Context, key *APIKey, id string) (*VedioMaterial, error) {
	if !vedioMaterialKeyAllowed(key) || !isVedioMaterialID(id) {
		return nil, ErrVedioNotFound
	}
	store, ok := s.store.(VedioMaterialStore)
	if !ok {
		return nil, ErrVedioMaterialUnavailable
	}
	return store.GetMaterial(ctx, id, key.UserID, key.ID, key.Group.ID)
}

func (s *VedioService) DeleteMaterial(ctx context.Context, key *APIKey, id string) error {
	if !vedioMaterialKeyAllowed(key) || !isVedioMaterialID(id) {
		return ErrVedioNotFound
	}
	store, ok := s.store.(VedioMaterialStore)
	if !ok {
		return ErrVedioMaterialUnavailable
	}
	return store.DeleteMaterial(ctx, id, key.UserID, key.ID, key.Group.ID)
}

var vedioReferenceFields = []string{"reference_images", "reference_videos", "reference_audios", "first_image", "last_image"}

func vedioReferences(body map[string]json.RawMessage, field string) ([]string, bool) {
	raw, ok := body[field]
	if !ok {
		return nil, false
	}
	var refs []string
	if json.Unmarshal(raw, &refs) == nil {
		return refs, false
	}
	var single string
	_ = json.Unmarshal(raw, &single)
	return []string{single}, true
}

func vedioReferenceKind(field string) string {
	switch field {
	case "reference_videos":
		return "video"
	case "reference_audios":
		return "audio"
	default:
		return "image"
	}
}

// Resolve only owned, ready and unexpired objects; raw provider asset IDs are never accepted.
func (s *VedioService) resolveMaterials(ctx context.Context, key *APIKey, r *VedioRequest) ([]string, error) {
	ids := []string{}
	for _, field := range vedioReferenceFields {
		refs, single := vedioReferences(r.Body, field)
		var duration float64
		for i, ref := range refs {
			if !isVedioMaterialID(ref) {
				continue
			}
			m, err := s.Material(ctx, key, ref)
			if err != nil || m.State != "ready" || m.Kind != vedioReferenceKind(field) || time.Until(m.Expires) < time.Hour {
				return nil, ErrVedioMaterialUnavailable
			}
			refs[i] = m.URL
			duration += m.Duration
			ids = append(ids, m.ID)
		}
		// Seedance's prose limits are stricter than its published JSON schema.
		if strings.HasPrefix(r.Model, "seedance-") && (field == "reference_videos" || field == "reference_audios") && (len(refs) > 3 || duration > 15.001) {
			return nil, ErrVedioMaterialUnavailable
		}
		if len(refs) > 0 {
			if single {
				r.Body[field], _ = json.Marshal(refs[0])
			} else {
				r.Body[field], _ = json.Marshal(refs)
			}
		}
	}
	return ids, nil
}

func (s *VedioService) cleanupMaterials(ctx context.Context) {
	store, ok := s.store.(VedioMaterialStore)
	if !ok {
		return
	}
	uploader, enabled := s.storage.resolve()
	if !enabled || uploader == nil {
		return
	}
	deleter, ok := uploader.storage.(materialObjectDeleter)
	if !ok {
		return
	}
	rows, err := store.ExpiredMaterials(ctx)
	if err != nil {
		return
	}
	for _, m := range rows {
		if deleter.Delete(ctx, m.ObjectKey) == nil {
			_ = store.PurgeMaterial(ctx, m.ID)
		}
	}
}

type VedioAsset struct {
	Field  string
	Index  int
	Single bool
	URL    string
	ID     string
	State  string
}

type vedioAssetCleanupStore interface {
	AssetCleanupTasks(context.Context) ([]*VedioTask, error)
	CompleteAssetCleanup(context.Context, string) error
}

func (s *VedioService) cleanupAssets(ctx context.Context) {
	store, ok := s.store.(vedioAssetCleanupStore)
	if !ok {
		return
	}
	tasks, err := store.AssetCleanupTasks(ctx)
	if err != nil {
		return
	}
	for _, t := range tasks {
		a, err := s.accounts.GetByID(ctx, t.AccountID)
		if err != nil || a == nil {
			continue
		}
		complete := true
		for _, asset := range t.Assets {
			if asset.ID == "" {
				continue
			}
			response, err := s.assetRequest(ctx, a, "assetDelete", map[string]string{"assetId": asset.ID})
			if err != nil {
				var status *vedioHTTPError
				if !errors.As(err, &status) || status.status != 404 {
					complete = false
				}
			} else {
				var id, status string
				_ = json.Unmarshal(response["assetId"], &id)
				_ = json.Unmarshal(response["status"], &status)
				if id != asset.ID || (status != "DISABLED" && status != "DELETED") {
					complete = false
				}
			}
		}
		if complete {
			_ = store.CompleteAssetCleanup(ctx, t.ID)
		}
	}
}

// The linked asset API applies to official/special Seedance editions, not relay routes.
func vedioAssetFamily(upstream string) string {
	switch upstream {
	case "sd_2.5_discount_v1", "sd_2.5_flash_discount", "sd_2.5_special_v1", "sd_2.5_flash_special":
		return "sd_2.5"
	case "sd_2.0_discount", "sd_2.0_special":
		return "sd"
	case "sd_2.0_fast_discount", "sd_2.0_fast_special":
		return "sd_fast"
	case "sd_2.0_mini_discount", "sd_2.0_mini_special":
		return "sd_mini"
	default:
		return ""
	}
}

// prepareAssets checkpoints every upload before sending it. A lost upload response
// fails this unsubmitted generation safely instead of duplicating a paid request.
func (s *VedioService) prepareAssets(ctx context.Context, t *VedioTask, a *Account) bool {
	var upstream string
	_ = json.Unmarshal(t.Body["model"], &upstream)
	family := vedioAssetFamily(upstream)
	if family == "" {
		return true
	}
	fail := func() bool {
		t.State = "settling"
		t.ErrorCode = "material_preparation_failed"
		_ = s.store.Save(ctx, t, 0)
		return false
	}
	if t.Assets == nil {
		t.Assets = []VedioAsset{}
		for _, field := range vedioReferenceFields {
			refs, single := vedioReferences(t.Body, field)
			for i, u := range refs {
				t.Assets = append(t.Assets, VedioAsset{Field: field, Index: i, Single: single, URL: u, State: "new"})
			}
		}
	}
	if len(t.Assets) == 0 {
		return true
	}
	if time.Since(t.Created) > 30*time.Minute {
		return fail()
	}
	for i := range t.Assets {
		asset := &t.Assets[i]
		if asset.State == "active" {
			continue
		}
		if asset.State == "uploading" {
			return fail()
		}
		var response map[string]json.RawMessage
		var err error
		if asset.ID == "" {
			asset.State = "uploading"
			t.State = "preparing"
			if s.store.Save(ctx, t, 4*time.Minute) != nil {
				return false
			}
			typ := map[string]string{"image": "Image", "video": "Video", "audio": "Audio"}[vedioReferenceKind(asset.Field)]
			response, err = s.assetRequest(ctx, a, "assetUpload", map[string]string{"assetType": typ, "url": asset.URL, "name": t.ID, "model": family})
			if err != nil {
				return fail()
			}
			_ = json.Unmarshal(response["assetId"], &asset.ID)
			if !strings.HasPrefix(asset.ID, "asset-") || validateUpstreamPathSegment("asset", asset.ID) != nil {
				return fail()
			}
		} else {
			response, err = s.assetRequest(ctx, a, "assetDetail", map[string]string{"assetId": asset.ID})
			if err != nil {
				var rejected *vedioHTTPError
				if errors.As(err, &rejected) && rejected.definitive() {
					return fail()
				}
				_ = s.store.Save(ctx, t, 8*time.Second)
				return false
			}
			var id string
			_ = json.Unmarshal(response["assetId"], &id)
			if id != asset.ID {
				return fail()
			}
		}
		var status string
		_ = json.Unmarshal(response["status"], &status)
		switch status {
		case "ACTIVE":
			asset.State = "active"
		case "NONE", "UPLOADING", "PROCESSING":
			asset.State = "processing"
		default:
			return fail()
		}
		t.State = "preparing"
		if s.store.Save(ctx, t, 4*time.Minute) != nil {
			return false
		}
		if asset.State != "active" {
			_ = s.store.Save(ctx, t, 8*time.Second)
			return false
		}
	}
	for _, asset := range t.Assets {
		refs, _ := vedioReferences(t.Body, asset.Field)
		if asset.Index >= len(refs) {
			return fail()
		}
		refs[asset.Index] = "assetId://" + asset.ID
		if asset.Single {
			t.Body[asset.Field], _ = json.Marshal(refs[0])
		} else {
			t.Body[asset.Field], _ = json.Marshal(refs)
		}
	}
	return true
}

func (s *VedioService) assetRequest(ctx context.Context, a *Account, operation string, body any) (map[string]json.RawMessage, error) {
	switch operation {
	case "assetUpload", "assetDetail", "assetDelete":
	default:
		return nil, fmt.Errorf("invalid material operation")
	}
	response, err := s.requestPath(ctx, a, "POST", "/asset/seedance2/"+operation, body)
	if err != nil {
		return nil, err
	}
	if rawCode, wrapped := response["code"]; wrapped {
		var code int
		if string(rawCode) == "null" || json.Unmarshal(rawCode, &code) != nil || code != 0 {
			return nil, errors.New("material request rejected")
		}
		var data map[string]json.RawMessage
		if json.Unmarshal(response["data"], &data) != nil || data == nil {
			return nil, errors.New("invalid material response")
		}
		return data, nil
	}
	return response, nil
}
