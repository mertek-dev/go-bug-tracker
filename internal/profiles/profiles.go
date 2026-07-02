// Package profiles stores and reads profiling data: one captured profile per
// transaction (Sentry "sample format" v1, SDK-sampled and stored in full). The
// raw profile JSON lives in the content-addressed blob store; a profiles row
// keeps the metadata + linkage to its trace/transaction. It mirrors the perf
// pattern — the ingest stage enqueues a job per profile item and a worker calls
// HandleJob to persist it. Flamegraph aggregation happens on read (flamegraph.go).
package profiles

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"go-bug-tracker/internal/ids"
	"go-bug-tracker/internal/sentry"
)

// JobKind is the queue kind for "persist one profile".
const JobKind = "digest_profile"

// ErrNotFound is returned when a profile id has no row.
var ErrNotFound = errors.New("profile not found")

// BlobStore is the content-addressed blob store (satisfied by blob.Store).
type BlobStore interface {
	Put(ctx context.Context, data []byte) (string, error)
	Get(ctx context.Context, key string) ([]byte, error)
}

// Store persists + reads profiling data.
type Store struct {
	db   *sql.DB
	blob BlobStore
}

func NewStore(db *sql.DB, blob BlobStore) *Store { return &Store{db: db, blob: blob} }

type jobPayload struct {
	ProjectID string `json:"project_id"`
	Raw       string `json:"raw"`
}

// EncodeJob builds a profile job payload.
func EncodeJob(projectID, raw string) (string, error) {
	b, err := json.Marshal(jobPayload{ProjectID: projectID, Raw: raw})
	return string(b), err
}

// HandleJob parses + persists one profile job (worker entry point).
func (s *Store) HandleJob(ctx context.Context, payload string) error {
	var p jobPayload
	if err := json.Unmarshal([]byte(payload), &p); err != nil {
		return fmt.Errorf("decode profile job: %w", err)
	}
	pf, err := sentry.ParseProfile([]byte(p.Raw))
	if err != nil {
		return fmt.Errorf("parse profile: %w", err)
	}
	return s.Persist(ctx, p.ProjectID, pf, []byte(p.Raw), time.Now())
}

// Persist stores the raw profile in the blob store and a metadata row. A profile
// without an event_id (no idempotency key) is dropped. Re-sent event ids are
// ignored (idempotent).
func (s *Store) Persist(ctx context.Context, projectID string, pf *sentry.Profile, raw []byte, receivedAt time.Time) error {
	if pf.EventID == "" {
		return nil
	}

	// Skip the blob write on a known duplicate (the unique index is the real guard).
	var dup string
	err := s.db.QueryRowContext(ctx,
		`SELECT id FROM profiles WHERE project_id = ? AND event_id = ?`, projectID, pf.EventID).Scan(&dup)
	if err == nil {
		return nil // already stored
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}

	key, err := s.blob.Put(ctx, raw)
	if err != nil {
		return fmt.Errorf("store profile blob: %w", err)
	}

	var traceID, txID, txn string
	if tx := pf.Txn(); tx != nil {
		traceID, txID, txn = tx.TraceID, tx.ID, tx.Name
	}

	// INSERT OR IGNORE makes the (project_id, event_id) unique index idempotent
	// even under a concurrent-worker race past the pre-check above.
	_, err = s.db.ExecContext(ctx,
		`INSERT OR IGNORE INTO profiles
			(id, event_id, project_id, trace_id, transaction_id, txn, blob_key,
			 duration_ms, sample_count, thread_count, environment, release, platform, received_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		ids.New(), pf.EventID, projectID, nullStr(traceID), nullStr(txID), nullStr(txn), key,
		durationMS(pf), len(pf.Profile.Samples), threadCount(pf),
		nullStr(pf.Environment), nullStr(pf.Release), nullStr(pf.Platform), receivedAt.UnixMilli())
	return err
}

// Summary is the list-view metadata for one stored profile.
type Summary struct {
	ID            string  `json:"id"`
	EventID       string  `json:"event_id"`
	TraceID       string  `json:"trace_id,omitempty"`
	TransactionID string  `json:"transaction_id,omitempty"`
	Transaction   string  `json:"transaction,omitempty"`
	DurationMs    float64 `json:"duration_ms"`
	SampleCount   int     `json:"sample_count"`
	ThreadCount   int     `json:"thread_count"`
	Environment   string  `json:"environment,omitempty"`
	Release       string  `json:"release,omitempty"`
	Platform      string  `json:"platform,omitempty"`
	ReceivedAt    int64   `json:"received_at"`
}

// List returns a project's stored profiles, newest first. When traceID is
// non-empty, only profiles on that trace are returned (the trace→profile link).
func (s *Store) List(ctx context.Context, projectID, traceID string, limit int) ([]Summary, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	q := `SELECT id, event_id, COALESCE(trace_id,''), COALESCE(transaction_id,''), COALESCE(txn,''),
			duration_ms, sample_count, thread_count,
			COALESCE(environment,''), COALESCE(release,''), COALESCE(platform,''), received_at
		 FROM profiles WHERE project_id = ?`
	args := []any{projectID}
	if traceID != "" {
		q += ` AND trace_id = ?`
		args = append(args, traceID)
	}
	q += ` ORDER BY received_at DESC LIMIT ?`
	args = append(args, limit)

	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []Summary{}
	for rows.Next() {
		var p Summary
		if err := rows.Scan(&p.ID, &p.EventID, &p.TraceID, &p.TransactionID, &p.Transaction,
			&p.DurationMs, &p.SampleCount, &p.ThreadCount,
			&p.Environment, &p.Release, &p.Platform, &p.ReceivedAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// Detail is a single profile's metadata plus its aggregated flamegraph.
type Detail struct {
	Summary
	Flamegraph *Flamegraph `json:"flamegraph"`
}

// Get loads one profile, parses its blob, and builds the flamegraph for threadID
// (empty = the active/busiest thread).
func (s *Store) Get(ctx context.Context, projectID, profileID, threadID string) (*Detail, error) {
	var p Summary
	var blobKey string
	err := s.db.QueryRowContext(ctx,
		`SELECT id, event_id, COALESCE(trace_id,''), COALESCE(transaction_id,''), COALESCE(txn,''),
			duration_ms, sample_count, thread_count,
			COALESCE(environment,''), COALESCE(release,''), COALESCE(platform,''), received_at, blob_key
		 FROM profiles WHERE project_id = ? AND id = ?`, projectID, profileID).
		Scan(&p.ID, &p.EventID, &p.TraceID, &p.TransactionID, &p.Transaction,
			&p.DurationMs, &p.SampleCount, &p.ThreadCount,
			&p.Environment, &p.Release, &p.Platform, &p.ReceivedAt, &blobKey)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}

	raw, err := s.blob.Get(ctx, blobKey)
	if err != nil {
		return nil, fmt.Errorf("read profile blob: %w", err)
	}
	pf, err := sentry.ParseProfile(raw)
	if err != nil {
		return nil, fmt.Errorf("parse profile blob: %w", err)
	}
	return &Detail{Summary: p, Flamegraph: BuildFlamegraph(pf, threadID)}, nil
}

// TransactionSummary is one transaction name that has profiles, with rollup
// stats (for the "aggregate by transaction" picker).
type TransactionSummary struct {
	Transaction   string  `json:"transaction"`
	ProfileCount  int     `json:"profile_count"`
	SampleCount   int64   `json:"sample_count"`
	AvgDurationMs float64 `json:"avg_duration_ms"`
	LastReceived  int64   `json:"last_received"`
}

// Transactions lists the distinct transaction names that have profiles in a
// project, newest activity first, so the UI can offer an aggregate view.
func (s *Store) Transactions(ctx context.Context, projectID string) ([]TransactionSummary, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT txn, COUNT(*), COALESCE(SUM(sample_count),0), COALESCE(AVG(duration_ms),0), MAX(received_at)
		 FROM profiles WHERE project_id = ? AND txn IS NOT NULL AND txn <> ''
		 GROUP BY txn ORDER BY MAX(received_at) DESC LIMIT 500`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TransactionSummary{}
	for rows.Next() {
		var t TransactionSummary
		if err := rows.Scan(&t.Transaction, &t.ProfileCount, &t.SampleCount, &t.AvgDurationMs, &t.LastReceived); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// aggregateProfileCap bounds how many profiles one aggregate request loads +
// parses from the blob store (analytical view; recent profiles are the sample).
const aggregateProfileCap = 100

// AggregateFlamegraph merges the most-recent profiles for one transaction name
// into a single flamegraph. It loads up to `limit` profile blobs (capped at
// aggregateProfileCap), newest first, and reports `truncated` when more matched.
func (s *Store) AggregateFlamegraph(ctx context.Context, projectID, txn string, limit int) (*AggregateFlamegraph, error) {
	if limit <= 0 || limit > aggregateProfileCap {
		limit = aggregateProfileCap
	}
	// Fetch one extra to detect truncation without a separate COUNT.
	rows, err := s.db.QueryContext(ctx,
		`SELECT blob_key FROM profiles WHERE project_id = ? AND txn = ?
		 ORDER BY received_at DESC LIMIT ?`, projectID, txn, limit+1)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var keys []string
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			return nil, err
		}
		keys = append(keys, k)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(keys) == 0 {
		return nil, ErrNotFound
	}
	truncated := len(keys) > limit
	if truncated {
		keys = keys[:limit]
	}

	profs := make([]*sentry.Profile, 0, len(keys))
	for _, k := range keys {
		raw, err := s.blob.Get(ctx, k)
		if err != nil {
			return nil, fmt.Errorf("read profile blob: %w", err)
		}
		pf, err := sentry.ParseProfile(raw)
		if err != nil {
			continue // skip a corrupt blob rather than fail the whole aggregate
		}
		profs = append(profs, pf)
	}
	return BuildAggregateFlamegraph(txn, profs, truncated), nil
}

// EvictOlderThan deletes a project's profiles received before cutoffMS. Blobs are
// content-addressed (possibly shared) and not GC'd here, matching sourcemap
// behavior. Returns the number of profiles deleted.
func (s *Store) EvictOlderThan(ctx context.Context, projectID string, cutoffMS int64) (int, error) {
	res, err := s.db.ExecContext(ctx,
		`DELETE FROM profiles WHERE project_id = ? AND received_at < ?`, projectID, cutoffMS)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}

// durationMS is the wall-clock span of the samples (max−min elapsed), falling
// back to the transaction's relative window.
func durationMS(pf *sentry.Profile) float64 {
	var min, max uint64
	first := true
	for _, s := range pf.Profile.Samples {
		e := s.ElapsedSinceStartNS
		if first {
			min, max, first = e, e, false
			continue
		}
		if e < min {
			min = e
		}
		if e > max {
			max = e
		}
	}
	if !first && max >= min {
		if d := float64(max-min) / 1e6; d > 0 {
			return d
		}
	}
	if tx := pf.Txn(); tx != nil && tx.RelativeEndNS >= tx.RelativeStartNS {
		return float64(tx.RelativeEndNS-tx.RelativeStartNS) / 1e6
	}
	return 0
}

func threadCount(pf *sentry.Profile) int {
	seen := map[string]struct{}{}
	for _, s := range pf.Profile.Samples {
		seen[s.ThreadID.String()] = struct{}{}
	}
	return len(seen)
}

func nullStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}
