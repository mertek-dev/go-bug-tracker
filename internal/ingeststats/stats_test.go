package ingeststats

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"go-bug-tracker/internal/storage/sqlite"
	"go-bug-tracker/migrations"
)

func newRecorder(t *testing.T) *Recorder {
	t.Helper()
	dsn := "file:" + filepath.Join(t.TempDir(), "stats.db") + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)"
	db, err := sqlite.Open(dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := sqlite.Migrate(db, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return NewRecorder(db)
}

func TestRecordAndSummary(t *testing.T) {
	r := newRecorder(t)
	clock := time.Date(2026, 6, 24, 10, 30, 0, 0, time.UTC)
	r.now = func() time.Time { return clock }
	ctx := context.Background()

	mustRecord(t, r, ctx, "p1", OutcomeAccepted, 5)
	mustRecord(t, r, ctx, "p1", OutcomeAccepted, 3) // same hour → accumulate
	mustRecord(t, r, ctx, "p1", OutcomeRateLimited, 2)
	mustRecord(t, r, ctx, "p1", OutcomeClientDiscarded, 4)
	mustRecord(t, r, ctx, "p2", OutcomeAccepted, 99) // other project, must not leak

	tot, err := r.Summary(ctx, "p1", 24)
	if err != nil {
		t.Fatalf("summary: %v", err)
	}
	if tot.Accepted != 8 || tot.RateLimited != 2 || tot.ClientDiscarded != 4 {
		t.Fatalf("totals = %+v, want 8/2/4", tot)
	}
}

func TestSummaryWindowExcludesOld(t *testing.T) {
	r := newRecorder(t)
	base := time.Date(2026, 6, 24, 10, 0, 0, 0, time.UTC)
	ctx := context.Background()

	r.now = func() time.Time { return base.Add(-48 * time.Hour) } // 2 days ago
	mustRecord(t, r, ctx, "p1", OutcomeAccepted, 10)
	r.now = func() time.Time { return base } // now
	mustRecord(t, r, ctx, "p1", OutcomeAccepted, 1)

	tot, err := r.Summary(ctx, "p1", 24) // last 24h only
	if err != nil {
		t.Fatalf("summary: %v", err)
	}
	if tot.Accepted != 1 {
		t.Fatalf("accepted = %d, want 1 (old excluded)", tot.Accepted)
	}
}

func mustRecord(t *testing.T, r *Recorder, ctx context.Context, p, outcome string, n int) {
	t.Helper()
	if err := r.Record(ctx, p, outcome, n); err != nil {
		t.Fatalf("record: %v", err)
	}
}
