package issues

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"go-bug-tracker/internal/ids"
	"go-bug-tracker/internal/storage/sqlite"
	"go-bug-tracker/migrations"
)

const testProject = "proj-1"

func newRepo(t *testing.T) (Repository, *sql.DB) {
	t.Helper()
	dsn := "file:" + filepath.Join(t.TempDir(), "issues.db") + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)"
	db, err := sqlite.Open(dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := sqlite.Migrate(db, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return NewRepository(db), db
}

func seedIssue(t *testing.T, db *sql.DB, shortID int64, status string, lastSeenMS int64) {
	t.Helper()
	_, err := db.Exec(
		`INSERT INTO issues (id, project_id, short_id, status, first_seen, last_seen, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		ids.New(), testProject, shortID, status, lastSeenMS, lastSeenMS, lastSeenMS)
	if err != nil {
		t.Fatalf("seed issue: %v", err)
	}
}

func TestListPaginates(t *testing.T) {
	repo, db := newRepo(t)
	ctx := context.Background()
	for i := int64(1); i <= 5; i++ {
		seedIssue(t, db, i, StatusUnresolved, i*100) // last_seen 100..500
	}

	// Page 1: newest first.
	p1, next1, err := repo.List(ctx, testProject, ListFilter{Limit: 2})
	if err != nil {
		t.Fatalf("list p1: %v", err)
	}
	if len(p1) != 2 || p1[0].ShortID != 5 || p1[1].ShortID != 4 {
		t.Fatalf("p1 = %v", shortIDs(p1))
	}
	if next1 == "" {
		t.Fatal("expected a next cursor")
	}

	// Page 2 via cursor.
	p2, next2, err := repo.List(ctx, testProject, ListFilter{Limit: 2, Cursor: next1})
	if err != nil {
		t.Fatalf("list p2: %v", err)
	}
	if len(p2) != 2 || p2[0].ShortID != 3 || p2[1].ShortID != 2 {
		t.Fatalf("p2 = %v", shortIDs(p2))
	}

	// Page 3: last one, no further cursor.
	p3, next3, _ := repo.List(ctx, testProject, ListFilter{Limit: 2, Cursor: next2})
	if len(p3) != 1 || p3[0].ShortID != 1 {
		t.Fatalf("p3 = %v", shortIDs(p3))
	}
	if next3 != "" {
		t.Errorf("expected no next cursor, got %q", next3)
	}
}

func TestListStatusFilter(t *testing.T) {
	repo, db := newRepo(t)
	seedIssue(t, db, 1, StatusUnresolved, 100)
	seedIssue(t, db, 2, StatusResolved, 200)
	seedIssue(t, db, 3, StatusUnresolved, 300)

	got, _, err := repo.List(context.Background(), testProject, ListFilter{Status: StatusUnresolved})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("unresolved count = %d, want 2", len(got))
	}
	for _, i := range got {
		if i.Status != StatusUnresolved {
			t.Errorf("got status %q", i.Status)
		}
	}
}

func TestGet(t *testing.T) {
	repo, db := newRepo(t)
	seedIssue(t, db, 7, StatusUnresolved, 100)
	list, _, _ := repo.List(context.Background(), testProject, ListFilter{})
	got, err := repo.Get(context.Background(), list[0].ID)
	if err != nil || got.ShortID != 7 {
		t.Fatalf("Get = (%+v, %v)", got, err)
	}
	if _, err := repo.Get(context.Background(), "missing"); err != ErrIssueNotFound {
		t.Errorf("missing err = %v, want ErrIssueNotFound", err)
	}
}

func shortIDs(is []Issue) []int64 {
	out := make([]int64, len(is))
	for i, x := range is {
		out[i] = x.ShortID
	}
	return out
}
