package http

import (
	"context"
	"database/sql"
	"log/slog"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/logger"
	"github.com/gofiber/fiber/v2/middleware/recover"
	"github.com/gofiber/fiber/v2/middleware/requestid"

	"go-bug-tracker/internal/config"
)

// Params carries the dependencies the HTTP layer needs.
type Params struct {
	Config *config.Config
	DB     *sql.DB
	Logger *slog.Logger
}

// Server wraps the Fiber app. This package is the only one that imports Fiber.
type Server struct {
	app *fiber.App
	log *slog.Logger
}

// New builds the HTTP server with baseline middleware and routes. Feature routes
// (ingest, auth, projects, ...) are registered here as they land.
func New(p Params) *Server {
	app := fiber.New(fiber.Config{
		AppName:               "go-bug-tracker",
		DisableStartupMessage: true,
		ErrorHandler:          errorHandler,
	})

	app.Use(requestid.New())
	app.Use(recover.New())
	app.Use(logger.New())

	registerSystemRoutes(app, p)

	return &Server{app: app, log: p.Logger}
}

// Listen blocks serving on addr (e.g. ":8080").
func (s *Server) Listen(addr string) error { return s.app.Listen(addr) }

// Shutdown gracefully drains in-flight requests.
func (s *Server) Shutdown(ctx context.Context) error { return s.app.ShutdownWithContext(ctx) }

func registerSystemRoutes(app *fiber.App, p Params) {
	app.Get("/healthz", func(c *fiber.Ctx) error {
		ctx, cancel := context.WithTimeout(c.UserContext(), 2*time.Second)
		defer cancel()
		if err := p.DB.PingContext(ctx); err != nil {
			return c.Status(fiber.StatusServiceUnavailable).
				JSON(fiber.Map{"status": "unhealthy", "error": "database unavailable"})
		}
		return c.JSON(fiber.Map{"status": "ok"})
	})

	// Placeholder root until the SPA + API routes land.
	app.Get("/", func(c *fiber.Ctx) error {
		return c.JSON(fiber.Map{
			"service": "go-bug-tracker",
			"status":  "phase 0 — foundations",
		})
	})
}
