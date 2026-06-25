// Package perf stores and reads performance data: transactions (sampled by the
// SDK, stored in full) and their spans, plus distributed-trace assembly. It
// mirrors the digest pattern — the ingest stage enqueues a job per transaction
// item and a worker calls HandleJob to persist it.
package perf

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"time"

	"go-bug-tracker/internal/ids"
	"go-bug-tracker/internal/sentry"
)

// JobKind is the queue kind for "persist one transaction".
const JobKind = "digest_transaction"

// ErrTraceNotFound is returned when a trace id has no transactions/spans/errors.
var ErrTraceNotFound = errors.New("trace not found")

// Store persists + reads performance data.
type Store struct{ db *sql.DB }

func NewStore(db *sql.DB) *Store { return &Store{db: db} }

type jobPayload struct {
	ProjectID string `json:"project_id"`
	Raw       string `json:"raw"`
}

// EncodeJob builds a transaction job payload.
func EncodeJob(projectID, raw string) (string, error) {
	b, err := json.Marshal(jobPayload{ProjectID: projectID, Raw: raw})
	return string(b), err
}

// HandleJob parses + persists one transaction job (worker entry point).
func (s *Store) HandleJob(ctx context.Context, payload string) error {
	var p jobPayload
	if err := json.Unmarshal([]byte(payload), &p); err != nil {
		return fmt.Errorf("decode transaction job: %w", err)
	}
	e, err := sentry.ParseEvent([]byte(p.Raw))
	if err != nil {
		return fmt.Errorf("parse transaction: %w", err)
	}
	return s.Persist(ctx, p.ProjectID, e, time.Now())
}

// Persist stores a transaction + its spans. A transaction with no trace context
// is dropped (can't be placed in a trace). Re-sent event ids are ignored.
func (s *Store) Persist(ctx context.Context, projectID string, e *sentry.Event, receivedAt time.Time) error {
	tr := e.Trace()
	if tr == nil || tr.TraceID == "" {
		return nil
	}
	startMs := floatMs(e.StartTime())
	endMs := floatMs(e.Time())
	dur := endMs - startMs
	if dur < 0 {
		dur = 0
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var dup string
	err = tx.QueryRowContext(ctx,
		`SELECT id FROM transactions WHERE project_id = ? AND event_id = ?`, projectID, e.EventID).Scan(&dup)
	if err == nil {
		return tx.Commit() // idempotent no-op
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}

	txID := ids.New()
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO transactions (id, event_id, project_id, trace_id, span_id, parent_span_id,
			txn, op, status, environment, release, platform, start_ms, end_ms, duration_ms, received_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		txID, e.EventID, projectID, tr.TraceID, tr.SpanID, nullStr(tr.ParentSpanID),
		e.Transaction, nullStr(tr.Op), nullStr(tr.Status), nullStr(e.Environment), nullStr(e.Release),
		nullStr(e.Platform), startMs, endMs, dur, receivedAt.UnixMilli()); err != nil {
		return err
	}

	for _, sp := range e.Spans {
		sStart := floatMs(sp.Start())
		sEnd := floatMs(sp.End())
		sDur := sEnd - sStart
		if sDur < 0 {
			sDur = 0
		}
		traceID := sp.TraceID
		if traceID == "" {
			traceID = tr.TraceID
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO spans (id, transaction_id, project_id, trace_id, span_id, parent_span_id,
				op, description, status, start_ms, end_ms, duration_ms)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			ids.New(), txID, projectID, traceID, sp.SpanID, nullStr(sp.ParentSpanID),
			nullStr(sp.Op), nullStr(sp.Description), nullStr(sp.Status), sStart, sEnd, sDur); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// TxStat is the aggregated performance of one transaction name over a window.
type TxStat struct {
	Transaction string
	Op          string
	Count       int64
	AvgMs       float64
	P50         float64
	P75         float64
	P95         float64
	P99         float64
	Tpm         float64 // throughput: transactions per minute over the window
}

// ListTransactions aggregates per-transaction-name stats since sinceMS, slowest
// (p95) first. windowMinutes drives throughput.
func (s *Store) ListTransactions(ctx context.Context, projectID string, sinceMS int64, windowMinutes float64) ([]TxStat, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT txn, COALESCE(op,''), duration_ms FROM transactions
		 WHERE project_id = ? AND start_ms >= ?`, projectID, float64(sinceMS))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	type acc struct {
		op   string
		durs []float64
	}
	byName := map[string]*acc{}
	for rows.Next() {
		var name, op string
		var dur float64
		if err := rows.Scan(&name, &op, &dur); err != nil {
			return nil, err
		}
		a := byName[name]
		if a == nil {
			a = &acc{op: op}
			byName[name] = a
		}
		if op != "" {
			a.op = op
		}
		a.durs = append(a.durs, dur)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if windowMinutes <= 0 {
		windowMinutes = 1
	}

	out := make([]TxStat, 0, len(byName))
	for name, a := range byName {
		sort.Float64s(a.durs)
		n := len(a.durs)
		sum := 0.0
		for _, d := range a.durs {
			sum += d
		}
		out = append(out, TxStat{
			Transaction: name, Op: a.op, Count: int64(n),
			AvgMs: sum / float64(n),
			P50:   percentile(a.durs, 50), P75: percentile(a.durs, 75),
			P95: percentile(a.durs, 95), P99: percentile(a.durs, 99),
			Tpm: float64(n) / windowMinutes,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].P95 > out[j].P95 })
	return out, nil
}

// TraceSpan is one node in a trace's waterfall (a transaction root or a span).
type TraceSpan struct {
	SpanID        string
	ParentSpanID  string
	Op            string
	Description   string
	Status        string
	StartMs       float64
	EndMs         float64
	DurationMs    float64
	IsTransaction bool
	Transaction   string // set when IsTransaction
}

// TraceError is an error event recorded on the same trace.
type TraceError struct {
	EventID string
	IssueID string
	Type    string
	Value   string
	Level   string
}

// Trace is everything recorded under one trace id.
type Trace struct {
	TraceID string
	Spans   []TraceSpan
	Errors  []TraceError
}

// GetTrace assembles a trace: its transaction roots + spans + any errors on it.
func (s *Store) GetTrace(ctx context.Context, projectID, traceID string) (*Trace, error) {
	t := &Trace{TraceID: traceID}

	txRows, err := s.db.QueryContext(ctx,
		`SELECT span_id, COALESCE(parent_span_id,''), COALESCE(op,''), txn, COALESCE(status,''),
			start_ms, end_ms, duration_ms
		 FROM transactions WHERE project_id = ? AND trace_id = ? ORDER BY start_ms ASC`, projectID, traceID)
	if err != nil {
		return nil, err
	}
	for txRows.Next() {
		var sp TraceSpan
		if err := txRows.Scan(&sp.SpanID, &sp.ParentSpanID, &sp.Op, &sp.Transaction, &sp.Status,
			&sp.StartMs, &sp.EndMs, &sp.DurationMs); err != nil {
			_ = txRows.Close()
			return nil, err
		}
		sp.IsTransaction = true
		sp.Description = sp.Transaction
		t.Spans = append(t.Spans, sp)
	}
	_ = txRows.Close()

	spanRows, err := s.db.QueryContext(ctx,
		`SELECT span_id, COALESCE(parent_span_id,''), COALESCE(op,''), COALESCE(description,''), COALESCE(status,''),
			start_ms, end_ms, duration_ms
		 FROM spans WHERE project_id = ? AND trace_id = ? ORDER BY start_ms ASC`, projectID, traceID)
	if err != nil {
		return nil, err
	}
	for spanRows.Next() {
		var sp TraceSpan
		if err := spanRows.Scan(&sp.SpanID, &sp.ParentSpanID, &sp.Op, &sp.Description, &sp.Status,
			&sp.StartMs, &sp.EndMs, &sp.DurationMs); err != nil {
			_ = spanRows.Close()
			return nil, err
		}
		t.Spans = append(t.Spans, sp)
	}
	_ = spanRows.Close()

	errRows, err := s.db.QueryContext(ctx,
		`SELECT event_id, issue_id, calculated_type, COALESCE(calculated_value,''), level
		 FROM events WHERE project_id = ? AND trace_id = ? ORDER BY received_at ASC`, projectID, traceID)
	if err != nil {
		return nil, err
	}
	for errRows.Next() {
		var e TraceError
		if err := errRows.Scan(&e.EventID, &e.IssueID, &e.Type, &e.Value, &e.Level); err != nil {
			_ = errRows.Close()
			return nil, err
		}
		t.Errors = append(t.Errors, e)
	}
	_ = errRows.Close()

	if len(t.Spans) == 0 && len(t.Errors) == 0 {
		return nil, ErrTraceNotFound
	}
	return t, nil
}

// EvictOlderThan deletes a project's transactions (and their spans) received
// before cutoffMS. Spans are removed explicitly (FK cascade isn't relied upon).
// Returns the number of transactions deleted.
func (s *Store) EvictOlderThan(ctx context.Context, projectID string, cutoffMS int64) (int, error) {
	if _, err := s.db.ExecContext(ctx,
		`DELETE FROM spans WHERE transaction_id IN
			(SELECT id FROM transactions WHERE project_id = ? AND received_at < ?)`,
		projectID, cutoffMS); err != nil {
		return 0, err
	}
	res, err := s.db.ExecContext(ctx,
		`DELETE FROM transactions WHERE project_id = ? AND received_at < ?`, projectID, cutoffMS)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}

// percentile returns the p-th percentile (0..100) of a sorted slice, with linear
// interpolation between ranks (numpy's default method).
func percentile(sorted []float64, p float64) float64 {
	n := len(sorted)
	if n == 0 {
		return 0
	}
	if n == 1 {
		return sorted[0]
	}
	rank := (p / 100) * float64(n-1)
	lo := int(math.Floor(rank))
	hi := int(math.Ceil(rank))
	if lo == hi {
		return sorted[lo]
	}
	frac := rank - float64(lo)
	return sorted[lo]*(1-frac) + sorted[hi]*frac
}

func floatMs(t time.Time) float64 {
	if t.IsZero() {
		return 0
	}
	return float64(t.UnixNano()) / 1e6
}

func nullStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}
