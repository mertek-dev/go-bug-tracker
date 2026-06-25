package org

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"go-bug-tracker/internal/storage/sqlite"
	"go-bug-tracker/migrations"
)

func newService(t *testing.T) *Service {
	t.Helper()
	dsn := "file:" + filepath.Join(t.TempDir(), "org.db") + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)"
	db, err := sqlite.Open(dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := sqlite.Migrate(db, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return NewService(db)
}

func TestGetSeededDefault(t *testing.T) {
	s := newService(t)
	got, err := s.Get(context.Background())
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Name != "My Organization" || got.DefaultRetentionMaxEvents != 10000 {
		t.Fatalf("defaults = %+v", got)
	}
}

func TestUpdate(t *testing.T) {
	ctx := context.Background()
	s := newService(t)
	got, err := s.Update(ctx, "  Acme Inc.  ", 5000)
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if got.Name != "Acme Inc." || got.DefaultRetentionMaxEvents != 5000 {
		t.Fatalf("updated = %+v", got)
	}
	// Persisted.
	reread, _ := s.Get(ctx)
	if reread.Name != "Acme Inc." {
		t.Fatalf("reread = %+v", reread)
	}
	// Empty name rejected.
	if _, err := s.Update(ctx, "   ", 1); !errors.Is(err, ErrInvalidName) {
		t.Fatalf("empty name err = %v, want ErrInvalidName", err)
	}
}
