package monitors

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"time"

	"go-bug-tracker/internal/ids"
	"go-bug-tracker/internal/notify"
)

// Scheduler periodically evaluates cron monitors (missed/timeout) and polls
// uptime monitors. It runs serialized in one goroutine (SQLite single-writer).
type Scheduler struct {
	db       *sql.DB
	notifier notify.MonitorNotifier
	interval time.Duration
	log      *slog.Logger
	poller   *Poller // optional; set via SetPoller (uptime)
	hub      *Hub    // optional; set via SetHub (SSE realtime)
}

// NewScheduler builds the monitor scheduler. interval is the evaluation cadence.
func NewScheduler(db *sql.DB, notifier notify.MonitorNotifier, interval time.Duration, log *slog.Logger) *Scheduler {
	if log == nil {
		log = slog.Default()
	}
	return &Scheduler{db: db, notifier: notifier, interval: interval, log: log}
}

// SetPoller enables uptime polling on the same tick (see poller.go).
func (s *Scheduler) SetPoller(p *Poller) { s.poller = p }

// SetHub wires an SSE hub the scheduler publishes status changes to.
func (s *Scheduler) SetHub(h *Hub) { s.hub = h }

// statusEvent is the SSE payload broadcast when a monitor's state changes.
type statusEvent struct {
	Type   string `json:"type"` // always "monitor"
	ID     string `json:"id"`
	Status string `json:"status"`
}

func (s *Scheduler) publish(projectID, monitorID, status string) {
	s.hub.Publish(projectID, statusEvent{Type: "monitor", ID: monitorID, Status: status})
}

// Run evaluates monitors on a ticker until ctx is cancelled. Runs in its own goroutine.
func (s *Scheduler) Run(ctx context.Context) {
	if s.interval <= 0 {
		s.log.Info("monitors: scheduler disabled")
		return
	}
	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.tick(ctx)
		}
	}
}

func (s *Scheduler) tick(ctx context.Context) {
	now := time.Now()
	if err := s.evalCrons(ctx, now); err != nil {
		s.log.Warn("monitors: cron eval failed", "err", err)
	}
	if s.poller != nil {
		if err := s.pollDue(ctx, now); err != nil {
			s.log.Warn("monitors: uptime poll failed", "err", err)
		}
	}
}

// evalCrons records missed + timed-out cron check-ins and raises alerts.
func (s *Scheduler) evalCrons(ctx context.Context, now time.Time) error {
	if err := s.evalMissed(ctx, now); err != nil {
		return err
	}
	return s.evalTimeouts(ctx, now)
}

// evalMissed finds enabled cron monitors whose next-expected check-in (plus
// grace) has passed, records a synthetic "missed" check-in, advances the next
// expected time (so each missed slot alerts at most once), and notifies.
func (s *Scheduler) evalMissed(ctx context.Context, now time.Time) error {
	nowMS := now.UnixMilli()
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+monitorCols+` FROM monitors
		 WHERE type = 'cron' AND enabled = 1 AND next_expected_at IS NOT NULL
		   AND next_expected_at + checkin_margin * 60000 < ?`, nowMS)
	if err != nil {
		return err
	}
	var due []Monitor
	for rows.Next() {
		m, err := scanMonitor(rows)
		if err != nil {
			rows.Close()
			return err
		}
		due = append(due, m)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	for _, m := range due {
		expected := m.NextExpectedAt
		next := nextExpected(m, now)
		if _, err := s.db.ExecContext(ctx,
			`INSERT INTO check_ins (id, monitor_id, project_id, check_in_id, status, environment, expected_at, created_at)
			 VALUES (?, ?, ?, '', 'missed', '', ?, ?)`,
			ids.New(), m.ID, m.ProjectID, expected, nowMS); err != nil {
			return err
		}
		if _, err := s.db.ExecContext(ctx,
			`UPDATE monitors SET status = 'missed', next_expected_at = ?, updated_at = ? WHERE id = ?`,
			nullMS(next), nowMS, m.ID); err != nil {
			return err
		}
		s.publish(m.ProjectID, m.ID, StatusMissed)
		s.alert(ctx, notify.MonitorAlert{
			Kind: notify.KindMonitorMissed, ProjectID: m.ProjectID, MonitorID: m.ID,
			Name: m.Name, Slug: m.Slug,
			Detail: fmt.Sprintf("No check-in by %s (%s)",
				time.UnixMilli(expected).UTC().Format("2006-01-02 15:04 MST"), scheduleDesc(m)),
		})
	}
	return nil
}

// evalTimeouts finds in-progress check-ins that ran past their monitor's
// max_runtime, marks them timed out, and notifies.
func (s *Scheduler) evalTimeouts(ctx context.Context, now time.Time) error {
	nowMS := now.UnixMilli()
	rows, err := s.db.QueryContext(ctx,
		`SELECT c.id, m.id, m.project_id, m.name, m.slug, m.max_runtime
		 FROM check_ins c JOIN monitors m ON m.id = c.monitor_id
		 WHERE c.status = 'in_progress' AND m.max_runtime > 0
		   AND c.created_at + m.max_runtime * 60000 < ?`, nowMS)
	if err != nil {
		return err
	}
	type to struct {
		checkID, monitorID, projectID, name, slug string
		maxRuntime                                 int
	}
	var timeouts []to
	for rows.Next() {
		var t to
		if err := rows.Scan(&t.checkID, &t.monitorID, &t.projectID, &t.name, &t.slug, &t.maxRuntime); err != nil {
			rows.Close()
			return err
		}
		timeouts = append(timeouts, t)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	for _, t := range timeouts {
		if _, err := s.db.ExecContext(ctx,
			`UPDATE check_ins SET status = 'timeout' WHERE id = ?`, t.checkID); err != nil {
			return err
		}
		if _, err := s.db.ExecContext(ctx,
			`UPDATE monitors SET status = 'timeout', updated_at = ? WHERE id = ?`, nowMS, t.monitorID); err != nil {
			return err
		}
		s.publish(t.projectID, t.monitorID, StatusTimeout)
		s.alert(ctx, notify.MonitorAlert{
			Kind: notify.KindMonitorTimeout, ProjectID: t.projectID, MonitorID: t.monitorID,
			Name: t.name, Slug: t.slug,
			Detail: fmt.Sprintf("Check-in ran longer than %d min", t.maxRuntime),
		})
	}
	return nil
}

func (s *Scheduler) alert(ctx context.Context, a notify.MonitorAlert) {
	if s.notifier != nil {
		s.notifier.MonitorAlert(ctx, a)
	}
}

func scheduleDesc(m Monitor) string {
	switch m.ScheduleType {
	case "crontab":
		return m.Schedule
	case "interval":
		return "every " + m.Schedule + " " + m.ScheduleUnit
	default:
		return "no schedule"
	}
}
