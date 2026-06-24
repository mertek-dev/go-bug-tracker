package http

import (
	"errors"
	"time"

	"github.com/gofiber/fiber/v2"

	"go-bug-tracker/internal/auth"
)

func (s *Server) handleUpdateProfile(c *fiber.Ctx) error {
	var body struct {
		DisplayName string `json:"display_name"`
		Email       string `json:"email"`
	}
	if err := c.BodyParser(&body); err != nil {
		return apiErr(fiber.StatusBadRequest, "bad_request", "invalid JSON body")
	}
	u, err := s.auth.UpdateProfile(c.UserContext(), currentUser(c).ID, body.DisplayName, body.Email)
	if err != nil {
		return mapAccountError(err)
	}
	return ok(c, toUserView(u))
}

func (s *Server) handleChangePassword(c *fiber.Ctx) error {
	var body struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if err := c.BodyParser(&body); err != nil {
		return apiErr(fiber.StatusBadRequest, "bad_request", "invalid JSON body")
	}
	if err := s.auth.ChangePassword(c.UserContext(), currentUser(c).ID, body.CurrentPassword, body.NewPassword); err != nil {
		return mapAccountError(err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}

type sessionView struct {
	ID        string `json:"id"`
	CreatedAt string `json:"created_at"`
	ExpiresAt string `json:"expires_at"`
	UserAgent string `json:"user_agent,omitempty"`
	IP        string `json:"ip,omitempty"`
	Current   bool   `json:"current"`
}

func (s *Server) handleListSessions(c *fiber.Ctx) error {
	sessions, err := s.auth.ListSessions(c.UserContext(), currentUser(c).ID)
	if err != nil {
		return err
	}
	current := c.Cookies(sessionCookieName)
	views := make([]sessionView, 0, len(sessions))
	for _, sess := range sessions {
		views = append(views, sessionView{
			ID:        sess.ID,
			CreatedAt: sess.CreatedAt.UTC().Format(time.RFC3339),
			ExpiresAt: sess.ExpiresAt.UTC().Format(time.RFC3339),
			UserAgent: sess.UserAgent,
			IP:        sess.IP,
			Current:   sess.ID == current,
		})
	}
	return ok(c, views)
}

func (s *Server) handleRevokeSession(c *fiber.Ctx) error {
	id := c.Params("id")
	if err := s.auth.RevokeSession(c.UserContext(), currentUser(c).ID, id); err != nil {
		if errors.Is(err, auth.ErrSessionNotFound) {
			return apiErr(fiber.StatusNotFound, "session_not_found", "session not found")
		}
		return err
	}
	// Revoking the current session also clears its cookie.
	if id == c.Cookies(sessionCookieName) {
		s.clearSessionCookie(c)
	}
	return c.SendStatus(fiber.StatusNoContent)
}

func mapAccountError(err error) error {
	switch {
	case errors.Is(err, auth.ErrInvalidCredentials):
		return apiErr(fiber.StatusUnprocessableEntity, "wrong_password", "current password is incorrect")
	case errors.Is(err, auth.ErrWeakPassword):
		return apiErr(fiber.StatusUnprocessableEntity, "weak_password", "password must be at least 8 characters")
	case errors.Is(err, auth.ErrInvalidEmail):
		return apiErr(fiber.StatusUnprocessableEntity, "invalid_email", "invalid email address")
	case errors.Is(err, auth.ErrEmailTaken):
		return apiErr(fiber.StatusConflict, "email_taken", "that email address is already in use")
	default:
		return err
	}
}
