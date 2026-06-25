package profiles

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"go-bug-tracker/internal/sentry"
	"go-bug-tracker/internal/storage/blob"
	"go-bug-tracker/internal/storage/sqlite"
	"go-bug-tracker/migrations"
)

const projID = "p1"

func newStore(t *testing.T) (*Store, *sql.DB) {
	t.Helper()
	dsn := "file:" + filepath.Join(t.TempDir(), "prof.db") + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)"
	db, err := sqlite.Open(dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := sqlite.Migrate(db, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if _, err := db.Exec(
		`INSERT INTO projects (id, project_number, slug, name, created_at) VALUES (?, 1, 'p', 'P', 0)`, projID); err != nil {
		t.Fatalf("seed project: %v", err)
	}
	bs, err := blob.NewStore(filepath.Join(t.TempDir(), "blobs"))
	if err != nil {
		t.Fatalf("blob store: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return NewStore(db, bs), db
}

func persist(t *testing.T, s *Store, raw string, at time.Time) {
	t.Helper()
	pf, err := sentry.ParseProfile([]byte(raw))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if err := s.Persist(context.Background(), projID, pf, []byte(raw), at); err != nil {
		t.Fatalf("persist: %v", err)
	}
}

func TestPersistListGet(t *testing.T) {
	s, _ := newStore(t)
	ctx := context.Background()
	persist(t, s, sampleProfile, time.Now())

	list, err := s.List(ctx, projID, "", 0)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("list len = %d, want 1", len(list))
	}
	p := list[0]
	if p.Transaction != "GET /" || p.TraceID != "trace1" {
		t.Fatalf("summary = %+v, want txn 'GET /' trace 'trace1'", p)
	}
	if p.SampleCount != 4 || p.ThreadCount != 2 {
		t.Fatalf("counts = samples %d threads %d, want 4/2", p.SampleCount, p.ThreadCount)
	}
	if p.DurationMs < 19.9 || p.DurationMs > 20.1 { // (20ms-0)/1e6 span
		t.Fatalf("duration = %.3f, want ~20ms", p.DurationMs)
	}

	// Trace filter.
	if got, _ := s.List(ctx, projID, "trace1", 0); len(got) != 1 {
		t.Fatalf("trace filter trace1 = %d, want 1", len(got))
	}
	if got, _ := s.List(ctx, projID, "nope", 0); len(got) != 0 {
		t.Fatalf("trace filter nope = %d, want 0", len(got))
	}

	// Get builds the flamegraph from the stored blob.
	d, err := s.Get(ctx, projID, p.ID, "")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if d.Flamegraph == nil || d.Flamegraph.SampleCount != 3 {
		t.Fatalf("flamegraph = %+v, want active-thread sample_count 3", d.Flamegraph)
	}
}

func TestPersistIdempotent(t *testing.T) {
	s, db := newStore(t)
	persist(t, s, sampleProfile, time.Now())
	persist(t, s, sampleProfile, time.Now()) // same event_id

	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM profiles WHERE project_id=?`, projID).Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	if n != 1 {
		t.Fatalf("rows = %d, want 1 (idempotent)", n)
	}
}

func TestPersistDropsWithoutEventID(t *testing.T) {
	s, db := newStore(t)
	persist(t, s, `{"profile":{"samples":[],"stacks":[],"frames":[]}}`, time.Now())
	var n int
	_ = db.QueryRow(`SELECT COUNT(*) FROM profiles`).Scan(&n)
	if n != 0 {
		t.Fatalf("rows = %d, want 0 (no event_id → dropped)", n)
	}
}

func TestEvictOlderThan(t *testing.T) {
	s, db := newStore(t)
	ctx := context.Background()
	old := time.Now().Add(-48 * time.Hour)
	persist(t, s, sampleProfile, old)

	cutoff := time.Now().Add(-24 * time.Hour).UnixMilli()
	deleted, err := s.EvictOlderThan(ctx, projID, cutoff)
	if err != nil {
		t.Fatalf("evict: %v", err)
	}
	if deleted != 1 {
		t.Fatalf("deleted = %d, want 1", deleted)
	}
	var n int
	_ = db.QueryRow(`SELECT COUNT(*) FROM profiles`).Scan(&n)
	if n != 0 {
		t.Fatalf("rows = %d, want 0 after evict", n)
	}
}

func TestGetNotFound(t *testing.T) {
	s, _ := newStore(t)
	if _, err := s.Get(context.Background(), projID, "missing", ""); err != ErrNotFound {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}
