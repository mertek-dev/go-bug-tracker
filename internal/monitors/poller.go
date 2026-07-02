package monitors

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"

	"go-bug-tracker/internal/ids"
	"go-bug-tracker/internal/notify"
)

// Poller performs SSRF-guarded HTTP uptime checks.
type Poller struct {
	db     *sql.DB
	guard  *SSRFGuard
	client *http.Client
}

// NewPoller builds an uptime poller whose HTTP client refuses to connect to
// blocked IPs (via the guard's dial control) and caps redirects.
func NewPoller(db *sql.DB, guard *SSRFGuard) *Poller {
	dialer := &net.Dialer{Timeout: 10 * time.Second, Control: guard.Control}
	tr := &http.Transport{
		DialContext:           dialer.DialContext,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 15 * time.Second,
		DisableKeepAlives:     true,
	}
	client := &http.Client{
		Transport: tr,
		CheckRedirect: func(_ *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("too many redirects")
			}
			return nil
		},
	}
	return &Poller{db: db, guard: guard, client: client}
}

// PollResult is the outcome of one check.
type PollResult struct {
	Status     string // up | down
	StatusCode int
	LatencyMS  int
	Err        string
}

// Poll performs one HTTP check of a monitor's URL.
func (p *Poller) Poll(ctx context.Context, m Monitor) PollResult {
	if err := p.guard.ValidateURL(ctx, m.URL); err != nil {
		return PollResult{Status: StatusDown, Err: err.Error()}
	}
	timeout := time.Duration(m.TimeoutMS) * time.Millisecond
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	method := m.Method
	if method == "" {
		method = http.MethodGet
	}
	req, err := http.NewRequestWithContext(reqCtx, method, m.URL, nil)
	if err != nil {
		return PollResult{Status: StatusDown, Err: err.Error()}
	}
	req.Header.Set("User-Agent", "go-bug-tracker-uptime/1.0")
	if m.Headers != "" {
		var hdrs map[string]string
		if json.Unmarshal([]byte(m.Headers), &hdrs) == nil {
			for k, v := range hdrs {
				req.Header.Set(k, v)
			}
		}
	}
	switch m.AuthType {
	case "basic":
		req.SetBasicAuth(m.AuthUsername, m.AuthSecret)
	case "bearer":
		req.Header.Set("Authorization", "Bearer "+m.AuthSecret)
	}

	start := time.Now()
	resp, err := p.client.Do(req)
	latency := int(time.Since(start).Milliseconds())
	if err != nil {
		return PollResult{Status: StatusDown, LatencyMS: latency, Err: trimErr(err)}
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))

	ok := false
	if m.ExpectedStatus > 0 {
		ok = resp.StatusCode == m.ExpectedStatus
	} else {
		ok = resp.StatusCode >= 200 && resp.StatusCode < 300
	}
	r := PollResult{StatusCode: resp.StatusCode, LatencyMS: latency}
	if ok {
		r.Status = StatusUp
	} else {
		r.Status = StatusDown
		r.Err = fmt.Sprintf("unexpected status %d", resp.StatusCode)
	}
	return r
}

func trimErr(err error) string {
	s := err.Error()
	if len(s) > 200 {
		s = s[:200]
	}
	return s
}

// pollDue (Scheduler method) polls every enabled uptime monitor whose interval
// has elapsed, records the result, and alerts on up↔down transitions.
func (s *Scheduler) pollDue(ctx context.Context, now time.Time) error {
	nowMS := now.UnixMilli()
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+monitorCols+` FROM monitors
		 WHERE type = 'uptime' AND enabled = 1
		   AND (last_poll_at IS NULL OR last_poll_at + interval_seconds * 1000 <= ?)`, nowMS)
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
		res := s.poller.Poll(ctx, m)
		checkedMS := time.Now().UnixMilli()
		down := res.Status != StatusUp && res.Status != StatusOK
		// Raw result + per-day rollup increment in one tx so the rollup can never
		// drift from uptime_results.
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO uptime_results (id, monitor_id, project_id, status, status_code, latency_ms, error, checked_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			ids.New(), m.ID, m.ProjectID, res.Status, res.StatusCode, res.LatencyMS, res.Err, checkedMS); err != nil {
			_ = tx.Rollback()
			return err
		}
		if err := bumpUptimeDaily(ctx, tx, m.ID, checkedMS, down); err != nil {
			_ = tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
		if _, err := s.db.ExecContext(ctx,
			`UPDATE monitors SET status = ?, last_poll_at = ?, last_check_at = ?, last_duration_ms = ?, updated_at = ?
			 WHERE id = ?`,
			res.Status, checkedMS, checkedMS, float64(res.LatencyMS), checkedMS, m.ID); err != nil {
			return err
		}
		// Bound history by age (keep a little over the 90-day status-page window).
		// Raw rows can be pruned aggressively now that the rollup carries the
		// daily buckets; both are pruned past the window.
		cutoff := now.Add(-95 * 24 * time.Hour).UnixMilli()
		_, _ = s.db.ExecContext(ctx,
			`DELETE FROM uptime_results WHERE monitor_id = ? AND checked_at < ?`, m.ID, cutoff)
		_, _ = s.db.ExecContext(ctx,
			`DELETE FROM uptime_daily WHERE monitor_id = ? AND day < ?`, m.ID, dayIndex(cutoff))

		// Realtime: every poll publishes the current status (so the status page
		// updates live, not only on transitions).
		s.publish(m.ProjectID, m.ID, res.Status)

		// Alert on transition only (interval-gated polls mean each transition
		// alerts at most once).
		if kind, ok := uptimeTransition(m.Status, res.Status); ok {
			detail := fmt.Sprintf("%s %s — %s", m.Method, m.URL, pollDetail(res))
			if kind == notify.KindUptimeUp {
				detail = fmt.Sprintf("%s %s is back up (%dms)", m.Method, m.URL, res.LatencyMS)
			}
			s.alert(ctx, notify.MonitorAlert{
				Kind: kind, ProjectID: m.ProjectID, MonitorID: m.ID, Name: m.Name, Slug: m.Slug,
				Detail: detail,
			})
		}
	}
	return nil
}

// uptimeTransition decides whether a status change warrants an alert. It alerts
// when a check starts failing (→down) or recovers (down→up); the initial
// unknown→up case and steady states are silent.
func uptimeTransition(prev, cur string) (string, bool) {
	switch {
	case cur == StatusDown && prev != StatusDown:
		return notify.KindUptimeDown, true
	case cur == StatusUp && prev == StatusDown:
		return notify.KindUptimeUp, true
	default:
		return "", false
	}
}

func pollDetail(r PollResult) string {
	if r.Err != "" {
		return r.Err
	}
	return fmt.Sprintf("status %d", r.StatusCode)
}
