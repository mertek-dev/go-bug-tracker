package issues

import (
	"context"
	"database/sql"
	"log/slog"
	"time"

	"go-bug-tracker/internal/ids"
	"go-bug-tracker/internal/notify"
)

// DefaultNewAge is how long a new issue stays "new" before the sweeper matures
// it to "ongoing" (mirrors Sentry's 7-day new window).
const DefaultNewAge = 7 * 24 * time.Hour

// Sweeper runs the time-driven half of the triage lifecycle that the digest
// (event-driven) can't: it unarchives issues whose archive-until time has
// passed and ages "new" issues into "ongoing". One goroutine, like
// retention.Sweeper / alerts.Scheduler.
type Sweeper struct {
	db       *sql.DB
	interval time.Duration
	newAge   time.Duration
	log      *slog.Logger
	notifier notify.IssueNotifier // optional: fires unarchive alerts
}

// NewSweeper builds the triage sweeper. interval defaults to a minute; newAge
// defaults to DefaultNewAge.
func NewSweeper(db *sql.DB, interval time.Duration, log *slog.Logger) *Sweeper {
	if interval <= 0 {
		interval = time.Minute
	}
	if log == nil {
		log = slog.Default()
	}
	return &Sweeper{db: db, interval: interval, newAge: DefaultNewAge, log: log}
}

// SetNotifier attaches a notifier invoked when a time-archived issue auto-reopens.
func (s *Sweeper) SetNotifier(n notify.IssueNotifier) { s.notifier = n }

// Run sweeps on a ticker until ctx is cancelled.
func (s *Sweeper) Run(ctx context.Context) {
	t := time.NewTicker(s.interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := s.Tick(ctx, time.Now()); err != nil {
				s.log.Warn("issues: triage sweep failed", "err", err)
			}
		}
	}
}

// Tick performs one sweep: time-based unarchive, new→ongoing aging, then
// priority auto-derivation. Returns the first error encountered.
func (s *Sweeper) Tick(ctx context.Context, now time.Time) error {
	if err := s.unarchiveDue(ctx, now); err != nil {
		return err
	}
	if err := s.ageNewIssues(ctx, now); err != nil {
		return err
	}
	return s.derivePriorities(ctx, now)
}

// derivePriorities recomputes priority from the trailing-7d volume + distinct
// users + substatus for every unresolved, unlocked issue, updating those whose
// tier changed. Issues whose priority was set by hand (priority_locked) are
// left alone.
func (s *Sweeper) derivePriorities(ctx context.Context, now time.Time) error {
	since := now.Add(-7 * 24 * time.Hour).UnixMilli()
	rows, err := s.db.QueryContext(ctx,
		`SELECT i.id, i.level, i.priority, COALESCE(i.substatus, ''), i.users_seen,
			COALESCE((SELECT SUM(count) FROM event_buckets eb
				WHERE eb.scope = 'issue' AND eb.scope_id = i.id AND eb.bucket_ts >= ?), 0)
		 FROM issues i
		 WHERE i.status = 'unresolved' AND i.priority_locked = 0`, since)
	if err != nil {
		return err
	}
	type change struct {
		id, priority string
	}
	var changes []change
	for rows.Next() {
		var id, level, priority, substatus string
		var users, events int64
		if err := rows.Scan(&id, &level, &priority, &substatus, &users, &events); err != nil {
			_ = rows.Close()
			return err
		}
		if want := DerivePriority(level, events, users, substatus); want != priority {
			changes = append(changes, change{id, want})
		}
	}
	_ = rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, c := range changes {
		if _, err := s.db.ExecContext(ctx,
			`UPDATE issues SET priority = ? WHERE id = ? AND priority_locked = 0`, c.priority, c.id); err != nil {
			return err
		}
	}
	if len(changes) > 0 {
		s.log.Info("issues: auto-derived priorities", "count", len(changes))
	}
	return nil
}

// unarchiveDue reopens archived issues whose mute_until has passed.
func (s *Sweeper) unarchiveDue(ctx context.Context, now time.Time) error {
	rows, err := s.db.QueryContext(ctx,
		`UPDATE issues SET status = 'unresolved', substatus = 'ongoing', is_muted = 0,
			mute_until = NULL, archive_until_count = NULL, escalation_threshold = NULL
		 WHERE status = 'ignored' AND mute_until IS NOT NULL AND mute_until <= ?
		 RETURNING id, project_id, short_id, calculated_type, calculated_value, level`,
		now.UnixMilli())
	if err != nil {
		return err
	}
	type reopened struct {
		id, project, typ, value, level string
		shortID                        int64
	}
	var list []reopened
	for rows.Next() {
		var r reopened
		if err := rows.Scan(&r.id, &r.project, &r.shortID, &r.typ, &r.value, &r.level); err != nil {
			_ = rows.Close()
			return err
		}
		list = append(list, r)
	}
	_ = rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	for _, r := range list {
		if _, err := s.db.ExecContext(ctx,
			`INSERT INTO turning_points (id, issue_id, kind, at) VALUES (?, ?, 'unmuted', ?)`,
			ids.New(), r.id, now.UnixMilli()); err != nil {
			return err
		}
		if s.notifier != nil {
			s.notifier.IssueAlert(ctx, notify.Alert{
				Kind:      notify.KindUnmute,
				ProjectID: r.project,
				IssueID:   r.id,
				ShortID:   r.shortID,
				Title:     Title(r.typ, r.value),
				Level:     r.level,
			})
		}
	}
	if len(list) > 0 {
		s.log.Info("issues: unarchived issues past their archive time", "count", len(list))
	}
	return nil
}

// ageNewIssues matures issues that have been "new" longer than newAge to "ongoing".
func (s *Sweeper) ageNewIssues(ctx context.Context, now time.Time) error {
	cutoff := now.Add(-s.newAge).UnixMilli()
	rows, err := s.db.QueryContext(ctx,
		`UPDATE issues SET substatus = 'ongoing'
		 WHERE status = 'unresolved' AND substatus = 'new' AND first_seen <= ?
		 RETURNING id`, cutoff)
	if err != nil {
		return err
	}
	var ids2 []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			_ = rows.Close()
			return err
		}
		ids2 = append(ids2, id)
	}
	_ = rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, id := range ids2 {
		if _, err := s.db.ExecContext(ctx,
			`INSERT INTO turning_points (id, issue_id, kind, at) VALUES (?, ?, 'ongoing', ?)`,
			ids.New(), id, now.UnixMilli()); err != nil {
			return err
		}
	}
	if len(ids2) > 0 {
		s.log.Info("issues: matured new issues to ongoing", "count", len(ids2))
	}
	return nil
}
