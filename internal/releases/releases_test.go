package releases

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"go-bug-tracker/internal/storage/sqlite"
	"go-bug-tracker/migrations"
)

func newService(t *testing.T) (*Service, *sql.DB) {
	t.Helper()
	dsn := "file:" + filepath.Join(t.TempDir(), "rel.db") + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)"
	db, err := sqlite.Open(dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := sqlite.Migrate(db, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return NewService(db), db
}

func seedRelease(t *testing.T, db *sql.DB, id, version string, lastAt, events int64) {
	t.Helper()
	if _, err := db.Exec(
		`INSERT INTO releases (id, project_id, version, first_event_at, last_event_at, event_count, created_at)
		 VALUES (?, 'p1', ?, ?, ?, ?, ?)`,
		id, version, lastAt, lastAt, events, lastAt); err != nil {
		t.Fatalf("seed release: %v", err)
	}
}

var nextShortID int64

func seedIssue(t *testing.T, db *sql.DB, id, firstRelease string) {
	t.Helper()
	nextShortID++
	if _, err := db.Exec(
		`INSERT INTO issues (id, project_id, short_id, status, first_release, first_seen, last_seen, created_at)
		 VALUES (?, 'p1', ?, 'unresolved', ?, 0, 0, 0)`,
		id, nextShortID, firstRelease); err != nil {
		t.Fatalf("seed issue: %v", err)
	}
}

func TestListAndGet(t *testing.T) {
	s, db := newService(t)
	ctx := context.Background()
	seedRelease(t, db, "r1", "web@1.0.0", 100, 5)
	seedRelease(t, db, "r2", "web@2.0.0", 200, 3)
	// Two issues first seen in 2.0.0, one in 1.0.0.
	seedIssue(t, db, "i1", "web@2.0.0")
	seedIssue(t, db, "i2", "web@2.0.0")
	seedIssue(t, db, "i3", "web@1.0.0")

	list, err := s.List(ctx, "p1")
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("len = %d, want 2", len(list))
	}
	// Ordered by last_event_at DESC → 2.0.0 first.
	if list[0].Version != "web@2.0.0" || list[1].Version != "web@1.0.0" {
		t.Fatalf("order = %s, %s", list[0].Version, list[1].Version)
	}
	if list[0].EventCount != 3 || list[0].NewIssueCount != 2 {
		t.Fatalf("2.0.0 = events %d / new %d, want 3/2", list[0].EventCount, list[0].NewIssueCount)
	}
	if list[1].NewIssueCount != 1 {
		t.Fatalf("1.0.0 new = %d, want 1", list[1].NewIssueCount)
	}

	r, err := s.Get(ctx, "r2")
	if err != nil || r.Version != "web@2.0.0" || r.NewIssueCount != 2 {
		t.Fatalf("Get r2 = %+v, %v", r, err)
	}
	if _, err := s.Get(ctx, "missing"); err != ErrNotFound {
		t.Fatalf("Get missing err = %v, want ErrNotFound", err)
	}
}

func seedSessions(t *testing.T, db *sql.DB, release string, bucket, total, crashed int64) {
	t.Helper()
	if _, err := db.Exec(
		`INSERT INTO session_aggregates (project_id, release, environment, bucket_ts, sessions, sessions_crashed)
		 VALUES ('p1', ?, 'production', ?, ?, ?)`,
		release, bucket, total, crashed); err != nil {
		t.Fatalf("seed sessions: %v", err)
	}
}

func TestHealth(t *testing.T) {
	s, db := newService(t)
	ctx := context.Background()
	seedRelease(t, db, "r1", "web@1.0.0", 100, 5)
	seedRelease(t, db, "r2", "web@2.0.0", 200, 3)
	// 1.0.0: 100 sessions, 10 crashed → 90% crash-free, 25% adoption.
	// 2.0.0: 300 sessions, 3 crashed  → 99% crash-free, 75% adoption.
	seedSessions(t, db, "web@1.0.0", 3600, 60, 6)
	seedSessions(t, db, "web@1.0.0", 7200, 40, 4)
	seedSessions(t, db, "web@2.0.0", 3600, 300, 3)

	list, err := s.List(ctx, "p1")
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	byVer := map[string]Release{}
	for _, r := range list {
		byVer[r.Version] = r
	}

	v1 := byVer["web@1.0.0"]
	if v1.TotalSessions != 100 || v1.CrashedSessions != 10 {
		t.Fatalf("1.0.0 sessions = %d/%d, want 100/10", v1.TotalSessions, v1.CrashedSessions)
	}
	if v1.CrashFreeSessions == nil || *v1.CrashFreeSessions != 90 {
		t.Fatalf("1.0.0 crash-free = %v, want 90", v1.CrashFreeSessions)
	}
	if v1.Adoption == nil || *v1.Adoption != 25 {
		t.Fatalf("1.0.0 adoption = %v, want 25", v1.Adoption)
	}

	v2 := byVer["web@2.0.0"]
	if v2.CrashFreeSessions == nil || *v2.CrashFreeSessions != 99 {
		t.Fatalf("2.0.0 crash-free = %v, want 99", v2.CrashFreeSessions)
	}
	if v2.Adoption == nil || *v2.Adoption != 75 {
		t.Fatalf("2.0.0 adoption = %v, want 75", v2.Adoption)
	}

	// A release with no sessions → nil health, not a divide-by-zero.
	seedRelease(t, db, "r3", "web@3.0.0", 300, 1)
	r3, err := s.Get(ctx, "r3")
	if err != nil {
		t.Fatalf("Get r3: %v", err)
	}
	if r3.CrashFreeSessions != nil {
		t.Fatalf("3.0.0 crash-free = %v, want nil", r3.CrashFreeSessions)
	}
	if r3.Adoption == nil || *r3.Adoption != 0 {
		t.Fatalf("3.0.0 adoption = %v, want 0", r3.Adoption)
	}
}

func TestCrashFreeUsers(t *testing.T) {
	s, db := newService(t)
	ctx := context.Background()
	seedRelease(t, db, "r1", "web@1.0.0", 100, 5)
	// 4 distinct users, 1 crashed → 75% crash-free users.
	for _, u := range []struct {
		did     string
		crashed int
	}{{"a", 0}, {"b", 0}, {"c", 0}, {"d", 1}} {
		if _, err := db.Exec(
			`INSERT INTO session_users (project_id, release, did, crashed) VALUES ('p1', 'web@1.0.0', ?, ?)`,
			u.did, u.crashed); err != nil {
			t.Fatalf("seed user: %v", err)
		}
	}
	r, err := s.Get(ctx, "r1")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if r.TotalUsers != 4 || r.CrashedUsers != 1 {
		t.Fatalf("users = %d/%d, want 4/1", r.TotalUsers, r.CrashedUsers)
	}
	if r.CrashFreeUsers == nil || *r.CrashFreeUsers != 75 {
		t.Fatalf("crash-free users = %v, want 75", r.CrashFreeUsers)
	}
}

func TestDeploys(t *testing.T) {
	s, db := newService(t)
	ctx := context.Background()
	seedRelease(t, db, "r1", "web@1.0.0", 100, 5)

	if got, err := s.ListDeploys(ctx, "p1", "web@1.0.0"); err != nil || len(got) != 0 {
		t.Fatalf("empty ListDeploys = (%v, %v)", got, err)
	}
	d, err := s.CreateDeploy(ctx, "p1", "web@1.0.0", DeployInput{
		Environment: "production", Name: "deploy-42", URL: "https://ci/42",
	})
	if err != nil || d.ID == "" {
		t.Fatalf("CreateDeploy = (%+v, %v)", d, err)
	}
	got, err := s.ListDeploys(ctx, "p1", "web@1.0.0")
	if err != nil {
		t.Fatalf("ListDeploys: %v", err)
	}
	if len(got) != 1 || got[0].Environment != "production" || got[0].Name != "deploy-42" {
		t.Fatalf("ListDeploys = %+v", got)
	}
}
