package http

import (
	"errors"

	"github.com/gofiber/fiber/v2"

	"go-bug-tracker/internal/teams"
)

type teamView struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Slug         string `json:"slug"`
	ProjectCount int    `json:"project_count"`
}

func toTeamView(t teams.Team) teamView {
	return teamView{ID: t.ID, Name: t.Name, Slug: t.Slug}
}

func (s *Server) handleListTeams(c *fiber.Ctx) error {
	ts, err := s.teams.ListWithCounts(c.UserContext())
	if err != nil {
		return err
	}
	views := make([]teamView, 0, len(ts))
	for _, t := range ts {
		views = append(views, teamView{
			ID: t.ID, Name: t.Name, Slug: t.Slug, ProjectCount: t.ProjectCount,
		})
	}
	return ok(c, views)
}

func (s *Server) handleCreateTeam(c *fiber.Ctx) error {
	var body struct {
		Name string `json:"name"`
		Slug string `json:"slug"`
	}
	if err := c.BodyParser(&body); err != nil {
		return apiErr(fiber.StatusBadRequest, "bad_request", "invalid JSON body")
	}
	t, err := s.teams.Create(c.UserContext(), body.Name, body.Slug)
	if err != nil {
		return mapTeamError(err)
	}
	s.recordAudit(c, "team.create", "team", t.ID, t.Name)
	return created(c, toTeamView(*t))
}

func (s *Server) handleUpdateTeam(c *fiber.Ctx) error {
	var body struct {
		Name string `json:"name"`
		Slug string `json:"slug"`
	}
	if err := c.BodyParser(&body); err != nil {
		return apiErr(fiber.StatusBadRequest, "bad_request", "invalid JSON body")
	}
	t, err := s.teams.Update(c.UserContext(), c.Params("id"), body.Name, body.Slug)
	if err != nil {
		return mapTeamError(err)
	}
	return ok(c, toTeamView(*t))
}

func (s *Server) handleDeleteTeam(c *fiber.Ctx) error {
	if err := s.teams.Delete(c.UserContext(), c.Params("id")); err != nil {
		return mapTeamError(err)
	}
	s.recordAudit(c, "team.delete", "team", c.Params("id"), "")
	return c.SendStatus(fiber.StatusNoContent)
}

type teamMembersView struct {
	UserIDs []string `json:"user_ids"`
}

func (s *Server) handleListTeamMembers(c *fiber.Ctx) error {
	ids, err := s.teams.ListMembers(c.UserContext(), c.Params("id"))
	if err != nil {
		return mapTeamError(err)
	}
	return ok(c, teamMembersView{UserIDs: ids})
}

func (s *Server) handleSetTeamMembers(c *fiber.Ctx) error {
	var body struct {
		UserIDs []string `json:"user_ids"`
	}
	if err := c.BodyParser(&body); err != nil {
		return apiErr(fiber.StatusBadRequest, "bad_request", "invalid JSON body")
	}
	if err := s.teams.SetMembers(c.UserContext(), c.Params("id"), body.UserIDs); err != nil {
		return mapTeamError(err)
	}
	s.recordAudit(c, "team.set_members", "team", c.Params("id"), "")
	ids, err := s.teams.ListMembers(c.UserContext(), c.Params("id"))
	if err != nil {
		return mapTeamError(err)
	}
	return ok(c, teamMembersView{UserIDs: ids})
}

func mapTeamError(err error) error {
	switch {
	case errors.Is(err, teams.ErrTeamNotFound):
		return apiErr(fiber.StatusNotFound, "team_not_found", "team not found")
	case errors.Is(err, teams.ErrInvalidName):
		return apiErr(fiber.StatusUnprocessableEntity, "invalid_name", "team name must not be empty")
	case errors.Is(err, teams.ErrSlugTaken):
		return apiErr(fiber.StatusConflict, "slug_taken", "that slug is already in use")
	case errors.Is(err, teams.ErrLastTeam):
		return apiErr(fiber.StatusConflict, "last_team", "cannot delete the last team")
	case errors.Is(err, teams.ErrTeamHasProjects):
		return apiErr(fiber.StatusConflict, "team_has_projects", "reassign this team's projects before deleting it")
	default:
		return err
	}
}
