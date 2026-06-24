package http

import (
	"errors"
	"time"

	"github.com/gofiber/fiber/v2"

	"go-bug-tracker/internal/projects"
)

type keyView struct {
	ID        string `json:"id"`
	SentryKey string `json:"sentry_key"`
	Label     string `json:"label"`
	DSN       string `json:"dsn"`
	IsActive  bool   `json:"is_active"`
}

type projectView struct {
	ID                 string    `json:"id"`
	ProjectNumber      int64     `json:"project_number"`
	Slug               string    `json:"slug"`
	Name               string    `json:"name"`
	Platform           string    `json:"platform"`
	IssueCount         int64     `json:"issue_count"`
	RetentionMaxEvents int       `json:"retention_max_events"`
	Keys               []keyView `json:"keys,omitempty"`
	CreatedAt          string    `json:"created_at"`
}

func (s *Server) projectView(p *projects.Project) projectView {
	v := projectView{
		ID:                 p.ID,
		ProjectNumber:      p.ProjectNumber,
		Slug:               p.Slug,
		Name:               p.Name,
		Platform:           p.Platform,
		IssueCount:         p.IssueCount,
		RetentionMaxEvents: p.RetentionMaxEvents,
		CreatedAt:          p.CreatedAt.UTC().Format(time.RFC3339),
	}
	for _, k := range p.Keys {
		v.Keys = append(v.Keys, keyView{
			ID:        k.ID,
			SentryKey: k.SentryKey,
			Label:     k.Label,
			DSN:       s.projects.DSN(*p, k),
			IsActive:  k.IsActive,
		})
	}
	return v
}

func (s *Server) handleListProjects(c *fiber.Ctx) error {
	ps, err := s.projects.List(c.UserContext())
	if err != nil {
		return err
	}
	views := make([]projectView, 0, len(ps))
	for i := range ps {
		views = append(views, s.projectView(&ps[i]))
	}
	return ok(c, views)
}

func (s *Server) handleCreateProject(c *fiber.Ctx) error {
	var body struct {
		Name     string `json:"name"`
		Platform string `json:"platform"`
	}
	if err := c.BodyParser(&body); err != nil {
		return apiErr(fiber.StatusBadRequest, "bad_request", "invalid JSON body")
	}
	p, err := s.projects.Create(c.UserContext(), body.Name, body.Platform)
	if err != nil {
		return mapProjectError(err)
	}
	return created(c, s.projectView(p))
}

func (s *Server) handleGetProject(c *fiber.Ctx) error {
	p, err := s.projects.Get(c.UserContext(), c.Params("id"))
	if err != nil {
		return mapProjectError(err)
	}
	return ok(c, s.projectView(p))
}

func mapProjectError(err error) error {
	switch {
	case errors.Is(err, projects.ErrProjectNotFound):
		return apiErr(fiber.StatusNotFound, "project_not_found", "project not found")
	case errors.Is(err, projects.ErrInvalidName):
		return apiErr(fiber.StatusUnprocessableEntity, "invalid_name", "project name must not be empty")
	default:
		return err
	}
}
