package http

import (
	"time"

	"github.com/gofiber/fiber/v2"

	"go-bug-tracker/internal/auth"
)

const (
	sessionCookieName = "session"
	localsUserKey     = "user"
)

// requireAuth rejects requests without a valid session cookie and stashes the
// authenticated user in c.Locals.
func (s *Server) requireAuth(c *fiber.Ctx) error {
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
