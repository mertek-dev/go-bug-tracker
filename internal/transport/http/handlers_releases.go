package http

import (
	"errors"
	"time"

	"github.com/gofiber/fiber/v2"

	"go-bug-tracker/internal/releases"
)

type releaseView struct {
	ID            string `json:"id"`
	Version       string `json:"version"`
	FirstEventAt  string `json:"first_event_at,omitempty"`
	LastEventAt   string `json:"last_event_at,omitempty"`
	EventCount    int64  `json:"event_count"`
	NewIssueCount int64  `json:"new_issue_count"`
	CreatedAt     string `json:"created_at"`

	// Release health.
	TotalSessions     int64    `json:"total_sessions"`
	CrashedSessions   int64    `json:"crashed_sessions"`
	CrashFreeSessions *float64 `json:"crash_free_sessions,omitempty"`
	Adoption          *float64 `json:"adoption,omitempty"`
}

func toReleaseView(r releases.Release) releaseView {
	v := releaseView{
		ID: r.ID, Version: r.Version, EventCount: r.EventCount,
		NewIssueCount: r.NewIssueCount,
		CreatedAt:     r.CreatedAt.UTC().Format(time.RFC3339),
		TotalSessions: r.TotalSessions, CrashedSessions: r.CrashedSessions,
		CrashFreeSessions: r.CrashFreeSessions, Adoption: r.Adoption,
	}
	if r.FirstEventAt != nil {
		v.FirstEventAt = r.FirstEventAt.UTC().Format(time.RFC3339)
	}
	if r.LastEventAt != nil {
		v.LastEventAt = r.LastEventAt.UTC().Format(time.RFC3339)
	}
	return v
}

func (s *Server) handleListReleases(c *fiber.Ctx) error {
	rels, err := s.releases.List(c.UserContext(), c.Params("id"))
	if err != nil {
		return err
	}
	views := make([]releaseView, 0, len(rels))
	for _, r := range rels {
		views = append(views, toReleaseView(r))
	}
	return ok(c, views)
}

func (s *Server) handleGetRelease(c *fiber.Ctx) error {
	r, err := s.releases.Get(c.UserContext(), c.Params("id"))
	if err != nil {
		if errors.Is(err, releases.ErrNotFound) {
			return apiErr(fiber.StatusNotFound, "release_not_found", "release not found")
		}
		return err
	}
	return ok(c, toReleaseView(*r))
}
