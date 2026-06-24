package ingest_test

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go-bug-tracker/internal/ids"
	"go-bug-tracker/internal/ingest"
	"go-bug-tracker/internal/ingeststats"
	"go-bug-tracker/internal/jobs"
	"go-bug-tracker/internal/projects"
	"go-bug-tracker/internal/quota"
	"go-bug-tracker/internal/storage/sqlite"
	"go-bug-tracker/migrations"
)

func setupQuota(t *testing.T, per5min int) (*ingest.Service, *ingeststats.Recorder, string, int64) {
	t.Helper()
	dsn := "file:" + filepath.Join(t.TempDir(), "q.db") + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)"
	db, err := sqlite.Open(dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := sqlite.Migrate(db, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	pid := ids.New()
	const num int64 = 42
	if _, err := db.Exec(`INSERT INTO projects (id, project_number, slug, name, created_at) VALUES (?, ?, 'p', 'P', ?)`,
		pid, num, time.Now().UnixMilli()); err != nil {
		t.Fatalf("seed project: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO project_keys (id, project_id, sentry_key, label, is_active, created_at) VALUES (?, ?, 'goodkey', 'default', 1, ?)`,
		ids.New(), pid, time.Now().UnixMilli()); err != nil {
		t.Fatalf("seed key: %v", err)
	}

	stats := ingeststats.NewRecorder(db)
	svc := ingest.NewService(ingest.Config{
		Projects: projects.NewService(projects.NewRepository(db), projects.Config{BaseURL: "http://localhost:8080"}),
		Queue:    jobs.NewQueue(db),
		Quota: quota.NewService(db,
			quota.Limits{Per5Min: per5min, PerHour: 1000000, PerMonth: 1000000},
			quota.Limits{Per5Min: 1000000, PerHour: 1000000, PerMonth: 1000000}),
		Stats:            stats,
		MaxEventBytes:    1 << 20,
		MaxEnvelopeBytes: 100 << 20,
	})
	return svc, stats, pid, num
}

func TestEnvelopeQuotaRejected(t *testing.T) {
	svc, stats, pid, num := setupQuota(t, 2)
	ctx := context.Background()

	for i := 1; i <= 2; i++ {
		if _, err := svc.Envelope(ctx, num, "Sentry sentry_key=goodkey", "", "",
			strings.NewReader(envelope(fmt.Sprintf("e%d", i), "E", "v", "t"))); err != nil {
			t.Fatalf("event %d should be accepted: %v", i, err)
		}
	}
	// 3rd over the per-5min limit of 2.
	_, err := svc.Envelope(ctx, num, "Sentry sentry_key=goodkey", "", "",
		strings.NewReader(envelope("e3", "E", "v", "t")))
	var qerr *ingest.QuotaError
	if err == nil || !errors.As(err, &qerr) {
		t.Fatalf("err = %v, want *QuotaError", err)
	}
	if qerr.RetryAfter <= 0 || qerr.Header == "" {
		t.Fatalf("quota error = %+v", qerr)
	}

	tot, err := stats.Summary(ctx, pid, 24)
	if err != nil {
		t.Fatalf("summary: %v", err)
	}
	if tot.Accepted != 2 || tot.RateLimited != 1 {
		t.Fatalf("totals = %+v, want accepted=2 rate_limited=1", tot)
	}
}

func TestClientReportCounted(t *testing.T) {
	svc, stats, pid, num := setupQuota(t, 1000)
	ctx := context.Background()

	report := `{"discarded_events":[{"reason":"ratelimit_backoff","category":"error","quantity":5},{"reason":"queue_overflow","category":"error","quantity":2}]}`
	env := fmt.Sprintf("{}\n{\"type\":\"client_report\",\"length\":%d}\n%s\n", len(report), report)
	if _, err := svc.Envelope(ctx, num, "Sentry sentry_key=goodkey", "", "",
		strings.NewReader(env)); err != nil {
		t.Fatalf("envelope: %v", err)
	}

	tot, err := stats.Summary(ctx, pid, 24)
	if err != nil {
		t.Fatalf("summary: %v", err)
	}
	if tot.ClientDiscarded != 7 {
		t.Fatalf("client_discarded = %d, want 7", tot.ClientDiscarded)
	}
}
