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

// Alert describes the issue event worth notifying about.
type Alert struct {
	Kind      string
	ProjectID string
	IssueID   string
	ShortID   int64
	Title     string
	Culprit   string
	Level     string
}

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

// Config wires a Service.
type Config struct {
	Sender      Sender
	BaseURL     string
	Recipients  RecipientFunc
	ProjectName ProjectNameFunc
	Logger      *slog.Logger
}

// Service is the default IssueNotifier: it formats an email and hands it to a Sender.
type Service struct {
	sender      Sender
	baseURL     string
	recipients  RecipientFunc
	projectName ProjectNameFunc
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
		log:         log,
	}
}

// SendPasswordReset emails a single-use reset link built from the base URL. It
// is transactional (one recipient) and best-effort: a delivery failure is logged
// but never propagated. When no SMTP is configured the Sender logs the link,
// which is the intended dev/self-hosted fallback.
func (s *Service) SendPasswordReset(ctx context.Context, email, token string) {
	if s.sender == nil {
		return
	}
	link := s.baseURL + "/reset-password?token=" + url.QueryEscape(token)
	subject := "Reset your password"
	body := "We received a request to reset the password for your account.\r\n\r\n" +
		"Open this link to choose a new password:\r\n" + link + "\r\n\r\n" +
		"This link expires in 1 hour and can be used once. " +
		"If you didn't request a password reset, you can safely ignore this email.\r\n"
	if err := s.sender.Send(ctx, []string{email}, subject, body); err != nil {
		s.log.Warn("password reset email failed", "err", err)
	}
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

	project := a.ProjectID
	if s.projectName != nil {
		if name, err := s.projectName(ctx, a.ProjectID); err == nil && name != "" {
			project = name
		}
	}

	subject, body := s.format(a, project)
	if err := s.sender.Send(ctx, to, subject, body); err != nil {
		s.log.Warn("notify: send failed", "err", err, "issue_id", a.IssueID)
		return
	}
	s.log.Info("notify: issue alert sent", "kind", a.Kind, "issue_id", a.IssueID, "recipients", len(to))
}

// MentionAlert emails the specific users named in `to` that they were mentioned
// in a comment on an issue. Unlike IssueAlert it targets explicit recipients
// (the mentioned users) rather than all project members. Errors are logged.
func (s *Service) MentionAlert(ctx context.Context, to []string, a Alert, byName string) {
	if s.sender == nil || len(to) == 0 {
		return
	}
	project := a.ProjectID
	if s.projectName != nil {
		if name, err := s.projectName(ctx, a.ProjectID); err == nil && name != "" {
			project = name
		}
	}
	title := a.Title
	if title == "" {
		title = "(no title)"
	}
	who := byName
	if who == "" {
		who = "Someone"
	}
	subject := fmt.Sprintf("[%s] %s mentioned you: %s", project, who, title)
	var b strings.Builder
	fmt.Fprintf(&b, "%s mentioned you on an issue in %s\n\n%s\n", who, project, title)
	if a.IssueID != "" && s.baseURL != "" {
		fmt.Fprintf(&b, "\n%s/projects/%s/issues/%s\n", s.baseURL, a.ProjectID, a.IssueID)
	}
	if err := s.sender.Send(ctx, to, subject, b.String()); err != nil {
		s.log.Warn("notify: mention send failed", "err", err, "issue_id", a.IssueID)
		return
	}
	s.log.Info("notify: mention sent", "issue_id", a.IssueID, "recipients", len(to))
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
	project := a.ProjectID
	if s.projectName != nil {
		if name, err := s.projectName(ctx, a.ProjectID); err == nil && name != "" {
			project = name
		}
	}
	name := a.Name
	if name == "" {
		name = a.Slug
	}
	verb := map[string]string{
		KindMonitorMissed:  "Cron missed",
		KindMonitorTimeout: "Cron timed out",
		KindUptimeDown:     "Uptime down",
		KindUptimeUp:       "Uptime recovered",
	}[a.Kind]
	if verb == "" {
		verb = "Monitor alert"
	}
	subject := fmt.Sprintf("[%s] %s: %s", project, verb, name)
	var b strings.Builder
	fmt.Fprintf(&b, "%s in %s\n\n%s\n", verb, project, name)
	if a.Detail != "" {
		fmt.Fprintf(&b, "%s\n", a.Detail)
	}
	if s.baseURL != "" {
		fmt.Fprintf(&b, "\n%s/projects/%s/monitors/%s\n", s.baseURL, a.ProjectID, a.MonitorID)
	}
	if err := s.sender.Send(ctx, to, subject, b.String()); err != nil {
		s.log.Warn("notify: monitor send failed", "err", err, "monitor_id", a.MonitorID)
		return
	}
	s.log.Info("notify: monitor alert sent", "kind", a.Kind, "monitor_id", a.MonitorID, "recipients", len(to))
}

func (s *Service) format(a Alert, project string) (subject, body string) {
	verb := "New issue"
	switch a.Kind {
	case KindRegression:
		verb = "Regression"
	case KindUnmute:
		verb = "Escalating"
	}
	title := a.Title
	if title == "" {
		title = "(no title)"
	}
	subject = fmt.Sprintf("[%s] %s: %s", project, verb, title)

	var b strings.Builder
	fmt.Fprintf(&b, "%s in %s\n\n", verb, project)
	fmt.Fprintf(&b, "%s\n", title)
	if a.Culprit != "" {
		fmt.Fprintf(&b, "Culprit: %s\n", a.Culprit)
	}
	if a.Level != "" {
		fmt.Fprintf(&b, "Level: %s\n", a.Level)
	}
	if s.baseURL != "" {
		fmt.Fprintf(&b, "\n%s/projects/%s/issues/%s\n", s.baseURL, a.ProjectID, a.IssueID)
	}
	return subject, b.String()
}
