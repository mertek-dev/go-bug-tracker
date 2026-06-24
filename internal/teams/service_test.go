package teams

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
	dsn := "file:" + filepath.Join(t.TempDir(), "teams.db") + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)"
	db, err := sqlite.Open(dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := sqlite.Migrate(db, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return NewService(NewRepository(db))
}

func TestCreateAndList(t *testing.T) {
	ctx := context.Background()
	s := newService(t)

	a, err := s.Create(ctx, "Platform Team", "")
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if a.Slug != "platform-team" {
		t.Errorf("slug = %q, want platform-team", a.Slug)
	}

	teams, err := s.List(ctx)
	if err != nil || len(teams) != 1 {
		t.Fatalf("list = %v (%d), want 1", err, len(teams))
	}
}

func TestCustomSlugUniqueness(t *testing.T) {
	ctx := context.Background()
	s := newService(t)
	if _, err := s.Create(ctx, "Alpha", "core"); err != nil {
		t.Fatalf("create: %v", err)
	}
	if _, err := s.Create(ctx, "Beta", "core"); !errors.Is(err, ErrSlugTaken) {
		t.Fatalf("duplicate slug err = %v, want ErrSlugTaken", err)
	}
}

func TestEnsureDefault(t *testing.T) {
	ctx := context.Background()
	s := newService(t)
	if err := s.EnsureDefault(ctx); err != nil {
		t.Fatalf("ensure: %v", err)
	}
	teams, _ := s.List(ctx)
	if len(teams) != 1 || teams[0].Slug != "default" {
		t.Fatalf("expected one default team, got %+v", teams)
	}
	// Idempotent.
	if err := s.EnsureDefault(ctx); err != nil {
		t.Fatalf("ensure 2: %v", err)
	}
	teams, _ = s.List(ctx)
	if len(teams) != 1 {
		t.Fatalf("EnsureDefault not idempotent: %d teams", len(teams))
	}
}

func TestInvalidName(t *testing.T) {
	ctx := context.Background()
	s := newService(t)
	if _, err := s.Create(ctx, "  ", ""); !errors.Is(err, ErrInvalidName) {
		t.Errorf("err = %v, want ErrInvalidName", err)
	}
}
