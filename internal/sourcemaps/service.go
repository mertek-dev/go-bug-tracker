package sourcemaps

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go-bug-tracker/internal/ids"
)

// Validation errors.
var (
	ErrEmptyRelease = errors.New("release must not be empty")
	ErrEmptyName    = errors.New("artifact name must not be empty")
	ErrInvalidType  = errors.New("artifact type must be 'minified' or 'sourcemap'")
	ErrTooLarge     = errors.New("artifact exceeds the size limit")
)

// BlobStore stores artifact content by content hash.
type BlobStore interface {
	Put(ctx context.Context, data []byte) (string, error)
	Get(ctx context.Context, key string) ([]byte, error)
}

// Service uploads release artifacts and resolves minified frames during digest.
type Service struct {
	repo     Repository
	blob     BlobStore
	maxBytes int64
	now      func() time.Time
}

// NewService builds the source-maps service. maxBytes caps a single artifact.
func NewService(repo Repository, blob BlobStore, maxBytes int64) *Service {
	return &Service{repo: repo, blob: blob, maxBytes: maxBytes, now: time.Now}
}

// Upload stores one artifact's content in the blob store and indexes its metadata.
func (s *Service) Upload(ctx context.Context, projectID, release, name, artifactType string, data []byte) (*Artifact, error) {
	if release == "" {
		return nil, ErrEmptyRelease
	}
	if name == "" {
		return nil, ErrEmptyName
	}
	if artifactType != TypeMinified && artifactType != TypeSourceMap {
		return nil, ErrInvalidType
	}
	if s.maxBytes > 0 && int64(len(data)) > s.maxBytes {
		return nil, ErrTooLarge
	}
	key, err := s.blob.Put(ctx, data)
	if err != nil {
		return nil, fmt.Errorf("sourcemaps: store blob: %w", err)
	}
	a := Artifact{
		ID:        ids.New(),
		ProjectID: projectID,
		Release:   release,
		Name:      name,
		Type:      artifactType,
		BlobKey:   key,
		Size:      int64(len(data)),
		CreatedAt: s.now(),
	}
	if err := s.repo.Upsert(ctx, a); err != nil {
		return nil, err
	}
	return &a, nil
}

// List returns a release's artifacts.
func (s *Service) List(ctx context.Context, projectID, release string) ([]Artifact, error) {
	return s.repo.List(ctx, projectID, release)
}
