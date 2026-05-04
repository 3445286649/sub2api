package service

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

const defaultPublicImageTTL = 24 * time.Hour

type publicImageEntry struct {
	Data      []byte
	MimeType  string
	ETag      string
	ExpiresAt time.Time
}

// PublicImageStore stores short-lived generated images for browser preview URLs.
type PublicImageStore struct {
	mu    sync.RWMutex
	ttl   time.Duration
	items map[string]map[int]publicImageEntry
}

var defaultPublicImageStore = NewPublicImageStore(defaultPublicImageTTL)

func NewPublicImageStore(ttl time.Duration) *PublicImageStore {
	if ttl <= 0 {
		ttl = defaultPublicImageTTL
	}
	return &PublicImageStore{
		ttl:   ttl,
		items: make(map[string]map[int]publicImageEntry),
	}
}

func DefaultPublicImageStore() *PublicImageStore {
	return defaultPublicImageStore
}

func NewPublicImageResponseID() string {
	token := strings.ReplaceAll(uuid.NewString(), "-", "")
	if len(token) > 24 {
		token = token[:24]
	}
	return "img_" + token
}

func (s *PublicImageStore) StoreBase64(responseID string, index int, rawBase64 string, outputFormat string) (string, error) {
	if s == nil {
		return "", fmt.Errorf("public image store is nil")
	}
	responseID = strings.TrimSpace(responseID)
	if responseID == "" {
		return "", fmt.Errorf("response id is required")
	}
	if index < 0 {
		return "", fmt.Errorf("image index must be >= 0")
	}

	normalized := normalizeOpenAIImageBase64(rawBase64)
	if normalized == "" {
		return "", fmt.Errorf("invalid image base64 payload")
	}

	data, err := base64.StdEncoding.DecodeString(normalized)
	if err != nil {
		return "", err
	}

	now := time.Now()
	entry := publicImageEntry{
		Data:      data,
		MimeType:  openAIImageOutputMIMEType(outputFormat),
		ETag:      buildPublicImageETag(data),
		ExpiresAt: now.Add(s.ttl),
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	s.sweepExpiredLocked(now)
	bucket := s.items[responseID]
	if bucket == nil {
		bucket = make(map[int]publicImageEntry)
		s.items[responseID] = bucket
	}
	bucket[index] = entry
	return s.URL(responseID, index), nil
}

func (s *PublicImageStore) Get(responseID string, index int) (publicImageEntry, bool) {
	if s == nil {
		return publicImageEntry{}, false
	}
	now := time.Now()

	s.mu.RLock()
	bucket := s.items[strings.TrimSpace(responseID)]
	entry, ok := bucket[index]
	s.mu.RUnlock()
	if !ok {
		return publicImageEntry{}, false
	}
	if entry.ExpiresAt.After(now) {
		return entry, true
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	bucket = s.items[strings.TrimSpace(responseID)]
	entry, ok = bucket[index]
	if !ok {
		return publicImageEntry{}, false
	}
	if entry.ExpiresAt.After(now) {
		return entry, true
	}
	delete(bucket, index)
	if len(bucket) == 0 {
		delete(s.items, strings.TrimSpace(responseID))
	}
	return publicImageEntry{}, false
}

func (s *PublicImageStore) URL(responseID string, index int) string {
	return fmt.Sprintf("/p/img/%s/%d", strings.TrimSpace(responseID), index)
}

func (s *PublicImageStore) sweepExpiredLocked(now time.Time) {
	for responseID, bucket := range s.items {
		for index, entry := range bucket {
			if !entry.ExpiresAt.After(now) {
				delete(bucket, index)
			}
		}
		if len(bucket) == 0 {
			delete(s.items, responseID)
		}
	}
}

func buildPublicImageETag(data []byte) string {
	sum := sha256.Sum256(data)
	return `"` + hex.EncodeToString(sum[:16]) + `"`
}
