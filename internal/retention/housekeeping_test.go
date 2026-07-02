package retention

import (
	"context"
	"log/slog"
	"testing"
	"time"
)

func fixedSweeper(t *testing.T, now time.Time) *Sweeper {
	t.Helper()
	db := newDB(t)
	s := NewSweeper(db, 0, time.Minute, slog.Default())
	s.now = func() time.Time { return now }
	return s
}

func count(t *testing.T, s *Sweeper, q string, args ...any) int {
	t.Helper()
	var n int
	if err := s.db.QueryRow(q, args...).Scan(&n); err != nil {
		t.Fatalf("count %q: %v", q, err)
	}
	return n
}

func TestSweepHousekeeping(t *testing.T) {
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	s := fixedSweeper(t, now)
	s.SetHousekeeping(30) // 30-day horizon
	ctx := context.Background()

	old := now.Add(-40 * 24 * time.Hour).UnixMilli()  // past the horizon
	fresh := now.Add(-1 * 24 * time.Hour).UnixMilli() // within the horizon
	exec := func(q string, args ...any) {
		if _, err := s.db.Exec(q, args...); err != nil {
			t.Fatalf("seed %q: %v", q, err)
		}
	}

	// event_buckets: pruned by age.
	exec(`INSERT INTO event_buckets (scope, scope_id, bucket_ts, count) VALUES ('issue','i1',?,1)`, old)
	exec(`INSERT INTO event_buckets (scope, scope_id, bucket_ts, count) VALUES ('issue','i1',?,1)`, fresh)
	// jobs: only done/failed pruned by age; queued kept regardless.
	exec(`INSERT INTO jobs (id, kind, payload, status, run_after, created_at) VALUES ('j1','digest','',  'done',   0, ?)`, old)
	exec(`INSERT INTO jobs (id, kind, payload, status, run_after, created_at) VALUES ('j2','digest','',  'done',   0, ?)`, fresh)
	exec(`INSERT INTO jobs (id, kind, payload, status, run_after, created_at) VALUES ('j3','digest','',  'queued', 0, ?)`, old)
	// auth_sessions: pruned when already expired (by now, not the horizon).
	exec(`INSERT INTO auth_sessions (id, user_id, created_at, expires_at) VALUES ('s1','u1',0,?)`, now.Add(-time.Hour).UnixMilli())
	exec(`INSERT INTO auth_sessions (id, user_id, created_at, expires_at) VALUES ('s2','u1',0,?)`, now.Add(time.Hour).UnixMilli())

	if _, err := s.SweepHousekeeping(ctx); err != nil {
		t.Fatalf("housekeeping: %v", err)
	}

	if got := count(t, s, `SELECT COUNT(*) FROM event_buckets`); got != 1 {
		t.Errorf("event_buckets = %d, want 1 (old pruned)", got)
	}
	if got := count(t, s, `SELECT COUNT(*) FROM jobs`); got != 2 {
		t.Errorf("jobs = %d, want 2 (old done pruned; fresh done + queued kept)", got)
	}
	if got := count(t, s, `SELECT COUNT(*) FROM jobs WHERE status='queued'`); got != 1 {
		t.Errorf("queued job was pruned")
	}
	if got := count(t, s, `SELECT COUNT(*) FROM auth_sessions`); got != 1 {
		t.Errorf("auth_sessions = %d, want 1 (expired pruned)", got)
	}
}

func TestSweepHousekeepingDisabled(t *testing.T) {
	s := fixedSweeper(t, time.Now())
	// days = 0 → disabled, no-op.
	if n, err := s.SweepHousekeeping(context.Background()); err != nil || n != 0 {
		t.Fatalf("disabled sweep = (%d, %v), want (0, nil)", n, err)
	}
}

// fakeBlob implements the BlobStore interface for GC tests.
type fakeBlob struct {
	items   map[string]time.Time
	deleted map[string]bool
}

func (f *fakeBlob) Walk(fn func(key string, modTime time.Time) error) error {
	for k, mt := range f.items {
		if f.deleted[k] {
			continue
		}
		if err := fn(k, mt); err != nil {
			return err
		}
	}
	return nil
}

func (f *fakeBlob) Delete(_ context.Context, key string) error {
	f.deleted[key] = true
	return nil
}

func TestSweepBlobs(t *testing.T) {
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	s := fixedSweeper(t, now)
	ctx := context.Background()

	// K1 referenced by an event; K2 orphan (old); K3 orphan but fresh (grace).
	if _, err := s.db.Exec(
		`INSERT INTO events (id, event_id, project_id, issue_id, grouping_id, received_at, timestamp, blob_key)
		 VALUES ('e1','e1','p1','i1','g1',0,0,'K1')`); err != nil {
		t.Fatalf("seed event: %v", err)
	}
	blob := &fakeBlob{
		items: map[string]time.Time{
			"K1": now.Add(-2 * time.Hour),   // referenced → kept
			"K2": now.Add(-2 * time.Hour),   // orphan, old → deleted
			"K3": now.Add(-1 * time.Minute), // orphan, fresh → kept (grace)
		},
		deleted: map[string]bool{},
	}
	s.SetBlobGC(blob, time.Hour)

	n, err := s.SweepBlobs(ctx)
	if err != nil {
		t.Fatalf("sweep blobs: %v", err)
	}
	if n != 1 || !blob.deleted["K2"] {
		t.Errorf("deleted = %d (%v), want only K2 reclaimed", n, blob.deleted)
	}
	if blob.deleted["K1"] {
		t.Errorf("referenced blob K1 was deleted")
	}
	if blob.deleted["K3"] {
		t.Errorf("in-grace blob K3 was deleted")
	}
}
