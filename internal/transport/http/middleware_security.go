package http

import (
	"strings"

	"github.com/gofiber/fiber/v2"
)

// csp is built once: a policy compatible with the Vite-built SPA (inline module
// preamble + runtime env.js) — 'self' for scripts/styles plus 'unsafe-inline'
// for that preamble, data: images, and self-only connect/frame rules.
var csp = strings.Join([]string{
	"default-src 'self'",
	"base-uri 'self'",
	"frame-ancestors 'none'",
	"object-src 'none'",
	"img-src 'self' data:",
	"style-src 'self' 'unsafe-inline' https://fonts.googleapis.com",
	"font-src 'self' https://fonts.gstatic.com data:",
	"script-src 'self' 'unsafe-inline'",
	"connect-src 'self'",
	"form-action 'self'",
}, "; ")

// securityHeaders adds baseline hardening headers to every response.
func securityHeaders(c *fiber.Ctx) error {
	c.Set("X-Content-Type-Options", "nosniff")
	c.Set("X-Frame-Options", "DENY")
	c.Set("Referrer-Policy", "strict-origin-when-cross-origin")
	c.Set("X-XSS-Protection", "0") // modern browsers rely on CSP, not the legacy auditor
	c.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
	c.Set("Content-Security-Policy", csp)
	return c.Next()
}
