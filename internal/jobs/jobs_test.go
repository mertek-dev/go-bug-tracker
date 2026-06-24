package jobs

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"go-bug-tracker/internal/storage/sqlite"
	"go-bug-tracker/migrations"
)

func testDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := "file:" + filepath.Join(t.TempDir(), "jobs.db") + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)"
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

func TestEnqueueDequeueComplete(t *testing.T) {
	ctx := context.Background()
	q := NewQueue(testDB(t))

	id, err := q.Enqueue(ctx, "test", `{"x":1}`, time.Time{})
	if err != nil {
		t.Fatalf("enqueue: %v", err)
	}

	job, err := q.Dequeue(ctx)
	if err != nil {
		t.Fatalf("dequeue: %v", err)
	}
	if job == nil || job.ID != id {
		t.Fatalf("dequeue returned %v, want job %s", job, id)
	}
	if job.Kind != "test" || job.Payload != `{"x":1}` {
		t.Fatalf("job fields wrong: %+v", job)
	}
	if job.Attempts != 1 {
		t.Fatalf("attempts = %d, want 1 after lease", job.Attempts)
	}

	if err := q.complete(ctx, job.ID); err != nil {
		t.Fatalf("complete: %v", err)
	}
	next, err := q.Dequeue(ctx)
	if err != nil {
		t.Fatalf("dequeue after complete: %v", err)
	}
	if next != nil {
		t.Fatalf("expected no job after complete, got %s", next.ID)
	}
}

func TestFailReschedulesWithBackoff(t *testing.T) {
	ctx := context.Background()
	q := NewQueue(testDB(t))

	if _, err := q.Enqueue(ctx, "test", "{}", time.Time{}); err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	job, _ := q.Dequeue(ctx)
	if job == nil {
		t.Fatal("expected a job")
	}
	if err := q.fail(ctx, *job, errors.New("boom")); err != nil {
		t.Fatalf("fail: %v", err)
	}
	// Rescheduled into the future (backoff), so not immediately dequeueable.
	if again, _ := q.Dequeue(ctx); again != nil {
		t.Fatalf("job should be delayed by backoff, but was dequeued")
	}
}

func TestFailMarksFailedAfterMaxAttempts(t *testing.T) {
	ctx := context.Background()
	q := NewQueue(testDB(t))
	if _, err := q.Enqueue(ctx, "test", "{}", time.Time{}); err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	job, _ := q.Dequeue(ctx)
	job.Attempts = job.MaxAttempts // simulate exhaustion
	if err := q.fail(ctx, *job, errors.New("boom")); err != nil {
		t.Fatalf("fail: %v", err)
	}
	var status string
	if err := q.db.QueryRowContext(ctx, `SELECT status FROM jobs WHERE id = ?`, job.ID).Scan(&status); err != nil {
		t.Fatalf("scan: %v", err)
	}
	if status != "failed" {
		t.Fatalf("status = %q, want failed", status)
	}
}

func TestPoolProcessesJob(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	q := NewQueue(testDB(t))

	done := make(chan Job, 1)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	p := NewPool(q, 2, logger)
	p.pollInterval = 10 * time.Millisecond
	p.Register("greet", func(_ context.Context, j Job) error {
		done <- j
		return nil
	})

	if _, err := q.Enqueue(ctx, "greet", `"hi"`, time.Time{}); err != nil {
		t.Fatalf("enqueue: %v", err)
	}

	go p.Run(ctx)

	select {
	case j := <-done:
		if j.Kind != "greet" {
			t.Fatalf("handled kind = %q", j.Kind)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("pool did not process the job in time")
	}
}
