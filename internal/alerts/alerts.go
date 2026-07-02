// Package alerts is the Phase 11 alerting engine. It matches alertable events
// against per-project rules, fans each match out to the rule's channels
// (email / webhook / slack), rate-limits per dedup key to avoid storms, and
// records every fan-out as a durable Delivery processed by a retrying jobs
// worker. It implements notify.IssueNotifier + notify.MonitorNotifier so the
// digest and monitor schedulers dispatch into it unchanged.
package alerts

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"

	"go-bug-tracker/internal/ids"
	"go-bug-tracker/internal/netguard"
	"go-bug-tracker/internal/notify"
	"go-bug-tracker/internal/notify/email"
)

// Enqueuer is the durable-job seam (satisfied by *jobs.Queue).
type Enqueuer interface {
	Enqueue(ctx context.Context, kind, payload string, runAt time.Time) (string, error)
}

// RecipientFunc resolves the org member emails (the email channel's "members" target).
type RecipientFunc func(ctx context.Context) ([]string, error)

// EmailsByIDsFunc resolves emails for a set of user ids (for member-targeted
// channels) or, when passed team ids, the emails of those teams' members.
type EmailsByIDsFunc func(ctx context.Context, ids []string) ([]string, error)

// ProjectNameFunc resolves a project's display name for message subjects.
type ProjectNameFunc func(ctx context.Context, projectID string) (string, error)

// LocaleFunc resolves the preferred email locale for a set of recipient emails
// (lowercased email → locale). Missing entries fall back to the default. Nil →
// every recipient gets the default locale.
type LocaleFunc func(ctx context.Context, emails []string) (map[string]string, error)

// Config wires a Service.
type Config struct {
	DB      *sql.DB
	Queue   Enqueuer
	Sender  notify.Sender
	BaseURL string
	Members RecipientFunc
	// UserEmails resolves emails for explicit member ids; TeamEmails resolves the
	// emails of the members of the given teams. Both optional (nil → skipped).
	UserEmails         EmailsByIDsFunc
	TeamEmails         EmailsByIDsFunc
	ProjectName        ProjectNameFunc
	Locales            LocaleFunc
	SlackClientID      string
	SlackClientSecret  string
	SlackSigningSecret string
	// WebhookAllowPrivate lifts the SSRF guard so webhook channels may POST to
	// private/loopback targets (off by default).
	WebhookAllowPrivate bool
	Logger              *slog.Logger
}

// Service is the alerting engine.
type Service struct {
	db          *sql.DB
	queue       Enqueuer
	sender      notify.Sender
	baseURL     string
	members     RecipientFunc
	userEmails  EmailsByIDsFunc
	teamEmails  EmailsByIDsFunc
	projectName ProjectNameFunc
	locales     LocaleFunc
	slackID     string
	slackSecret string
	slackSign   string
	guard       *netguard.Guard
	http        *http.Client
	log         *slog.Logger
}

// NewService builds the engine.
func NewService(cfg Config) *Service {
	log := cfg.Logger
	if log == nil {
		log = slog.Default()
	}
	guard := netguard.New(cfg.WebhookAllowPrivate)
	return &Service{
		db:          cfg.DB,
		queue:       cfg.Queue,
		sender:      cfg.Sender,
		baseURL:     strings.TrimRight(cfg.BaseURL, "/"),
		members:     cfg.Members,
		userEmails:  cfg.UserEmails,
		teamEmails:  cfg.TeamEmails,
		projectName: cfg.ProjectName,
		locales:     cfg.Locales,
		slackID:     cfg.SlackClientID,
		slackSecret: cfg.SlackClientSecret,
		slackSign:   cfg.SlackSigningSecret,
		guard:       guard,
		http: &http.Client{
			Timeout:   15 * time.Second,
			Transport: &http.Transport{DialContext: (&net.Dialer{Timeout: 10 * time.Second, Control: guard.Control}).DialContext},
		},
		log: log,
	}
}

// Event is a normalized alertable occurrence dispatched through the rules.
type Event struct {
	Trigger     string `json:"trigger"`
	ProjectID   string `json:"project_id"`
	Environment string `json:"environment,omitempty"`
	Level       string `json:"level,omitempty"`

	IssueID string `json:"issue_id,omitempty"`
	ShortID int64  `json:"short_id,omitempty"`
	Title   string `json:"title,omitempty"`
	Culprit string `json:"culprit,omitempty"`

	MonitorID   string `json:"monitor_id,omitempty"`
	MonitorName string `json:"monitor_name,omitempty"`
	MonitorSlug string `json:"monitor_slug,omitempty"`

	Count  int64  `json:"count,omitempty"`  // volume_spike: events in window
	Detail string `json:"detail,omitempty"` // human reason (monitor/volume)

	// Event snapshot for richer issue-alert emails (all optional).
	EventID   string       `json:"event_id,omitempty"`
	ExcType   string       `json:"exc_type,omitempty"`
	ExcValue  string       `json:"exc_value,omitempty"`
	Frames    []EventFrame `json:"frames,omitempty"`
	Tags      []EventTag   `json:"tags,omitempty"`
	UserID    string       `json:"user_id,omitempty"`
	UserEmail string       `json:"user_email,omitempty"`
	UserName  string       `json:"user_name,omitempty"`

	DedupKey   string    `json:"-"`
	OccurredAt time.Time `json:"occurred_at"`
}

// EventFrame is one stack frame carried on an Event for alert emails.
type EventFrame struct {
	Function string `json:"function,omitempty"`
	File     string `json:"file,omitempty"`
	Line     int    `json:"line,omitempty"`
	InApp    bool   `json:"in_app,omitempty"`
}

// EventTag is one event tag carried on an Event for alert emails.
type EventTag struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// IssueAlert (notify.IssueNotifier) maps a digest issue alert to an Event.
func (s *Service) IssueAlert(ctx context.Context, a notify.Alert) {
	trigger := map[string]string{
		notify.KindNew:        TriggerNewIssue,
		notify.KindRegression: TriggerRegression,
		notify.KindUnmute:     TriggerUnmute,
	}[a.Kind]
	if trigger == "" {
		return
	}
	when := a.When
	if when.IsZero() {
		when = time.Now()
	}
	frames := make([]EventFrame, 0, len(a.Frames))
	for _, f := range a.Frames {
		frames = append(frames, EventFrame{Function: f.Function, File: f.File, Line: f.Line, InApp: f.InApp})
	}
	tags := make([]EventTag, 0, len(a.Tags))
	for _, t := range a.Tags {
		tags = append(tags, EventTag{Key: t.Key, Value: t.Value})
	}
	s.Dispatch(ctx, Event{
		Trigger: trigger, ProjectID: a.ProjectID, Level: a.Level, Environment: a.Environment,
		IssueID: a.IssueID, ShortID: a.ShortID, Title: a.Title, Culprit: a.Culprit,
		EventID: a.EventID, ExcType: a.ExcType, ExcValue: a.ExcValue, Frames: frames, Tags: tags,
		UserID: a.UserID, UserEmail: a.UserEmail, UserName: a.UserName,
		DedupKey: a.IssueID, OccurredAt: when,
	})
}

// MonitorAlert (notify.MonitorNotifier) maps a monitor state change to an Event.
func (s *Service) MonitorAlert(ctx context.Context, a notify.MonitorAlert) {
	s.Dispatch(ctx, Event{
		Trigger: TriggerMonitorFail, ProjectID: a.ProjectID,
		MonitorID: a.MonitorID, MonitorName: a.Name, MonitorSlug: a.Slug,
		Detail:   monitorVerb(a.Kind) + ": " + a.Detail,
		DedupKey: a.MonitorID + ":" + a.Kind, OccurredAt: time.Now(),
	})
}

func monitorVerb(kind string) string {
	switch kind {
	case notify.KindMonitorMissed:
		return "Cron missed"
	case notify.KindMonitorTimeout:
		return "Cron timed out"
	case notify.KindUptimeDown:
		return "Uptime down"
	case notify.KindUptimeUp:
		return "Uptime recovered"
	default:
		return "Monitor alert"
	}
}

// Dispatch matches the event against the project's enabled rules and enqueues a
// delivery per (matching rule, channel) that isn't rate-limited. Best-effort:
// errors are logged, never propagated (a flaky channel can't wedge the caller).
func (s *Service) Dispatch(ctx context.Context, ev Event) {
	if ev.DedupKey == "" {
		ev.DedupKey = ev.IssueID + ev.MonitorID
	}
	if ev.OccurredAt.IsZero() {
		ev.OccurredAt = time.Now()
	}
	rules, err := s.rulesFor(ctx, ev.ProjectID, ev.Trigger)
	if err != nil {
		s.log.Warn("alerts: load rules failed", "err", err, "project", ev.ProjectID)
		return
	}
	for _, r := range rules {
		if !ruleMatches(r, ev) {
			continue
		}
		for _, chID := range r.ChannelIDs {
			ch, err := s.getChannel(ctx, chID)
			if err != nil || !ch.Enabled {
				continue
			}
			if s.rateLimited(ctx, r, chID, ev.DedupKey) {
				continue
			}
			if err := s.enqueueDelivery(ctx, r, ch, ev); err != nil {
				s.log.Warn("alerts: enqueue delivery failed", "err", err, "rule", r.ID, "channel", chID)
			}
		}
	}
}

// ruleMatches applies a rule's environment + min-level conditions to an event.
// (volume_spike thresholds are enforced by the volume scheduler before dispatch.)
func ruleMatches(r Rule, ev Event) bool {
	if r.Environment != "" && !strings.EqualFold(r.Environment, ev.Environment) {
		return false
	}
	if r.MinLevel != "" && ev.Level != "" && severityRank(ev.Level) < severityRank(r.MinLevel) {
		return false
	}
	return true
}

// rateLimited reports whether a non-failed delivery for the same (rule, channel,
// dedup key) already exists within the rule's rate-limit window.
func (s *Service) rateLimited(ctx context.Context, r Rule, channelID, dedupKey string) bool {
	if r.RateLimitMinutes <= 0 {
		return false
	}
	since := time.Now().Add(-time.Duration(r.RateLimitMinutes) * time.Minute).UnixMilli()
	var one int
	err := s.db.QueryRowContext(ctx,
		`SELECT 1 FROM alert_deliveries
		 WHERE rule_id = ? AND channel_id = ? AND dedup_key = ? AND status <> 'failed' AND created_at >= ?
		 LIMIT 1`, r.ID, channelID, dedupKey, since).Scan(&one)
	return err == nil
}

// enqueueDelivery writes a pending Delivery row and enqueues its job.
func (s *Service) enqueueDelivery(ctx context.Context, r Rule, ch Channel, ev Event) error {
	payload, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	id := ids.New()
	// Stored for the deliveries list; the sent email's subject is localized
	// per-recipient at send time.
	subject := subjectFor(ev, s.projectNameOr(ctx, ev.ProjectID), email.DefaultLocale)
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO alert_deliveries
			(id, project_id, rule_id, channel_id, channel_type, trigger, dedup_key, target, subject, payload, status, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, '', ?, ?, 'pending', ?)`,
		id, ev.ProjectID, r.ID, ch.ID, ch.Type, ev.Trigger, ev.DedupKey, subject, string(payload), time.Now().UnixMilli()); err != nil {
		return err
	}
	jobPayload, err := json.Marshal(deliveryJob{DeliveryID: id})
	if err != nil {
		return err
	}
	_, err = s.queue.Enqueue(ctx, JobKind, string(jobPayload), time.Now())
	return err
}

func (s *Service) projectNameOr(ctx context.Context, projectID string) string {
	if s.projectName != nil {
		if name, err := s.projectName(ctx, projectID); err == nil && name != "" {
			return name
		}
	}
	return projectID
}

func subjectFor(ev Event, project, locale string) string {
	switch ev.Trigger {
	case TriggerNewIssue:
		return fmt.Sprintf("[%s] %s: %s", project, email.T(locale, "verb_new_issue"), titleOr(ev.Title))
	case TriggerRegression:
		return fmt.Sprintf("[%s] %s: %s", project, email.T(locale, "verb_regression"), titleOr(ev.Title))
	case TriggerUnmute:
		return fmt.Sprintf("[%s] %s: %s", project, email.T(locale, "verb_unmuted"), titleOr(ev.Title))
	case TriggerVolumeSpike:
		return fmt.Sprintf("[%s] %s: %d %s", project, email.T(locale, "verb_volume_spike"), ev.Count, email.T(locale, "meta_events"))
	case TriggerMonitorFail:
		name := ev.MonitorName
		if name == "" {
			name = ev.MonitorSlug
		}
		return fmt.Sprintf("[%s] %s: %s", project, email.T(locale, "verb_monitor"), name)
	default:
		return fmt.Sprintf("[%s] %s", project, email.T(locale, "verb_alert"))
	}
}

func titleOr(t string) string {
	if t == "" {
		return "(no title)"
	}
	return t
}

func (s *Service) issueURL(ev Event) string {
	if s.baseURL == "" {
		return ""
	}
	switch ev.Trigger {
	case TriggerMonitorFail:
		return fmt.Sprintf("%s/projects/%s/monitors/%s", s.baseURL, ev.ProjectID, ev.MonitorID)
	case TriggerVolumeSpike:
		return fmt.Sprintf("%s/projects/%s", s.baseURL, ev.ProjectID)
	default:
		if ev.IssueID == "" {
			return ""
		}
		return fmt.Sprintf("%s/projects/%s/issues/%s", s.baseURL, ev.ProjectID, ev.IssueID)
	}
}
