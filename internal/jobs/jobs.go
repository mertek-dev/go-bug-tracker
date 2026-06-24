package jobs

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync"
	"time"

	"go-bug-tracker/internal/ids"
)

// Job is a unit of background work pulled from the durable queue.
type Job struct {
	ID          string
	Kind        string
	Payload     string
	Attempts    int
	MaxAttempts int
}

// Handler processes a job. Returning an error reschedules the job (with backoff)
// until MaxAttempts is reached, after which it is marked failed.
type Handler func(ctx context.Context, job Job) error

// Queue is a SQLite-backed durable job queue. Dequeue is serialized with a mutex
// so concurrent workers in this process never lease the same row.
type Queue struct {
	db       *sql.DB
	leaseTTL time.Duration
	mu       sync.Mutex
}

func NewQueue(db *sql.DB) *Queue {
	return &Queue{db: db, leaseTTL: time.Minute}
}

func nowMS() int64 { return time.Now().UnixMilli() }

// Enqueue adds a job to run at or after runAt (zero = immediately).
func (q *Queue) Enqueue(ctx context.Context, kind, payload string, runAt time.Time) (string, error) {
	id := ids.New()
	ra := nowMS()
	if !runAt.IsZero() {
		ra = runAt.UnixMilli()
	}
	_, err := q.db.ExecContext(ctx,
		`INSERT INTO jobs (id, kind, payload, status, run_after, attempts, max_attempts, created_at)
		 VALUES (?, ?, ?, 'queued', ?, 0, 5, ?)`,
		id, kind, payload, ra, nowMS())
	if err != nil {
		return "", fmt.Errorf("enqueue: %w", err)
	}
	return id, nil
}

// Dequeue leases the next runnable job (queued and due, or a leased job whose
// lease expired). Returns (nil, nil) when nothing is ready.
func (q *Queue) Dequeue(ctx context.Context) (*Job, error) {
	q.mu.Lock()
	defer q.mu.Unlock()

	now := nowMS()
	tx, err := q.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	var j Job
	err = tx.QueryRowContext(ctx,
		`SELECT id, kind, payload, attempts, max_attempts FROM jobs
		 WHERE (status = 'queued' AND run_after <= ?)
		    OR (status = 'leased' AND leased_until <= ?)
		 ORDER BY run_after LIMIT 1`, now, now).
		Scan(&j.ID, &j.Kind, &j.Payload, &j.Attempts, &j.MaxAttempts)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	if _, err := tx.ExecContext(ctx,
		`UPDATE jobs SET status = 'leased', leased_until = ?, attempts = attempts + 1 WHERE id = ?`,
		now+q.leaseTTL.Milliseconds(), j.ID); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	j.Attempts++ // reflect the increment we just committed
	return &j, nil
}

// complete marks a job done.
func (q *Queue) complete(ctx context.Context, id string) error {
	_, err := q.db.ExecContext(ctx, `UPDATE jobs SET status = 'done' WHERE id = ?`, id)
	return err
}

// fail reschedules the job with backoff, or marks it failed once attempts are
// exhausted.
func (q *Queue) fail(ctx context.Context, j Job, cause error) error {
	if j.Attempts >= j.MaxAttempts {
		_, err := q.db.ExecContext(ctx,
			`UPDATE jobs SET status = 'failed', last_error = ? WHERE id = ?`, cause.Error(), j.ID)
		return err
	}
	runAfter := nowMS() + backoff(j.Attempts).Milliseconds()
	_, err := q.db.ExecContext(ctx,
		`UPDATE jobs SET status = 'queued', run_after = ?, last_error = ? WHERE id = ?`,
		runAfter, cause.Error(), j.ID)
	return err
}

// backoff is exponential with a cap: ~1s, 2s, 4s, ... up to 5m.
func backoff(attempts int) time.Duration {
	d := time.Second << uint(attempts-1)
	if d <= 0 || d > 5*time.Minute {
		return 5 * time.Minute
	}
	return d
}
