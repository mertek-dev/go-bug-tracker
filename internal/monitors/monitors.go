package monitors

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

// JobKind is the queue kind for "persist one cron check-in".
const JobKind = "digest_check_in"

// Monitor types + statuses.
const (
	TypeCron   = "cron"
	TypeUptime = "uptime"

	StatusUnknown = "unknown"
	StatusOK      = "ok"
	StatusMissed  = "missed"
	StatusTimeout = "timeout"
	StatusError   = "error"
	StatusUp      = "up"
	StatusDown    = "down"
)

// ErrNotFound is returned when a monitor id doesn't exist (in the project).
var ErrNotFound = errors.New("monitor not found")

// Monitor is a cron or uptime monitor.
type Monitor struct {
	ID, ProjectID, Slug, Name, Type, Status string
	Enabled                                 bool
	// cron schedule
	ScheduleType, Schedule, ScheduleUnit string
	CheckinMargin, MaxRuntime            int
	Timezone                             string
	// uptime config
	URL, Method                                string
	IntervalSeconds, TimeoutMS, ExpectedStatus int
	Headers                                    string // JSON object {name: value}
	AuthType, AuthUsername, AuthSecret         string
	// bookkeeping (epoch ms; 0 = unset)
	LastCheckAt, NextExpectedAt, LastPollAt int64
	LastDurationMS                          float64
	CreatedAt, UpdatedAt                    int64
}

// CheckIn is one recorded cron check-in (real or synthetic missed/timeout).
type CheckIn struct {
	ID, MonitorID, ProjectID, CheckInID, Status, Environment string
	DurationMS                                               float64
	ExpectedAt, CreatedAt                                    int64
}

// UptimeResult is one recorded uptime poll.
type UptimeResult struct {
	ID, MonitorID, ProjectID, Status, Error string
	StatusCode, LatencyMS                   int
	CheckedAt                               int64
}

// Store persists + reads monitor data.
type Store struct {
	db  *sql.DB
	hub *Hub // optional; set via SetHub (SSE realtime on check-in persist)
}

func NewStore(db *sql.DB) *Store { return &Store{db: db} }

// SetHub wires an SSE hub so persisted check-ins publish a realtime event.
func (s *Store) SetHub(h *Hub) { s.hub = h }

type jobPayload struct {
	ProjectID string `json:"project_id"`
	Raw       string `json:"raw"`
}

// EncodeJob builds a check-in job payload.
func EncodeJob(projectID, raw string) (string, error) {
	b, err := json.Marshal(jobPayload{ProjectID: projectID, Raw: raw})
	return string(b), err
}

// HandleJob parses + persists one check-in job (worker entry point).
func (s *Store) HandleJob(ctx context.Context, payload string) error {
	var p jobPayload
	if err := json.Unmarshal([]byte(payload), &p); err != nil {
		return fmt.Errorf("decode check-in job: %w", err)
	}
	ci, err := sentry.ParseCheckIn([]byte(p.Raw))
	if err != nil {
		return fmt.Errorf("parse check-in: %w", err)
	}
	return s.PersistCheckIn(ctx, p.ProjectID, ci, time.Now())
}

const monitorCols = `id, project_id, slug, name, type, status, enabled,
	schedule_type, schedule, schedule_unit, checkin_margin, max_runtime, timezone,
	url, method, interval_seconds, timeout_ms, expected_status, headers, auth_type, auth_username, auth_secret,
	COALESCE(last_check_at,0), COALESCE(last_duration_ms,0), COALESCE(next_expected_at,0),
	COALESCE(last_poll_at,0), created_at, updated_at`

func scanMonitor(sc interface{ Scan(...any) error }) (Monitor, error) {
	var m Monitor
	err := sc.Scan(&m.ID, &m.ProjectID, &m.Slug, &m.Name, &m.Type, &m.Status, &m.Enabled,
		&m.ScheduleType, &m.Schedule, &m.ScheduleUnit, &m.CheckinMargin, &m.MaxRuntime, &m.Timezone,
		&m.URL, &m.Method, &m.IntervalSeconds, &m.TimeoutMS, &m.ExpectedStatus,
		&m.Headers, &m.AuthType, &m.AuthUsername, &m.AuthSecret,
		&m.LastCheckAt, &m.LastDurationMS, &m.NextExpectedAt, &m.LastPollAt, &m.CreatedAt, &m.UpdatedAt)
	return m, err
}

// PersistCheckIn records a cron check-in, upserting its monitor (creating it on
// first sight, applying any inline monitor_config schedule) and advancing the
// monitor's status + next-expected time. A check-in with no monitor_slug is
// dropped. in_progress→ok/error with the same check_in_id updates in place.
func (s *Store) PersistCheckIn(ctx context.Context, projectID string, ci *sentry.CheckIn, now time.Time) error {
	if ci.MonitorSlug == "" {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	mon, err := s.upsertMonitor(ctx, tx, projectID, ci, now)
	if err != nil {
		return err
	}

	status := ci.Status
	nowMS := now.UnixMilli()
	var dur any
	if ci.Duration != nil {
		dur = *ci.Duration * 1000.0 // seconds → ms
	}

	if status == "in_progress" {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO check_ins (id, monitor_id, project_id, check_in_id, status, duration_ms, environment, created_at)
			 VALUES (?, ?, ?, ?, 'in_progress', ?, ?, ?)`,
			ids.New(), mon.ID, projectID, ci.CheckInID, dur, ci.Environment, nowMS); err != nil {
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
		s.publish(projectID, mon.ID, mon.Status)
		return nil
	}

	// Terminal check-in (ok|error|...). Update a matching in_progress row in place.
	updated := false
	if ci.CheckInID != "" {
		res, err := tx.ExecContext(ctx,
			`UPDATE check_ins SET status = ?, duration_ms = COALESCE(?, duration_ms)
			 WHERE monitor_id = ? AND check_in_id = ? AND status = 'in_progress'`,
			status, dur, mon.ID, ci.CheckInID)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n > 0 {
			updated = true
		}
	}
	if !updated {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO check_ins (id, monitor_id, project_id, check_in_id, status, duration_ms, environment, created_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			ids.New(), mon.ID, projectID, ci.CheckInID, status, dur, ci.Environment, nowMS); err != nil {
			return err
		}
	}

	monStatus := StatusOK
	if status == "error" {
		monStatus = StatusError
	}
	next := nextExpected(mon, now)
	if _, err := tx.ExecContext(ctx,
		`UPDATE monitors SET status = ?, last_check_at = ?, last_duration_ms = COALESCE(?, last_duration_ms),
			next_expected_at = ?, updated_at = ? WHERE id = ?`,
		monStatus, nowMS, dur, nullMS(next), nowMS, mon.ID); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.publish(projectID, mon.ID, monStatus)
	return nil
}

// publish emits an SSE status event for a monitor (no-op when no hub is wired).
func (s *Store) publish(projectID, monitorID, status string) {
	s.hub.Publish(projectID, statusEvent{Type: "monitor", ID: monitorID, Status: status})
}

// upsertMonitor finds the monitor by (project, slug), creating it on first sight
// and applying an inline monitor_config schedule. Returns the current row.
func (s *Store) upsertMonitor(ctx context.Context, tx *sql.Tx, projectID string, ci *sentry.CheckIn, now time.Time) (Monitor, error) {
	row := tx.QueryRowContext(ctx,
		`SELECT `+monitorCols+` FROM monitors WHERE project_id = ? AND slug = ?`, projectID, ci.MonitorSlug)
	mon, err := scanMonitor(row)
	nowMS := now.UnixMilli()
	if errors.Is(err, sql.ErrNoRows) {
		mon = Monitor{
			ID: ids.New(), ProjectID: projectID, Slug: ci.MonitorSlug, Name: ci.MonitorSlug,
			Type: TypeCron, Status: StatusUnknown, Enabled: true, Timezone: "UTC",
			CreatedAt: nowMS, UpdatedAt: nowMS,
		}
		applyConfig(&mon, ci.MonitorConfig)
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO monitors (id, project_id, slug, name, type, status, enabled,
				schedule_type, schedule, schedule_unit, checkin_margin, max_runtime, timezone,
				created_at, updated_at)
			 VALUES (?, ?, ?, ?, 'cron', ?, 1, ?, ?, ?, ?, ?, ?, ?, ?)`,
			mon.ID, mon.ProjectID, mon.Slug, mon.Name, mon.Status,
			mon.ScheduleType, mon.Schedule, mon.ScheduleUnit, mon.CheckinMargin, mon.MaxRuntime, mon.Timezone,
			mon.CreatedAt, mon.UpdatedAt); err != nil {
			return Monitor{}, err
		}
		return mon, nil
	}
	if err != nil {
		return Monitor{}, err
	}
	// Existing monitor: apply schedule changes from monitor_config, if any.
	if ci.MonitorConfig != nil {
		applyConfig(&mon, ci.MonitorConfig)
		if _, err := tx.ExecContext(ctx,
			`UPDATE monitors SET schedule_type = ?, schedule = ?, schedule_unit = ?,
				checkin_margin = ?, max_runtime = ?, timezone = ?, updated_at = ? WHERE id = ?`,
			mon.ScheduleType, mon.Schedule, mon.ScheduleUnit, mon.CheckinMargin, mon.MaxRuntime,
			mon.Timezone, nowMS, mon.ID); err != nil {
			return Monitor{}, err
		}
	}
	return mon, nil
}

func applyConfig(m *Monitor, cfg *sentry.MonitorConfig) {
	if cfg == nil {
		return
	}
	m.ScheduleType = cfg.Schedule.Type
	m.Schedule = cfg.Schedule.Value.String()
	m.ScheduleUnit = cfg.Schedule.Unit
	if cfg.CheckinMargin != nil {
		m.CheckinMargin = *cfg.CheckinMargin
	}
	if cfg.MaxRuntime != nil {
		m.MaxRuntime = *cfg.MaxRuntime
	}
	if cfg.Timezone != "" {
		m.Timezone = cfg.Timezone
	}
}

// nextExpected computes the monitor's next due time from its schedule, or zero.
func nextExpected(m Monitor, from time.Time) time.Time {
	if m.ScheduleType == "" {
		return time.Time{}
	}
	sched, err := ParseSchedule(m.ScheduleType, m.Schedule, m.ScheduleUnit, m.Timezone)
	if err != nil {
		return time.Time{}
	}
	next, err := sched.Next(from)
	if err != nil {
		return time.Time{}
	}
	return next
}

func nullMS(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t.UnixMilli()
}

// ListMonitors returns a project's monitors, newest first.
func (s *Store) ListMonitors(ctx context.Context, projectID string) ([]Monitor, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+monitorCols+` FROM monitors WHERE project_id = ? ORDER BY created_at DESC`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Monitor
	for rows.Next() {
		m, err := scanMonitor(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// GetMonitor returns one monitor scoped to a project.
func (s *Store) GetMonitor(ctx context.Context, projectID, monitorID string) (*Monitor, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT `+monitorCols+` FROM monitors WHERE id = ? AND project_id = ?`, monitorID, projectID)
	m, err := scanMonitor(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &m, nil
}

// ListCheckIns returns a monitor's recent check-ins, newest first.
func (s *Store) ListCheckIns(ctx context.Context, monitorID string, limit int) ([]CheckIn, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, monitor_id, project_id, check_in_id, status, COALESCE(duration_ms,0),
			environment, COALESCE(expected_at,0), created_at
		 FROM check_ins WHERE monitor_id = ? ORDER BY created_at DESC LIMIT ?`, monitorID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CheckIn
	for rows.Next() {
		var c CheckIn
		if err := rows.Scan(&c.ID, &c.MonitorID, &c.ProjectID, &c.CheckInID, &c.Status,
			&c.DurationMS, &c.Environment, &c.ExpectedAt, &c.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// DayStatus is one day's rolled-up health for the status-page bar chart.
type DayStatus struct {
	Date      string  // YYYY-MM-DD (UTC)
	Status    string  // up | degraded | down | nodata
	UptimePct float64 // 0..100 (0 when nodata)
	Total     int     // checks recorded that day
}

func dayIndex(ms int64) int64 { return ms / 86_400_000 }

// dbExecer is the write subset shared by *sql.DB and *sql.Tx.
type dbExecer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// bumpUptimeDaily increments the per-day uptime rollup for one terminal poll
// result. Called by the poller (inside the same tx as the raw insert) so the
// rollup stays exactly consistent with uptime_results.
func bumpUptimeDaily(ctx context.Context, db dbExecer, monitorID string, checkedMS int64, down bool) error {
	d := 0
	if down {
		d = 1
	}
	_, err := db.ExecContext(ctx,
		`INSERT INTO uptime_daily (monitor_id, day, total, down) VALUES (?, ?, 1, ?)
		 ON CONFLICT(monitor_id, day) DO UPDATE SET total = total + 1, down = down + excluded.down`,
		monitorID, dayIndex(checkedMS), d)
	return err
}

// UptimeDaily rolls a monitor's checks into per-day buckets over the last `days`
// (capped 90), filling empty days as "nodata", and returns the overall uptime %.
// Uptime monitors aggregate uptime_results; cron monitors aggregate check_ins.
func (s *Store) UptimeDaily(ctx context.Context, m Monitor, days int, now time.Time) ([]DayStatus, float64, error) {
	if days <= 0 || days > 90 {
		days = 90
	}
	today := dayIndex(now.UnixMilli())
	start := today - int64(days-1)
	startMS := start * 86_400_000

	type cell struct{ total, down int }
	cells := map[int64]*cell{}
	add := func(di int64, down bool) {
		if di < start || di > today {
			return
		}
		c := cells[di]
		if c == nil {
			c = &cell{}
			cells[di] = c
		}
		c.total++
		if down {
			c.down++
		}
	}

	if m.Type == TypeUptime {
		// Uptime: read the pre-aggregated per-day rollup (maintained by the
		// poller) rather than scanning every raw result.
		rows, err := s.db.QueryContext(ctx,
			`SELECT day, total, down FROM uptime_daily WHERE monitor_id = ? AND day >= ?`, m.ID, start)
		if err != nil {
			return nil, 0, err
		}
		defer rows.Close()
		for rows.Next() {
			var di, total, down int64
			if err := rows.Scan(&di, &total, &down); err != nil {
				return nil, 0, err
			}
			if di < start || di > today {
				continue
			}
			cells[di] = &cell{total: int(total), down: int(down)}
		}
		if err := rows.Err(); err != nil {
			return nil, 0, err
		}
	} else {
		// Cron: check-ins are low-frequency (≈one per schedule period), so a
		// direct scan is cheap and needs no rollup.
		rows, err := s.db.QueryContext(ctx,
			`SELECT status, created_at FROM check_ins WHERE monitor_id = ? AND created_at >= ?`, m.ID, startMS)
		if err != nil {
			return nil, 0, err
		}
		defer rows.Close()
		for rows.Next() {
			var status string
			var ms int64
			if err := rows.Scan(&status, &ms); err != nil {
				return nil, 0, err
			}
			if status == "in_progress" {
				continue // not a terminal result
			}
			down := status != StatusOK && status != StatusUp
			add(dayIndex(ms), down)
		}
		if err := rows.Err(); err != nil {
			return nil, 0, err
		}
	}

	out := make([]DayStatus, 0, days)
	totUp, totAll := 0, 0
	for di := start; di <= today; di++ {
		ds := DayStatus{Date: time.UnixMilli(di * 86_400_000).UTC().Format("2006-01-02")}
		c := cells[di]
		if c == nil || c.total == 0 {
			ds.Status = "nodata"
		} else {
			up := c.total - c.down
			ds.Total = c.total
			ds.UptimePct = float64(up) / float64(c.total) * 100
			totUp += up
			totAll += c.total
			switch {
			case c.down == 0:
				ds.Status = StatusUp
			case c.down == c.total:
				ds.Status = StatusDown
			default:
				ds.Status = "degraded"
			}
		}
		out = append(out, ds)
	}
	overall := 0.0
	if totAll > 0 {
		overall = float64(totUp) / float64(totAll) * 100
	}
	return out, overall, nil
}

// ListUptimeResults returns a monitor's recent uptime polls, newest first.
func (s *Store) ListUptimeResults(ctx context.Context, monitorID string, limit int) ([]UptimeResult, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, monitor_id, project_id, status, status_code, latency_ms, error, checked_at
		 FROM uptime_results WHERE monitor_id = ? ORDER BY checked_at DESC LIMIT ?`, monitorID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []UptimeResult
	for rows.Next() {
		var r UptimeResult
		if err := rows.Scan(&r.ID, &r.MonitorID, &r.ProjectID, &r.Status, &r.StatusCode,
			&r.LatencyMS, &r.Error, &r.CheckedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
