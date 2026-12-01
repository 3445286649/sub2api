package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

var ErrVedioNotFound = errors.New("media task not found")
var ErrVedioConflict = errors.New("idempotency key was used with a different request")
var ErrVedioQuoteChanged = errors.New("media quote changed")

// VedioTask is private persistence state. HTTP handlers only serialize Public().
type VedioTask struct {
	TeamID                      *int64
	ID                          string
	UserID                      int64
	APIKeyID                    int64
	GroupID                     int64
	AccountID                   int64
	IdempotencyKey              string
	RequestHash                 string
	State                       string
	Model                       string
	Kind                        string
	Body                        map[string]json.RawMessage
	Quote                       VedioQuote
	AccountStatsQuote           *VedioQuote
	AccountStatsPricingResolved bool
	AccountRateMultiplier       *float64
	Duration                    int
	Resolution                  string
	Created                     time.Time
	Items                       []VedioItem
	ErrorCode                   string
	ActualCost                  float64
	LeaseToken                  string
	Outputs                     int
	ResumedAt                   time.Time
	MaterialIDs                 []string
	Assets                      []VedioAsset
}

type VedioItem struct {
	UpstreamID                                               string
	State                                                    string
	URL                                                      string
	CoverURL                                                 string
	LastFrameURL                                             string
	LastFrameSource                                          string
	ObjectKey, CoverObjectKey, LastFrameObjectKey, StorageID string
	UsageKnown                                               bool
	InputTokens                                              int
	OutputTokens                                             int
	CostCredits                                              float64
}

func (t *VedioTask) Public() map[string]any {
	results := make([]map[string]any, 0, len(t.Items))
	for i, item := range t.Items {
		result := map[string]any{"id": fmt.Sprintf("%s-%d", t.ID, i+1), "status": item.State}
		if item.State == "completed" {
			result["url"] = item.URL
			if item.CoverURL != "" {
				result["cover_url"] = item.CoverURL
			}
			if item.LastFrameURL != "" {
				result["last_frame_url"] = item.LastFrameURL
			}
		}
		results = append(results, result)
	}
	billing := map[string]any{"currency": "USD", "status": "reserved", "reserved": t.Quote.Amount, "input_tokens": 0, "output_tokens": 0, "usage_confirmed": false}
	input, output, completed, known := 0, 0, 0, true
	for _, item := range t.Items {
		if item.State == "completed" {
			completed++
			input += item.InputTokens
			output += item.OutputTokens
			known = known && item.UsageKnown
		}
	}
	billing["input_tokens"], billing["output_tokens"], billing["usage_confirmed"] = input, output, completed > 0 && known
	if t.State == "completed" || t.State == "failed" {
		billing["status"], billing["actual"], billing["released"] = "settled", t.ActualCost, QuantizeUsageBillingAmount(t.Quote.Amount-t.ActualCost)
	}
	return map[string]any{"id": t.ID, "object": t.Kind, "model": t.Model, "status": t.State, "created": t.Created.Unix(), "results": results, "quote": t.Quote, "cost": t.ActualCost, "error_code": t.ErrorCode, "request_id": t.IdempotencyKey, "api_key_id": t.APIKeyID, "group_id": t.GroupID, "billing": billing}
}

type VedioTaskStore interface {
	Create(context.Context, *VedioTask, int) (*VedioTask, error)
	Get(context.Context, string, int64, int64) (*VedioTask, error)
	Claim(context.Context) (*VedioTask, error)
	Save(context.Context, *VedioTask, time.Duration) error
	FindByIdempotency(context.Context, int64, int64, string) (*VedioTask, error)
	List(context.Context, int64, int64, VedioTaskFilter) ([]*VedioTask, bool, error)
	ListReview(context.Context) ([]*VedioTask, error)
	ResolveReview(context.Context, string, string, []string) error
}

type VedioService struct {
	store    VedioTaskStore
	accounts AccountRepository
	billing  UsageBillingRepository
	usage    UsageLogRepository
	resolver *ModelPricingResolver
	gateway  *OpenAIGatewayService
	auth     *APIKeyService
	storage  *ImageStorageSettingService
	http     *http.Client // guarded public media downloader; never carries account credentials
	stop     chan struct{}
	once     sync.Once
	stopOnce sync.Once
	wg       sync.WaitGroup
	cancel   context.CancelFunc
}

func NewVedioService(store VedioTaskStore, accounts AccountRepository, billing UsageBillingRepository, usage UsageLogRepository, resolver *ModelPricingResolver, gateway *OpenAIGatewayService, auth *APIKeyService, storage *ImageStorageSettingService) *VedioService {
	return &VedioService{store: store, accounts: accounts, billing: billing, usage: usage, resolver: resolver, gateway: gateway, auth: auth, storage: storage, http: defaultImageDownloadHTTPClient(), stop: make(chan struct{})}
}

func (s *VedioService) Start() {
	s.once.Do(func() {
		runtimeCtx, cancel := context.WithCancel(context.Background())
		s.cancel = cancel
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			ticker := time.NewTicker(time.Minute)
			defer ticker.Stop()
			for {
				select {
				case <-runtimeCtx.Done():
					return
				case <-ticker.C:
					ctx, stop := context.WithTimeout(runtimeCtx, 45*time.Second)
					s.cleanupMaterials(ctx)
					s.cleanupAssets(ctx)
					stop()
				}
			}
		}()
		for worker := 0; worker < 4; worker++ {
			s.wg.Add(1)
			go func() {
				defer s.wg.Done()
				ticker := time.NewTicker(2 * time.Second)
				defer ticker.Stop()
				for {
					select {
					case <-s.stop:
						return
					case <-ticker.C:
						ctx, cancel := context.WithTimeout(runtimeCtx, 3*time.Minute)
						task, err := s.store.Claim(ctx)
						if err == nil && task != nil {
							s.process(ctx, task)
						}
						cancel()
					}
				}
			}()
		}
	})
}

func (s *VedioService) Stop() {
	s.stopOnce.Do(func() {
		close(s.stop)
		if s.cancel != nil {
			s.cancel()
		}
	})
	s.wg.Wait()
}

func (s *VedioService) ListReview(ctx context.Context) ([]*VedioTask, error) {
	return s.store.ListReview(ctx)
}
func (s *VedioService) ResolveReview(ctx context.Context, id, action string, ids []string) error {
	for _, id := range ids {
		if validateUpstreamPathSegment("task", id) != nil {
			return fmt.Errorf("invalid recovery task ID")
		}
	}
	return s.store.ResolveReview(ctx, id, action, ids)
}

func (s *VedioService) Models(ctx context.Context, key *APIKey) ([]VedioModel, error) {
	result := []VedioModel{}
	if key == nil || key.Group == nil || key.Group.Platform != PlatformVedio {
		return result, nil
	}
	accounts, err := s.accounts.ListSchedulableByGroupIDAndPlatform(ctx, key.Group.ID, PlatformVedio)
	if err != nil {
		return nil, err
	}
	for _, model := range VedioModels() {
		if key.Group.ModelAllowlistEnabled() && !key.Group.ModelAllowlist.Allows(model.ID) {
			continue
		}
		if model.Kind == "image" && !GroupAllowsImageGeneration(key.Group) {
			continue
		}
		p := s.resolver.Resolve(ctx, PricingInput{Model: model.ID, GroupID: &key.Group.ID, Group: key.Group})
		if p == nil || p.channelPricing == nil || len(p.channelPricing.MediaPrices) == 0 {
			continue
		}
		for i := range accounts {
			a := &accounts[i]
			if a.Type == AccountTypeAPIKey && a.IsSchedulable() && a.IsModelSupported(model.ID) && userAccountAllowed(withAccountRestrictionGroup(ctx, &key.Group.ID), a) {
				result = append(result, model)
				break
			}
		}
	}
	return result, nil
}

func (s *VedioService) Quote(ctx context.Context, key *APIKey, body []byte, kind string) (VedioRequest, VedioModel, VedioQuote, error) {
	r, m, err := ParseVedioRequest(body, kind)
	if err != nil {
		return r, m, VedioQuote{}, err
	}
	if key == nil || key.Group == nil || key.User == nil || key.Group.Platform != PlatformVedio || key.Group.IsSubscriptionType() {
		return r, m, VedioQuote{}, fmt.Errorf("a Video group is required")
	}
	if key.Group.ModelAllowlistEnabled() && !key.Group.ModelAllowlist.Allows(r.Model) {
		return r, m, VedioQuote{}, fmt.Errorf("model is not allowed by this group")
	}
	if r.materialIDs, err = s.resolveMaterials(ctx, key, &r); err != nil {
		return r, m, VedioQuote{}, err
	}
	if m.Kind == "image" && !GroupAllowsImageGeneration(key.Group) {
		return r, m, VedioQuote{}, fmt.Errorf("image generation is disabled for this group")
	}
	p := s.resolver.Resolve(ctx, PricingInput{Model: r.Model, GroupID: &key.Group.ID, Group: key.Group})
	if p == nil || p.channelPricing == nil || len(p.channelPricing.MediaPrices) == 0 {
		return r, m, VedioQuote{}, fmt.Errorf("this model has no configured media price")
	}
	rate := key.Group.RateMultiplier
	if key.TeamID == nil {
		rate = s.gateway.ResolveUserGroupRateMultiplier(ctx, key.UserID, key.Group.ID, rate)
	}
	if m.Kind == "image" && key.Group.ImageRateIndependent {
		rate = key.Group.ImageRateMultiplier
	}
	if m.Kind == "video" && key.Group.VideoRateIndependent {
		rate = key.Group.VideoRateMultiplier
	}
	outputs := 1
	if m.Kind == "audio" {
		outputs = 2
	}
	var videos []string
	_ = json.Unmarshal(r.Body["reference_videos"], &videos)
	q, err := QuoteVedio(p.channelPricing.MediaPrices, r.Resolution, r.Duration, outputs, len(videos) > 0, r.Version, rate)
	if err == nil {
		q.Hash = VedioQuoteHash(key, body, q)
	}
	return r, m, q, err
}

func (s *VedioService) Submit(ctx context.Context, key *APIKey, body []byte, kind, idempotency string, expectedQuote ...string) (*VedioTask, error) {
	if len(idempotency) > 128 {
		return nil, fmt.Errorf("idempotency key is too long")
	}
	if key != nil && idempotency != "" {
		old, err := s.store.FindByIdempotency(ctx, key.UserID, key.ID, idempotency)
		if err == nil {
			if old.RequestHash != HashUsageRequestPayload(body) {
				return nil, ErrVedioConflict
			}
			return old, nil
		}
		if !errors.Is(err, ErrVedioNotFound) {
			return nil, err
		}
	}
	r, m, q, err := s.Quote(ctx, key, body, kind)
	if err != nil {
		return nil, err
	}
	if len(expectedQuote) > 0 && expectedQuote[0] != "" && expectedQuote[0] != q.Hash {
		return nil, ErrVedioQuoteChanged
	}
	if key.Group.IsSubscriptionType() {
		return nil, fmt.Errorf("media tasks currently require a balance-billed group")
	}
	if uploader, enabled := s.storage.resolve(); !enabled || uploader == nil {
		return nil, fmt.Errorf("media storage is not configured")
	}
	if idempotency == "" {
		idempotency = uuid.NewString()
	}
	accounts, err := s.accounts.ListSchedulableByGroupIDAndPlatform(ctx, key.Group.ID, PlatformVedio)
	if err != nil {
		return nil, fmt.Errorf("media capacity is unavailable")
	}
	for i := range accounts {
		a := &accounts[i]
		if a.Type != AccountTypeAPIKey || !a.IsSchedulable() || !a.IsModelSupported(r.Model) || !userAccountAllowed(withAccountRestrictionGroup(ctx, key.GroupID), a) {
			continue
		}
		upstream := a.GetMappedModel(r.Model)
		if upstream == r.Model {
			upstream = m.Upstream
		}
		r.Body["model"], _ = json.Marshal(upstream)
		t := &VedioTask{TeamID: key.TeamID, ID: "vedio_" + uuid.NewString(), UserID: key.UserID, APIKeyID: key.ID, GroupID: key.Group.ID, AccountID: a.ID, IdempotencyKey: idempotency, RequestHash: HashUsageRequestPayload(body), State: "created", Model: r.Model, Kind: m.Kind, Body: r.Body, Quote: q, Duration: r.Duration, Resolution: r.Resolution, Created: time.Now().UTC()}
		t.MaterialIDs = r.materialIDs
		t.Outputs = 1
		if m.Kind == "audio" {
			t.Outputs = 2
		}
		if err := s.snapshotAccountStatsPricing(ctx, t, a); err != nil {
			return nil, err
		}
		created, createErr := s.store.Create(ctx, t, a.Concurrency)
		if createErr == nil {
			s.invalidate(ctx, t.UserID)
			return created, nil
		}
		if errors.Is(createErr, ErrVedioConflict) {
			return nil, createErr
		}
	}
	return nil, fmt.Errorf("no media account has available capacity")
}

func (s *VedioService) Get(ctx context.Context, key *APIKey, id string) (*VedioTask, error) {
	if key == nil {
		return nil, ErrVedioNotFound
	}
	return s.store.Get(ctx, id, key.UserID, key.ID)
}

func (s *VedioService) invalidate(ctx context.Context, user int64) {
	if s.auth != nil {
		s.auth.InvalidateAuthCacheByUserID(ctx, user)
	}
	if s.gateway != nil && s.gateway.billingCacheService != nil {
		cache := s.gateway.billingCacheService
		_ = cache.InvalidateUserBalance(ctx, user)
		if cache.cache != nil {
			_ = cache.cache.DeleteUserPlatformQuotaCache(ctx, user, PlatformVedio)
		}
	}
}

func (s *VedioService) hold(t *VedioTask, operation string) *BatchImageBalanceHoldCommand {
	id := BatchImageHoldRequestID(t.ID)
	if operation == "capture" {
		id = BatchImageCaptureRequestID(t.ID)
	}
	return &BatchImageBalanceHoldCommand{TeamID: t.TeamID, RequestID: id, APIKeyID: t.APIKeyID, UserID: t.UserID, BatchID: t.ID, HoldAmount: t.Quote.Amount, ActualAmount: t.ActualCost, RequestPayloadHash: t.RequestHash}
}

func (s *VedioService) process(ctx context.Context, t *VedioTask) {
	if t.State == "submitting" {
		t.State = "uncertain"
		t.ErrorCode = "generation_submit_uncertain"
		_ = s.store.Save(ctx, t, 0)
		return
	}
	// Settlement must still release reserved funds if the account was removed.
	if t.State == "settling" {
		a := &Account{ID: t.AccountID, Type: AccountTypeAPIKey}
		if !t.AccountStatsPricingResolved {
			loaded, err := s.accounts.GetByID(ctx, t.AccountID)
			if err != nil && !errors.Is(err, ErrAccountNotFound) {
				_ = s.store.Save(ctx, t, time.Minute)
				return
			}
			if loaded != nil {
				a = loaded
			}
		}
		s.settle(ctx, t, a)
		return
	}
	a, err := s.accounts.GetByID(ctx, t.AccountID)
	if err != nil || a == nil {
		t.ErrorCode = "account_unavailable"
		if errors.Is(err, ErrAccountNotFound) || err == nil {
			if t.State == "created" || t.State == "preparing" {
				t.State = "settling"
			} else {
				t.State = "manual_required"
			}
		}
		_ = s.store.Save(ctx, t, time.Minute)
		return
	}
	if t.State == "created" || t.State == "preparing" {
		if !s.prepareAssets(ctx, t, a) {
			return
		}
		s.invalidate(ctx, t.UserID)
		t.State = "submitting"
		if s.store.Save(ctx, t, 0) != nil {
			return
		}
		response, submitErr := s.request(ctx, a, http.MethodPost, "", t.Body)
		if submitErr != nil {
			t.State = "uncertain"
			t.ErrorCode = "generation_submit_uncertain"
			var rejected *vedioHTTPError
			if errors.As(submitErr, &rejected) && rejected.definitive() {
				t.State = "settling"
				t.ErrorCode = "generation_rejected"
			}
			_ = s.store.Save(ctx, t, 0)
			return
		}
		var ids []string
		_ = json.Unmarshal(response["task_ids"], &ids)
		if len(ids) == 0 {
			var id string
			_ = json.Unmarshal(response["id"], &id)
			if id != "" {
				ids = []string{id}
			}
		}
		if len(ids) == 0 {
			t.State = "uncertain"
			t.ErrorCode = "generation_submit_uncertain"
			_ = s.store.Save(ctx, t, 0)
			return
		}
		seen := map[string]bool{}
		for _, id := range ids {
			if validateUpstreamPathSegment("task", id) != nil || seen[id] {
				t.State = "uncertain"
				t.ErrorCode = "generation_submit_uncertain"
				_ = s.store.Save(ctx, t, 0)
				return
			}
			seen[id] = true
			t.Items = append(t.Items, VedioItem{UpstreamID: id, State: "queued"})
		}
		t.State = "processing"
		if t.Outputs > 0 && len(ids) != t.Outputs {
			t.State = "manual_required"
			t.ErrorCode = "generation_needs_review"
		}
		_ = s.store.Save(ctx, t, 8*time.Second)
		return
	}
	terminal := true
	pollSince := t.Created
	if !t.ResumedAt.IsZero() {
		pollSince = t.ResumedAt
	}
	if time.Since(pollSince) > 24*time.Hour {
		t.State = "manual_required"
		t.ErrorCode = "generation_needs_review"
		_ = s.store.Save(ctx, t, 0)
		return
	}
	for i := range t.Items {
		item := &t.Items[i]
		if item.State == "completed" || item.State == "failed" {
			continue
		}
		if item.State == "delivering" && item.LastFrameSource != "" && item.URL != "" {
			if !s.copyPendingLastFrame(ctx, t.ID, i, item) {
				terminal = false
				continue
			}
			item.State = "completed"
			continue
		}
		response, err := s.request(ctx, a, http.MethodGet, item.UpstreamID, nil)
		if err != nil {
			terminal = false
			continue
		}
		var status string
		_ = json.Unmarshal(response["status"], &status)
		switch status {
		case "failed":
			item.State = "failed"
		case "completed":
			var usage struct {
				Input  *int `json:"input_tokens"`
				Output *int `json:"output_tokens"`
				Total  *int `json:"total_tokens"`
			}
			usageErr := json.Unmarshal(response["usage"], &usage)
			if t.Quote.Tariff.Unit == "token" {
				// A total plus output determines an omitted input counter exactly.
				// A total alone is billable only when both directions cost the same.
				// Explicit null or malformed counters must still require review.
				if usageErr == nil && usage.Total != nil && *usage.Total >= 0 {
					var fields map[string]json.RawMessage
					_ = json.Unmarshal(response["usage"], &fields)
					if _, hasInput := fields["input_tokens"]; !hasInput {
						if usage.Output != nil && *usage.Output >= 0 && *usage.Total >= *usage.Output {
							input := *usage.Total - *usage.Output
							usage.Input = &input
						} else if _, hasOutput := fields["output_tokens"]; !hasOutput && t.Quote.Tariff.Price == t.Quote.Tariff.OutputPrice {
							zero := 0
							usage.Input, usage.Output = &zero, usage.Total
						}
					}
				}
				// Confirm billable usage before delivering the file. Missing or
				// malformed counters must never silently become a free result.
				valid := usageErr == nil && usage.Input != nil && usage.Output != nil && *usage.Input >= 0 && *usage.Output >= 0
				if valid {
					input, output, successful := *usage.Input, *usage.Output, 1
					for j, previous := range t.Items {
						if j != i && previous.State == "completed" {
							input += previous.InputTokens
							output += previous.OutputTokens
							successful++
						}
					}
					_, usageErr = t.Quote.Settle(successful, max(max(len(t.Items), t.Outputs), 1), input, output)
					valid = usageErr == nil
				}
				if !valid {
					t.State = "manual_required"
					t.ErrorCode = "billing_needs_review"
					_ = s.store.Save(ctx, t, 0)
					return
				}
			}
			var raw string
			for _, field := range []string{t.Kind + "_url", "result_url", "media_url"} {
				_ = json.Unmarshal(response[field], &raw)
				if raw != "" {
					break
				}
			}
			object, err := s.copyMediaObject(ctx, t.ID, i, raw, t.Kind)
			if err != nil {
				item.State = "delivering"
				terminal = false
				continue
			}
			item.URL, item.ObjectKey, item.StorageID = object.URL, object.Key, object.StorageID
			item.State = "completed"
			_ = json.Unmarshal(response["amount"], &item.CostCredits)
			if usageErr == nil && usage.Input != nil && usage.Output != nil && *usage.Input >= 0 && *usage.Output >= 0 {
				item.InputTokens = *usage.Input
				item.OutputTokens = *usage.Output
				item.UsageKnown = true
			}
			var cover string
			_ = json.Unmarshal(response["cover_image_url"], &cover)
			if cover != "" {
				if o, e := s.copyMediaObject(ctx, t.ID, i+100, cover, "image"); e == nil && o.StorageID == item.StorageID {
					item.CoverURL, item.CoverObjectKey = o.URL, o.Key
				}
			}
			var lastFrame string
			_ = json.Unmarshal(response["last_frame_url"], &lastFrame)
			if lastFrame == "" {
				_ = json.Unmarshal(response["lastFrameUrl"], &lastFrame)
			}
			if lastFrame == "" {
				var content struct {
					LastFrame string `json:"last_frame_url"`
				}
				_ = json.Unmarshal(response["content"], &content)
				lastFrame = content.LastFrame
			}
			if lastFrame != "" {
				item.LastFrameSource = lastFrame
				if !s.copyPendingLastFrame(ctx, t.ID, i, item) {
					item.State = "delivering"
					terminal = false
				}
			}
		case "delivery_exception", "manual_required":
			t.State = "manual_required"
			t.ErrorCode = "generation_needs_review"
			_ = s.store.Save(ctx, t, 0)
			return
		default:
			item.State = "processing"
			terminal = false
		}
	}
	if terminal {
		t.State = "settling"
	}
	if err := s.store.Save(ctx, t, 8*time.Second); err != nil {
		return
	}
	if terminal {
		s.settle(ctx, t, a)
	}
}

func (s *VedioService) copyPendingLastFrame(ctx context.Context, task string, index int, item *VedioItem) bool {
	object, err := s.copyMediaObject(ctx, task, index+200, item.LastFrameSource, "image")
	if err != nil || object.StorageID != item.StorageID {
		return false
	}
	item.LastFrameURL, item.LastFrameObjectKey = object.URL, object.Key
	item.LastFrameSource = ""
	return true
}

func (s *VedioService) request(ctx context.Context, a *Account, method, id string, body any) (map[string]json.RawMessage, error) {
	endpoint := "/v2/model-center/tasks"
	if id != "" {
		if validateUpstreamPathSegment("task", id) != nil {
			return nil, errors.New("invalid task")
		}
		endpoint += "/" + id
	}
	return s.requestPath(ctx, a, method, endpoint, body)
}

func (s *VedioService) requestPath(ctx context.Context, a *Account, method, endpointPath string, body any) (map[string]json.RawMessage, error) {
	base, err := vedioServiceBaseURL(a.GetCredential("base_url"))
	if err != nil {
		return nil, err
	}
	base, err = s.gateway.validateUpstreamBaseURL(base)
	if err != nil {
		return nil, err
	}
	endpoint := strings.TrimRight(base, "/") + endpointPath
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+a.GetCredential("api_key"))
	req.Header.Set("Content-Type", "application/json")
	proxy := ""
	if a.ProxyID != nil && a.Proxy != nil {
		proxy = a.Proxy.URL()
	}
	requestCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	req = req.WithContext(requestCtx)
	resp, err := s.gateway.httpUpstream.Do(req, proxy, a.ID, a.Concurrency)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, &vedioHTTPError{status: resp.StatusCode}
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	var result map[string]json.RawMessage
	if json.Unmarshal(data, &result) != nil || result == nil {
		return nil, errors.New("invalid media response")
	}
	return result, nil
}

func (s *VedioService) copyMedia(ctx context.Context, task string, index int, raw, kind string) (string, error) {
	o, err := s.copyMediaObject(ctx, task, index, raw, kind)
	return o.URL, err
}

type vedioStoredObject struct{ Key, URL, StorageID string }

func (s *VedioService) copyMediaObject(ctx context.Context, task string, index int, raw, kind string) (vedioStoredObject, error) {
	var object vedioStoredObject
	uploader, enabled := s.storage.resolve()
	if !enabled || uploader == nil || uploader.storage == nil {
		return object, errors.New("storage unavailable")
	}
	if !isPublicVideoReferenceURL(raw) {
		return object, errors.New("invalid result URL")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return object, err
	}
	resp, err := s.http.Do(req)
	if err != nil {
		return object, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return object, errors.New("media download failed")
	}
	const maxBytes = 256 << 20
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil || len(data) > maxBytes {
		return object, errors.New("media download exceeds limit")
	}
	contentType, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if !strings.HasPrefix(contentType, kind+"/") && contentType != "application/octet-stream" || len(data) == 0 {
		return object, errors.New("invalid media file")
	}
	object.Key = path.Join(uploader.prefix, fmt.Sprintf("vedio/%s/%d", task, index))
	if storage, ok := uploader.storage.(VedioObjectStorage); ok {
		object.StorageID = storage.MediaStorageIdentity()
	}
	object.URL, err = uploader.storage.Save(ctx, object.Key, contentType, data)
	if err == nil && !isPublicVideoReferenceURL(object.URL) {
		err = errors.New("invalid stored media URL")
	}
	return object, err
}

type vedioHTTPError struct{ status int }

func (e *vedioHTTPError) Error() string { return fmt.Sprintf("media HTTP status %d", e.status) }
func (e *vedioHTTPError) definitive() bool {
	switch e.status {
	case 400, 401, 403, 404, 405, 413, 415, 422:
		return true
	}
	return false
}

func (s *VedioService) settle(ctx context.Context, t *VedioTask, a *Account) {
	success, input, output := 0, 0, 0
	for _, item := range t.Items {
		if item.State == "completed" {
			success++
		}
		input += item.InputTokens
		output += item.OutputTokens
	}
	total := max(max(len(t.Items), t.Outputs), 1)
	amount, err := t.Quote.Settle(success, total, input, output)
	if err != nil {
		t.State = "manual_required"
		t.ErrorCode = "billing_needs_review"
		_ = s.store.Save(ctx, t, 0)
		return
	}
	t.ActualCost = amount
	if !t.AccountStatsPricingResolved {
		if err = s.snapshotAccountStatsPricing(ctx, t, a); err != nil {
			_ = s.store.Save(ctx, t, time.Minute)
			return
		}
		// Persist the original-price snapshot before any retriable billing writes.
		if s.store.Save(ctx, t, 0) != nil {
			return
		}
	}
	var statsCost *float64
	if t.AccountStatsQuote != nil {
		cost, costErr := t.AccountStatsQuote.settlementCost(success, total, input, output)
		if costErr != nil {
			t.State = "manual_required"
			t.ErrorCode = "billing_needs_review"
			_ = s.store.Save(ctx, t, 0)
			return
		}
		statsCost = &cost
	}
	if _, err = s.billing.CaptureBatchImageBalance(ctx, s.hold(t, "capture")); err != nil {
		_ = s.store.Save(ctx, t, time.Minute)
		return
	}
	cmd := &UsageBillingCommand{TeamID: t.TeamID, TeamUsageBucketDate: time.Now().UTC().Format("2006-01-02"), TeamUsageTotalCost: amount, TeamUsageActualCost: amount, RequestID: "vedio-usage:" + t.ID, APIKeyID: t.APIKeyID, UserID: t.UserID, AccountID: a.ID, AccountType: a.Type, Model: t.Model, MediaType: t.Kind, APIKeyQuotaCost: amount, APIKeyRateLimitCost: amount, AccountQuotaCost: amount, RequestPayloadHash: t.RequestHash}
	if _, err = s.billing.Apply(ctx, cmd); err != nil {
		_ = s.store.Save(ctx, t, time.Minute)
		return
	}
	mode := string(BillingModePerRequest)
	if t.Quote.Tariff.Unit == "second" {
		mode = string(BillingModeVideo)
	}
	if t.Kind == "image" {
		mode = string(BillingModeImage)
	}
	if t.Quote.Tariff.Unit == "token" {
		mode = string(BillingModeToken)
	}
	log := &UsageLog{TeamID: t.TeamID, UserID: t.UserID, APIKeyID: t.APIKeyID, AccountID: t.AccountID, GroupID: &t.GroupID, RequestID: cmd.RequestID, Model: t.Model, ActualCost: amount, TotalCost: amount, RateMultiplier: t.Quote.Multiplier, BillingMode: &mode, BillingType: BillingTypeBalance, MediaType: &t.Kind, CreatedAt: time.Now()}
	log.InputTokens = input
	log.OutputTokens = output
	log.AccountStatsCost = statsCost
	log.AccountRateMultiplier = t.AccountRateMultiplier
	if t.Kind == "image" {
		log.ImageCount = success
		size := t.Resolution
		if size != "1K" && size != "2K" && size != "4K" {
			size = "mixed"
		}
		log.ImageSize = &size
	}
	if _, err = s.usage.Create(ctx, log); err != nil {
		_ = s.store.Save(ctx, t, time.Minute)
		return
	}
	s.invalidate(ctx, t.UserID)
	t.State = "completed"
	if success == 0 {
		t.State = "failed"
		if t.ErrorCode == "" {
			t.ErrorCode = "generation_failed"
		}
	}
	if s.store.Save(ctx, t, 0) == nil {
		s.invalidate(ctx, t.UserID)
	}
}
