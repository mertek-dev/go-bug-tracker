package blob

import (
	"context"
	"testing"
)

func TestPutGetIdempotent(t *testing.T) {
	s, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatalf("new: %v", err)
	}
	ctx := context.Background()
	data := []byte("hello source map")

	key, err := s.Put(ctx, data)
	if err != nil {
		t.Fatalf("put: %v", err)
	}
	if key != Key(data) {
		t.Fatalf("key = %q, want content hash", key)
	}
	// Same content → same key, no error (idempotent).
	key2, err := s.Put(ctx, data)
	if err != nil || key2 != key {
		t.Fatalf("re-put = (%q, %v), want (%q, nil)", key2, err, key)
	}
	if !s.Exists(key) {
		t.Fatal("Exists should be true after Put")
	}

	got, err := s.Get(ctx, key)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if string(got) != string(data) {
		t.Fatalf("got %q, want %q", got, data)
	}
}

func TestDistinctContentDistinctKeys(t *testing.T) {
	s, _ := NewStore(t.TempDir())
	ctx := context.Background()
	k1, _ := s.Put(ctx, []byte("a"))
	k2, _ := s.Put(ctx, []byte("b"))
	if k1 == k2 {
		t.Fatal("different content must produce different keys")
	}
}
