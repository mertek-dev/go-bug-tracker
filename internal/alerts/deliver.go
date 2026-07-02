package alerts

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"go-bug-tracker/internal/notify"
	"go-bug-tracker/internal/notify/email"
)

// JobKind is the queue kind for "deliver one alert".
const JobKind = "alert_delivery"

type deliveryJob struct {
	DeliveryID string `json:"delivery_id"`
}

// HandleDelivery processes one delivery job: load the pending delivery + its
// channel, render the channel-specific message, send it, and record the
// outcome. Returning an error reschedules the job (jobs backoff); on the final
// attempt the delivery is marked failed. attempt is 1-based and includes this run.
func (s *Service) HandleDelivery(ctx context.Context, payload string, attempt, maxAttempts int) error {
	var dj deliveryJob
	if err := json.Unmarshal([]byte(payload), &dj); err != nil {
		return fmt.Errorf("decode delivery job: %w", err)
	}

	var projectID, channelID, channelType, evJSON, status string
	err := s.db.QueryRowContext(ctx,
		`SELECT project_id, COALESCE(channel_id,''), channel_type, payload, status
		 FROM alert_deliveries WHERE id = ?`, dj.DeliveryID).
		Scan(&projectID, &channelID, &channelType, &evJSON, &status)
	if errors.Is(err, sql.ErrNoRows) {
		return nil // nothing to deliver (deleted) — treat as done
	}
	if err != nil {
		return err
	}
	if status == StatusSent {
		return nil // idempotent
	}

	var ev Event
	if err := json.Unmarshal([]byte(evJSON), &ev); err != nil {
		return s.markFailed(ctx, dj.DeliveryID, attempt, fmt.Errorf("decode event: %w", err))
	}
	ch, err := s.getChannel(ctx, channelID)
	if err != nil {
		return s.recordResult(ctx, dj.DeliveryID, attempt, maxAttempts, "", fmt.Errorf("channel: %w", err))
	}

	target, sendErr := s.send(ctx, ch, ev)
	return s.recordResult(ctx, dj.DeliveryID, attempt, maxAttempts, target, sendErr)
}

// send dispatches to the right channel renderer and returns the resolved target.
func (s *Service) send(ctx context.Context, ch Channel, ev Event) (string, error) {
	switch ch.Type {
	case ChannelEmail:
		return s.sendEmail(ctx, ch, ev)
	case ChannelWebhook:
		return s.sendWebhook(ctx, ch, ev)
	case ChannelSlack:
		return s.sendSlack(ctx, ch, ev)
	default:
		return "", fmt.Errorf("unknown channel type %q", ch.Type)
	}
}

func (s *Service) sendEmail(ctx context.Context, ch Channel, ev Event) (string, error) {
	if s.sender == nil {
		return "", errors.New("no email sender configured")
	}
	var cfg EmailConfig
	_ = json.Unmarshal(ch.Config, &cfg)
	to, err := s.emailRecipients(ctx, cfg)
	if err != nil {
		return "", err
	}
	target := strings.Join(to, ", ")
	if len(to) == 0 {
		return target, errors.New("no recipients")
	}
	project := s.projectNameOr(ctx, ev.ProjectID)

	// Localize per recipient: group by each recipient's preferred language and
	// render + send once per locale group.
	var localeByEmail map[string]string
	if s.locales != nil {
		if m, err := s.locales(ctx, to); err != nil {
			s.log.Warn("alerts: locale lookup failed; using default", "err", err)
		} else {
			localeByEmail = m
		}
	}
	for locale, group := range email.GroupByLocale(to, localeByEmail) {
		subject := subjectFor(ev, project, locale)
		html, text, err := email.Render(s.notification(ev, project, locale))
		if err != nil {
			return target, err
		}
		if err := s.sender.Send(ctx, group, notify.Message{Subject: subject, HTML: html, Text: text}); err != nil {
			return target, err
		}
	}
	return target, nil
}

// emailRecipients resolves an EmailConfig to a deduped recipient list: explicit
// recipients ∪ all-members (when Members set) ∪ the named members (UserIDs) ∪ the
// members of the named teams (TeamIDs). When the channel targets nothing at all,
// it falls back to all members (the default "Members (email)" behavior).
func (s *Service) emailRecipients(ctx context.Context, cfg EmailConfig) ([]string, error) {
	seen := map[string]struct{}{}
	var to []string
	add := func(emails []string) {
		for _, e := range emails {
			e = strings.TrimSpace(e)
			if e == "" {
				continue
			}
			key := strings.ToLower(e)
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			to = append(to, e)
		}
	}

	targeted := len(cfg.Recipients) > 0 || len(cfg.UserIDs) > 0 || len(cfg.TeamIDs) > 0
	add(cfg.Recipients)
	// All members: when explicitly requested, or when nothing was targeted at all.
	if cfg.Members || !targeted {
		if s.members == nil {
			return nil, errors.New("no member resolver configured")
		}
		all, err := s.members(ctx)
		if err != nil {
			return nil, err
		}
		add(all)
	}
	if len(cfg.UserIDs) > 0 && s.userEmails != nil {
		emails, err := s.userEmails(ctx, cfg.UserIDs)
		if err != nil {
			return nil, err
		}
		add(emails)
	}
	if len(cfg.TeamIDs) > 0 && s.teamEmails != nil {
		emails, err := s.teamEmails(ctx, cfg.TeamIDs)
		if err != nil {
			return nil, err
		}
		add(emails)
	}
	return to, nil
}

func (s *Service) sendWebhook(ctx context.Context, ch Channel, ev Event) (string, error) {
	var cfg WebhookConfig
	if err := json.Unmarshal(ch.Config, &cfg); err != nil {
		return "", fmt.Errorf("bad webhook config: %w", err)
	}
	if cfg.URL == "" {
		return "", errors.New("webhook url not set")
	}
	// SSRF guard: block private/loopback targets unless explicitly allowed.
	if err := s.guard.ValidateURL(ctx, cfg.URL); err != nil {
		return cfg.URL, err
	}
	var body []byte
	var err error
	if cfg.Format == "sentry" {
		body, err = json.Marshal(s.sentryPayload(ev))
	} else {
		body, err = json.Marshal(s.genericPayload(ev))
	}
	if err != nil {
		return cfg.URL, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, cfg.URL, bytes.NewReader(body))
	if err != nil {
		return cfg.URL, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "go-bug-tracker-alerts")
	if cfg.Secret != "" {
		mac := hmac.New(sha256.New, []byte(cfg.Secret))
		mac.Write(body)
		req.Header.Set("X-Alert-Signature", "sha256="+hex.EncodeToString(mac.Sum(nil)))
	}
	resp, err := s.http.Do(req)
	if err != nil {
		return cfg.URL, err
	}
	defer func() {
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
	}()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return cfg.URL, fmt.Errorf("webhook returned %d", resp.StatusCode)
	}
	return cfg.URL, nil
}

// genericPayload is our own stable webhook shape.
func (s *Service) genericPayload(ev Event) map[string]any {
	return map[string]any{
		"trigger":      ev.Trigger,
		"project_id":   ev.ProjectID,
		"environment":  ev.Environment,
		"level":        ev.Level,
		"issue_id":     ev.IssueID,
		"short_id":     ev.ShortID,
		"title":        ev.Title,
		"culprit":      ev.Culprit,
		"monitor_id":   ev.MonitorID,
		"monitor_name": ev.MonitorName,
		"count":        ev.Count,
		"detail":       ev.Detail,
		"url":          s.issueURL(ev),
		"occurred_at":  ev.OccurredAt.UTC().Format(time.RFC3339),
	}
}

// sentryPayload approximates Sentry's issue-alert webhook shape so existing
// Sentry webhook consumers can ingest our alerts.
func (s *Service) sentryPayload(ev Event) map[string]any {
	action := "triggered"
	if ev.Trigger == TriggerNewIssue {
		action = "created"
	}
	return map[string]any{
		"action": action,
		"data": map[string]any{
			"issue": map[string]any{
				"id":      ev.IssueID,
				"shortId": ev.ShortID,
				"title":   ev.Title,
				"culprit": ev.Culprit,
				"level":   ev.Level,
				"web_url": s.issueURL(ev),
				"project": map[string]any{"id": ev.ProjectID},
			},
		},
		"trigger":     ev.Trigger,
		"occurred_at": ev.OccurredAt.UTC().Format(time.RFC3339),
	}
}

// bodyText is the plain-text email body.
// notification maps an alert Event onto the shared email component. The button
// is dropped when no link can be built (e.g. no BASE_URL).
func (s *Service) notification(ev Event, project, locale string) email.Notification {
	n := email.Notification{Locale: locale}
	switch ev.Trigger {
	case TriggerMonitorFail:
		name := ev.MonitorName
		if name == "" {
			name = ev.MonitorSlug
		}
		n.Heading = email.Tf(locale, "fmt_monitor_in", project)
		n.Body = name
		if ev.Detail != "" {
			n.Meta = append(n.Meta, email.MetaRow{Label: email.T(locale, "meta_detail"), Value: ev.Detail})
		}
		n.ButtonLabel = email.T(locale, "btn_view_monitor")
	case TriggerVolumeSpike:
		n.Heading = email.Tf(locale, "fmt_volume_spike_in", project)
		n.Body = ev.Detail
		if ev.Count > 0 {
			n.Meta = append(n.Meta, email.MetaRow{Label: email.T(locale, "meta_events"), Value: fmt.Sprintf("%d", ev.Count)})
		}
		n.ButtonLabel = email.T(locale, "btn_view_project")
	default:
		verb := map[string]string{
			TriggerNewIssue:   email.T(locale, "verb_new_issue"),
			TriggerRegression: email.T(locale, "verb_regression"),
			TriggerUnmute:     email.T(locale, "verb_unmuted"),
		}[ev.Trigger]
		if verb == "" {
			verb = email.T(locale, "verb_alert")
		}
		n.Heading = email.Tf(locale, "fmt_in", verb, project)
		n.Body = titleOr(ev.Title)
		if ev.Environment != "" {
			n.Meta = append(n.Meta, email.MetaRow{Label: email.T(locale, "meta_environment"), Value: ev.Environment})
		}
		if ev.Culprit != "" {
			n.Meta = append(n.Meta, email.MetaRow{Label: email.T(locale, "meta_culprit"), Value: ev.Culprit})
		}
		if ev.Level != "" {
			n.Meta = append(n.Meta, email.MetaRow{Label: email.T(locale, "meta_level"), Value: ev.Level})
		}
		if u := userDisplay(ev); u != "" {
			n.Meta = append(n.Meta, email.MetaRow{Label: email.T(locale, "meta_user"), Value: u})
		}
		if !ev.OccurredAt.IsZero() {
			n.Meta = append(n.Meta, email.MetaRow{Label: email.T(locale, "meta_when"), Value: ev.OccurredAt.UTC().Format("2006-01-02 15:04 MST")})
		}
		// Exception detail + tags (Sentry-style).
		n.ExceptionType = ev.ExcType
		n.ExceptionValue = ev.ExcValue
		for _, f := range ev.Frames {
			n.Frames = append(n.Frames, email.Frame{Function: f.Function, Location: frameLocation(f), InApp: f.InApp})
		}
		for _, t := range ev.Tags {
			n.Tags = append(n.Tags, email.MetaRow{Label: t.Key, Value: t.Value})
		}
		n.ButtonLabel = email.T(locale, "btn_view_issue")
	}
	n.Preheader = n.Heading
	if url := s.issueURL(ev); url != "" {
		n.ButtonURL = url
	} else {
		n.ButtonLabel = ""
	}
	return n
}

// userDisplay picks the most identifying user field for the email meta row.
func userDisplay(ev Event) string {
	switch {
	case ev.UserEmail != "":
		return ev.UserEmail
	case ev.UserName != "":
		return ev.UserName
	case ev.UserID != "":
		return ev.UserID
	}
	return ""
}

// frameLocation formats a frame's source location as "file:line" (or just the
// file when there's no line number).
func frameLocation(f EventFrame) string {
	if f.File == "" {
		return ""
	}
	if f.Line > 0 {
		return fmt.Sprintf("%s:%d", f.File, f.Line)
	}
	return f.File
}

// recordResult updates the delivery row after a send attempt.
func (s *Service) recordResult(ctx context.Context, id string, attempt, maxAttempts int, target string, sendErr error) error {
	if sendErr == nil {
		_, err := s.db.ExecContext(ctx,
			`UPDATE alert_deliveries SET status = 'sent', delivered_at = ?, attempts = ?, target = ?, error = ''
			 WHERE id = ?`, time.Now().UnixMilli(), attempt, target, id)
		if err != nil {
			return err
		}
		s.log.Info("alerts: delivered", "delivery", id, "target", target)
		return nil
	}
	// failure: mark failed only once retries are exhausted, else keep pending.
	status := StatusPending
	if attempt >= maxAttempts {
		status = StatusFailed
	}
	_, _ = s.db.ExecContext(ctx,
		`UPDATE alert_deliveries SET status = ?, attempts = ?, target = ?, error = ? WHERE id = ?`,
		status, attempt, target, sendErr.Error(), id)
	return sendErr // reschedule via jobs backoff (until exhausted)
}

// TestChannel sends a sample alert through a channel synchronously and returns
// the send error (nil = delivered). Used by the "test channel" settings action.
func (s *Service) TestChannel(ctx context.Context, channelID string) error {
	ch, err := s.getChannel(ctx, channelID)
	if err != nil {
		return err
	}
	ev := Event{
		Trigger:    TriggerNewIssue,
		ProjectID:  ch.ProjectID,
		Level:      "error",
		Title:      "Test alert from Go Bug Tracker",
		Culprit:    "alerts.TestChannel",
		Detail:     "This is a test delivery to verify the channel works.",
		DedupKey:   "test",
		OccurredAt: time.Now(),
	}
	_, err = s.send(ctx, ch, ev)
	return err
}

func (s *Service) markFailed(ctx context.Context, id string, attempt int, cause error) error {
	_, _ = s.db.ExecContext(ctx,
		`UPDATE alert_deliveries SET status = 'failed', attempts = ?, error = ? WHERE id = ?`,
		attempt, cause.Error(), id)
	return nil // unrenderable payload won't get better on retry — don't reschedule
}
