package blob

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
)

// Store is a content-addressed blob store on the local filesystem. Blobs are
// keyed by the hex SHA-256 of their content and sharded into 256 subdirectories
// by the first byte of the key. Writes are idempotent (same content → same key).
type Store struct {
	root string
}

// NewStore creates the store rooted at dir (created if missing).
func NewStore(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("blob: create root: %w", err)
	}
	return &Store{root: dir}, nil
}

// Key returns the content-address (hex SHA-256) for data without storing it.
func Key(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func (s *Store) path(key string) string {
	shard := "00"
	if len(key) >= 2 {
		shard = key[:2]
	}
	return filepath.Join(s.root, shard, key)
}

// Put writes data and returns its content key. A blob that already exists is not
// rewritten.
func (s *Store) Put(_ context.Context, data []byte) (string, error) {
	key := Key(data)
	p := s.path(key)
	if _, err := os.Stat(p); err == nil {
		return key, nil // already stored
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return "", fmt.Errorf("blob: mkdir: %w", err)
	}
	// Write to a temp file then rename for atomicity.
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return "", fmt.Errorf("blob: write: %w", err)
	}
	if err := os.Rename(tmp, p); err != nil {
		_ = os.Remove(tmp)
		return "", fmt.Errorf("blob: rename: %w", err)
	}
	return key, nil
}

// Get reads a blob by key.
func (s *Store) Get(_ context.Context, key string) ([]byte, error) {
	return os.ReadFile(s.path(key))
}

// Exists reports whether a blob is present.
func (s *Store) Exists(key string) bool {
	_, err := os.Stat(s.path(key))
	return err == nil
}
