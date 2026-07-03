// Package retention evicts stored events once a project exceeds its event cap.
// First-seen and regression marker events are protected (never_evict); among the
// rest, the most-irrelevant and oldest are evicted first. A background sweeper
// runs this periodically.
package retention

import (
	"context"
	"database/sql"
	"log/slog"
	"time"
)

// PerfEvictor deletes a project's performance data older than a cutoff
// (satisfied by perf.Store and profiles.Store).
type PerfEvictor interface {
	EvictOlderThan(ctx context.Context, projectID string, cutoffMS int64) (int, error)
}

// ProjectPurger hard-deletes soft-deleted projects whose grace period elapsed
// (satisfied by projects.Service). Returns the number purged.
type ProjectPurger interface {
	PurgeExpired(ctx context.Context) (int, error)
}

// Sweeper performs retention eviction.
type Sweeper struct {
	db        *sql.DB
	maxEvents int
	interval  time.Duration
	log       *slog.Logger
	now       func() time.Time

	maxEventAgeDays int // delete error events older than N days (0 = disabled)

	perf     PerfEvictor // optional: transactions/spans eviction
	perfDays int         // perf_retention_days

	profiles     PerfEvictor // optional: profile eviction
	profilesDays int         // profile_retention_days

	housekeepingDays int // age cap for unbounded rollup/log/session tables

	projectPurger ProjectPurger // optional: purge expired soft-deleted projects

	blob         BlobStore     // optional: orphaned-blob GC
	blobInterval time.Duration // GC cadence (separate, slower clock)
}

// SetProjectPurger enables purging of soft-deleted projects past their grace
// period on the retention sweep clock.
func (s *Sweeper) SetProjectPurger(p ProjectPurger) { s.projectPurger = p }

// SetMaxEventAge enables age-based error-event eviction: any event older than
// `days` is deleted on the sweep clock (0 disables). Complements the count cap.
func (s *Sweeper) SetMaxEventAge(days int) { s.maxEventAgeDays = days }

// SetPerf enables performance-data eviction on the same sweep clock, keeping
// transactions/spans bounded independently of error retention.
func (s *Sweeper) SetPerf(e PerfEvictor, retentionDays int) {
	s.perf = e
	s.perfDays = retentionDays
}

// SetProfiles enables profile eviction on the same sweep clock, bounded by
// profile_retention_days (independent of error + transaction retention).
func (s *Sweeper) SetProfiles(e PerfEvictor, retentionDays int) {
	s.profiles = e
	s.profilesDays = retentionDays
}

// SweepPerfAll evicts every project's transactions older than perf_retention_days.
func (s *Sweeper) SweepPerfAll(ctx context.Context) (int, error) {
	return s.sweepByAge(ctx, s.perf, s.perfDays, "perf")
}

// SweepProfilesAll evicts every project's profiles older than profile_retention_days.
func (s *Sweeper) SweepProfilesAll(ctx context.Context) (int, error) {
	return s.sweepByAge(ctx, s.profiles, s.profilesDays, "profile")
}

// sweepByAge evicts an age-bounded data category (transactions or profiles)
// across all projects using its dedicated retention clock.
func (s *Sweeper) sweepByAge(ctx context.Context, e PerfEvictor, days int, label string) (int, error) {
	if e == nil || days <= 0 {
		return 0, nil
	}
	cutoff := time.Now().Add(-time.Duration(days) * 24 * time.Hour).UnixMilli()
	rows, err := s.db.QueryContext(ctx, `SELECT id FROM projects`)
	if err != nil {
		return 0, err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	total := 0
	for _, id := range ids {
		n, err := e.EvictOlderThan(ctx, id, cutoff)
		if err != nil {
			s.log.Warn("retention: "+label+" evict failed", "project_id", id, "err", err)
			continue
		}
		total += n
	}
	return total, nil
}

// NewSweeper builds a retention sweeper. maxEvents is the per-project stored-event
// cap; interval is how often Run sweeps.
func NewSweeper(db *sql.DB, maxEvents int, interval time.Duration, log *slog.Logger) *Sweeper {
	if log == nil {
		log = slog.Default()
	}
	return &Sweeper{db: db, maxEvents: maxEvents, interval: interval, log: log, now: time.Now}
}

// SweepProject evicts the oldest, most-irrelevant non-protected events for one
// project down to the cap, then repairs the denormalized counters. Returns the
// number of events deleted.
func (s *Sweeper) SweepProject(ctx context.Context, projectID string) (int, error) {
	if s.maxEvents <= 0 {
		return 0, nil // unlimited
	}
	var stored int
	if err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM events WHERE project_id = ?`, projectID).Scan(&stored); err != nil {
		return 0, err
	}
	overflow := stored - s.maxEvents
	if overflow <= 0 {
		return 0, nil
	}

	res, err := s.db.ExecContext(ctx,
		`DELETE FROM events WHERE id IN (
			SELECT id FROM events
			WHERE project_id = ? AND never_evict = 0
			ORDER BY irrelevance DESC, received_at ASC, id ASC
			LIMIT ?
		)`, projectID, overflow)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return 0, nil
	}
	if err := s.repairCounts(ctx, projectID); err != nil {
		return int(n), err
	}
	return int(n), nil
}

// repairCounts recomputes the denormalized stored-event counts for a project's
// issues and the project itself after events are deleted (times_seen is
// untouched — it counts all events ever seen, not just those still stored).
func (s *Sweeper) repairCounts(ctx context.Context, projectID string) error {
	if _, err := s.db.ExecContext(ctx,
		`UPDATE issues SET stored_event_count = (
			SELECT COUNT(*) FROM events WHERE events.issue_id = issues.id
		) WHERE project_id = ?`, projectID); err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx,
		`UPDATE projects SET stored_event_count = (
			SELECT COUNT(*) FROM events WHERE events.project_id = ?
		) WHERE id = ?`, projectID, projectID); err != nil {
		return err
	}
	return nil
}

// SweepAgeProject deletes a project's non-protected events older than the
// max-event-age cutoff, then repairs its counters. Returns the number deleted.
func (s *Sweeper) SweepAgeProject(ctx context.Context, projectID string, cutoffMS int64) (int, error) {
	res, err := s.db.ExecContext(ctx,
		`DELETE FROM events WHERE project_id = ? AND never_evict = 0 AND received_at < ?`,
		projectID, cutoffMS)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return 0, nil
	}
	if err := s.repairCounts(ctx, projectID); err != nil {
		return int(n), err
	}
	return int(n), nil
}

// SweepAgeAll deletes error events older than max_event_age_days across every
// project. First-seen/regression marker events (never_evict) are preserved.
func (s *Sweeper) SweepAgeAll(ctx context.Context) (int, error) {
	if s.maxEventAgeDays <= 0 {
		return 0, nil
	}
	cutoff := s.now().Add(-time.Duration(s.maxEventAgeDays) * 24 * time.Hour).UnixMilli()
	rows, err := s.db.QueryContext(ctx, `SELECT id FROM projects`)
	if err != nil {
		return 0, err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	total := 0
	for _, id := range ids {
		n, err := s.SweepAgeProject(ctx, id, cutoff)
		if err != nil {
			s.log.Warn("retention: age sweep failed", "project_id", id, "err", err)
			continue
		}
		total += n
	}
	return total, nil
}

// SweepAll evicts across every project currently over the cap. Returns total deleted.
func (s *Sweeper) SweepAll(ctx context.Context) (int, error) {
	if s.maxEvents <= 0 {
		return 0, nil
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT id FROM projects WHERE stored_event_count > ?`, s.maxEvents)
	if err != nil {
		return 0, err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}

	total := 0
	for _, id := range ids {
		n, err := s.SweepProject(ctx, id)
		if err != nil {
			s.log.Warn("retention: sweep project failed", "project_id", id, "err", err)
			continue
		}
		total += n
	}
	return total, nil
}

// Run sweeps on a ticker until ctx is cancelled. Intended to run in its own goroutine.
func (s *Sweeper) Run(ctx context.Context) {
	perfOff := s.perf == nil || s.perfDays <= 0
	profilesOff := s.profiles == nil || s.profilesDays <= 0
	houseOff := s.housekeepingDays <= 0
	ageOff := s.maxEventAgeDays <= 0
	if s.interval <= 0 || (s.maxEvents <= 0 && ageOff && perfOff && profilesOff && houseOff && s.projectPurger == nil) {
		s.log.Info("retention: sweeper disabled", "max_events", s.maxEvents)
		return
	}
	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if s.maxEvents > 0 {
				if n, err := s.SweepAll(ctx); err != nil {
					s.log.Warn("retention: sweep failed", "err", err)
				} else if n > 0 {
					s.log.Info("retention: evicted events", "deleted", n)
				}
			}
			if n, err := s.SweepAgeAll(ctx); err != nil {
				s.log.Warn("retention: age sweep failed", "err", err)
			} else if n > 0 {
				s.log.Info("retention: evicted aged events", "deleted", n)
			}
			if n, err := s.SweepPerfAll(ctx); err != nil {
				s.log.Warn("retention: perf sweep failed", "err", err)
			} else if n > 0 {
				s.log.Info("retention: evicted transactions", "deleted", n)
			}
			if n, err := s.SweepProfilesAll(ctx); err != nil {
				s.log.Warn("retention: profile sweep failed", "err", err)
			} else if n > 0 {
				s.log.Info("retention: evicted profiles", "deleted", n)
			}
			if n, err := s.SweepHousekeeping(ctx); err != nil {
				s.log.Warn("retention: housekeeping sweep failed", "err", err)
			} else if n > 0 {
				s.log.Info("retention: housekeeping pruned rows", "deleted", n)
			}
			if s.projectPurger != nil {
				if n, err := s.projectPurger.PurgeExpired(ctx); err != nil {
					s.log.Warn("retention: project purge failed", "err", err)
				} else if n > 0 {
					s.log.Info("retention: purged deleted projects", "count", n)
				}
			}
		}
	}
}
