package http

import (
	"bytes"
	"errors"
	"strconv"

	"github.com/gofiber/fiber/v2"

	"go-bug-tracker/internal/ingest"
)

func (s *Server) handleIngestEnvelope(c *fiber.Ctx) error {
	num, err := strconv.ParseInt(c.Params("project_id"), 10, 64)
	if err != nil {
		return apiErr(fiber.StatusBadRequest, "bad_request", "invalid project id")
	}
	id, err := s.ingest.Envelope(c.UserContext(), num,
		c.Get("X-Sentry-Auth"), c.Query("sentry_key"), c.Get("Content-Encoding"),
		bytes.NewReader(c.Body()))
	if err != nil {
		return s.mapIngestError(c, err)
	}
	return c.JSON(fiber.Map{"id": id})
}

func (s *Server) handleIngestStore(c *fiber.Ctx) error {
	num, err := strconv.ParseInt(c.Params("project_id"), 10, 64)
	if err != nil {
		return apiErr(fiber.StatusBadRequest, "bad_request", "invalid project id")
	}
	id, err := s.ingest.Store(c.UserContext(), num,
		c.Get("X-Sentry-Auth"), c.Query("sentry_key"), c.Get("Content-Encoding"),
		bytes.NewReader(c.Body()))
	if err != nil {
		return s.mapIngestError(c, err)
	}
	return c.JSON(fiber.Map{"id": id})
}

// handleUserFeedback accepts a crash-report / widget feedback submission
// (DSN-authenticated). Accepts Sentry's field names + snake_case aliases.
func (s *Server) handleUserFeedback(c *fiber.Ctx) error {
	num, err := strconv.ParseInt(c.Params("project_id"), 10, 64)
	if err != nil {
		return apiErr(fiber.StatusBadRequest, "bad_request", "invalid project id")
	}
	var body struct {
		EventID  string `json:"event_id"`
		Name     string `json:"name"`
		Email    string `json:"email"`
		Comments string `json:"comments"`
		Message  string `json:"message"` // alias some widgets use for comments
	}
	if err := c.BodyParser(&body); err != nil {
		return apiErr(fiber.StatusBadRequest, "bad_request", "invalid JSON body")
	}
	comments := body.Comments
	if comments == "" {
		comments = body.Message
	}
	if err := s.ingest.UserFeedback(c.UserContext(), num,
		c.Get("X-Sentry-Auth"), c.Query("sentry_key"),
		body.EventID, body.Name, body.Email, comments); err != nil {
		return s.mapIngestError(c, err)
	}
	return c.SendStatus(fiber.StatusCreated)
}

func (s *Server) mapIngestError(c *fiber.Ctx, err error) error {
	// Quota → 429 with Sentry rate-limit headers. Written directly so the headers
	// survive into the response.
	var qerr *ingest.QuotaError
	if errors.As(err, &qerr) {
		c.Set("X-Sentry-Rate-Limits", qerr.Header)
		c.Set("Retry-After", strconv.Itoa(qerr.RetryAfter))
		return c.Status(fiber.StatusTooManyRequests).JSON(fiber.Map{
			"error": fiber.Map{"code": "rate_limited", "message": "quota exceeded"},
		})
	}
	switch {
	case errors.Is(err, ingest.ErrUnauthorized):
		return apiErr(fiber.StatusForbidden, "invalid_dsn", "invalid project or key")
	case errors.Is(err, ingest.ErrPayloadTooLarge):
		return apiErr(fiber.StatusRequestEntityTooLarge, "payload_too_large", "payload too large")
	case errors.Is(err, ingest.ErrBadRequest):
		return apiErr(fiber.StatusBadRequest, "bad_request", "malformed request")
	default:
		return err
	}
}

// ingestCORS allows browser SDKs to post cross-origin; OPTIONS preflight returns 200.
func ingestCORS(c *fiber.Ctx) error {
	c.Set("Access-Control-Allow-Origin", "*")
	c.Set("Access-Control-Allow-Methods", "POST, OPTIONS")
	c.Set("Access-Control-Allow-Headers", "Content-Type, Content-Encoding, X-Sentry-Auth")
	if c.Method() == fiber.MethodOptions {
		return c.SendStatus(fiber.StatusOK)
	}
	return c.Next()
}
