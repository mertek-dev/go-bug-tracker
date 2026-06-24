// Package quota enforces per-project and global event ingestion limits using
// fixed time windows (5min / hour / month). It runs synchronously on the ingest
// path (see CLAUDE.md: ingest authenticates + enforces quota + parses + persists).
package quota

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// Window identifiers.
const (
	win5Min  = "5min"
	winHour  = "hour"
	winMonth = "month"
)

const (
	scopeProject = "project"
	scopeGlobal  = "global"
	globalID     = "global"
)

// Limits is a per-window event ceiling. A non-positive limit disables that window.
type Limits struct {
	Per5Min  int
	PerHour  int
	PerMonth int
}

// Decision is the outcome of a quota check.
type Decision struct {
	Allowed    bool
	RetryAfter int    // seconds until the violated window resets (0 when allowed)
	Scope      string // "project" | "global"
	Reason     string // "quota_exceeded"
	Categories string // affected data categories, e.g. "error"
}

// RateLimitHeader renders the Sentry X-Sentry-Rate-Limits value:
// <retry_after>:<categories>:<scope>:<reason_code>.
func (d Decision) RateLimitHeader() string {
	return fmt.Sprintf("%d:%s:%s:%s", d.RetryAfter, d.Categories, d.Scope, d.Reason)
}

// Service tracks counters in SQLite.
type Service struct {
	db      *sql.DB
	project Limits
	global  Limits
	now     func() time.Time
}

// NewService builds a quota service with project- and global-scope limits.
func NewService(db *sql.DB, project, global Limits) *Service {
	return &Service{db: db, project: project, global: global, now: time.Now}
}

type windowCheck struct {
	name   string
	bucket int64
	limit  int
	reset  int64 // unix seconds when this window's bucket ends
}

func (s *Service) windows(now time.Time, lim Limits) []windowCheck {
	sec := now.Unix()
	month := int64(now.Year()*100 + int(now.Month()))
	// First day of next month, for the monthly reset time.
	nextMonth := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location()).AddDate(0, 1, 0)
	return []windowCheck{
		{win5Min, sec - sec%300, lim.Per5Min, sec - sec%300 + 300},
		{winHour, sec - sec%3600, lim.PerHour, sec - sec%3600 + 3600},
		{winMonth, month, lim.PerMonth, nextMonth.Unix()},
	}
}

// Allow records n events for a project and reports whether they're within both
// the project and global quotas. Counters are incremented even on rejection
// (fixed-window): once over, the window stays limited until it rolls, so SDKs
// keep backing off. The most-constraining violated window sets RetryAfter.
func (s *Service) Allow(ctx context.Context, projectID string, n int) (Decision, error) {
	if n <= 0 {
		n = 1
	}
	now := s.now()

	scopes := []struct {
		name string
		id   string
		lim  Limits
	}{
		{scopeProject, projectID, s.project},
		{scopeGlobal, globalID, s.global},
	}

	worst := Decision{Allowed: true}
	for _, sc := range scopes {
		for _, w := range s.windows(now, sc.lim) {
			if w.limit <= 0 {
				continue // window disabled
			}
			count, err := s.bump(ctx, sc.name, sc.id, w.name, w.bucket, n)
			if err != nil {
				return Decision{}, err
			}
			if count > int64(w.limit) {
				retry := int(w.reset - now.Unix())
				if retry < 1 {
					retry = 1
				}
				// Keep the most conservative (largest) retry-after across violations.
				if worst.Allowed || retry > worst.RetryAfter {
					worst = Decision{
						Allowed:    false,
						RetryAfter: retry,
						Scope:      sc.name,
						Reason:     "quota_exceeded",
						Categories: "error",
					}
				}
			}
		}
	}
	return worst, nil
}

// bump increments a counter and returns its new value.
func (s *Service) bump(ctx context.Context, scope, id, window string, bucket int64, n int) (int64, error) {
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO quota_counters (scope, scope_id, window, bucket, count) VALUES (?, ?, ?, ?, ?)
		 ON CONFLICT(scope, scope_id, window, bucket) DO UPDATE SET count = count + excluded.count`,
		scope, id, window, bucket, n); err != nil {
		return 0, err
	}
	var count int64
	err := s.db.QueryRowContext(ctx,
		`SELECT count FROM quota_counters WHERE scope = ? AND scope_id = ? AND window = ? AND bucket = ?`,
		scope, id, window, bucket).Scan(&count)
	return count, err
}

// Usage reports a project's current counts for each window (for the stats endpoint).
type Usage struct {
	Per5Min  int64 `json:"per_5min"`
	PerHour  int64 `json:"per_hour"`
	PerMonth int64 `json:"per_month"`
}

// ProjectUsage returns the current-window counts for a project without incrementing.
func (s *Service) ProjectUsage(ctx context.Context, projectID string) (Usage, error) {
	now := s.now()
	var u Usage
	for _, w := range s.windows(now, s.project) {
		var count int64
		err := s.db.QueryRowContext(ctx,
			`SELECT COALESCE(count, 0) FROM quota_counters
			 WHERE scope = 'project' AND scope_id = ? AND window = ? AND bucket = ?`,
			projectID, w.name, w.bucket).Scan(&count)
		if err != nil && err != sql.ErrNoRows {
			return Usage{}, err
		}
		switch w.name {
		case win5Min:
			u.Per5Min = count
		case winHour:
			u.PerHour = count
		case winMonth:
			u.PerMonth = count
		}
	}
	return u, nil
}

// Limits exposes the configured per-project limits (for the stats endpoint).
func (s *Service) ProjectLimits() Limits { return s.project }
