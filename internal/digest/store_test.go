package digest

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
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

func scanStr(t *testing.T, db *sql.DB, q string, args ...any) string {
	t.Helper()
	var v string
	if err := db.QueryRow(q, args...).Scan(&v); err != nil {
		t.Fatalf("query %q: %v", q, err)
	}
	return v
}

func TestUsersSeenCountsDistinctUsers(t *testing.T) {
	s, db, pid := setup(t)

	// Same grouping (same type/value/txn), three events from two distinct users.
	withUser := func(id, user string) *sentry.Event {
		e := evt(id, "ValueError", "boom")
		e.User = &sentry.User{ID: user}
		return e
	}
	r := persist(t, s, pid, withUser("e1", "alice"))
	persist(t, s, pid, withUser("e2", "bob"))
	persist(t, s, pid, withUser("e3", "alice")) // repeat user → no new distinct user

	if got := scanInt(t, db, `SELECT times_seen FROM issues WHERE id = ?`, r.IssueID); got != 3 {
		t.Errorf("times_seen = %d, want 3", got)
	}
	if got := scanInt(t, db, `SELECT users_seen FROM issues WHERE id = ?`, r.IssueID); got != 2 {
		t.Errorf("users_seen = %d, want 2 (alice, bob)", got)
	}
	if got := scanInt(t, db, `SELECT COUNT(*) FROM issue_users WHERE issue_id = ?`, r.IssueID); got != 2 {
		t.Errorf("issue_users rows = %d, want 2", got)
	}
	// An event with no user identity leaves the count untouched.
	persist(t, s, pid, evt("e4", "ValueError", "boom"))
	if got := scanInt(t, db, `SELECT users_seen FROM issues WHERE id = ?`, r.IssueID); got != 2 {
		t.Errorf("users_seen after anonymous event = %d, want 2", got)
	}
}

func TestUserKeyPrecedenceEmailFallback(t *testing.T) {
	s, db, pid := setup(t)
	e := evt("e1", "ValueError", "boom")
	e.User = &sentry.User{Email: "a@b.com"} // no id → email is the key
	r := persist(t, s, pid, e)
	if got := scanInt(t, db, `SELECT users_seen FROM issues WHERE id = ?`, r.IssueID); got != 1 {
		t.Errorf("users_seen = %d, want 1", got)
	}
	var uk string
	if err := db.QueryRow(`SELECT user_key FROM issue_users WHERE issue_id = ?`, r.IssueID).Scan(&uk); err != nil {
		t.Fatalf("query user_key: %v", err)
	}
	if uk != "a@b.com" {
		t.Errorf("user_key = %q, want a@b.com", uk)
	}
}

func TestPriorityDefaultFromLevel(t *testing.T) {
	s, db, pid := setup(t)
	cases := []struct {
		level sentry.Level
		want  string
	}{
		{sentry.LevelFatal, issues.PriorityHigh},
		{sentry.LevelError, issues.PriorityHigh},
		{sentry.LevelWarning, issues.PriorityMedium},
		{sentry.LevelInfo, issues.PriorityLow},
		{sentry.LevelDebug, issues.PriorityLow},
	}
	for i, c := range cases {
		e := evt("p"+string(rune('a'+i)), "T"+string(rune('a'+i)), "v")
		e.Level = c.level
		r := persist(t, s, pid, e)
		var got string
		if err := db.QueryRow(`SELECT priority FROM issues WHERE id = ?`, r.IssueID).Scan(&got); err != nil {
			t.Fatalf("query priority: %v", err)
		}
		if got != c.want {
			t.Errorf("level %s → priority %q, want %q", c.level, got, c.want)
		}
	}
}

func TestPlatformDenormalizedOntoIssue(t *testing.T) {
	s, db, pid := setup(t)
	e := evt("e1", "ValueError", "boom")
	e.Platform = "node"
	r := persist(t, s, pid, e)
	var got string
	if err := db.QueryRow(`SELECT COALESCE(platform,'') FROM issues WHERE id = ?`, r.IssueID).Scan(&got); err != nil {
		t.Fatalf("query platform: %v", err)
	}
	if got != "node" {
		t.Errorf("platform = %q, want node", got)
	}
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

// evtRel builds an error event carrying a release and an explicit timestamp
// (epoch seconds) — used to exercise release-ordering logic.
func evtRel(eventID, typ, value, release string, tsSec int64) *sentry.Event {
	e := evt(eventID, typ, value)
	e.Release = release
	e.Timestamp = json.RawMessage(fmt.Sprintf("%d", tsSec))
	return e
}

func TestResolveInNextReleaseSuppressesSameReleaseRegression(t *testing.T) {
	s, db, pid := setup(t)
	t0 := time.Now().Add(-time.Hour).Unix()

	// First sight in release 1.0 creates the issue + registers release 1.0.
	r := persist(t, s, pid, evtRel("e1", "ValueError", "boom", "1.0", t0))

	// Resolve "in next release", anchored at 1.0.
	if _, err := db.Exec(
		`UPDATE issues SET status = 'resolved', substatus = NULL, resolved_in_release = '1.0' WHERE id = ?`,
		r.IssueID); err != nil {
		t.Fatalf("resolve-in-release: %v", err)
	}

	// A recurrence in the SAME release must NOT regress (fix hasn't shipped).
	r2 := persist(t, s, pid, evtRel("e2", "ValueError", "boom", "1.0", t0+10))
	if r2.Regressed {
		t.Fatal("same-release recurrence should not regress a resolve-in-next-release issue")
	}
	if got := scanStr(t, db, `SELECT status FROM issues WHERE id = ?`, r.IssueID); got != "resolved" {
		t.Fatalf("status = %q, want resolved", got)
	}

	// A recurrence in a strictly NEWER release regresses + clears the anchor.
	r3 := persist(t, s, pid, evtRel("e3", "ValueError", "boom", "1.1", t0+100))
	if !r3.Regressed {
		t.Fatal("newer-release recurrence should regress")
	}
	if got := scanStr(t, db, `SELECT status FROM issues WHERE id = ?`, r.IssueID); got != "unresolved" {
		t.Fatalf("status = %q, want unresolved", got)
	}
	if got := scanStr(t, db, `SELECT COALESCE(resolved_in_release, '') FROM issues WHERE id = ?`, r.IssueID); got != "" {
		t.Fatalf("resolved_in_release = %q, want cleared", got)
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

func TestDerivedTagsIndexed(t *testing.T) {
	s, db, pid := setup(t)
	ctx := context.Background()

	e := evt("e1", "TypeError", "boom")
	e.Transaction = "GET /api/orders"
	e.ServerName = "web-01"
	e.Request = &sentry.Request{URL: "https://shop.example.com/checkout", Method: "POST"}
	e.SDK = &sentry.SDK{Name: "sentry.javascript.nextjs", Version: "10.1.0"}
	e.Contexts = &sentry.Contexts{
		Browser: &sentry.VersionContext{Name: "Chrome", Version: "120.0"},
		OS:      &sentry.VersionContext{Name: "Mac OS X", Version: "14.5"},
		Device:  &sentry.DeviceContext{Family: "Apple", Model: "MacBookPro18,1"},
	}
	// An explicit SDK tag must win over the value promoted from contexts.
	e.Tags = sentry.Tags{"browser.name": "Chromium"}

	if _, err := s.Persist(ctx, PersistInput{
		ProjectID: pid, Event: e, Grouping: issues.ComputeGrouping(e), Raw: "{}", ReceivedAt: time.Now(),
	}); err != nil {
		t.Fatalf("persist: %v", err)
	}

	has := func(key, val string) {
		t.Helper()
		if got := scanInt(t, db, `SELECT COUNT(*) FROM issue_tags WHERE key=? AND value=?`, key, val); got != 1 {
			t.Errorf("issue_tags %s=%q count = %d, want 1", key, val, got)
		}
	}
	has("transaction", "GET /api/orders")
	has("server_name", "web-01")
	has("url", "https://shop.example.com/checkout")
	has("http.method", "POST")
	has("sdk.name", "sentry.javascript.nextjs")
	has("browser", "Chrome 120.0")
	has("os.name", "Mac OS X")
	has("device", "MacBookPro18,1")
	has("device.family", "Apple")
	has("browser.name", "Chromium") // explicit tag beat the derived "Chrome"

	repo := issues.NewRepository(db)
	keys, err := repo.TagKeys(ctx, pid, "", 100)
	if err != nil {
		t.Fatalf("TagKeys: %v", err)
	}
	for _, want := range []string{"transaction", "url", "browser", "os.name", "device"} {
		found := false
		for _, k := range keys {
			if k == want {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("TagKeys missing %q; got %v", want, keys)
		}
	}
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
