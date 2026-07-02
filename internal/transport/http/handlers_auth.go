package http

import (
	"errors"

	"github.com/gofiber/fiber/v2"

	"go-bug-tracker/internal/auth"
)

type userView struct {
	ID          string `json:"id"`
	Email       string `json:"email"`
	DisplayName string `json:"display_name"`
	Role        string `json:"role"`
	TOTPEnabled bool   `json:"totp_enabled"`
	Locale      string `json:"locale"`
}

func toUserView(u *auth.User) userView {
	return userView{
		ID: u.ID, Email: u.Email, DisplayName: u.DisplayName, Role: u.Role,
		TOTPEnabled: u.TOTPEnabled, Locale: u.Locale,
	}
}

func (s *Server) handleListUsers(c *fiber.Ctx) error {
	users, err := s.auth.ListUsers(c.UserContext())
	if err != nil {
		return err
	}
	views := make([]userView, 0, len(users))
	for i := range users {
		views = append(views, toUserView(&users[i]))
	}
	return ok(c, views)
}

func (s *Server) handleSetupStatus(c *fiber.Ctx) error {
	needs, err := s.auth.NeedsSetup(c.UserContext())
	if err != nil {
		return err
	}
	return ok(c, fiber.Map{"needs_setup": needs})
}

func (s *Server) handleSetup(c *fiber.Ctx) error {
	var body struct {
		Email       string `json:"email"`
		Password    string `json:"password"`
		DisplayName string `json:"display_name"`
	}
	if err := c.BodyParser(&body); err != nil {
		return apiErr(fiber.StatusBadRequest, "bad_request", "invalid JSON body")
	}
	user, err := s.auth.Setup(c.UserContext(), body.Email, body.Password, body.DisplayName)
	if err != nil {
		return mapAuthError(err)
	}
	// Log the new admin in immediately (no 2FA on a brand-new account).
	sess, _, err := s.auth.Login(c.UserContext(), body.Email, body.Password, "", c.Get("User-Agent"), c.IP())
	if err != nil {
		return err
	}
	s.setSessionCookie(c, sess.ID, s.auth.SessionTTL())
	return ok(c, toUserView(user))
}

func (s *Server) handleLogin(c *fiber.Ctx) error {
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
		TOTPCode string `json:"totp_code"`
	}
	if err := c.BodyParser(&body); err != nil {
		return apiErr(fiber.StatusBadRequest, "bad_request", "invalid JSON body")
	}
	sess, user, err := s.auth.Login(c.UserContext(), body.Email, body.Password, body.TOTPCode, c.Get("User-Agent"), c.IP())
	if err != nil {
		return mapAuthError(err)
	}
	s.setSessionCookie(c, sess.ID, s.auth.SessionTTL())
	s.recordAuditActor(c, user.ID, user.Email, "auth.login", "user", user.ID, "")
	return ok(c, toUserView(user))
}

// handleForgotPassword issues a reset link. It always responds 200 (never
// revealing whether the email is registered) and emails the link only when the
// account exists and is active.
func (s *Server) handleForgotPassword(c *fiber.Ctx) error {
	var body struct {
		Email string `json:"email"`
	}
	if err := c.BodyParser(&body); err != nil {
		return apiErr(fiber.StatusBadRequest, "bad_request", "invalid JSON body")
	}
	token, user, err := s.auth.RequestPasswordReset(c.UserContext(), body.Email)
	if err != nil {
		return err
	}
	if user != nil && token != "" {
		s.notify.SendPasswordReset(c.UserContext(), user.Email, token, user.Locale)
		s.recordAuditActor(c, user.ID, user.Email, "auth.password_reset_requested", "user", user.ID, "")
	}
	return ok(c, fiber.Map{"ok": true})
}

// handleValidateResetToken reports whether a reset link is still usable (for the
// reset page to check on load) without consuming it.
func (s *Server) handleValidateResetToken(c *fiber.Ctx) error {
	if err := s.auth.CheckResetToken(c.UserContext(), c.Params("token")); err != nil {
		return mapAuthError(err)
	}
	return ok(c, fiber.Map{"ok": true})
}

// handleResetPassword consumes a valid reset token and sets the new password.
// All of the user's sessions are invalidated; the client then signs in afresh.
func (s *Server) handleResetPassword(c *fiber.Ctx) error {
	var body struct {
		Token    string `json:"token"`
		Password string `json:"password"`
	}
	if err := c.BodyParser(&body); err != nil {
		return apiErr(fiber.StatusBadRequest, "bad_request", "invalid JSON body")
	}
	user, err := s.auth.ResetPassword(c.UserContext(), body.Token, body.Password)
	if err != nil {
		return mapAuthError(err)
	}
	s.recordAuditActor(c, user.ID, user.Email, "auth.password_reset", "user", user.ID, "")
	return ok(c, fiber.Map{"ok": true})
}

func (s *Server) handleLogout(c *fiber.Ctx) error {
	if sid := c.Cookies(sessionCookieName); sid != "" {
		_ = s.auth.Logout(c.UserContext(), sid)
	}
	s.clearSessionCookie(c)
	return c.SendStatus(fiber.StatusNoContent)
}

func (s *Server) handleMe(c *fiber.Ctx) error {
	return ok(c, toUserView(currentUser(c)))
}

func mapAuthError(err error) error {
	switch {
	case errors.Is(err, auth.ErrTOTPRequired):
		return apiErr(fiber.StatusUnauthorized, "totp_required", "two-factor code required")
	case errors.Is(err, auth.ErrInvalidTOTP):
		return apiErr(fiber.StatusUnauthorized, "invalid_totp", "invalid two-factor code")
	case errors.Is(err, auth.ErrInvalidCredentials):
		return apiErr(fiber.StatusUnauthorized, "invalid_credentials", "email or password incorrect")
	case errors.Is(err, auth.ErrAlreadyInitialized):
		return apiErr(fiber.StatusConflict, "already_initialized", "setup has already been completed")
	case errors.Is(err, auth.ErrWeakPassword):
		return apiErr(fiber.StatusUnprocessableEntity, "weak_password", "password must be at least 8 characters")
	case errors.Is(err, auth.ErrInvalidEmail):
		return apiErr(fiber.StatusUnprocessableEntity, "invalid_email", "invalid email address")
	case errors.Is(err, auth.ErrResetTokenInvalid):
		return apiErr(fiber.StatusBadRequest, "reset_invalid", "this reset link is invalid or has expired")
	case errors.Is(err, auth.ErrUserInactive):
		return apiErr(fiber.StatusForbidden, "user_inactive", "this account is disabled")
	default:
		return err
	}
}
