// Package notify sends notifications when the digest stage creates or reopens an
// issue. It is a deliberately small precursor to the Phase 10 alerting engine:
// one channel (email), no rules, best-effort delivery (failures are logged, never
// propagated, so a flaky mail server can't wedge the digest worker).
package notify

import (
	"context"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"time"

	"go-bug-tracker/internal/notify/email"
)

// Kind discriminates the alert reason.
const (
	KindNew        = "new"        // a brand-new issue
	KindRegression = "regression" // a resolved issue reopened by a fresh event
	KindUnmute     = "unmute"     // an archived issue auto-reopened (escalation / condition met)

	KindMonitorMissed  = "monitor_missed"   // a cron monitor didn't check in on time
	KindMonitorTimeout = "monitor_timeout"  // an in-progress check-in exceeded max_runtime
	KindUptimeDown     = "uptime_down"      // an uptime check started failing
	KindUptimeUp       = "uptime_recovered" // an uptime check recovered
)

// Alert describes the issue event worth notifying about. The trailing fields
// carry a snapshot of the triggering event so alert emails can show the
// exception, a few key stack frames, tags and the affected user — best-effort;
// all are optional and omitted from the message when empty.
type Alert struct {
	Kind      string
	ProjectID string
	IssueID   string
	ShortID   int64
	Title     string
	Culprit   string
	Level     string

	// Event snapshot (optional).
	Environment string
	EventID     string
	When        time.Time
	ExcType     string  // exception type, e.g. "KeyError"
	ExcValue    string  // exception message
	Frames      []Frame // crashing frame first (most-recent call first)
	Tags        []Tag   // sorted key/value tags
	UserID      string
	UserEmail   string
	UserName    string
}

// Frame is a single stack frame carried on an Alert (already trimmed/ordered).
type Frame struct {
	Function string
	File     string // filename (or module) — best available
	Line     int
	InApp    bool
}

// Tag is one event tag carried on an Alert.
type Tag struct{ Key, Value string }

// IssueNotifier is the seam the digest stage depends on.
type IssueNotifier interface {
	IssueAlert(ctx context.Context, a Alert)
}

// MonitorAlert describes a monitor state change worth notifying about.
type MonitorAlert struct {
	Kind      string
	ProjectID string
	MonitorID string
	Name      string
	Slug      string
	Detail    string // human-readable reason, e.g. "no check-in since 14:00 (0 * * * *)"
}

// MonitorNotifier is the seam the monitor scheduler depends on.
type MonitorNotifier interface {
	MonitorAlert(ctx context.Context, a MonitorAlert)
}

// RecipientFunc resolves the addresses to notify (e.g. all active users).
type RecipientFunc func(ctx context.Context) ([]string, error)

// ProjectNameFunc resolves a project's display name for the message subject.
type ProjectNameFunc func(ctx context.Context, projectID string) (string, error)

// LocaleFunc resolves the preferred email locale for a set of recipient emails
// (lowercased email → locale). Nil → every recipient gets the default locale.
type LocaleFunc func(ctx context.Context, emails []string) (map[string]string, error)

// Config wires a Service.
type Config struct {
	Sender      Sender
	BaseURL     string
	Recipients  RecipientFunc
	ProjectName ProjectNameFunc
	Locales     LocaleFunc
	Logger      *slog.Logger
}

// Service is the default IssueNotifier: it formats an email and hands it to a Sender.
type Service struct {
	sender      Sender
	baseURL     string
	recipients  RecipientFunc
	projectName ProjectNameFunc
	locales     LocaleFunc
	log         *slog.Logger
}

// NewService builds the notification service.
func NewService(cfg Config) *Service {
	log := cfg.Logger
	if log == nil {
		log = slog.Default()
	}
	return &Service{
		sender:      cfg.Sender,
		baseURL:     strings.TrimRight(cfg.BaseURL, "/"),
		recipients:  cfg.Recipients,
		projectName: cfg.ProjectName,
		locales:     cfg.Locales,
		log:         log,
	}
}

// SendPasswordReset emails a single-use reset link built from the base URL. It
// is transactional (one recipient) and best-effort: a delivery failure is logged
// but never propagated. When no SMTP is configured the Sender logs the link,
// which is the intended dev/self-hosted fallback.
func (s *Service) SendPasswordReset(ctx context.Context, addr, token, locale string) {
	if s.sender == nil {
		return
	}
	link := s.baseURL + "/reset-password?token=" + url.QueryEscape(token)
	s.send(ctx, []string{addr}, email.T(locale, "pwreset_subject"), "password reset", email.Notification{
		Locale:      locale,
		Preheader:   email.T(locale, "pwreset_preheader"),
		Heading:     email.T(locale, "pwreset_heading"),
		Body:        email.T(locale, "pwreset_body"),
		ButtonLabel: email.T(locale, "btn_reset_password"),
		ButtonURL:   link,
		Footnote:    email.T(locale, "pwreset_footnote"),
	})
}

// send renders a notification to HTML + text and dispatches it. All failures are
// logged, never propagated (best-effort delivery).
func (s *Service) send(ctx context.Context, to []string, subject, what string, n email.Notification) {
	html, text, err := email.Render(n)
	if err != nil {
		s.log.Warn("notify: render failed", "err", err, "what", what)
		return
	}
	if err := s.sender.Send(ctx, to, Message{Subject: subject, HTML: html, Text: text}); err != nil {
		s.log.Warn("notify: send failed", "err", err, "what", what)
		return
	}
	s.log.Info("notify: email sent", "what", what, "recipients", len(to))
}

// projectDisplay resolves a project's name for subjects/headings, falling back
// to the id when unknown.
func (s *Service) projectDisplay(ctx context.Context, projectID string) string {
	if s.projectName != nil {
		if name, err := s.projectName(ctx, projectID); err == nil && name != "" {
			return name
		}
	}
	return projectID
}

func titleOr(t string) string {
	if strings.TrimSpace(t) == "" {
		return "(no title)"
	}
	return t
}

// IssueAlert formats and sends the notification. All errors are logged, not returned.
func (s *Service) IssueAlert(ctx context.Context, a Alert) {
	if s.sender == nil || s.recipients == nil {
		return
	}
	to, err := s.recipients(ctx)
	if err != nil {
		s.log.Warn("notify: resolve recipients failed", "err", err)
		return
	}
	if len(to) == 0 {
		return
	}

	project := s.projectDisplay(ctx, a.ProjectID)
	verb := issueVerb(a.Kind)
	title := titleOr(a.Title)
	n := email.Notification{
		Preheader: verb + " in " + project,
		Heading:   verb + " in " + project,
		Body:      title,
	}
	if a.Culprit != "" {
		n.Meta = append(n.Meta, email.MetaRow{Label: "Culprit", Value: a.Culprit})
	}
	if a.Level != "" {
		n.Meta = append(n.Meta, email.MetaRow{Label: "Level", Value: a.Level})
	}
	if a.IssueID != "" && s.baseURL != "" {
		n.ButtonLabel = "View issue"
		n.ButtonURL = fmt.Sprintf("%s/projects/%s/issues/%s", s.baseURL, a.ProjectID, a.IssueID)
	}
	s.send(ctx, to, fmt.Sprintf("[%s] %s: %s", project, verb, title), "issue alert", n)
}

func issueVerb(kind string) string {
	switch kind {
	case KindRegression:
		return "Regression"
	case KindUnmute:
		return "Escalating"
	}
	return "New issue"
}

// MentionAlert emails the specific users named in `to` that they were mentioned
// in a comment on an issue. Unlike IssueAlert it targets explicit recipients
// (the mentioned users) rather than all project members. Errors are logged.
func (s *Service) MentionAlert(ctx context.Context, to []string, a Alert, byName string) {
	if s.sender == nil || len(to) == 0 {
		return
	}
	project := s.projectDisplay(ctx, a.ProjectID)
	title := titleOr(a.Title)
	var localeByEmail map[string]string
	if s.locales != nil {
		localeByEmail, _ = s.locales(ctx, to)
	}
	for locale, group := range email.GroupByLocale(to, localeByEmail) {
		who := byName
		if who == "" {
			who = email.T(locale, "mention_someone")
		}
		n := email.Notification{
			Locale:    locale,
			Preheader: email.Tf(locale, "fmt_mention_pre", who, project),
			Heading:   email.Tf(locale, "fmt_mention_heading", who),
			Body:      title,
			Meta:      []email.MetaRow{{Label: email.T(locale, "meta_project"), Value: project}},
		}
		if a.IssueID != "" && s.baseURL != "" {
			n.ButtonLabel = email.T(locale, "btn_view_issue")
			n.ButtonURL = fmt.Sprintf("%s/projects/%s/issues/%s", s.baseURL, a.ProjectID, a.IssueID)
		}
		s.send(ctx, group, "["+project+"] "+email.Tf(locale, "fmt_mention_subject", who, title), "mention", n)
	}
}

// MonitorAlert formats and sends a monitor notification. Errors are logged, not returned.
func (s *Service) MonitorAlert(ctx context.Context, a MonitorAlert) {
	if s.sender == nil || s.recipients == nil {
		return
	}
	to, err := s.recipients(ctx)
	if err != nil {
		s.log.Warn("notify: resolve recipients failed", "err", err)
		return
	}
	if len(to) == 0 {
		return
	}
	project := s.projectDisplay(ctx, a.ProjectID)
	name := a.Name
	if name == "" {
		name = a.Slug
	}
	verb := monitorVerb(a.Kind)
	n := email.Notification{
		Preheader: verb + " in " + project,
		Heading:   verb + " in " + project,
		Body:      name,
	}
	if a.Detail != "" {
		n.Meta = append(n.Meta, email.MetaRow{Label: "Detail", Value: a.Detail})
	}
	if s.baseURL != "" {
		n.ButtonLabel = "View monitor"
		n.ButtonURL = fmt.Sprintf("%s/projects/%s/monitors/%s", s.baseURL, a.ProjectID, a.MonitorID)
	}
	s.send(ctx, to, fmt.Sprintf("[%s] %s: %s", project, verb, name), "monitor alert", n)
}

func monitorVerb(kind string) string {
	if v := map[string]string{
		KindMonitorMissed:  "Cron missed",
		KindMonitorTimeout: "Cron timed out",
		KindUptimeDown:     "Uptime down",
		KindUptimeUp:       "Uptime recovered",
	}[kind]; v != "" {
		return v
	}
	return "Monitor alert"
}
