package issues

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"go-bug-tracker/internal/ids"
)

func firstIssueID(t *testing.T, repo Repository) string {
	t.Helper()
	list, _, err := repo.List(context.Background(), testProject, ListFilter{})
	if err != nil || len(list) == 0 {
		t.Fatalf("list: (%v, %d issues)", err, len(list))
	}
	return list[0].ID
}

func TestSetPriorityRepo(t *testing.T) {
	repo, db := newRepo(t)
	seedIssue(t, db, 1, StatusUnresolved, 100)
	id := firstIssueID(t, repo)

	// Seeded issues default to medium (column default).
	if got, _ := repo.Get(context.Background(), id); got.Priority != PriorityMedium {
		t.Fatalf("default priority = %q, want medium", got.Priority)
	}
	if err := repo.SetPriority(context.Background(), id, PriorityHigh); err != nil {
		t.Fatalf("SetPriority: %v", err)
	}
	if got, _ := repo.Get(context.Background(), id); got.Priority != PriorityHigh {
		t.Errorf("priority = %q, want high", got.Priority)
	}
	if err := repo.SetPriority(context.Background(), "missing", PriorityLow); !errors.Is(err, ErrIssueNotFound) {
		t.Errorf("missing err = %v, want ErrIssueNotFound", err)
	}
}

func TestSetPriorityServiceValidates(t *testing.T) {
	repo, db := newRepo(t)
	seedIssue(t, db, 1, StatusUnresolved, 100)
	id := firstIssueID(t, repo)
	svc := NewService(repo)

	if _, err := svc.SetPriority(context.Background(), id, "urgent"); !errors.Is(err, ErrInvalidPriority) {
		t.Fatalf("invalid priority err = %v, want ErrInvalidPriority", err)
	}
	got, err := svc.SetPriority(context.Background(), id, PriorityLow)
	if err != nil || got.Priority != PriorityLow {
		t.Fatalf("SetPriority low = (%+v, %v)", got, err)
	}
}

func TestRegressedInReleaseFilter(t *testing.T) {
	repo, db := newRepo(t)
	ctx := context.Background()
	seedIssue(t, db, 1, StatusUnresolved, 100)
	id := firstIssueID(t, repo)

	// This issue regressed in web@2.0.0.
	if _, err := db.Exec(
		`INSERT INTO turning_points (id, issue_id, kind, release, at) VALUES (?, ?, 'regressed', 'web@2.0.0', 0)`,
		ids.New(), id); err != nil {
		t.Fatalf("seed turning point: %v", err)
	}

	got, _, err := repo.List(ctx, testProject, ListFilter{RegressedInRelease: "web@2.0.0"})
	if err != nil {
		t.Fatalf("List regressed: %v", err)
	}
	if len(got) != 1 || got[0].ID != id {
		t.Fatalf("regressed in 2.0.0 = %v, want the seeded issue", got)
	}
	// A different release → no matches.
	other, _, _ := repo.List(ctx, testProject, ListFilter{RegressedInRelease: "web@9.9.9"})
	if len(other) != 0 {
		t.Fatalf("regressed in 9.9.9 = %d, want 0", len(other))
	}
}

func seedBucket(t *testing.T, db *sql.DB, issueID string, bucketTS, count int64) {
	t.Helper()
	if _, err := db.Exec(
		`INSERT INTO event_buckets (scope, scope_id, bucket_ts, count) VALUES ('issue', ?, ?, ?)`,
		issueID, bucketTS, count); err != nil {
		t.Fatalf("seed bucket: %v", err)
	}
}

func TestBatchStats(t *testing.T) {
	repo, db := newRepo(t)
	seedIssue(t, db, 1, StatusUnresolved, 1000)
	seedIssue(t, db, 2, StatusUnresolved, 2000)
	list, _, _ := repo.List(context.Background(), testProject, ListFilter{})
	a, b := list[0].ID, list[1].ID

	hour := int64(3_600_000)
	seedBucket(t, db, a, 10*hour, 3)
	seedBucket(t, db, a, 11*hour, 5)
	seedBucket(t, db, b, 11*hour, 7)
	seedBucket(t, db, a, 1*hour, 99) // before the window cutoff

	stats, err := repo.BatchStats(context.Background(), []string{a, b}, 9*hour)
	if err != nil {
		t.Fatalf("BatchStats: %v", err)
	}
	if len(stats[a]) != 2 {
		t.Fatalf("issue a buckets = %d, want 2 (the pre-window one excluded)", len(stats[a]))
	}
	if stats[a][0].Count != 3 || stats[a][1].Count != 5 {
		t.Errorf("issue a counts = %v, want [3 5]", []int64{stats[a][0].Count, stats[a][1].Count})
	}
	if len(stats[b]) != 1 || stats[b][0].Count != 7 {
		t.Errorf("issue b = %v, want one bucket of 7", stats[b])
	}

	// Empty input → empty map, no query.
	empty, err := repo.BatchStats(context.Background(), nil, 0)
	if err != nil || len(empty) != 0 {
		t.Errorf("empty BatchStats = (%v, %v)", empty, err)
	}
}
