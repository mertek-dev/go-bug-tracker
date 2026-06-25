package http

import (
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"

	"go-bug-tracker/internal/auth"
)

const (
	sessionCookieName = "session"
	localsUserKey     = "user"
)

// requireAuth accepts either a session cookie or an `Authorization: Bearer
// <token>` personal access token, and stashes the authenticated user in c.Locals.
func (s *Server) requireAuth(c *fiber.Ctx) error {
	// Bearer token (API clients) takes precedence when present.
	if h := c.Get("Authorization"); strings.HasPrefix(h, "Bearer ") {
		raw := strings.TrimSpace(strings.TrimPrefix(h, "Bearer "))
		user, err := s.auth.AuthenticateToken(c.UserContext(), raw)
		if err != nil {
			return apiErr(fiber.StatusUnauthorized, "unauthenticated", "invalid API token")
		}
		c.Locals(localsUserKey, user)
		return c.Next()
	}

	sid := c.Cookies(sessionCookieName)
	if sid == "" {
		return apiErr(fiber.StatusUnauthorized, "unauthenticated", "authentication required")
	}
	user, err := s.auth.Authenticate(c.UserContext(), sid)
	if err != nil {
		s.clearSessionCookie(c)
		return apiErr(fiber.StatusUnauthorized, "unauthenticated", "session invalid or expired")
	}
	c.Locals(localsUserKey, user)
	return c.Next()
}

// currentUser returns the authenticated user set by requireAuth.
func currentUser(c *fiber.Ctx) *auth.User {
	u, _ := c.Locals(localsUserKey).(*auth.User)
	return u
}

// requireAdmin rejects non-admin users. Must be chained after requireAuth.
func (s *Server) requireAdmin(c *fiber.Ctx) error {
	u := currentUser(c)
	if u == nil || u.Role != auth.RoleAdmin {
		return apiErr(fiber.StatusForbidden, "forbidden", "admin role required")
	}
	return c.Next()
}

func (s *Server) setSessionCookie(c *fiber.Ctx, sid string, ttl time.Duration) {
	c.Cookie(&fiber.Cookie{
		Name:     sessionCookieName,
		Value:    sid,
		Path:     "/",
		HTTPOnly: true,
		Secure:   s.secureCookies,
		SameSite: "Lax",
		Expires:  time.Now().Add(ttl),
	})
}

func (s *Server) clearSessionCookie(c *fiber.Ctx) {
	c.Cookie(&fiber.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		HTTPOnly: true,
		Secure:   s.secureCookies,
		SameSite: "Lax",
		Expires:  time.Now().Add(-time.Hour),
	})
}
