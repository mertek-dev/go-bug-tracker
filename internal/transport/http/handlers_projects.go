package http

import (
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"

	"go-bug-tracker/internal/inboundfilter"
	"go-bug-tracker/internal/issues"
	"go-bug-tracker/internal/projects"
	"go-bug-tracker/internal/teams"
)

type keyView struct {
	ID        string `json:"id"`
	SentryKey string `json:"sentry_key"`
	Label     string `json:"label"`
	DSN       string `json:"dsn"`
	IsActive  bool   `json:"is_active"`
}

type projectView struct {
	ID                 string          `json:"id"`
	ProjectNumber      int64           `json:"project_number"`
	TeamID             string          `json:"team_id"`
	Slug               string          `json:"slug"`
	Name               string          `json:"name"`
	Platform           string          `json:"platform"`
	IssueCount         int64           `json:"issue_count"`
	RetentionMaxEvents int             `json:"retention_max_events"`
	ScrubDefaults      bool            `json:"scrub_defaults"`
	ScrubFields        []string        `json:"scrub_fields"`
	ScrubRegexes       []string        `json:"scrub_regexes"`
	InboundFilters     json.RawMessage `json:"inbound_filters"`
	GroupingConfig     json.RawMessage `json:"grouping_config"`
	CodeMapping        json.RawMessage `json:"code_mapping"`
	Highlights         json.RawMessage `json:"highlights"`
	Keys               []keyView       `json:"keys,omitempty"`
	CreatedAt          string          `json:"created_at"`
	// Set only when the project is scheduled for deletion. PurgeAt is when the
	// grace period ends and the data is hard-deleted.
	PendingDeleteAt string `json:"pending_delete_at,omitempty"`
	PurgeAt         string `json:"purge_at,omitempty"`
}

func (s *Server) projectView(p *projects.Project) projectView {
	v := projectView{
		ID:                 p.ID,
		ProjectNumber:      p.ProjectNumber,
		TeamID:             p.TeamID,
		Slug:               p.Slug,
		Name:               p.Name,
		Platform:           p.Platform,
		IssueCount:         p.IssueCount,
		RetentionMaxEvents: p.RetentionMaxEvents,
		ScrubDefaults:      p.ScrubDefaults,
		ScrubFields:        emptyIfNil(p.ScrubFields),
		ScrubRegexes:       emptyIfNil(p.ScrubRegexes),
		InboundFilters:     rawJSONOrEmpty(p.InboundFilters),
		GroupingConfig:     rawJSONOrEmpty(p.GroupingConfig),
		CodeMapping:        rawJSONOrEmpty(p.CodeMapping),
		Highlights:         rawJSONOrEmpty(p.Highlights),
		CreatedAt:          p.CreatedAt.UTC().Format(time.RFC3339),
	}
	if p.PendingDeleteAt != nil {
		v.PendingDeleteAt = p.PendingDeleteAt.UTC().Format(time.RFC3339)
		v.PurgeAt = p.PendingDeleteAt.
			AddDate(0, 0, s.projects.PurgeGraceDays()).UTC().Format(time.RFC3339)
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
		Slug     string `json:"slug"`
		TeamID   string `json:"team_id"`
	}
	if err := c.BodyParser(&body); err != nil {
		return apiErr(fiber.StatusBadRequest, "bad_request", "invalid JSON body")
	}
	ctx := c.UserContext()
	teamID := strings.TrimSpace(body.TeamID)
	if teamID == "" {
		id, err := s.teams.DefaultID(ctx)
		if err != nil {
			return err
		}
		teamID = id
	} else if _, err := s.teams.GetByID(ctx, teamID); err != nil {
		if errors.Is(err, teams.ErrTeamNotFound) {
			return apiErr(fiber.StatusUnprocessableEntity, "invalid_team", "team not found")
		}
		return err
	}
	p, err := s.projects.Create(ctx, projects.CreateInput{
		Name:     body.Name,
		Platform: body.Platform,
		Slug:     body.Slug,
		TeamID:   teamID,
	})
	if err != nil {
		return mapProjectError(err)
	}
	// Seed default alert channel + rules so a new project notifies out of the box.
	if s.alerts != nil {
		if err := s.alerts.EnsureDefaults(ctx, p.ID); err != nil {
			s.log.Warn("alerts: seed defaults failed", "err", err, "project", p.ID)
		}
	}
	s.recordAudit(c, "project.create", "project", p.ID, p.Name)
	return created(c, s.projectView(p))
}

func (s *Server) handleGetProject(c *fiber.Ctx) error {
	p, err := s.projects.Get(c.UserContext(), c.Params("id"))
	if err != nil {
		return mapProjectError(err)
	}
	return ok(c, s.projectView(p))
}

// handleListPendingDeleteProjects lists projects scheduled for deletion (the
// trash / restore view), admin-only.
func (s *Server) handleListPendingDeleteProjects(c *fiber.Ctx) error {
	ps, err := s.projects.ListPendingDelete(c.UserContext())
	if err != nil {
		return err
	}
	views := make([]projectView, 0, len(ps))
	for i := range ps {
		views = append(views, s.projectView(&ps[i]))
	}
	return ok(c, views)
}

// handleDeleteProject schedules a project for deletion after the grace period
// (soft delete). Its data is retained and can be restored until purged.
func (s *Server) handleDeleteProject(c *fiber.Ctx) error {
	p, err := s.projects.Delete(c.UserContext(), c.Params("id"))
	if err != nil {
		return mapProjectError(err)
	}
	s.recordAudit(c, "project.delete", "project", p.ID, p.Name)
	return ok(c, s.projectView(p))
}

// handleRestoreProject cancels a project's pending deletion.
func (s *Server) handleRestoreProject(c *fiber.Ctx) error {
	p, err := s.projects.Restore(c.UserContext(), c.Params("id"))
	if err != nil {
		return mapProjectError(err)
	}
	s.recordAudit(c, "project.restore", "project", p.ID, p.Name)
	return ok(c, s.projectView(p))
}

// handleUpdateProject currently supports reassigning a project to a team (admin).
func (s *Server) handleUpdateProject(c *fiber.Ctx) error {
	var body struct {
		Name     *string `json:"name"`
		Slug     *string `json:"slug"`
		TeamID   *string `json:"team_id"`
		Platform *string `json:"platform"`
		Scrub    *struct {
			Defaults bool     `json:"defaults"`
			Fields   []string `json:"fields"`
			Regexes  []string `json:"regexes"`
		} `json:"scrub"`
		InboundFilters *inboundfilter.Config  `json:"inbound_filters"`
		GroupingConfig *issues.GroupingConfig `json:"grouping_config"`
		CodeMapping    *struct {
			Provider   string `json:"provider"`
			RepoURL    string `json:"repo_url"`
			Branch     string `json:"branch"`
			PathPrefix string `json:"path_prefix"`
		} `json:"code_mapping"`
		Highlights *struct {
			Paths []string `json:"paths"`
		} `json:"highlights"`
	}
	if err := c.BodyParser(&body); err != nil {
		return apiErr(fiber.StatusBadRequest, "bad_request", "invalid JSON body")
	}
	ctx := c.UserContext()
	id := c.Params("id")
	if body.Name == nil && body.Slug == nil && body.TeamID == nil && body.Platform == nil &&
		body.Scrub == nil && body.InboundFilters == nil && body.GroupingConfig == nil &&
		body.CodeMapping == nil && body.Highlights == nil {
		return apiErr(fiber.StatusUnprocessableEntity, "no_op", "nothing to update")
	}

	var p *projects.Project
	var err error

	// Name / slug edits.
	if body.Name != nil || body.Slug != nil {
		if p, err = s.projects.Update(ctx, id, body.Name, body.Slug); err != nil {
			return mapProjectError(err)
		}
	}

	// Platform change.
	if body.Platform != nil {
		if p, err = s.projects.SetPlatform(ctx, id, *body.Platform); err != nil {
			return mapProjectError(err)
		}
	}

	// Team reassignment.
	if body.TeamID != nil {
		teamID := strings.TrimSpace(*body.TeamID)
		if teamID != "" {
			if _, err := s.teams.GetByID(ctx, teamID); err != nil {
				if errors.Is(err, teams.ErrTeamNotFound) {
					return apiErr(fiber.StatusUnprocessableEntity, "invalid_team", "team not found")
				}
				return err
			}
		}
		if p, err = s.projects.SetTeam(ctx, id, teamID); err != nil {
			return mapProjectError(err)
		}
	}

	// Data-scrubbing config.
	if body.Scrub != nil {
		if p, err = s.projects.SetScrubConfig(ctx, id, body.Scrub.Defaults, body.Scrub.Fields, body.Scrub.Regexes); err != nil {
			return mapProjectError(err)
		}
	}

	// Inbound-filter config (normalized to the known fields).
	if body.InboundFilters != nil {
		raw, _ := json.Marshal(body.InboundFilters)
		if p, err = s.projects.SetInboundFilters(ctx, id, string(raw)); err != nil {
			return mapProjectError(err)
		}
	}

	// Server-side grouping config (fingerprint rules + message parameterization).
	if body.GroupingConfig != nil {
		raw, _ := json.Marshal(body.GroupingConfig)
		if p, err = s.projects.SetGroupingConfig(ctx, id, string(raw)); err != nil {
			return mapProjectError(err)
		}
	}

	// Code-mapping config (frame path → repo for "open in repo" links).
	if body.CodeMapping != nil {
		raw, _ := json.Marshal(body.CodeMapping)
		if p, err = s.projects.SetCodeMapping(ctx, id, string(raw)); err != nil {
			return mapProjectError(err)
		}
	}

	// Highlights config (curated event field paths shown atop the issue detail).
	if body.Highlights != nil {
		raw, _ := json.Marshal(body.Highlights)
		if p, err = s.projects.SetHighlights(ctx, id, string(raw)); err != nil {
			return mapProjectError(err)
		}
	}

	return ok(c, s.projectView(p))
}

func emptyIfNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// rawJSONOrEmpty returns a stored JSON config string as a raw message, defaulting
// to an empty object.
func rawJSONOrEmpty(raw string) json.RawMessage {
	if strings.TrimSpace(raw) == "" {
		return json.RawMessage("{}")
	}
	return json.RawMessage(raw)
}

func mapProjectError(err error) error {
	switch {
	case errors.Is(err, projects.ErrProjectNotFound):
		return apiErr(fiber.StatusNotFound, "project_not_found", "project not found")
	case errors.Is(err, projects.ErrInvalidName):
		return apiErr(fiber.StatusUnprocessableEntity, "invalid_name", "project name must not be empty")
	case errors.Is(err, projects.ErrInvalidSlug):
		return apiErr(fiber.StatusUnprocessableEntity, "invalid_slug", "slug must contain a letter or number")
	case errors.Is(err, projects.ErrSlugTaken):
		return apiErr(fiber.StatusConflict, "slug_taken", "that slug is already in use")
	default:
		return err
	}
}
