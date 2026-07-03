package retention

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"go-bug-tracker/internal/storage/sqlite"
	"go-bug-tracker/migrations"
)

func newDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := "file:" + filepath.Join(t.TempDir(), "ret.db") + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)"
	db, err := sqlite.Open(dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := sqlite.Migrate(db, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func seedProjectIssue(t *testing.T, db *sql.DB, projectID, issueID string, num, storedCount int) {
	t.Helper()
	if _, err := db.Exec(
		`INSERT INTO projects (id, project_number, slug, name, stored_event_count, created_at)
		 VALUES (?, ?, ?, ?, ?, 0)`, projectID, num, projectID, projectID, storedCount); err != nil {
		t.Fatalf("seed project: %v", err)
	}
	if _, err := db.Exec(
		`INSERT INTO issues (id, project_id, short_id, status, stored_event_count, first_seen, last_seen, created_at)
		 VALUES (?, ?, 1, 'unresolved', ?, 0, 0, 0)`, issueID, projectID, storedCount); err != nil {
		t.Fatalf("seed issue: %v", err)
	}
}

func seedEvent(t *testing.T, db *sql.DB, id, projectID, issueID string, receivedAt int64, neverEvict int) {
	t.Helper()
	if _, err := db.Exec(
		`INSERT INTO events (id, event_id, project_id, issue_id, grouping_id, received_at, timestamp, never_evict)
		 VALUES (?, ?, ?, ?, 'g1', ?, ?, ?)`,
		id, id, projectID, issueID, receivedAt, receivedAt, neverEvict); err != nil {
		t.Fatalf("seed event %s: %v", id, err)
	}
}

func countEvents(t *testing.T, db *sql.DB, projectID string) int {
	t.Helper()
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM events WHERE project_id = ?`, projectID).Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	return n
}

func eventExists(t *testing.T, db *sql.DB, id string) bool {
	t.Helper()
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM events WHERE id = ?`, id).Scan(&n); err != nil {
		t.Fatalf("exists: %v", err)
	}
	return n > 0
}

func TestSweepProjectEvictsOldestKeepsProtected(t *testing.T) {
	db := newDB(t)
	seedProjectIssue(t, db, "p1", "i1", 1, 6)
	// e1 is the oldest but protected (first-seen marker). e2..e6 are evictable.
	seedEvent(t, db, "e1", "p1", "i1", 1, 1)
	for i := 2; i <= 6; i++ {
		seedEvent(t, db, idFor(i), "p1", "i1", int64(i), 0)
	}

	s := NewSweeper(db, 3, time.Minute, nil)
	deleted, err := s.SweepProject(context.Background(), "p1")
	if err != nil {
		t.Fatalf("sweep: %v", err)
	}
	if deleted != 3 {
		t.Fatalf("deleted = %d, want 3", deleted)
	}
	if got := countEvents(t, db, "p1"); got != 3 {
		t.Fatalf("remaining = %d, want 3", got)
	}
	if !eventExists(t, db, "e1") {
		t.Fatal("protected first-seen event e1 was evicted")
	}
	// Oldest evictable (e2,e3,e4) gone; newest (e5,e6) kept.
	if eventExists(t, db, "e2") || eventExists(t, db, "e4") {
		t.Fatal("oldest evictable events should be gone")
	}
	if !eventExists(t, db, "e6") {
		t.Fatal("newest event should be kept")
	}

	// Denormalized counters repaired.
	var issueCount, projCount int
	_ = db.QueryRow(`SELECT stored_event_count FROM issues WHERE id='i1'`).Scan(&issueCount)
	_ = db.QueryRow(`SELECT stored_event_count FROM projects WHERE id='p1'`).Scan(&projCount)
	if issueCount != 3 || projCount != 3 {
		t.Fatalf("counters issue=%d proj=%d, want 3/3", issueCount, projCount)
	}
}

func TestSweepAgeAll(t *testing.T) {
	db := newDB(t)
	seedProjectIssue(t, db, "p1", "i1", 1, 3)
	const day = int64(24 * 60 * 60 * 1000)
	now := int64(1_700_000_000_000)
	// e1: old + evictable → deleted. e2: old but protected → kept. e3: recent → kept.
	seedEvent(t, db, "e1", "p1", "i1", now-40*day, 0)
	seedEvent(t, db, "e2", "p1", "i1", now-40*day, 1)
	seedEvent(t, db, "e3", "p1", "i1", now-10*day, 0)

	s := NewSweeper(db, 0, time.Minute, nil) // count cap off; isolate age sweep
	s.SetMaxEventAge(30)
	s.now = func() time.Time { return time.UnixMilli(now) }

	deleted, err := s.SweepAgeAll(context.Background())
	if err != nil {
		t.Fatalf("SweepAgeAll: %v", err)
	}
	if deleted != 1 {
		t.Fatalf("deleted = %d, want 1", deleted)
	}
	if eventExists(t, db, "e1") {
		t.Fatal("aged evictable event e1 should be deleted")
	}
	if !eventExists(t, db, "e2") {
		t.Fatal("protected event e2 should be kept despite age")
	}
	if !eventExists(t, db, "e3") {
		t.Fatal("recent event e3 should be kept")
	}
	var issueCount, projCount int
	_ = db.QueryRow(`SELECT stored_event_count FROM issues WHERE id='i1'`).Scan(&issueCount)
	_ = db.QueryRow(`SELECT stored_event_count FROM projects WHERE id='p1'`).Scan(&projCount)
	if issueCount != 2 || projCount != 2 {
		t.Fatalf("counters issue=%d proj=%d, want 2/2", issueCount, projCount)
	}

	// Disabled (0 days) is a no-op.
	s.SetMaxEventAge(0)
	if n, err := s.SweepAgeAll(context.Background()); err != nil || n != 0 {
		t.Fatalf("disabled age sweep: n=%d err=%v", n, err)
	}
}

func TestSweepProjectUnderCapNoop(t *testing.T) {
	db := newDB(t)
	seedProjectIssue(t, db, "p1", "i1", 1, 2)
	seedEvent(t, db, "e1", "p1", "i1", 1, 0)
	seedEvent(t, db, "e2", "p1", "i1", 2, 0)

	s := NewSweeper(db, 10, time.Minute, nil)
	deleted, err := s.SweepProject(context.Background(), "p1")
	if err != nil {
		t.Fatalf("sweep: %v", err)
	}
	if deleted != 0 || countEvents(t, db, "p1") != 2 {
		t.Fatalf("deleted=%d remaining=%d, want 0/2", deleted, countEvents(t, db, "p1"))
	}
}

func TestSweepAllOnlyOverCapProjects(t *testing.T) {
	db := newDB(t)
	seedProjectIssue(t, db, "p1", "i1", 1, 5) // over cap 3
	for i := 1; i <= 5; i++ {
		seedEvent(t, db, idFor(i), "p1", "i1", int64(i), 0)
	}
	seedProjectIssue(t, db, "p2", "i2", 2, 1) // under cap
	seedEvent(t, db, "z1", "p2", "i2", 1, 0)

	s := NewSweeper(db, 3, time.Minute, nil)
	total, err := s.SweepAll(context.Background())
	if err != nil {
		t.Fatalf("sweepall: %v", err)
	}
	if total != 2 {
		t.Fatalf("total deleted = %d, want 2", total)
	}
	if countEvents(t, db, "p1") != 3 || countEvents(t, db, "p2") != 1 {
		t.Fatalf("p1=%d p2=%d, want 3/1", countEvents(t, db, "p1"), countEvents(t, db, "p2"))
	}
}

func idFor(i int) string { return "e" + string(rune('0'+i)) }
