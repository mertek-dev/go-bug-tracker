package jobs

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"
)

// errNoHandler marks a job whose kind has no registered handler — a permanent
// failure (do not retry forever).
var errNoHandler = errors.New("no handler registered for job kind")

// Pool runs a fixed number of workers that lease and process jobs.
type Pool struct {
	queue        *Queue
	handlers     map[string]Handler
	workers      int
	pollInterval time.Duration
	log          *slog.Logger
}

func NewPool(q *Queue, workers int, logger *slog.Logger) *Pool {
	if workers < 1 {
		workers = 1
	}
	return &Pool{
		queue:        q,
		handlers:     make(map[string]Handler),
		workers:      workers,
		pollInterval: 200 * time.Millisecond,
		log:          logger,
	}
}

// Register binds a handler to a job kind. Call before Run.
func (p *Pool) Register(kind string, h Handler) { p.handlers[kind] = h }

// Run blocks, processing jobs until ctx is cancelled.
func (p *Pool) Run(ctx context.Context) {
	var wg sync.WaitGroup
	for i := 0; i < p.workers; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			p.worker(ctx, id)
		}(i)
	}
	wg.Wait()
}

func (p *Pool) worker(ctx context.Context, id int) {
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}

		job, err := p.queue.Dequeue(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			p.log.Error("dequeue failed", "worker", id, "err", err)
			if !sleep(ctx, p.pollInterval) {
				return
			}
			continue
		}
		if job == nil {
			if !sleep(ctx, p.pollInterval) {
				return
			}
			continue
		}
		p.process(ctx, *job)
	}
}

func (p *Pool) process(ctx context.Context, job Job) {
	h, ok := p.handlers[job.Kind]
	if !ok {
		_ = p.queue.fail(ctx, Job{ID: job.ID, Attempts: job.MaxAttempts, MaxAttempts: job.MaxAttempts}, errNoHandler)
		p.log.Error("no handler for job kind", "kind", job.Kind, "job", job.ID)
		return
	}
	if err := h(ctx, job); err != nil {
		if ferr := p.queue.fail(ctx, job, err); ferr != nil {
			p.log.Error("reschedule failed", "job", job.ID, "err", ferr)
		}
		return
	}
	if err := p.queue.complete(ctx, job.ID); err != nil {
		p.log.Error("complete failed", "job", job.ID, "err", err)
	}
}

// sleep waits for d or until ctx is cancelled; returns false if cancelled.
func sleep(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}
