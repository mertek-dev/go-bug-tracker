package http

import (
	"errors"
	"time"

	"github.com/gofiber/fiber/v2"

	"go-bug-tracker/internal/auth"
)

// Organization auth tokens: org-scoped bearer tokens for CI/automation, managed
// by admins. Unlike personal tokens they aren't tied to a user; presented as a
// bearer token they authenticate as an admin-equivalent principal.

type orgTokenView struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Scopes     []string `json:"scopes"`
	CreatedAt  string   `json:"created_at"`
	LastUsedAt string   `json:"last_used_at,omitempty"`
}

func toOrgTokenView(t auth.OrgToken) orgTokenView {
	v := orgTokenView{ID: t.ID, Name: t.Name, Scopes: t.Scopes, CreatedAt: t.CreatedAt.UTC().Format(time.RFC3339)}
	if v.Scopes == nil {
		v.Scopes = []string{}
	}
	if t.LastUsedAt != nil {
		v.LastUsedAt = t.LastUsedAt.UTC().Format(time.RFC3339)
	}
	return v
}

func (s *Server) handleListOrgTokens(c *fiber.Ctx) error {
	tokens, err := s.auth.ListOrgTokens(c.UserContext())
	if err != nil {
		return err
	}
	views := make([]orgTokenView, 0, len(tokens))
	for _, t := range tokens {
		views = append(views, toOrgTokenView(t))
	}
	return ok(c, views)
}

func (s *Server) handleCreateOrgToken(c *fiber.Ctx) error {
	var body struct {
		Name   string   `json:"name"`
		Scopes []string `json:"scopes"`
	}
	if err := c.BodyParser(&body); err != nil {
		return apiErr(fiber.StatusBadRequest, "bad_request", "invalid JSON body")
	}
	raw, t, err := s.auth.CreateOrgToken(c.UserContext(), body.Name, currentUser(c).ID, body.Scopes)
	if err != nil {
		return err
	}
	v := toOrgTokenView(*t)
	s.recordAudit(c, "org_token.create", "org_token", v.ID, v.Name)
	// The raw token is returned exactly once.
	return created(c, fiber.Map{
		"id": v.ID, "name": v.Name, "scopes": v.Scopes, "created_at": v.CreatedAt, "token": raw,
	})
}

func (s *Server) handleRevokeOrgToken(c *fiber.Ctx) error {
	if err := s.auth.RevokeOrgToken(c.UserContext(), c.Params("id")); err != nil {
		if errors.Is(err, auth.ErrTokenNotFound) {
			return apiErr(fiber.StatusNotFound, "token_not_found", "token not found")
		}
		return err
	}
	s.recordAudit(c, "org_token.revoke", "org_token", c.Params("id"), "")
	return c.SendStatus(fiber.StatusNoContent)
}
