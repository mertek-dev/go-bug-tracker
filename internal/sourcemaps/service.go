package sourcemaps

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"
	"time"

	"go-bug-tracker/internal/ids"
)

// Validation errors.
var (
	ErrEmptyRelease = errors.New("release must not be empty")
	ErrEmptyName    = errors.New("artifact name must not be empty")
	ErrInvalidType  = errors.New("artifact type must be 'minified' or 'sourcemap'")
	ErrTooLarge     = errors.New("artifact exceeds the size limit")
	ErrBadZip       = errors.New("could not read the zip archive")
)

// Zip-extraction guards (decompression-bomb protection): cap the entry count and
// the total decompressed size, in addition to the per-file limit (maxBytes).
const (
	maxZipEntries    = 4096
	maxZipTotalBytes = 256 << 20 // 256 MiB decompressed across the whole archive
)

// BlobStore stores artifact content by content hash.
type BlobStore interface {
	Put(ctx context.Context, data []byte) (string, error)
	Get(ctx context.Context, key string) ([]byte, error)
	Delete(ctx context.Context, key string) error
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

// ListReleases summarizes the releases a project has uploaded artifacts for.
func (s *Service) ListReleases(ctx context.Context, projectID string) ([]ReleaseArtifacts, error) {
	return s.repo.ListReleases(ctx, projectID)
}

// Content returns an artifact's metadata and raw bytes, for download.
func (s *Service) Content(ctx context.Context, projectID, id string) (*Artifact, []byte, error) {
	a, err := s.repo.Get(ctx, projectID, id)
	if err != nil {
		return nil, nil, err
	}
	data, err := s.blob.Get(ctx, a.BlobKey)
	if err != nil {
		return nil, nil, fmt.Errorf("sourcemaps: read blob: %w", err)
	}
	return a, data, nil
}

// classifyByName maps a file name to an artifact type, or "" if it isn't a
// JavaScript bundle or source map (so non-code files in a zip are skipped).
func classifyByName(name string) string {
	switch {
	case strings.HasSuffix(name, ".map"):
		return TypeSourceMap
	case strings.HasSuffix(name, ".js"),
		strings.HasSuffix(name, ".mjs"),
		strings.HasSuffix(name, ".cjs"),
		strings.HasSuffix(name, ".jsbundle"):
		return TypeMinified
	default:
		return ""
	}
}

// UploadZip extracts a zip archive and uploads each JavaScript bundle / source
// map inside it as an artifact for the release. Non-code files are skipped. It
// returns the created artifacts and the number of skipped entries. Decompression
// is bounded by per-file (maxBytes), per-archive (maxZipTotalBytes) and entry
// count (maxZipEntries) limits.
func (s *Service) UploadZip(ctx context.Context, projectID, release string, zipData []byte) ([]Artifact, int, error) {
	if release == "" {
		return nil, 0, ErrEmptyRelease
	}
	zr, err := zip.NewReader(bytes.NewReader(zipData), int64(len(zipData)))
	if err != nil {
		return nil, 0, ErrBadZip
	}
	if len(zr.File) > maxZipEntries {
		return nil, 0, ErrTooLarge
	}
	var created []Artifact
	skipped := 0
	var total int64
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		name := strings.TrimPrefix(strings.TrimPrefix(path.Clean(f.Name), "/"), "./")
		t := classifyByName(strings.ToLower(name))
		if t == "" {
			skipped++
			continue
		}
		if s.maxBytes > 0 && int64(f.UncompressedSize64) > s.maxBytes {
			return nil, 0, ErrTooLarge
		}
		total += int64(f.UncompressedSize64)
		if total > maxZipTotalBytes {
			return nil, 0, ErrTooLarge
		}
		data, err := readZipEntry(f, s.maxBytes)
		if err != nil {
			return nil, 0, err
		}
		a, err := s.Upload(ctx, projectID, release, name, t, data)
		if err != nil {
			return nil, 0, err
		}
		created = append(created, *a)
	}
	return created, skipped, nil
}

// readZipEntry reads a single entry, refusing to read past the per-file limit
// even if the header understates the size (belt-and-suspenders bomb guard).
func readZipEntry(f *zip.File, maxBytes int64) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, ErrBadZip
	}
	defer rc.Close()
	var r io.Reader = rc
	if maxBytes > 0 {
		r = io.LimitReader(rc, maxBytes+1)
	}
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, ErrBadZip
	}
	if maxBytes > 0 && int64(len(data)) > maxBytes {
		return nil, ErrTooLarge
	}
	return data, nil
}

// Bundle builds a zip archive of every artifact in a release, for download.
// Returns ErrArtifactNotFound when the release has no artifacts.
func (s *Service) Bundle(ctx context.Context, projectID, release string) ([]byte, error) {
	arts, err := s.repo.List(ctx, projectID, release)
	if err != nil {
		return nil, err
	}
	if len(arts) == 0 {
		return nil, ErrArtifactNotFound
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, a := range arts {
		data, err := s.blob.Get(ctx, a.BlobKey)
		if err != nil {
			return nil, fmt.Errorf("sourcemaps: read blob: %w", err)
		}
		entry := strings.TrimPrefix(strings.TrimPrefix(a.Name, "/"), "~/")
		w, err := zw.Create(entry)
		if err != nil {
			return nil, err
		}
		if _, err := w.Write(data); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Delete removes an artifact and reclaims its blob when nothing else references
// it. Blobs are content-addressed and the store is shared across subsystems
// (events, profiles, attachments), so the blob file is deleted only when no row
// in any of those tables — nor another artifact — still points at the same key.
func (s *Service) Delete(ctx context.Context, projectID, id string) error {
	a, err := s.repo.Get(ctx, projectID, id)
	if err != nil {
		return err // ErrArtifactNotFound when absent
	}
	found, err := s.repo.Delete(ctx, projectID, id)
	if err != nil {
		return err
	}
	if !found {
		return ErrArtifactNotFound
	}
	referenced, err := s.repo.BlobReferenced(ctx, a.BlobKey)
	if err != nil {
		// The metadata is gone; a failed reclaim check just leaves an orphan blob.
		return nil
	}
	if !referenced {
		_ = s.blob.Delete(ctx, a.BlobKey)
	}
	return nil
}
