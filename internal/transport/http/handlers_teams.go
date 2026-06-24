package http

import (
	"errors"

	"github.com/gofiber/fiber/v2"

	"go-bug-tracker/internal/teams"
)

type teamView struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Slug string `json:"slug"`
}

func toTeamView(t teams.Team) teamView {
	return teamView{ID: t.ID, Name: t.Name, Slug: t.Slug}
}

func (s *Server) handleListTeams(c *fiber.Ctx) error {
	ts, err := s.teams.List(c.UserContext())
	if err != nil {
		return err
	}
	views := make([]teamView, 0, len(ts))
	for _, t := range ts {
		views = append(views, toTeamView(t))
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
	return created(c, toTeamView(*t))
}

func mapTeamError(err error) error {
	switch {
	case errors.Is(err, teams.ErrInvalidName):
		return apiErr(fiber.StatusUnprocessableEntity, "invalid_name", "team name must not be empty")
	case errors.Is(err, teams.ErrSlugTaken):
		return apiErr(fiber.StatusConflict, "slug_taken", "that slug is already in use")
	default:
		return err
	}
}
