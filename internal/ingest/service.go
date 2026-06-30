package ingest

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"time"

	"go-bug-tracker/internal/digest"
	"go-bug-tracker/internal/ingeststats"
	"go-bug-tracker/internal/monitors"
	"go-bug-tracker/internal/perf"
	"go-bug-tracker/internal/profiles"
	"go-bug-tracker/internal/quota"
)

// Domain errors; the transport layer maps these to HTTP status codes.
var (
	ErrUnauthorized    = errors.New("invalid project or sentry_key")
	ErrPayloadTooLarge = errors.New("payload too large")
	ErrBadRequest      = errors.New("malformed request")
)

// QuotaError signals the project/install is over quota. The transport layer maps
// it to 429 with the Sentry rate-limit headers.
type QuotaError struct {
	RetryAfter int    // seconds
	Header     string // X-Sentry-Rate-Limits value
}

func (e *QuotaError) Error() string { return "quota exceeded" }

// ProjectResolver authenticates an inbound event by (project_number, sentry_key),
// returning the internal project id.
type ProjectResolver interface {
	ResolveForIngest(ctx context.Context, projectNumber int64, sentryKey string) (string, error)
}

// Enqueuer schedules a background job (satisfied by jobs.Queue).
type Enqueuer interface {
	Enqueue(ctx context.Context, kind, payload string, runAt time.Time) (string, error)
}

// AttachmentSaver stores an event attachment (satisfied by attachments.Store).
// Optional; nil disables attachment ingestion.
type AttachmentSaver interface {
	Save(ctx context.Context, projectID, eventID, name, contentType, attachmentType string, data []byte) error
}

// FeedbackSaver stores user feedback (satisfied by feedback.Store). Optional;
// nil disables the user-feedback endpoint.
type FeedbackSaver interface {
	Save(ctx context.Context, projectID, eventID, name, email, comments string) error
}

// pendingAttachment buffers one attachment item until the project is resolved.
type pendingAttachment struct {
	name           string
	contentType    string
	attachmentType string
	data           []byte
}

// QuotaChecker enforces ingestion limits (satisfied by quota.Service).
type QuotaChecker interface {
	Allow(ctx context.Context, projectID string, n int) (quota.Decision, error)
}

// StatsRecorder records ingest outcomes (satisfied by ingeststats.Recorder).
type StatsRecorder interface {
	Record(ctx context.Context, projectID, outcome string, n int) error
}

// SessionRecorder rolls up release-health sessions (satisfied by
// sessions.Recorder). Aggregation is a light UPSERT, so it runs inline.
type SessionRecorder interface {
	RecordSession(ctx context.Context, projectID string, payload []byte) error
	RecordSessions(ctx context.Context, projectID string, payload []byte) error
}

// Config configures the ingest Service.
type Config struct {
	Projects         ProjectResolver
	Queue            Enqueuer
	Quota            QuotaChecker    // optional; nil disables quota enforcement
	Stats            StatsRecorder   // optional; nil disables outcome accounting
	Sessions         SessionRecorder // optional; nil disables release-health rollups
	Attachments      AttachmentSaver // optional; nil disables attachment ingestion
	Feedback         FeedbackSaver   // optional; nil disables the user-feedback endpoint
	MaxEventBytes    int64
	MaxProfileBytes  int64 // per-item cap for profile items (larger than events)
	MaxEnvelopeBytes int64
}

// Service implements the Sentry-compatible intake. It authenticates, enforces
// quota, decodes, parses, and enqueues a digest job per event — doing no
// grouping/storage itself.
type Service struct {
	projects         ProjectResolver
	queue            Enqueuer
	quota            QuotaChecker
	stats            StatsRecorder
	sessions         SessionRecorder
	attachments      AttachmentSaver
	feedback         FeedbackSaver
	maxEventBytes    int64
	maxProfileBytes  int64
	maxEnvelopeBytes int64
}

func NewService(cfg Config) *Service {
	return &Service{
		projects:         cfg.Projects,
		queue:            cfg.Queue,
		quota:            cfg.Quota,
		stats:            cfg.Stats,
		sessions:         cfg.Sessions,
		attachments:      cfg.Attachments,
		feedback:         cfg.Feedback,
		maxEventBytes:    cfg.MaxEventBytes,
		maxProfileBytes:  cfg.MaxProfileBytes,
		maxEnvelopeBytes: cfg.MaxEnvelopeBytes,
	}
}

// maxItemBytes is the per-item cap handed to the envelope parser: large enough
// for profiles, while the event guard stays tight (enforced per-item below).
func (s *Service) maxItemBytes() int64 {
	if s.maxProfileBytes > s.maxEventBytes {
		return s.maxProfileBytes
	}
	return s.maxEventBytes
}

// Envelope handles POST /api/{project_number}/envelope/. Returns the envelope's
// event id on success.
func (s *Service) Envelope(ctx context.Context, projectNumber int64, authHeader, querySentryKey, contentEncoding string, body io.Reader) (string, error) {
	// Authenticate from header/query up front when possible.
	projectID := ""
	if key := ResolveSentryKey(authHeader, querySentryKey, ""); key != "" {
		id, err := s.projects.ResolveForIngest(ctx, projectNumber, key)
		if err != nil {
			return "", ErrUnauthorized
		}
		projectID = id
	}

	decoded, err := DecodeContentEncoding(contentEncoding, body)
	if err != nil {
		return "", ErrBadRequest
	}
	limited := LimitReader(decoded, s.maxEnvelopeBytes)

	var events [][]byte
	var transactions [][]byte
	var profileItems [][]byte
	var checkInItems [][]byte
	var sessionItems, sessionAggItems [][]byte
	var attachmentItems []pendingAttachment
	clientDiscarded := 0
	header, err := ParseEnvelope(limited, s.maxItemBytes(), func(h ItemHeader, p []byte) error {
		switch h.Type {
		case "event":
			// Events keep the tight per-item cap even though the parser allows
			// larger profile items.
			if int64(len(p)) > s.maxEventBytes {
				return ErrItemTooLarge
			}
			events = append(events, append([]byte(nil), p...))
		case "transaction":
			transactions = append(transactions, append([]byte(nil), p...))
		case "profile":
			profileItems = append(profileItems, append([]byte(nil), p...))
		case "check_in":
			checkInItems = append(checkInItems, append([]byte(nil), p...))
		case "session":
			sessionItems = append(sessionItems, append([]byte(nil), p...))
		case "sessions":
			sessionAggItems = append(sessionAggItems, append([]byte(nil), p...))
		case "client_report":
			clientDiscarded += countDiscarded(p)
		case "attachment":
			if s.attachments != nil {
				attachmentItems = append(attachmentItems, pendingAttachment{
					name: h.Filename, contentType: h.ContentType,
					attachmentType: h.AttachmentType, data: append([]byte(nil), p...),
				})
			}
		}
		return nil
	})
	if err != nil {
		if errors.Is(err, ErrItemTooLarge) || errors.Is(err, ErrBodyTooLarge) {
			return "", ErrPayloadTooLarge
		}
		return "", ErrBadRequest
	}

	// Fall back to the envelope DSN for the key if header/query had none.
	if projectID == "" {
		key := ResolveSentryKey("", "", header.DSN)
		if key == "" {
			return "", ErrUnauthorized
		}
		id, err := s.projects.ResolveForIngest(ctx, projectNumber, key)
		if err != nil {
			return "", ErrUnauthorized
		}
		projectID = id
	}

	s.record(ctx, projectID, ingeststats.OutcomeClientDiscarded, clientDiscarded)
	s.recordSessions(ctx, projectID, sessionItems, sessionAggItems)

	// Attachments belong to the envelope's event_id; store them best-effort (a
	// failure must not drop the event).
	if len(attachmentItems) > 0 && header.EventID != "" {
		for _, a := range attachmentItems {
			_ = s.attachments.Save(ctx, projectID, header.EventID, a.name, a.contentType, a.attachmentType, a.data)
		}
	}

	// Transactions are a separate data category: sampled by the SDK, stored in
	// full, no server-side resampling and no error-quota consumption.
	for _, raw := range transactions {
		if err := s.enqueueTransaction(ctx, projectID, raw); err != nil {
			return "", err
		}
	}

	// Profiles are likewise SDK-sampled and stored in full; they don't consume
	// the event quota.
	for _, raw := range profileItems {
		if err := s.enqueueProfile(ctx, projectID, raw); err != nil {
			return "", err
		}
	}

	// Cron check-ins go to the monitor worker; they don't consume the event quota.
	for _, raw := range checkInItems {
		if err := s.enqueueCheckIn(ctx, projectID, raw); err != nil {
			return "", err
		}
	}

	if len(events) > 0 {
		if err := s.checkQuota(ctx, projectID, len(events)); err != nil {
			return "", err
		}
		for _, raw := range events {
			if err := s.enqueue(ctx, projectID, raw); err != nil {
				return "", err
			}
		}
		s.record(ctx, projectID, ingeststats.OutcomeAccepted, len(events))
	}
	return header.EventID, nil
}

// Store handles the legacy POST /api/{project_number}/store/ — a single bare
// event JSON body.
func (s *Service) Store(ctx context.Context, projectNumber int64, authHeader, querySentryKey, contentEncoding string, body io.Reader) (string, error) {
	key := ResolveSentryKey(authHeader, querySentryKey, "")
	if key == "" {
		return "", ErrUnauthorized
	}
	projectID, err := s.projects.ResolveForIngest(ctx, projectNumber, key)
	if err != nil {
		return "", ErrUnauthorized
	}

	decoded, err := DecodeContentEncoding(contentEncoding, body)
	if err != nil {
		return "", ErrBadRequest
	}
	raw, err := io.ReadAll(LimitReader(decoded, s.maxEventBytes))
	if err != nil {
		if errors.Is(err, ErrBodyTooLarge) {
			return "", ErrPayloadTooLarge
		}
		return "", ErrBadRequest
	}

	if err := s.checkQuota(ctx, projectID, 1); err != nil {
		return "", err
	}
	if err := s.enqueue(ctx, projectID, raw); err != nil {
		return "", err
	}
	s.record(ctx, projectID, ingeststats.OutcomeAccepted, 1)

	var probe struct {
		EventID string `json:"event_id"`
	}
	_ = json.Unmarshal(raw, &probe)
	return probe.EventID, nil
}

// UserFeedback handles POST /api/{project_number}/user-feedback/ — a crash-report
// / widget submission tied to an event. DSN-authenticated like the ingest paths;
// it consumes no event quota.
func (s *Service) UserFeedback(ctx context.Context, projectNumber int64, authHeader, querySentryKey, eventID, name, email, comments string) error {
	if s.feedback == nil {
		return ErrBadRequest
	}
	key := ResolveSentryKey(authHeader, querySentryKey, "")
	if key == "" {
		return ErrUnauthorized
	}
	projectID, err := s.projects.ResolveForIngest(ctx, projectNumber, key)
	if err != nil {
		return ErrUnauthorized
	}
	if strings.TrimSpace(comments) == "" && strings.TrimSpace(name) == "" {
		return ErrBadRequest
	}
	return s.feedback.Save(ctx, projectID, eventID, name, email, comments)
}

// checkQuota enforces limits and records a rate-limited outcome on rejection.
func (s *Service) checkQuota(ctx context.Context, projectID string, n int) error {
	if s.quota == nil {
		return nil
	}
	d, err := s.quota.Allow(ctx, projectID, n)
	if err != nil {
		return err
	}
	if !d.Allowed {
		s.record(ctx, projectID, ingeststats.OutcomeRateLimited, n)
		return &QuotaError{RetryAfter: d.RetryAfter, Header: d.RateLimitHeader()}
	}
	return nil
}

// recordSessions rolls up release-health sessions. Sessions are a separate
// data category from events — they bypass the event quota and never fail the
// envelope (best-effort).
func (s *Service) recordSessions(ctx context.Context, projectID string, single, aggregated [][]byte) {
	if s.sessions == nil {
		return
	}
	for _, p := range single {
		_ = s.sessions.RecordSession(ctx, projectID, p)
	}
	for _, p := range aggregated {
		_ = s.sessions.RecordSessions(ctx, projectID, p)
	}
}

func (s *Service) record(ctx context.Context, projectID, outcome string, n int) {
	if s.stats == nil || n <= 0 {
		return
	}
	_ = s.stats.Record(ctx, projectID, outcome, n)
}

func (s *Service) enqueue(ctx context.Context, projectID string, raw []byte) error {
	payload, err := digest.EncodeJob(projectID, string(raw))
	if err != nil {
		return err
	}
	_, err = s.queue.Enqueue(ctx, digest.JobKind, payload, time.Time{})
	return err
}

func (s *Service) enqueueTransaction(ctx context.Context, projectID string, raw []byte) error {
	payload, err := perf.EncodeJob(projectID, string(raw))
	if err != nil {
		return err
	}
	_, err = s.queue.Enqueue(ctx, perf.JobKind, payload, time.Time{})
	return err
}

func (s *Service) enqueueProfile(ctx context.Context, projectID string, raw []byte) error {
	payload, err := profiles.EncodeJob(projectID, string(raw))
	if err != nil {
		return err
	}
	_, err = s.queue.Enqueue(ctx, profiles.JobKind, payload, time.Time{})
	return err
}

func (s *Service) enqueueCheckIn(ctx context.Context, projectID string, raw []byte) error {
	payload, err := monitors.EncodeJob(projectID, string(raw))
	if err != nil {
		return err
	}
	_, err = s.queue.Enqueue(ctx, monitors.JobKind, payload, time.Time{})
	return err
}

// countDiscarded sums the quantities in a client_report's discarded_events.
func countDiscarded(payload []byte) int {
	var report struct {
		DiscardedEvents []struct {
			Quantity int `json:"quantity"`
		} `json:"discarded_events"`
	}
	if err := json.Unmarshal(payload, &report); err != nil {
		return 0
	}
	total := 0
	for _, d := range report.DiscardedEvents {
		if d.Quantity > 0 {
			total += d.Quantity
		}
	}
	return total
}
