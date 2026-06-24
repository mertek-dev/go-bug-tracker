package digest

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"go-bug-tracker/internal/ids"
	"go-bug-tracker/internal/issues"
	"go-bug-tracker/internal/sentry"
	"go-bug-tracker/internal/storage/sqlite"
	"go-bug-tracker/migrations"
)

func setup(t *testing.T) (*Store, *sql.DB, string) {
	t.Helper()
	dsn := "file:" + filepath.Join(t.TempDir(), "digest.db") + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)"
	db, err := sqlite.Open(dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := sqlite.Migrate(db, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	projectID := ids.New()
	if _, err := db.Exec(
		`INSERT INTO projects (id, project_number, slug, name, created_at) VALUES (?, 1, 'p', 'P', ?)`,
		projectID, time.Now().UnixMilli()); err != nil {
		t.Fatalf("seed project: %v", err)
	}
	return NewStore(db), db, projectID
}

func evt(eventID, typ, value string) *sentry.Event {
	return &sentry.Event{
		EventID:     eventID,
		Transaction: "GET /x",
		Exception:   &sentry.ExceptionInterface{Values: []sentry.Exception{{Type: typ, Value: value}}},
	}
}

func persist(t *testing.T, s *Store, pid string, e *sentry.Event) Result {
	t.Helper()
	r, err := s.Persist(context.Background(), PersistInput{
		ProjectID:  pid,
		Event:      e,
		Grouping:   issues.ComputeGrouping(e),
		Raw:        `{"event_id":"` + e.EventID + `"}`,
		ReceivedAt: time.Now(),
	})
	if err != nil {
		t.Fatalf("persist: %v", err)
	}
	return r
}

func scanInt(t *testing.T, db *sql.DB, q string, args ...any) int64 {
	t.Helper()
	var n int64
	if err := db.QueryRow(q, args...).Scan(&n); err != nil {
		t.Fatalf("query %q: %v", q, err)
	}
	return n
}

func TestPersistCreatesIssue(t *testing.T) {
	s, db, pid := setup(t)
	r := persist(t, s, pid, evt("e1", "ValueError", "boom"))

	if !r.IssueCreated || r.ShortID != 1 {
		t.Fatalf("result = %+v, want created with short_id 1", r)
	}
	if got := scanInt(t, db, `SELECT times_seen FROM issues WHERE id = ?`, r.IssueID); got != 1 {
		t.Errorf("times_seen = %d, want 1", got)
	}
	if got := scanInt(t, db, `SELECT issue_count FROM projects WHERE id = ?`, pid); got != 1 {
		t.Errorf("project issue_count = %d, want 1", got)
	}
	if got := scanInt(t, db, `SELECT digested_event_count FROM projects WHERE id = ?`, pid); got != 1 {
		t.Errorf("digested_event_count = %d, want 1", got)
	}
	if got := scanInt(t, db, `SELECT COUNT(*) FROM turning_points WHERE issue_id = ? AND kind = 'first_seen'`, r.IssueID); got != 1 {
		t.Errorf("first_seen turning points = %d, want 1", got)
	}
}

func TestSameGroupingReusesIssue(t *testing.T) {
	s, db, pid := setup(t)
	r1 := persist(t, s, pid, evt("e1", "ValueError", "boom"))
	r2 := persist(t, s, pid, evt("e2", "ValueError", "boom"))

	if r2.IssueCreated {
		t.Fatal("second event with same grouping should reuse the issue")
	}
	if r1.IssueID != r2.IssueID {
		t.Fatalf("issue ids differ: %s vs %s", r1.IssueID, r2.IssueID)
	}
	if got := scanInt(t, db, `SELECT times_seen FROM issues WHERE id = ?`, r1.IssueID); got != 2 {
		t.Errorf("times_seen = %d, want 2", got)
	}
	if got := scanInt(t, db, `SELECT COUNT(*) FROM issues WHERE project_id = ?`, pid); got != 1 {
		t.Errorf("issue count = %d, want 1", got)
	}
}

func TestNewGroupingNewIssue(t *testing.T) {
	s, db, pid := setup(t)
	persist(t, s, pid, evt("e1", "ValueError", "boom"))
	r2 := persist(t, s, pid, evt("e2", "TypeError", "nope"))

	if !r2.IssueCreated || r2.ShortID != 2 {
		t.Fatalf("result = %+v, want created with short_id 2", r2)
	}
	if got := scanInt(t, db, `SELECT COUNT(*) FROM issues WHERE project_id = ?`, pid); got != 2 {
		t.Errorf("issue count = %d, want 2", got)
	}
}

func TestRegressionReopensResolvedIssue(t *testing.T) {
	s, db, pid := setup(t)
	r := persist(t, s, pid, evt("e1", "ValueError", "boom"))

	// Resolve it, then a new event on the same grouping should regress it.
	if _, err := db.Exec(`UPDATE issues SET status = 'resolved' WHERE id = ?`, r.IssueID); err != nil {
		t.Fatalf("resolve: %v", err)
	}
	r2 := persist(t, s, pid, evt("e2", "ValueError", "boom"))
	if !r2.Regressed {
		t.Fatal("expected Regressed = true")
	}
	var status string
	_ = db.QueryRow(`SELECT status FROM issues WHERE id = ?`, r.IssueID).Scan(&status)
	if status != "unresolved" {
		t.Fatalf("status = %q, want unresolved", status)
	}
	if got := scanInt(t, db, `SELECT COUNT(*) FROM turning_points WHERE issue_id = ? AND kind = 'regressed'`, r.IssueID); got != 1 {
		t.Errorf("regressed turning points = %d, want 1", got)
	}
}

func TestTagsBucketsAndSearch(t *testing.T) {
	s, db, pid := setup(t)
	ctx := context.Background()

	e := evt("e1", "TypeError", "undefined is not a function")
	e.Environment = "production"
	e.Tags = sentry.Tags{"browser": "chrome"}
	if _, err := s.Persist(ctx, PersistInput{
		ProjectID: pid, Event: e, Grouping: issues.ComputeGrouping(e), Raw: "{}", ReceivedAt: time.Now(),
	}); err != nil {
		t.Fatalf("persist: %v", err)
	}

	if got := scanInt(t, db, `SELECT COUNT(*) FROM issue_tags WHERE key='browser' AND value='chrome'`); got != 1 {
		t.Errorf("issue_tags browser:chrome = %d, want 1", got)
	}
	if got := scanInt(t, db, `SELECT COUNT(*) FROM issue_tags WHERE key='environment' AND value='production'`); got != 1 {
		t.Errorf("synthetic environment tag = %d, want 1", got)
	}
	if got := scanInt(t, db, `SELECT COUNT(*) FROM event_buckets WHERE scope='issue'`); got != 1 {
		t.Errorf("issue buckets = %d, want 1", got)
	}
	if got := scanInt(t, db, `SELECT COUNT(*) FROM issues_fts`); got != 1 {
		t.Errorf("fts rows = %d, want 1", got)
	}

	repo := issues.NewRepository(db)
	check := func(q string, want int) {
		got, _, err := repo.List(ctx, pid, issues.ListFilter{Query: q})
		if err != nil {
			t.Fatalf("list %q: %v", q, err)
		}
		if len(got) != want {
			t.Errorf("query %q → %d issues, want %d", q, len(got), want)
		}
	}
	check("browser:chrome", 1)
	check("browser:firefox", 0)
	check("environment:production", 1)
	check("undefined", 1) // free-text via FTS
	check("nonexistentword", 0)
}

func TestDuplicateEventIgnored(t *testing.T) {
	s, db, pid := setup(t)
	r1 := persist(t, s, pid, evt("dup", "ValueError", "boom"))
	r2 := persist(t, s, pid, evt("dup", "ValueError", "boom"))

	if !r2.Duplicate {
		t.Fatal("re-sent event_id should be a duplicate no-op")
	}
	if got := scanInt(t, db, `SELECT times_seen FROM issues WHERE id = ?`, r1.IssueID); got != 1 {
		t.Errorf("times_seen = %d, want 1 (duplicate must not count)", got)
	}
	if got := scanInt(t, db, `SELECT COUNT(*) FROM events WHERE project_id = ?`, pid); got != 1 {
		t.Errorf("event rows = %d, want 1", got)
	}
}
