package projects

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"go-bug-tracker/internal/storage/sqlite"
	"go-bug-tracker/migrations"
)

func newService(t *testing.T) *Service {
	t.Helper()
	dsn := "file:" + filepath.Join(t.TempDir(), "proj.db") + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)"
	db, err := sqlite.Open(dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := sqlite.Migrate(db, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return NewService(NewRepository(db), Config{
		BaseURL:            "https://bugs.example.com",
		RetentionMaxEvents: 10000,
		PerfRetentionDays:  7,
	})
}

func TestCreateAllocatesNumberSlugAndKey(t *testing.T) {
	ctx := context.Background()
	s := newService(t)

	a, err := s.Create(ctx, CreateInput{Name: "Web App", Platform: "javascript"})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if a.ProjectNumber != 1 {
		t.Errorf("first project_number = %d, want 1", a.ProjectNumber)
	}
	if a.Slug != "web-app" {
		t.Errorf("slug = %q, want web-app", a.Slug)
	}
	if len(a.Keys) != 1 || len(a.Keys[0].SentryKey) != 32 {
		t.Fatalf("expected one 32-char sentry key, got %+v", a.Keys)
	}

	b, err := s.Create(ctx, CreateInput{Name: "API", Platform: "go"})
	if err != nil {
		t.Fatalf("create 2: %v", err)
	}
	if b.ProjectNumber != 2 {
		t.Errorf("second project_number = %d, want 2", b.ProjectNumber)
	}
}

func TestCreateUniqueSlug(t *testing.T) {
	ctx := context.Background()
	s := newService(t)
	a, _ := s.Create(ctx, CreateInput{Name: "Web App"})
	b, _ := s.Create(ctx, CreateInput{Name: "Web App"})
	if a.Slug == b.Slug {
		t.Fatalf("slugs collided: %q == %q", a.Slug, b.Slug)
	}
	if !strings.HasPrefix(b.Slug, "web-app-") {
		t.Errorf("second slug = %q, want web-app-<suffix>", b.Slug)
	}
}

func TestDSNRendering(t *testing.T) {
	ctx := context.Background()
	s := newService(t)
	p, _ := s.Create(ctx, CreateInput{Name: "Web App"})
	dsn := s.DSN(*p, p.Keys[0])
	want := "https://" + p.Keys[0].SentryKey + "@bugs.example.com/1"
	if dsn != want {
		t.Fatalf("DSN = %q, want %q", dsn, want)
	}
}

func TestResolveForIngest(t *testing.T) {
	ctx := context.Background()
	s := newService(t)
	p, _ := s.Create(ctx, CreateInput{Name: "Web App"})
	key := p.Keys[0]

	gotP, gotK, err := s.repo.ResolveForIngest(ctx, p.ProjectNumber, key.SentryKey)
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if gotP.ID != p.ID || gotK.SentryKey != key.SentryKey {
		t.Fatalf("resolve mismatch: %+v / %+v", gotP, gotK)
	}
	if _, _, err := s.repo.ResolveForIngest(ctx, p.ProjectNumber, "wrongkey"); !errors.Is(err, ErrProjectNotFound) {
		t.Errorf("bad key err = %v, want ErrProjectNotFound", err)
	}
}

func TestGetUnknownProject(t *testing.T) {
	ctx := context.Background()
	s := newService(t)
	if _, err := s.Get(ctx, "01ZZZZZZZZZZZZZZZZZZZZZZZZZ"); !errors.Is(err, ErrProjectNotFound) {
		t.Errorf("err = %v, want ErrProjectNotFound", err)
	}
}

func strptr(s string) *string { return &s }

func TestUpdateNameAndSlug(t *testing.T) {
	ctx := context.Background()
	s := newService(t)
	p, err := s.Create(ctx, CreateInput{Name: "Web App", Platform: "javascript"})
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	// Rename + re-slug.
	up, err := s.Update(ctx, p.ID, strptr("Checkout Service"), strptr("Checkout API"))
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if up.Name != "Checkout Service" || up.Slug != "checkout-api" {
		t.Fatalf("got name=%q slug=%q, want 'Checkout Service'/'checkout-api'", up.Name, up.Slug)
	}

	// Name-only update keeps the slug.
	up, err = s.Update(ctx, p.ID, strptr("Checkout"), nil)
	if err != nil || up.Slug != "checkout-api" {
		t.Fatalf("name-only update: slug=%q err=%v", up.Slug, err)
	}

	// Re-saving the same slug is allowed (not a self-conflict).
	if _, err := s.Update(ctx, p.ID, nil, strptr("checkout-api")); err != nil {
		t.Fatalf("same-slug update should be ok, got %v", err)
	}

	// Empty name / empty slug rejected.
	if _, err := s.Update(ctx, p.ID, strptr("   "), nil); !errors.Is(err, ErrInvalidName) {
		t.Fatalf("empty name err = %v, want ErrInvalidName", err)
	}
	if _, err := s.Update(ctx, p.ID, nil, strptr("!!!")); !errors.Is(err, ErrInvalidSlug) {
		t.Fatalf("empty slug err = %v, want ErrInvalidSlug", err)
	}

	// Slug collision with another project.
	other, err := s.Create(ctx, CreateInput{Name: "Other", Platform: "go"})
	if err != nil {
		t.Fatalf("create other: %v", err)
	}
	if _, err := s.Update(ctx, other.ID, nil, strptr("checkout-api")); !errors.Is(err, ErrSlugTaken) {
		t.Fatalf("collision err = %v, want ErrSlugTaken", err)
	}
}
