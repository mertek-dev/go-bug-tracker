package digest

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"go-bug-tracker/internal/issues"
	"go-bug-tracker/internal/notify"
	"go-bug-tracker/internal/sentry"
)

// JobKind is the queue kind for "digest one error event".
const JobKind = "digest_event"

// jobPayload is what the ingest stage enqueues: the owning project plus the raw
// event JSON. (For Phase 1 the raw event travels inline; large payloads will move
// to the blob store later.)
type jobPayload struct {
	ProjectID string `json:"project_id"`
	Raw       string `json:"raw"`
}

// EncodeJob builds a digest job payload string.
func EncodeJob(projectID, rawEvent string) (string, error) {
	b, err := json.Marshal(jobPayload{ProjectID: projectID, Raw: rawEvent})
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// HandleJob processes one digest job: parse the event, group it, and persist.
// Safe to call from a jobs worker.
func (s *Store) HandleJob(ctx context.Context, payload string) error {
	var p jobPayload
	if err := json.Unmarshal([]byte(payload), &p); err != nil {
		return fmt.Errorf("decode digest job: %w", err)
	}
	raw := p.Raw
	// Resolve minified JS frames to original source before grouping + storage, so
	// the issue groups on (and the UI shows) original frames.
	if s.resolver != nil {
		if resolved, changed, rerr := s.resolver.ResolveEventJSON(ctx, p.ProjectID, []byte(p.Raw)); rerr == nil && changed {
			raw = string(resolved)
		}
	}
	// Stamp the user with a geo location resolved from its IP before scrubbing,
	// so country survives even when the raw IP is later redacted (best-effort).
	if s.geo != nil {
		if enriched, changed, gerr := s.geo.EnrichEventJSON([]byte(raw)); gerr == nil && changed {
			raw = string(enriched)
		}
	}
	// Redact sensitive data before grouping + storage (secrets never persist).
	if s.scrubber != nil {
		if scrubbed, serr := s.scrubber.ScrubEventJSON(ctx, p.ProjectID, []byte(raw)); serr == nil {
			raw = string(scrubbed)
		}
	}
	e, err := sentry.ParseEvent([]byte(raw))
	if err != nil {
		return fmt.Errorf("parse event: %w", err)
	}
	// Inbound filters: drop known-noise events (crawlers/legacy browsers/localhost/
	// denylisted release|message) before grouping + storage. A filter error is
	// non-fatal — keep the event rather than lose it.
	if s.filter != nil {
		if drop, _, ferr := s.filter.ShouldDrop(ctx, p.ProjectID, e); ferr == nil && drop {
			return nil
		}
	}
	// Group under the project's server-side config (fingerprint rules + message
	// parameterization); the Grouper falls back to defaults when unconfigured.
	g := issues.NewGrouper(s.db).Result(ctx, p.ProjectID, e)
	res, err := s.Persist(ctx, PersistInput{
		ProjectID:  p.ProjectID,
		Event:      e,
		Grouping:   g,
		Raw:        raw,
		ReceivedAt: time.Now(),
	})
	if err != nil {
		return err
	}
	// Derive feature-flag change history from this event's flag evaluations
	// (best-effort — never fail the digest over it).
	if s.flags != nil {
		_ = s.flags.ObserveEvent(ctx, p.ProjectID, e.Time().UnixMilli(), []byte(raw))
	}
	s.notify(ctx, p.ProjectID, res, g, e)
	return nil
}

// notify fires a best-effort issue alert when an issue is created or reopened.
func (s *Store) notify(ctx context.Context, projectID string, res Result, g issues.GroupingResult, e *sentry.Event) {
	if s.notifier == nil {
		return
	}
	kind := ""
	switch {
	case res.IssueCreated:
		kind = notify.KindNew
	case res.Regressed:
		kind = notify.KindRegression
	case res.Escalated:
		kind = notify.KindUnmute
	default:
		return
	}
	s.notifier.IssueAlert(ctx, notify.Alert{
		Kind:      kind,
		ProjectID: projectID,
		IssueID:   res.IssueID,
		ShortID:   res.ShortID,
		Title:     issues.Title(g.Type, g.Value),
		Culprit:   g.Transaction,
		Level:     string(e.Level),
	})
}
