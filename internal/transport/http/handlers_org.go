package http

import (
	"errors"
	"time"

	"github.com/gofiber/fiber/v2"

	"go-bug-tracker/internal/org"
)

type orgView struct {
	Name                      string `json:"name"`
	DefaultRetentionMaxEvents int    `json:"default_retention_max_events"`
	UpdatedAt                 string `json:"updated_at"`
}

func toOrgView(s *org.Settings) orgView {
	return orgView{
		Name:                      s.Name,
		DefaultRetentionMaxEvents: s.DefaultRetentionMaxEvents,
		UpdatedAt:                 s.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

func (s *Server) handleGetOrg(c *fiber.Ctx) error {
	settings, err := s.org.Get(c.UserContext())
	if err != nil {
		return err
	}
	return ok(c, toOrgView(settings))
}

func (s *Server) handleUpdateOrg(c *fiber.Ctx) error {
	var body struct {
		Name                      string `json:"name"`
		DefaultRetentionMaxEvents int    `json:"default_retention_max_events"`
	}
	if err := c.BodyParser(&body); err != nil {
		return apiErr(fiber.StatusBadRequest, "bad_request", "invalid JSON body")
	}
	settings, err := s.org.Update(c.UserContext(), body.Name, body.DefaultRetentionMaxEvents)
	if err != nil {
		if errors.Is(err, org.ErrInvalidName) {
			return apiErr(fiber.StatusUnprocessableEntity, "invalid_name", "organization name must not be empty")
		}
		return err
	}
	s.recordAudit(c, "org.update", "org", "", settings.Name)
	return ok(c, toOrgView(settings))
}
