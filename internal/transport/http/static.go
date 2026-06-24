package http

import (
	"net/http"
	"os"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/filesystem"
)

// registerStaticRoutes serves the built SPA from distDir with client-side-routing
// fallback to index.html. It is a no-op when distDir is absent (the dev case,
// where the SPA is served by Vite on its own port and proxies /api here).
//
// The SPA is NOT embedded in the binary — distDir is plain files on disk
// (populated by the cmd/run entrypoint / Docker copy), so frontend changes never
// require recompiling the backend. API and health routes are excluded so they
// keep returning JSON rather than index.html.
func (s *Server) registerStaticRoutes(app *fiber.App, distDir string) {
	if distDir == "" {
		return
	}
	if _, err := os.Stat(distDir); err != nil {
		s.log.Info("SPA dist dir not present; not serving static assets (dev: use Vite)", "dir", distDir)
		return
	}
	app.Use(filesystem.New(filesystem.Config{
		Root:         http.Dir(distDir),
		Index:        "index.html",
		NotFoundFile: "index.html", // SPA fallback for client-side routes
		Browse:       false,
		Next:         func(c *fiber.Ctx) bool { return isBackendPath(c.Path()) },
	}))
}

func isBackendPath(p string) bool {
	return strings.HasPrefix(p, "/api/") || p == "/healthz"
}
