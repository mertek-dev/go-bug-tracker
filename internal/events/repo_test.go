package events

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"go-bug-tracker/internal/storage/sqlite"
	"go-bug-tracker/migrations"
)

func newRepo(t *testing.T) (*repo, *sql.DB) {
	t.Helper()
	dsn := "file:" + filepath.Join(t.TempDir(), "events.db") + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)"
	db, err := sqlite.Open(dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := sqlite.Migrate(db, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return &repo{db: db}, db
}

func seedEvent(t *testing.T, db *sql.DB, id, issueID string, recvMS int64) {
	t.Helper()
	if _, err := db.Exec(
		`INSERT INTO events (id, event_id, project_id, issue_id, grouping_id, received_at, timestamp)
		 VALUES (?, ?, 'p1', ?, 'g1', ?, ?)`, id, id, issueID, recvMS, recvMS); err != nil {
		t.Fatalf("seed event %s: %v", id, err)
	}
}

func TestNeighbors(t *testing.T) {
	r, db := newRepo(t)
	ctx := context.Background()
	// oldest→newest: e1(100) e2(200) e3(300) e4(400)
	seedEvent(t, db, "e1", "i1", 100)
	seedEvent(t, db, "e2", "i1", 200)
	seedEvent(t, db, "e3", "i1", 300)
	seedEvent(t, db, "e4", "i1", 400)
	// a different issue's event must not leak in
	seedEvent(t, db, "x1", "i2", 250)

	mid, err := r.Neighbors(ctx, "i1", 200, "e2")
	if err != nil {
		t.Fatalf("neighbors: %v", err)
	}
	if mid.OlderID != "e1" || mid.NewerID != "e3" || mid.OldestID != "e1" || mid.LatestID != "e4" {
		t.Errorf("mid neighbors = %+v", mid)
	}
	if mid.Index != 2 || mid.Total != 4 {
		t.Errorf("mid index/total = %d/%d, want 2/4", mid.Index, mid.Total)
	}

	oldest, _ := r.Neighbors(ctx, "i1", 100, "e1")
	if oldest.OlderID != "" || oldest.NewerID != "e2" || oldest.Index != 1 {
		t.Errorf("oldest neighbors = %+v", oldest)
	}
	latest, _ := r.Neighbors(ctx, "i1", 400, "e4")
	if latest.NewerID != "" || latest.OlderID != "e3" || latest.Index != 4 {
		t.Errorf("latest neighbors = %+v", latest)
	}
}

func TestNeighborsTieBreaksOnID(t *testing.T) {
	r, db := newRepo(t)
	ctx := context.Background()
	// same received_at → ordered by id
	seedEvent(t, db, "a", "i1", 500)
	seedEvent(t, db, "b", "i1", 500)
	seedEvent(t, db, "c", "i1", 500)
	n, err := r.Neighbors(ctx, "i1", 500, "b")
	if err != nil {
		t.Fatalf("neighbors: %v", err)
	}
	if n.OlderID != "a" || n.NewerID != "c" || n.Index != 2 || n.Total != 3 {
		t.Errorf("tie neighbors = %+v, want older a / newer c / index 2", n)
	}
}

func TestGetForIssueScopes(t *testing.T) {
	r, db := newRepo(t)
	ctx := context.Background()
	seedEvent(t, db, "e1", "i1", 100)
	if _, err := r.GetForIssue(ctx, "i1", "e1"); err != nil {
		t.Errorf("GetForIssue(i1,e1) = %v, want event", err)
	}
	if _, err := r.GetForIssue(ctx, "i2", "e1"); err == nil {
		t.Error("GetForIssue(i2,e1) should not find an event from another issue")
	}
}
