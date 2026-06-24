package http

import (
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/csrf"
)

// registerAPIRoutes mounts the App API under /api/_ with CSRF protection.
// CSRF uses a double-submit cookie: GETs set a non-HttpOnly `csrf_` cookie that
// the SPA echoes back in the X-Csrf-Token header on unsafe requests.
func (s *Server) registerAPIRoutes(app *fiber.App) {
	api := app.Group("/api/_")
	api.Use(csrf.New(csrf.Config{
		KeyLookup:      "header:X-Csrf-Token",
		CookieName:     "csrf_",
		CookieSameSite: "Lax",
		CookieSecure:   s.secureCookies,
		CookieHTTPOnly: false,
		Expiration:     1 * time.Hour,
	}))

	api.Get("/setup/status", s.handleSetupStatus)
	api.Post("/setup", s.handleSetup)
	api.Post("/auth/login", s.handleLogin)
	api.Post("/auth/logout", s.handleLogout)
	api.Get("/auth/me", s.requireAuth, s.handleMe)

	team := api.Group("/teams", s.requireAuth)
	team.Get("/", s.handleListTeams)
	team.Post("/", s.handleCreateTeam)

	proj := api.Group("/projects", s.requireAuth)
	proj.Get("/", s.handleListProjects)
	proj.Post("/", s.handleCreateProject)
	proj.Get("/:id", s.handleGetProject)
}
