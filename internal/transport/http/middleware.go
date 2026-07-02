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

// scope enforces that a bearer-token principal holds at least one of `need`
// (after hierarchy expansion). Session logins and legacy tokens have no scopes
// (nil) and are unrestricted — they always pass. Must be chained after
// requireAuth. Multiple needs are OR-ed.
func (s *Server) scope(need ...string) fiber.Handler {
	return func(c *fiber.Ctx) error {
		u := currentUser(c)
		if u == nil {
			return apiErr(fiber.StatusUnauthorized, "unauthenticated", "authentication required")
		}
		if auth.HasAnyScope(u.Scopes, need) {
			return c.Next()
		}
		return apiErr(fiber.StatusForbidden, "insufficient_scope",
			"this API token lacks the required scope: "+strings.Join(need, " or "))
	}
}

// scopeMethod is a method-aware scope gate for a whole route group: safe methods
// (GET/HEAD/OPTIONS) require readNeed, unsafe methods require writeNeed. An empty
// scope for a class disables enforcement for that class (pass-through), which is
// how mixed-domain groups gate only reads and defer writes to per-route scopes.
func (s *Server) scopeMethod(readNeed, writeNeed string) fiber.Handler {
	return func(c *fiber.Ctx) error {
		u := currentUser(c)
		if u == nil {
			return apiErr(fiber.StatusUnauthorized, "unauthenticated", "authentication required")
		}
		var need string
		switch c.Method() {
		case fiber.MethodGet, fiber.MethodHead, fiber.MethodOptions:
			need = readNeed
		default:
			need = writeNeed
		}
		if need == "" || auth.HasAnyScope(u.Scopes, []string{need}) {
			return c.Next()
		}
		return apiErr(fiber.StatusForbidden, "insufficient_scope",
			"this API token lacks the required scope: "+need)
	}
}

// denyBearer blocks bearer-token principals outright, reserving a route for
// interactive (session) use. Account self-management and token administration
// must not be reachable by an API token — otherwise a narrow token could
// escalate by minting a broader one or changing the owner's credentials.
func (s *Server) denyBearer(c *fiber.Ctx) error {
	if strings.HasPrefix(c.Get("Authorization"), "Bearer ") {
		return apiErr(fiber.StatusForbidden, "session_only",
			"this action requires an interactive session, not an API token")
	}
	return c.Next()
}

// requireProjectActive rejects access to a project that is pending deletion (or
// doesn't exist), so every /projects/:id/* endpoint is uniformly blocked once a
// project is soft-deleted. `service.Get` stays permissive for internal callers;
// this guard is the edge enforcement.
//
// It parses the id from the path rather than c.Params("id"): as group-level
// middleware it runs before Fiber binds the final route's params, so c.Params
// would be empty. Exemptions: the collection routes (no id / "pending-delete"),
// DELETE (idempotent re-delete), and the restore route (acts on a pending one).
func (s *Server) requireProjectActive(c *fiber.Ctx) error {
	rest := strings.TrimPrefix(c.Path(), "/api/_/projects/")
	if rest == c.Path() {
		return c.Next() // not under /projects/<id>
	}
	id, _, _ := strings.Cut(rest, "/")
	if id == "" || id == "pending-delete" || c.Method() == fiber.MethodDelete ||
		strings.HasSuffix(c.Path(), "/restore") {
		return c.Next()
	}
	found, pending, err := s.projects.AccessState(c.UserContext(), id)
	if err != nil {
		return err
	}
	if !found || pending {
		return apiErr(fiber.StatusNotFound, "project_not_found", "project not found")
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
