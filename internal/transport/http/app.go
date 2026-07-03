package http

import (
	"context"
	"database/sql"
	"log/slog"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/logger"
	"github.com/gofiber/fiber/v2/middleware/recover"
	"github.com/gofiber/fiber/v2/middleware/requestid"

	"go-bug-tracker/internal/alerts"
	"go-bug-tracker/internal/attachments"
	"go-bug-tracker/internal/audit"
	"go-bug-tracker/internal/auth"
	"go-bug-tracker/internal/comments"
	"go-bug-tracker/internal/config"
	"go-bug-tracker/internal/dashboards"
	"go-bug-tracker/internal/events"
	"go-bug-tracker/internal/feedback"
	"go-bug-tracker/internal/ingest"
	"go-bug-tracker/internal/ingeststats"
	"go-bug-tracker/internal/issues"
	"go-bug-tracker/internal/monitors"
	"go-bug-tracker/internal/notify"
	"go-bug-tracker/internal/org"
	"go-bug-tracker/internal/participants"
	"go-bug-tracker/internal/perf"
	"go-bug-tracker/internal/profiles"
	"go-bug-tracker/internal/projects"
	"go-bug-tracker/internal/quota"
	"go-bug-tracker/internal/releases"
	"go-bug-tracker/internal/savedsearch"
	"go-bug-tracker/internal/sourcemaps"
	"go-bug-tracker/internal/teams"
)

// Params carries the dependencies the HTTP layer needs.
type Params struct {
	Config        *config.Config
	DB            *sql.DB
	Logger        *slog.Logger
	Auth          *auth.Service
	Teams         *teams.Service
	Projects      *projects.Service
	Issues        *issues.Service
	Events        *events.Service
	Comments      *comments.Service
	Participants  *participants.Service
	Notify        *notify.Service
	Ingest        *ingest.Service
	Quota         *quota.Service
	Stats         *ingeststats.Recorder
	Sourcemaps    *sourcemaps.Service
	Org           *org.Service
	Releases      *releases.Service
	Perf          *perf.Store
	Profiles      *profiles.Store
	Monitors      *monitors.Store
	MonitorPoller *monitors.Poller
	MonitorHub    *monitors.Hub
	Saved         *savedsearch.Service
	Dashboards    *dashboards.Store
	Alerts        *alerts.Service
	Audit         *audit.Recorder
	Attachments   *attachments.Store
	Feedback      *feedback.Store
}

// Server wraps the Fiber app. This package is the only one that imports Fiber.
type Server struct {
	app           *fiber.App
	log           *slog.Logger
	db            *sql.DB
	auth          *auth.Service
	teams         *teams.Service
	projects      *projects.Service
	issues        *issues.Service
	events        *events.Service
	comments      *comments.Service
	participants  *participants.Service
	notify        *notify.Service
	ingest        *ingest.Service
	quota         *quota.Service
	stats         *ingeststats.Recorder
	sourcemaps    *sourcemaps.Service
	org           *org.Service
	releases      *releases.Service
	perf          *perf.Store
	profiles      *profiles.Store
	monitors      *monitors.Store
	monitorPoller *monitors.Poller
	monitorHub    *monitors.Hub
	saved         *savedsearch.Service
	dashboards    *dashboards.Store
	alerts        *alerts.Service
	audit         *audit.Recorder
	attachments   *attachments.Store
	feedback      *feedback.Store
	secureCookies bool
}

// New builds the HTTP server with baseline middleware and routes.
func New(p Params) *Server {
	s := &Server{
		log:           p.Logger,
		db:            p.DB,
		auth:          p.Auth,
		teams:         p.Teams,
		projects:      p.Projects,
		issues:        p.Issues,
		events:        p.Events,
		comments:      p.Comments,
		participants:  p.Participants,
		notify:        p.Notify,
		ingest:        p.Ingest,
		quota:         p.Quota,
		stats:         p.Stats,
		sourcemaps:    p.Sourcemaps,
		org:           p.Org,
		releases:      p.Releases,
		perf:          p.Perf,
		profiles:      p.Profiles,
		monitors:      p.Monitors,
		monitorPoller: p.MonitorPoller,
		monitorHub:    p.MonitorHub,
		saved:         p.Saved,
		dashboards:    p.Dashboards,
		alerts:        p.Alerts,
		audit:         p.Audit,
		attachments:   p.Attachments,
		feedback:      p.Feedback,
		secureCookies: strings.EqualFold(p.Config.Env, "production"),
	}

	fcfg := fiber.Config{
		AppName:               "go-bug-tracker",
		DisableStartupMessage: true,
		ErrorHandler:          errorHandler,
		BodyLimit:             int(p.Config.MaxEnvelopeCompressedBytes),
	}
	// Behind a reverse proxy, resolve the real client IP from a forwarded header
	// (else c.IP() records the proxy). TrustedProxies (when set) restricts which
	// upstream peers may set it; empty ⇒ trust the header unconditionally.
	if p.Config.TrustProxyHeaders {
		fcfg.ProxyHeader = p.Config.ProxyHeader
		if len(p.Config.TrustedProxies) > 0 {
			fcfg.EnableTrustedProxyCheck = true
			fcfg.TrustedProxies = p.Config.TrustedProxies
		}
	}
	app := fiber.New(fcfg)
	app.Use(requestid.New())
	app.Use(recover.New())
	app.Use(logger.New())
	app.Use(securityHeaders)

	s.registerSystemRoutes(app)
	s.registerAPIRoutes(app)
	s.registerSlackRoutes(app)
	s.registerIngestRoutes(app)
	s.registerStaticRoutes(app, p.Config.DistDir) // must be last (catch-all SPA fallback)

	s.app = app
	return s
}

// Listen blocks serving on addr (e.g. ":8080").
func (s *Server) Listen(addr string) error { return s.app.Listen(addr) }

// Shutdown gracefully drains in-flight requests.
func (s *Server) Shutdown(ctx context.Context) error { return s.app.ShutdownWithContext(ctx) }

func (s *Server) registerSystemRoutes(app *fiber.App) {
	app.Get("/healthz", func(c *fiber.Ctx) error {
		ctx, cancel := context.WithTimeout(c.UserContext(), 2*time.Second)
		defer cancel()
		if err := s.db.PingContext(ctx); err != nil {
			return c.Status(fiber.StatusServiceUnavailable).
				JSON(fiber.Map{"status": "unhealthy", "error": "database unavailable"})
		}
		return c.JSON(fiber.Map{"status": "ok"})
	})
}
