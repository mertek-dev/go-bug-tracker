package ingest

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"time"

	"go-bug-tracker/internal/digest"
)

// Domain errors; the transport layer maps these to HTTP status codes.
var (
	ErrUnauthorized    = errors.New("invalid project or sentry_key")
	ErrPayloadTooLarge = errors.New("payload too large")
	ErrBadRequest      = errors.New("malformed request")
)

// ProjectResolver authenticates an inbound event by (project_number, sentry_key),
// returning the internal project id.
type ProjectResolver interface {
	ResolveForIngest(ctx context.Context, projectNumber int64, sentryKey string) (string, error)
}

// Enqueuer schedules a background job (satisfied by jobs.Queue).
type Enqueuer interface {
	Enqueue(ctx context.Context, kind, payload string, runAt time.Time) (string, error)
}

// Config configures the ingest Service.
type Config struct {
	Projects         ProjectResolver
	Queue            Enqueuer
	MaxEventBytes    int64
	MaxEnvelopeBytes int64
}

// Service implements the Sentry-compatible intake. It authenticates, decodes,
// parses, and enqueues a digest job per event — doing no grouping/storage itself.
type Service struct {
	projects         ProjectResolver
	queue            Enqueuer
	maxEventBytes    int64
	maxEnvelopeBytes int64
}

func NewService(cfg Config) *Service {
	return &Service{
		projects:         cfg.Projects,
		queue:            cfg.Queue,
		maxEventBytes:    cfg.MaxEventBytes,
		maxEnvelopeBytes: cfg.MaxEnvelopeBytes,
	}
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
	header, err := ParseEnvelope(limited, s.maxEventBytes, func(h ItemHeader, p []byte) error {
		if h.Type == "event" {
			events = append(events, append([]byte(nil), p...))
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

	for _, raw := range events {
		if err := s.enqueue(ctx, projectID, raw); err != nil {
			return "", err
		}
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
	if err := s.enqueue(ctx, projectID, raw); err != nil {
		return "", err
	}

	var probe struct {
		EventID string `json:"event_id"`
	}
	_ = json.Unmarshal(raw, &probe)
	return probe.EventID, nil
}

func (s *Service) enqueue(ctx context.Context, projectID string, raw []byte) error {
	payload, err := digest.EncodeJob(projectID, string(raw))
	if err != nil {
		return err
	}
	_, err = s.queue.Enqueue(ctx, digest.JobKind, payload, time.Time{})
	return err
}
