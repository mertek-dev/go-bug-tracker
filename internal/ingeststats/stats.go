// Package ingeststats records per-project ingest outcomes (accepted,
// rate-limited, client-discarded) in hourly buckets for observability.
package ingeststats

import (
	"context"
	"database/sql"
	"time"
)

// Outcomes.
const (
	OutcomeAccepted        = "accepted"
	OutcomeRateLimited     = "rate_limited"
	OutcomeClientDiscarded = "client_discarded"
)

// Recorder accumulates ingest outcomes.
type Recorder struct {
	db  *sql.DB
	now func() time.Time
}

// NewRecorder builds an ingest-stats recorder.
func NewRecorder(db *sql.DB) *Recorder { return &Recorder{db: db, now: time.Now} }

// Record adds n to a project's outcome counter for the current hour. Best-effort:
// callers may ignore the error (stats must never block ingest).
func (r *Recorder) Record(ctx context.Context, projectID, outcome string, n int) error {
	if n <= 0 || projectID == "" {
		return nil
	}
	bucket := r.now().Unix()
	bucket -= bucket % 3600
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO ingest_stats (project_id, bucket, outcome, count) VALUES (?, ?, ?, ?)
		 ON CONFLICT(project_id, bucket, outcome) DO UPDATE SET count = count + excluded.count`,
		projectID, bucket, outcome, n)
	return err
}

// Totals is a project's summed outcome counts over a window.
type Totals struct {
	Accepted        int64 `json:"accepted"`
	RateLimited     int64 `json:"rate_limited"`
	ClientDiscarded int64 `json:"client_discarded"`
}

// Summary returns a project's outcome totals over the last `hours` hours.
func (r *Recorder) Summary(ctx context.Context, projectID string, hours int) (Totals, error) {
	if hours <= 0 || hours > 24*90 {
		hours = 24
	}
	since := r.now().Add(-time.Duration(hours) * time.Hour).Unix()
	rows, err := r.db.QueryContext(ctx,
		`SELECT outcome, SUM(count) FROM ingest_stats
		 WHERE project_id = ? AND bucket >= ? GROUP BY outcome`,
		projectID, since)
	if err != nil {
		return Totals{}, err
	}
	defer rows.Close()
	var t Totals
	for rows.Next() {
		var outcome string
		var sum int64
		if err := rows.Scan(&outcome, &sum); err != nil {
			return Totals{}, err
		}
		switch outcome {
		case OutcomeAccepted:
			t.Accepted = sum
		case OutcomeRateLimited:
			t.RateLimited = sum
		case OutcomeClientDiscarded:
			t.ClientDiscarded = sum
		}
	}
	return t, rows.Err()
}
