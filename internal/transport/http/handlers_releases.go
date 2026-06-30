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
	TotalUsers        int64    `json:"total_users"`
	CrashedUsers      int64    `json:"crashed_users"`
	CrashFreeUsers    *float64 `json:"crash_free_users,omitempty"`
}

func toReleaseView(r releases.Release) releaseView {
	v := releaseView{
		ID: r.ID, Version: r.Version, EventCount: r.EventCount,
		NewIssueCount: r.NewIssueCount,
		CreatedAt:     r.CreatedAt.UTC().Format(time.RFC3339),
		TotalSessions: r.TotalSessions, CrashedSessions: r.CrashedSessions,
		CrashFreeSessions: r.CrashFreeSessions, Adoption: r.Adoption,
		TotalUsers: r.TotalUsers, CrashedUsers: r.CrashedUsers,
		CrashFreeUsers: r.CrashFreeUsers,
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

type deployView struct {
	ID           string `json:"id"`
	Release      string `json:"release"`
	Environment  string `json:"environment"`
	Name         string `json:"name,omitempty"`
	URL          string `json:"url,omitempty"`
	DateStarted  string `json:"date_started,omitempty"`
	DateFinished string `json:"date_finished,omitempty"`
	CreatedAt    string `json:"created_at"`
}

func toDeployView(d releases.Deploy) deployView {
	v := deployView{
		ID: d.ID, Release: d.Release, Environment: d.Environment,
		Name: d.Name, URL: d.URL, CreatedAt: d.CreatedAt.UTC().Format(time.RFC3339),
	}
	if d.DateStarted != nil {
		v.DateStarted = d.DateStarted.UTC().Format(time.RFC3339)
	}
	if d.DateFinished != nil {
		v.DateFinished = d.DateFinished.UTC().Format(time.RFC3339)
	}
	return v
}

func (s *Server) handleListDeploys(c *fiber.Ctx) error {
	r, err := s.releases.Get(c.UserContext(), c.Params("id"))
	if err != nil {
		if errors.Is(err, releases.ErrNotFound) {
			return apiErr(fiber.StatusNotFound, "release_not_found", "release not found")
		}
		return err
	}
	deps, err := s.releases.ListDeploys(c.UserContext(), r.ProjectID, r.Version)
	if err != nil {
		return err
	}
	views := make([]deployView, 0, len(deps))
	for _, d := range deps {
		views = append(views, toDeployView(d))
	}
	return ok(c, views)
}

func (s *Server) handleCreateDeploy(c *fiber.Ctx) error {
	r, err := s.releases.Get(c.UserContext(), c.Params("id"))
	if err != nil {
		if errors.Is(err, releases.ErrNotFound) {
			return apiErr(fiber.StatusNotFound, "release_not_found", "release not found")
		}
		return err
	}
	var body struct {
		Environment  string `json:"environment"`
		Name         string `json:"name"`
		URL          string `json:"url"`
		DateStarted  string `json:"date_started"`
		DateFinished string `json:"date_finished"`
	}
	if err := c.BodyParser(&body); err != nil {
		return apiErr(fiber.StatusBadRequest, "bad_request", "invalid JSON body")
	}
	if body.Environment == "" {
		return apiErr(fiber.StatusUnprocessableEntity, "invalid_deploy", "environment is required")
	}
	in := releases.DeployInput{
		Environment: body.Environment, Name: body.Name, URL: body.URL,
		DateStarted: parseRFC3339Ptr(body.DateStarted), DateFinished: parseRFC3339Ptr(body.DateFinished),
	}
	d, err := s.releases.CreateDeploy(c.UserContext(), r.ProjectID, r.Version, in)
	if err != nil {
		return err
	}
	return ok(c, toDeployView(*d))
}

// handleSetReleaseCommits replaces a release's commit list (pushed by CI).
func (s *Server) handleSetReleaseCommits(c *fiber.Ctx) error {
	r, err := s.releases.Get(c.UserContext(), c.Params("id"))
	if err != nil {
		if errors.Is(err, releases.ErrNotFound) {
			return apiErr(fiber.StatusNotFound, "release_not_found", "release not found")
		}
		return err
	}
	var body struct {
		Commits []struct {
			SHA         string   `json:"sha"`
			AuthorName  string   `json:"author_name"`
			AuthorEmail string   `json:"author_email"`
			Message     string   `json:"message"`
			Files       []string `json:"files"`
			Timestamp   string   `json:"timestamp"`
		} `json:"commits"`
	}
	if err := c.BodyParser(&body); err != nil {
		return apiErr(fiber.StatusBadRequest, "bad_request", "invalid JSON body")
	}
	in := make([]releases.CommitInput, 0, len(body.Commits))
	for _, c := range body.Commits {
		in = append(in, releases.CommitInput{
			SHA: c.SHA, AuthorName: c.AuthorName, AuthorEmail: c.AuthorEmail,
			Message: c.Message, Files: c.Files, CommittedAt: parseRFC3339Ptr(c.Timestamp),
		})
	}
	if err := s.releases.SetCommits(c.UserContext(), r.ID, in); err != nil {
		return err
	}
	s.recordAudit(c, "release.set_commits", "release", r.ID, r.Version)
	return c.SendStatus(fiber.StatusNoContent)
}

func parseRFC3339Ptr(s string) *time.Time {
	if s == "" {
		return nil
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return &t
	}
	return nil
}
