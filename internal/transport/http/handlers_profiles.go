package http

import (
	"errors"
	"strconv"

	"github.com/gofiber/fiber/v2"

	"go-bug-tracker/internal/profiles"
)

type profileSummaryView struct {
	ID            string  `json:"id"`
	EventID       string  `json:"event_id"`
	TraceID       string  `json:"trace_id,omitempty"`
	TransactionID string  `json:"transaction_id,omitempty"`
	Transaction   string  `json:"transaction,omitempty"`
	DurationMs    float64 `json:"duration_ms"`
	SampleCount   int     `json:"sample_count"`
	ThreadCount   int     `json:"thread_count"`
	Environment   string  `json:"environment,omitempty"`
	Release       string  `json:"release,omitempty"`
	Platform      string  `json:"platform,omitempty"`
	ReceivedAt    int64   `json:"received_at"`
}

func toProfileSummaryView(p profiles.Summary) profileSummaryView {
	return profileSummaryView{
		ID: p.ID, EventID: p.EventID, TraceID: p.TraceID, TransactionID: p.TransactionID,
		Transaction: p.Transaction, DurationMs: p.DurationMs, SampleCount: p.SampleCount,
		ThreadCount: p.ThreadCount, Environment: p.Environment, Release: p.Release,
		Platform: p.Platform, ReceivedAt: p.ReceivedAt,
	}
}

// handleListProfiles returns a project's stored profiles, newest first. An
// optional `trace` query param filters to one trace (the trace→profile link).
func (s *Server) handleListProfiles(c *fiber.Ctx) error {
	limit, _ := strconv.Atoi(c.Query("limit"))
	list, err := s.profiles.List(c.UserContext(), c.Params("id"), c.Query("trace"), limit)
	if err != nil {
		return err
	}
	out := make([]profileSummaryView, 0, len(list))
	for _, p := range list {
		out = append(out, toProfileSummaryView(p))
	}
	return ok(c, out)
}

type profileDetailView struct {
	profileSummaryView
	Flamegraph *profiles.Flamegraph `json:"flamegraph"`
}

// handleGetProfile returns one profile's metadata + aggregated flamegraph. An
// optional `thread` query param selects the thread (default: active/busiest).
func (s *Server) handleGetProfile(c *fiber.Ctx) error {
	d, err := s.profiles.Get(c.UserContext(), c.Params("id"), c.Params("profileId"), c.Query("thread"))
	if err != nil {
		if errors.Is(err, profiles.ErrNotFound) {
			return apiErr(fiber.StatusNotFound, "profile_not_found", "profile not found")
		}
		return err
	}
	return ok(c, profileDetailView{
		profileSummaryView: toProfileSummaryView(d.Summary),
		Flamegraph:         d.Flamegraph,
	})
}
