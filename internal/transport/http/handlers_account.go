package http

import (
	"encoding/base64"
	"errors"
	"time"

	"github.com/gofiber/fiber/v2"
	qrcode "github.com/skip2/go-qrcode"

	"go-bug-tracker/internal/auth"
)

func (s *Server) handleUpdateProfile(c *fiber.Ctx) error {
	var body struct {
		DisplayName string  `json:"display_name"`
		Email       string  `json:"email"`
		Locale      *string `json:"locale"` // pointer so an omitted field leaves the locale unchanged
	}
	if err := c.BodyParser(&body); err != nil {
		return apiErr(fiber.StatusBadRequest, "bad_request", "invalid JSON body")
	}
	cu := currentUser(c)
	locale := cu.Locale
	if body.Locale != nil {
		locale = *body.Locale
	}
	u, err := s.auth.UpdateProfile(c.UserContext(), cu.ID, body.DisplayName, body.Email, locale)
	if err != nil {
		return mapAccountError(err)
	}
	return ok(c, toUserView(u))
}

func (s *Server) handleSetLocale(c *fiber.Ctx) error {
	var body struct {
		Locale string `json:"locale"`
	}
	if err := c.BodyParser(&body); err != nil {
		return apiErr(fiber.StatusBadRequest, "bad_request", "invalid JSON body")
	}
	u, err := s.auth.SetLocale(c.UserContext(), currentUser(c).ID, body.Locale)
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

// --- 2FA (TOTP) ---

func (s *Server) handleBeginTOTP(c *fiber.Ctx) error {
	secret, url, err := s.auth.BeginTOTP(c.UserContext(), currentUser(c).ID)
	if err != nil {
		return err
	}
	resp := fiber.Map{"secret": secret, "otpauth_url": url}
	if png, qerr := qrcode.Encode(url, qrcode.Medium, 256); qerr == nil {
		resp["qr_png"] = "data:image/png;base64," + base64.StdEncoding.EncodeToString(png)
	}
	return ok(c, resp)
}

func (s *Server) handleEnableTOTP(c *fiber.Ctx) error {
	var body struct {
		Code string `json:"code"`
	}
	if err := c.BodyParser(&body); err != nil {
		return apiErr(fiber.StatusBadRequest, "bad_request", "invalid JSON body")
	}
	codes, err := s.auth.EnableTOTP(c.UserContext(), currentUser(c).ID, body.Code)
	if err != nil {
		return mapAccountError(err)
	}
	s.recordAudit(c, "twofa.enable", "user", currentUser(c).ID, "")
	return ok(c, fiber.Map{"recovery_codes": codes})
}

func (s *Server) handleRecoveryCodesStatus(c *fiber.Ctx) error {
	n, err := s.auth.RecoveryCodesRemaining(c.UserContext(), currentUser(c).ID)
	if err != nil {
		return err
	}
	return ok(c, fiber.Map{"remaining": n})
}

func (s *Server) handleRegenerateRecoveryCodes(c *fiber.Ctx) error {
	codes, err := s.auth.RegenerateRecoveryCodes(c.UserContext(), currentUser(c).ID)
	if err != nil {
		return mapAccountError(err)
	}
	return ok(c, fiber.Map{"recovery_codes": codes})
}

func (s *Server) handleDisableTOTP(c *fiber.Ctx) error {
	var body struct {
		Code string `json:"code"`
	}
	if err := c.BodyParser(&body); err != nil {
		return apiErr(fiber.StatusBadRequest, "bad_request", "invalid JSON body")
	}
	if err := s.auth.DisableTOTP(c.UserContext(), currentUser(c).ID, body.Code); err != nil {
		return mapAccountError(err)
	}
	s.recordAudit(c, "twofa.disable", "user", currentUser(c).ID, "")
	return c.SendStatus(fiber.StatusNoContent)
}

// --- API tokens ---

type tokenView struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Scopes     []string `json:"scopes"`
	CreatedAt  string   `json:"created_at"`
	LastUsedAt string   `json:"last_used_at,omitempty"`
}

func toTokenView(t auth.APIToken) tokenView {
	v := tokenView{ID: t.ID, Name: t.Name, Scopes: t.Scopes, CreatedAt: t.CreatedAt.UTC().Format(time.RFC3339)}
	if v.Scopes == nil {
		v.Scopes = []string{}
	}
	if t.LastUsedAt != nil {
		v.LastUsedAt = t.LastUsedAt.UTC().Format(time.RFC3339)
	}
	return v
}

func (s *Server) handleListTokens(c *fiber.Ctx) error {
	tokens, err := s.auth.ListAPITokens(c.UserContext(), currentUser(c).ID)
	if err != nil {
		return err
	}
	views := make([]tokenView, 0, len(tokens))
	for _, t := range tokens {
		views = append(views, toTokenView(t))
	}
	return ok(c, views)
}

func (s *Server) handleCreateToken(c *fiber.Ctx) error {
	var body struct {
		Name   string   `json:"name"`
		Scopes []string `json:"scopes"`
	}
	if err := c.BodyParser(&body); err != nil {
		return apiErr(fiber.StatusBadRequest, "bad_request", "invalid JSON body")
	}
	raw, t, err := s.auth.CreateAPIToken(c.UserContext(), currentUser(c).ID, body.Name, body.Scopes)
	if err != nil {
		return err
	}
	// The raw token is returned exactly once.
	v := toTokenView(*t)
	s.recordAudit(c, "token.create", "api_token", v.ID, v.Name)
	return created(c, fiber.Map{
		"id": v.ID, "name": v.Name, "scopes": v.Scopes, "created_at": v.CreatedAt, "token": raw,
	})
}

func (s *Server) handleRevokeToken(c *fiber.Ctx) error {
	if err := s.auth.RevokeAPIToken(c.UserContext(), currentUser(c).ID, c.Params("id")); err != nil {
		if errors.Is(err, auth.ErrTokenNotFound) {
			return apiErr(fiber.StatusNotFound, "token_not_found", "token not found")
		}
		return err
	}
	s.recordAudit(c, "token.revoke", "api_token", c.Params("id"), "")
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
	case errors.Is(err, auth.ErrInvalidTOTP):
		return apiErr(fiber.StatusUnprocessableEntity, "invalid_totp", "invalid two-factor code")
	case errors.Is(err, auth.ErrTOTPNotPending):
		return apiErr(fiber.StatusConflict, "totp_not_pending", "start 2FA setup first")
	default:
		return err
	}
}
