package projects

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"go-bug-tracker/internal/storage/sqlite"
	"go-bug-tracker/migrations"
)

func newServiceDB(t *testing.T) (*Service, *sql.DB) {
	t.Helper()
	dsn := "file:" + filepath.Join(t.TempDir(), "del.db") + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)"
	db, err := sqlite.Open(dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := sqlite.Migrate(db, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return NewService(NewRepository(db), Config{BaseURL: "https://x", RetentionMaxEvents: 10000, PerfRetentionDays: 7}), db
}

// seedProjectData inserts a representative row into each of the transitive /
// scope-based tables the purge must reach, so the completeness test can assert
// they're gone (and a sibling project's are not).
func seedProjectData(t *testing.T, db *sql.DB, projectID string) {
	t.Helper()
	issueID := "i-" + projectID
	eventID := "e-" + projectID
	exec := func(q string, a ...any) {
		if _, err := db.Exec(q, a...); err != nil {
			t.Fatalf("seed %q: %v", q, err)
		}
	}
	exec(`INSERT INTO issues (id, project_id, short_id, status, times_seen, users_seen, first_seen, last_seen, created_at)
	      VALUES (?, ?, 1, 'unresolved', 0, 0, 0, 0, 0)`, issueID, projectID)
	exec(`INSERT INTO events (id, event_id, project_id, issue_id, grouping_id, received_at, timestamp)
	      VALUES (?, ?, ?, ?, 'g', 0, 0)`, eventID, eventID, projectID, issueID)
	exec(`INSERT INTO event_tags (event_id, key, value) VALUES (?, 'env', 'prod')`, eventID)
	exec(`INSERT INTO issue_tags (issue_id, key, value, times_seen, last_seen) VALUES (?, 'env', 'prod', 1, 0)`, issueID)
	exec(`INSERT INTO event_buckets (scope, scope_id, bucket_ts, count) VALUES ('project', ?, 0, 5)`, projectID)
	exec(`INSERT INTO event_buckets (scope, scope_id, bucket_ts, count) VALUES ('issue', ?, 0, 5)`, issueID)
}

func countWhere(t *testing.T, db *sql.DB, q string, a ...any) int {
	t.Helper()
	var n int
	if err := db.QueryRow(q, a...).Scan(&n); err != nil {
		t.Fatalf("count %q: %v", q, err)
	}
	return n
}

func TestDeleteRestoreLifecycle(t *testing.T) {
	ctx := context.Background()
	s, _ := newServiceDB(t)
	p, _ := s.Create(ctx, CreateInput{Name: "Web"})

	// Active: listed, resolvable for ingest.
	if list, _ := s.List(ctx); len(list) != 1 {
		t.Fatalf("active list = %d, want 1", len(list))
	}
	if _, err := s.ResolveForIngest(ctx, p.ProjectNumber, p.Keys[0].SentryKey); err != nil {
		t.Fatalf("resolve active: %v", err)
	}

	// Delete → hidden, ingest rejected, shows in pending list.
	d, err := s.Delete(ctx, p.ID)
	if err != nil || d.PendingDeleteAt == nil {
		t.Fatalf("delete = %+v (err %v), want pending set", d, err)
	}
	if list, _ := s.List(ctx); len(list) != 0 {
		t.Errorf("after delete active list = %d, want 0 (hidden)", len(list))
	}
	if pend, _ := s.ListPendingDelete(ctx); len(pend) != 1 {
		t.Errorf("pending list = %d, want 1", len(pend))
	}
	if _, err := s.ResolveForIngest(ctx, p.ProjectNumber, p.Keys[0].SentryKey); !errors.Is(err, ErrProjectNotFound) {
		t.Errorf("resolve pending = %v, want ErrProjectNotFound (ingest rejected)", err)
	}

	// Re-deleting is idempotent (schedule unchanged).
	first := *d.PendingDeleteAt
	again, _ := s.Delete(ctx, p.ID)
	if !again.PendingDeleteAt.Equal(first) {
		t.Errorf("re-delete changed schedule: %v vs %v", again.PendingDeleteAt, first)
	}

	// Restore → active again.
	r, err := s.Restore(ctx, p.ID)
	if err != nil || r.PendingDeleteAt != nil {
		t.Fatalf("restore = %+v (err %v), want active", r, err)
	}
	if _, err := s.ResolveForIngest(ctx, p.ProjectNumber, p.Keys[0].SentryKey); err != nil {
		t.Errorf("resolve after restore: %v", err)
	}
}

func TestAccessState(t *testing.T) {
	ctx := context.Background()
	s, _ := newServiceDB(t)
	p, _ := s.Create(ctx, CreateInput{Name: "P"})

	assert := func(id string, wantFound, wantPending bool) {
		t.Helper()
		found, pending, err := s.AccessState(ctx, id)
		if err != nil || found != wantFound || pending != wantPending {
			t.Fatalf("AccessState(%q) = (found %v, pending %v, err %v), want (%v, %v)",
				id, found, pending, err, wantFound, wantPending)
		}
	}
	assert(p.ID, true, false)    // active
	assert("nope", false, false) // missing
	if _, err := s.Delete(ctx, p.ID); err != nil {
		t.Fatal(err)
	}
	assert(p.ID, true, true) // pending → guard blocks
	if _, err := s.Restore(ctx, p.ID); err != nil {
		t.Fatal(err)
	}
	assert(p.ID, true, false) // active again
}

func TestPurgeExpiredCompletenessAndIsolation(t *testing.T) {
	ctx := context.Background()
	s, db := newServiceDB(t)
	a, _ := s.Create(ctx, CreateInput{Name: "Doomed"})
	b, _ := s.Create(ctx, CreateInput{Name: "Survivor"})
	seedProjectData(t, db, a.ID)
	seedProjectData(t, db, b.ID)

	// A pending but within grace → not purged yet.
	if _, err := s.Delete(ctx, a.ID); err != nil {
		t.Fatalf("delete a: %v", err)
	}
	if n, err := s.PurgeExpired(ctx); err != nil || n != 0 {
		t.Fatalf("purge within grace = (%d, %v), want (0, nil)", n, err)
	}

	// Backdate A past the grace window, then purge.
	past := time.Now().Add(-time.Duration(s.PurgeGraceDays()+1) * 24 * time.Hour).UnixMilli()
	if err := s.repo.SetPendingDelete(ctx, a.ID, &past); err != nil {
		t.Fatalf("backdate: %v", err)
	}
	n, err := s.PurgeExpired(ctx)
	if err != nil || n != 1 {
		t.Fatalf("purge expired = (%d, %v), want (1, nil)", n, err)
	}

	// A: project row + every seeded table empty.
	if got := countWhere(t, db, `SELECT COUNT(*) FROM projects WHERE id = ?`, a.ID); got != 0 {
		t.Errorf("project row remains: %d", got)
	}
	checks := []struct {
		q string
	}{
		{`SELECT COUNT(*) FROM issues WHERE project_id = ?`},
		{`SELECT COUNT(*) FROM events WHERE project_id = ?`},
		{`SELECT COUNT(*) FROM project_keys WHERE project_id = ?`},
	}
	for _, c := range checks {
		if got := countWhere(t, db, c.q, a.ID); got != 0 {
			t.Errorf("A not purged: %q = %d", c.q, got)
		}
	}
	// Transitive/scope tables (no project_id): scoped by the seeded ids.
	if got := countWhere(t, db, `SELECT COUNT(*) FROM event_tags WHERE event_id = ?`, "e-"+a.ID); got != 0 {
		t.Errorf("A event_tags orphaned: %d", got)
	}
	if got := countWhere(t, db, `SELECT COUNT(*) FROM issue_tags WHERE issue_id = ?`, "i-"+a.ID); got != 0 {
		t.Errorf("A issue_tags orphaned: %d", got)
	}
	if got := countWhere(t, db, `SELECT COUNT(*) FROM event_buckets WHERE scope_id IN (?, ?)`, a.ID, "i-"+a.ID); got != 0 {
		t.Errorf("A event_buckets orphaned: %d", got)
	}

	// B: fully intact.
	if got := countWhere(t, db, `SELECT COUNT(*) FROM issues WHERE project_id = ?`, b.ID); got != 1 {
		t.Errorf("survivor issues = %d, want 1", got)
	}
	if got := countWhere(t, db, `SELECT COUNT(*) FROM event_tags WHERE event_id = ?`, "e-"+b.ID); got != 1 {
		t.Errorf("survivor event_tags = %d, want 1", got)
	}
	if got := countWhere(t, db, `SELECT COUNT(*) FROM event_buckets WHERE scope_id IN (?, ?)`, b.ID, "i-"+b.ID); got != 2 {
		t.Errorf("survivor event_buckets = %d, want 2", got)
	}
	if got := countWhere(t, db, `SELECT COUNT(*) FROM projects WHERE id = ?`, b.ID); got != 1 {
		t.Errorf("survivor project row = %d, want 1", got)
	}
}
