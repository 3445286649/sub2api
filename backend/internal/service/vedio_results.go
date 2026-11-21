package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
)

var ErrVedioResultUnavailable = errors.New("stored media unavailable")
var ErrVedioInvalidRange = errors.New("media range unavailable")

type VedioObjectReader struct {
	Body         io.ReadCloser
	ContentType  string
	Length       int64
	ContentRange string
}

// Serve stored objects by trusted server keys, never by a caller-provided URL.
type VedioObjectStorage interface {
	MediaStorageIdentity() string
	ObjectURL(context.Context, string) (string, error)
	OpenMedia(context.Context, string, string) (*VedioObjectReader, error)
}

func (s *VedioService) resultStorage(item VedioItem) VedioObjectStorage {
	if s.storage == nil || item.StorageID == "" {
		return nil
	}
	uploader, enabled := s.storage.resolve()
	if !enabled || uploader == nil {
		return nil
	}
	storage, ok := uploader.storage.(VedioObjectStorage)
	if !ok || storage.MediaStorageIdentity() != item.StorageID {
		return nil
	}
	return storage
}

// Refresh expiring URLs on a copy; reads never overwrite worker state or leases.
func (s *VedioService) PublicTask(ctx context.Context, task *VedioTask) map[string]any {
	t := *task
	t.Items = slices.Clone(task.Items)
	for i := range t.Items {
		item := &t.Items[i]
		storage := s.resultStorage(*item)
		if item.State != "completed" || storage == nil {
			continue
		}
		for _, object := range []struct {
			key string
			url *string
		}{{item.ObjectKey, &item.URL}, {item.CoverObjectKey, &item.CoverURL}, {item.LastFrameObjectKey, &item.LastFrameURL}} {
			if object.key == "" {
				continue
			}
			if url, err := storage.ObjectURL(ctx, object.key); err == nil && isPublicVideoReferenceURL(url) {
				*object.url = url
			}
		}
	}
	return t.Public()
}

func (s *VedioService) ResultContent(ctx context.Context, key *APIKey, taskID, resultID, part, byteRange string) (*VedioObjectReader, error) {
	task, err := s.Get(ctx, key, taskID)
	if err != nil {
		return nil, err
	}
	for i, item := range task.Items {
		if resultID != fmt.Sprintf("%s-%d", task.ID, i+1) || item.State != "completed" {
			continue
		}
		objectKey := item.ObjectKey
		switch part {
		case "cover":
			objectKey = item.CoverObjectKey
		case "last_frame":
			objectKey = item.LastFrameObjectKey
		case "media":
		default:
			return nil, ErrVedioNotFound
		}
		if objectKey == "" {
			return nil, ErrVedioNotFound
		}
		storage := s.resultStorage(item)
		if storage == nil {
			return nil, ErrVedioResultUnavailable
		}
		reader, err := storage.OpenMedia(ctx, objectKey, byteRange)
		if err != nil {
			if errors.Is(err, ErrVedioInvalidRange) {
				return nil, err
			}
			return nil, ErrVedioResultUnavailable
		}
		return reader, nil
	}
	return nil, ErrVedioNotFound
}
