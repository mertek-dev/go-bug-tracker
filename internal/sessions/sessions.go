// Package sessions records Sentry release-health sessions into hourly rollups
// (session_aggregates). It handles both envelope item types:
//
//   - "session"  — a single session update (init, then a terminal status).
//   - "sessions" — pre-aggregated terminal counts (server SDKs in health mode).
//
// Aggregation is a single indexed UPSERT per item, so the ingest path calls it
// inline (like quota/stats) rather than enqueuing a digest job. Single "session"
// items additionally feed a per-release distinct-user set (session_users) for
// crash-free *users*; pre-aggregated "sessions" items carry no user id, so they
// contribute session counts only (matching Sentry).
package sessions

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"go-bug-tracker/internal/ids"
)

// Recorder writes session rollups. A nil *Recorder is a no-op, so callers can
// hold one unconditionally.
type Recorder struct {
	db *sql.DB
}

func NewRecorder(db *sql.DB) *Recorder { return &Recorder{db: db} }

// delta is the per-(release, environment, hour) increment a single item yields.
type delta struct {
	release     string
	environment string
	bucketTs    int64 // unix seconds, floored to the hour
	sessions    int64
	crashed     int64
	errored     int64
	abnormal    int64
}

func (d delta) empty() bool {
	return d.sessions == 0 && d.crashed == 0 && d.errored == 0 && d.abnormal == 0
}

// RecordSession ingests one "session" envelope item.
func (r *Recorder) RecordSession(ctx context.Context, projectID string, payload []byte) error {
	if r == nil || r.db == nil {
		return nil
	}
	var s struct {
		Init      bool   `json:"init"`
		Status    string `json:"status"`
		Errors    int64  `json:"errors"`
		Started   string `json:"started"`
		Timestamp string `json:"timestamp"`
		Did       string `json:"did"`
		Attrs     struct {
			Release     string `json:"release"`
			Environment string `json:"environment"`
		} `json:"attrs"`
	}
	if err := json.Unmarshal(payload, &s); err != nil {
		return nil // malformed session items are dropped, not fatal to the envelope
	}
	if s.Attrs.Release == "" {
		return nil // no release → nothing to attribute health to
	}
	when := firstNonEmpty(s.Started, s.Timestamp)
	if err := r.registerRelease(ctx, projectID, s.Attrs.Release, when); err != nil {
		return err
	}
	if err := r.recordUser(ctx, projectID, s.Attrs.Release, s.Did, s.Status == "crashed"); err != nil {
		return err
	}
	d := delta{
		release:     s.Attrs.Release,
		environment: s.Attrs.Environment,
		bucketTs:    hourBucket(when),
	}
	if s.Init {
		d.sessions = 1
	}
	// Count a bad outcome only on a terminal status (sent once at end), so
	// repeated "ok" heartbeats don't inflate counts. A clean exit with errors>0
	// is an errored session (Sentry semantics).
	switch s.Status {
	case "crashed":
		d.crashed = 1
	case "abnormal":
		d.abnormal = 1
	case "errored":
		d.errored = 1
	case "exited":
		if s.Errors > 0 {
			d.errored = 1
		}
	}
	return r.apply(ctx, projectID, d)
}

// RecordSessions ingests one pre-aggregated "sessions" envelope item.
func (r *Recorder) RecordSessions(ctx context.Context, projectID string, payload []byte) error {
	if r == nil || r.db == nil {
		return nil
	}
	var s struct {
		Attrs struct {
			Release     string `json:"release"`
			Environment string `json:"environment"`
		} `json:"attrs"`
		Aggregates []struct {
			Started  string `json:"started"`
			Exited   int64  `json:"exited"`
			Errored  int64  `json:"errored"`
			Crashed  int64  `json:"crashed"`
			Abnormal int64  `json:"abnormal"`
		} `json:"aggregates"`
	}
	if err := json.Unmarshal(payload, &s); err != nil {
		return nil
	}
	if s.Attrs.Release == "" {
		return nil
	}
	when := ""
	if len(s.Aggregates) > 0 {
		when = s.Aggregates[0].Started
	}
	if err := r.registerRelease(ctx, projectID, s.Attrs.Release, when); err != nil {
		return err
	}
	for _, a := range s.Aggregates {
		d := delta{
			release:     s.Attrs.Release,
			environment: s.Attrs.Environment,
			bucketTs:    hourBucket(a.Started),
			sessions:    a.Exited + a.Errored + a.Crashed + a.Abnormal,
			crashed:     a.Crashed,
			errored:     a.Errored,
			abnormal:    a.Abnormal,
		}
		if err := r.apply(ctx, projectID, d); err != nil {
			return err
		}
	}
	return nil
}

// registerRelease ensures the release exists in the registry so a release seen
// only via sessions (no events) still shows up in the releases list. Event
// stats are left untouched — the digest owns those (DO NOTHING on conflict).
func (r *Recorder) registerRelease(ctx context.Context, projectID, version, when string) error {
	createdMS := int64(0)
	if t, ok := parseTS(when); ok {
		createdMS = t.UnixMilli()
	}
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO releases (id, project_id, version, created_at)
		 VALUES (?, ?, ?, ?)
		 ON CONFLICT(project_id, version) DO NOTHING`,
		ids.New(), projectID, version, createdMS)
	return err
}

// recordUser tracks one distinct user (did) for a release's crash-free-users
// metric: first sight inserts the user, and a crashed session flips their crash
// flag (sticky — once crashed, always counted as a crashed user).
func (r *Recorder) recordUser(ctx context.Context, projectID, release, did string, crashed bool) error {
	if did == "" {
		return nil
	}
	c := 0
	if crashed {
		c = 1
	}
	if _, err := r.db.ExecContext(ctx,
		`INSERT INTO session_users (project_id, release, did, crashed) VALUES (?, ?, ?, ?)
		 ON CONFLICT(project_id, release, did) DO UPDATE SET crashed = MAX(crashed, excluded.crashed)`,
		projectID, release, did, c); err != nil {
		return err
	}
	return nil
}

func (r *Recorder) apply(ctx context.Context, projectID string, d delta) error {
	if d.empty() {
		return nil
	}
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO session_aggregates
		     (project_id, release, environment, bucket_ts, sessions, sessions_crashed, sessions_errored, sessions_abnormal)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(project_id, release, environment, bucket_ts) DO UPDATE SET
		     sessions          = sessions + excluded.sessions,
		     sessions_crashed  = sessions_crashed + excluded.sessions_crashed,
		     sessions_errored  = sessions_errored + excluded.sessions_errored,
		     sessions_abnormal = sessions_abnormal + excluded.sessions_abnormal`,
		projectID, d.release, d.environment, d.bucketTs,
		d.sessions, d.crashed, d.errored, d.abnormal)
	return err
}

// hourBucket parses a timestamp and floors it to the hour (unix seconds). An
// unparseable/empty value falls back to bucket 0 so the row is still recorded
// (release totals stay correct even if the time bucket is off).
func hourBucket(ts string) int64 {
	t, ok := parseTS(ts)
	if !ok {
		return 0
	}
	return t.Unix() - (t.Unix() % 3600)
}

// parseTS parses an RFC3339 timestamp, tolerating SDKs that send fractional
// seconds without a 'Z'.
func parseTS(ts string) (time.Time, bool) {
	if ts == "" {
		return time.Time{}, false
	}
	if t, err := time.Parse(time.RFC3339, ts); err == nil {
		return t, true
	}
	if t, err := time.Parse("2006-01-02T15:04:05.999999999", ts); err == nil {
		return t, true
	}
	return time.Time{}, false
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
