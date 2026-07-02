// Package report generates the weekly digest email: an org-wide summary of the
// past week (errors, transactions, top issues, slowest transactions, per-project
// breakdown) sent to all active members at the start of each week. It is
// best-effort and idempotent — a run is recorded per period so a restart or a
// more-frequent scheduler tick never sends the same week twice, and a week with
// no events is skipped entirely.
package report

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"go-bug-tracker/internal/dashboards"
	"go-bug-tracker/internal/notify"
	"go-bug-tracker/internal/notify/email"
)

const weeklyKind = "weekly"

// dayMS is one day in milliseconds (the report's time-series bucket).
const dayMS = int64(86_400_000)

// barMaxPx is the tallest daily bar (px) in the event-volume chart.
const barMaxPx = 90

// barPalette is a distinct, accessible categorical palette; bars cycle through
// it by index so the report's charts are multi-colored.
var barPalette = []string{
	"#6366f1", // indigo
	"#8b5cf6", // violet
	"#0ea5e9", // sky
	"#14b8a6", // teal
	"#f59e0b", // amber
	"#ef4444", // red
	"#ec4899", // pink
	"#22c55e", // green
}

func paletteColor(i int) string {
	return barPalette[((i%len(barPalette))+len(barPalette))%len(barPalette)]
}

// segments turns an issue breakdown into the stacked-bar slices, keeping only
// nonzero buckets and normalizing their percentages to sum to exactly 100 (the
// last kept segment absorbs any rounding remainder). Each bucket has a fixed,
// semantic color. Returns nil when there are no issues in the window.
func segments(bd dashboards.Breakdown, locale string) []email.ReportSegment {
	if bd.Total <= 0 {
		return nil
	}
	defs := []struct {
		label string
		count int64
		color string
	}{
		{email.T(locale, "seg_new"), bd.New, "#6366f1"},           // indigo
		{email.T(locale, "seg_ongoing"), bd.Ongoing, "#f59e0b"},   // amber
		{email.T(locale, "seg_resolved"), bd.Resolved, "#22c55e"}, // green
		{email.T(locale, "seg_ignored"), bd.Ignored, "#a1a1aa"},   // gray
	}
	var out []email.ReportSegment
	for _, d := range defs {
		if d.count <= 0 {
			continue
		}
		pct := int((d.count*100 + bd.Total/2) / bd.Total) // rounded
		out = append(out, email.ReportSegment{Label: d.label, Count: d.count, Pct: pct, Color: d.color})
	}
	if len(out) == 0 {
		return nil
	}
	sum := 0
	for _, o := range out {
		sum += o.Pct
	}
	out[len(out)-1].Pct += 100 - sum // absorb rounding drift so widths total 100%
	if out[len(out)-1].Pct < 0 {
		out[len(out)-1].Pct = 0
	}
	return out
}

// RecipientFunc resolves the addresses that receive the report (active members).
type RecipientFunc func(ctx context.Context) ([]string, error)

// LocaleFunc resolves the preferred email locale for a set of recipient emails
// (lowercased email → locale). Nil → every recipient gets the default locale.
type LocaleFunc func(ctx context.Context, emails []string) (map[string]string, error)

// Overviewer computes the dashboard aggregates for a window. *dashboards.Store
// satisfies it; the seam keeps the report logic unit-testable without a DB.
type Overviewer interface {
	Overview(ctx context.Context, projectID string, sinceMS, untilMS, stepMS int64) (*dashboards.Overview, error)
	IssueBreakdown(ctx context.Context, projectID string, sinceMS, untilMS int64) (dashboards.Breakdown, error)
}

// Config wires a Service.
type Config struct {
	DB         *sql.DB
	Dashboards Overviewer
	Sender     notify.Sender
	Recipients RecipientFunc
	Locales    LocaleFunc
	BaseURL    string
	WeekStart  time.Weekday
	Hour       int           // hour-of-day (0–23, server local) to send on the week-start day
	Enabled    bool          // WEEKLY_REPORT_ENABLED
	Interval   time.Duration // scheduler tick cadence (default 1h)
	Logger     *slog.Logger
}

// Service builds and sends the weekly report.
type Service struct {
	db         *sql.DB
	dash       Overviewer
	sender     notify.Sender
	recipients RecipientFunc
	locales    LocaleFunc
	baseURL    string
	weekStart  time.Weekday
	hour       int
	enabled    bool
	interval   time.Duration
	log        *slog.Logger
}

// NewService builds the report service.
func NewService(cfg Config) *Service {
	log := cfg.Logger
	if log == nil {
		log = slog.Default()
	}
	interval := cfg.Interval
	if interval <= 0 {
		interval = time.Hour
	}
	hour := cfg.Hour
	if hour < 0 || hour > 23 {
		hour = 9
	}
	return &Service{
		db: cfg.DB, dash: cfg.Dashboards, sender: cfg.Sender, recipients: cfg.Recipients,
		locales: cfg.Locales, baseURL: cfg.BaseURL, weekStart: cfg.WeekStart, hour: hour,
		enabled: cfg.Enabled, interval: interval, log: log,
	}
}

// Run is the scheduler loop: on each tick it checks whether the current week's
// send moment has passed and, if this week hasn't been reported yet, generates
// and sends the previous week's digest. Ticks are cheap when there's nothing to do.
func (s *Service) Run(ctx context.Context) {
	if !s.enabled || s.sender == nil || s.dash == nil {
		return
	}
	t := time.NewTicker(s.interval)
	defer t.Stop()
	s.tick(ctx, time.Now()) // catch up promptly on boot
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.tick(ctx, time.Now())
		}
	}
}

// tick performs one scheduler evaluation at the given wall-clock time.
func (s *Service) tick(ctx context.Context, now time.Time) {
	curStart := weekStartOnOrBefore(now, s.weekStart)
	sendAt := curStart.Add(time.Duration(s.hour) * time.Hour)
	if now.Before(sendAt) {
		return // not yet time to send this week's report
	}
	periodKey := curStart.Format("2006-01-02")
	last, err := s.lastPeriod(ctx)
	if err != nil {
		s.log.Warn("report: read last run failed", "err", err)
		return
	}
	if last == periodKey {
		return // already handled this week
	}
	prevStart := curStart.AddDate(0, 0, -7)
	sent, err := s.BuildAndSend(ctx, prevStart, curStart)
	if err != nil {
		s.log.Warn("report: weekly send failed", "err", err)
		return // leave unrecorded so the next tick retries
	}
	if err := s.recordRun(ctx, periodKey, now); err != nil {
		s.log.Warn("report: record run failed", "err", err)
		return
	}
	s.log.Info("report: weekly processed", "period", periodKey, "sent", sent)
}

// BuildAndSend builds the report for the window [start, end) and emails it.
// Returns whether an email was sent (false when the week had no events or there
// were no recipients).
func (s *Service) BuildAndSend(ctx context.Context, start, end time.Time) (bool, error) {
	ov, err := s.dash.Overview(ctx, "", start.UnixMilli(), end.UnixMilli(), dayMS)
	if err != nil {
		return false, err
	}
	if ov.Summary.Events == 0 {
		return false, nil // nothing happened this week — skip entirely
	}
	if s.recipients == nil {
		return false, nil
	}
	to, err := s.recipients(ctx)
	if err != nil {
		return false, err
	}
	if len(to) == 0 {
		return false, nil
	}

	// Issue-status breakdown for the stacked bar (best-effort — a failure here
	// just omits that one chart).
	bd, err := s.dash.IssueBreakdown(ctx, "", start.UnixMilli(), end.UnixMilli())
	if err != nil {
		s.log.Warn("report: issue breakdown failed", "err", err)
		bd = dashboards.Breakdown{}
	}

	// Localize per recipient: group by preferred language, render + send per group.
	var localeByEmail map[string]string
	if s.locales != nil {
		if m, err := s.locales(ctx, to); err != nil {
			s.log.Warn("report: locale lookup failed; using default", "err", err)
		} else {
			localeByEmail = m
		}
	}
	period := periodLabel(start, end)
	for locale, group := range email.GroupByLocale(to, localeByEmail) {
		rep := s.buildReport(ov, bd, start, end, locale)
		html, text, err := email.RenderReport(rep)
		if err != nil {
			return false, err
		}
		subject := email.Tf(locale, "subj_weekly", period, ov.Summary.Events)
		if err := s.sender.Send(ctx, group, notify.Message{Subject: subject, HTML: html, Text: text}); err != nil {
			return false, err
		}
	}
	s.log.Info("report: weekly email sent", "recipients", len(to), "events", ov.Summary.Events)
	return true, nil
}

// periodLabel renders the human-readable inclusive date range for the window.
func periodLabel(start, end time.Time) string {
	lastDay := end.AddDate(0, 0, -1)
	return fmt.Sprintf("%s – %s", start.Format("Jan 2"), lastDay.Format("Jan 2, 2006"))
}

// buildReport maps a dashboard Overview + issue breakdown onto the email report.
func (s *Service) buildReport(ov *dashboards.Overview, bd dashboards.Breakdown, start, end time.Time, locale string) email.Report {
	rep := email.Report{
		Locale:       locale,
		Preheader:    email.Tf(locale, "subj_weekly", periodLabel(start, end), ov.Summary.Events),
		Heading:      email.T(locale, "report_title"),
		Period:       periodLabel(start, end),
		Events:       ov.Summary.Events,
		Transactions: ov.Summary.Transactions,
		NewIssues:    ov.Summary.NewIssues,
		Unresolved:   ov.Summary.UnresolvedIssues,
		CrashFree:    ov.Summary.CrashFreeSessions,
	}
	// Issue-status stacked bar. Segments with a nonzero count are kept and their
	// percentages are normalized to sum to exactly 100 (the last takes the remainder).
	rep.Breakdown = segments(bd, locale)

	// Daily event-volume column bar chart (heights scaled to the busiest day).
	var maxDay int64
	for _, s := range ov.Volume {
		if s.Count > maxDay {
			maxDay = s.Count
		}
	}
	for i, s := range ov.Volume {
		h := 0
		if maxDay > 0 && s.Count > 0 {
			h = int(int64(barMaxPx) * s.Count / maxDay)
			if h < 3 {
				h = 3 // keep a nonzero day visible
			}
		}
		rep.Volume = append(rep.Volume, email.ReportBar{
			Label:    time.UnixMilli(s.StartMS).Format("Mon"),
			Count:    s.Count,
			HeightPx: h,
			Color:    paletteColor(i),
		})
	}

	// Per-project horizontal bars (width relative to the busiest project).
	var maxProj int64
	for _, p := range ov.Projects {
		if p.Events > maxProj {
			maxProj = p.Events
		}
	}
	for i, p := range ov.Projects {
		pct := 0
		if maxProj > 0 {
			pct = int(100 * p.Events / maxProj)
		}
		rep.Projects = append(rep.Projects, email.ReportProject{
			Name: p.Name, Events: p.Events, Unresolved: p.UnresolvedIssues,
			CrashFree: p.CrashFreeSessions, BarPct: pct, Color: paletteColor(i),
		})
	}
	for _, i := range ov.TopIssues {
		rep.TopIssues = append(rep.TopIssues, email.ReportIssue{
			Title: issueTitle(i.Type, i.Value), Level: i.Level, Count: i.Count, URL: s.issueURL(i.ProjectID, i.ID),
		})
	}
	for _, t := range ov.TopTxns {
		rep.TopTxns = append(rep.TopTxns, email.ReportTxn{Transaction: t.Transaction, Op: t.Op, P95Ms: t.P95})
	}
	if s.baseURL != "" {
		rep.ButtonLabel = email.T(locale, "btn_open_dashboard")
		rep.ButtonURL = s.baseURL + "/dashboard"
	}
	return rep
}

func (s *Service) issueURL(projectID, issueID string) string {
	if s.baseURL == "" || projectID == "" || issueID == "" {
		return ""
	}
	return fmt.Sprintf("%s/projects/%s/issues/%s", s.baseURL, projectID, issueID)
}

func issueTitle(typ, val string) string {
	switch {
	case typ != "" && val != "":
		return typ + ": " + val
	case typ != "":
		return typ
	case val != "":
		return val
	}
	return "(no title)"
}

// lastPeriod returns the period key of the last recorded weekly run ("" if none).
func (s *Service) lastPeriod(ctx context.Context) (string, error) {
	var key string
	err := s.db.QueryRowContext(ctx, `SELECT period_key FROM report_runs WHERE kind = ?`, weeklyKind).Scan(&key)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return key, err
}

// recordRun upserts the last-processed period for the weekly report.
func (s *Service) recordRun(ctx context.Context, periodKey string, at time.Time) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO report_runs (kind, period_key, run_at) VALUES (?, ?, ?)
		 ON CONFLICT(kind) DO UPDATE SET period_key = excluded.period_key, run_at = excluded.run_at`,
		weeklyKind, periodKey, at.UnixMilli())
	return err
}

// weekStartOnOrBefore returns local midnight of the most recent `wd` weekday at
// or before t (the start of the week that contains t, given a configurable first
// day of the week).
func weekStartOnOrBefore(t time.Time, wd time.Weekday) time.Time {
	y, m, d := t.Date()
	midnight := time.Date(y, m, d, 0, 0, 0, 0, t.Location())
	delta := (int(midnight.Weekday()) - int(wd) + 7) % 7
	return midnight.AddDate(0, 0, -delta)
}
