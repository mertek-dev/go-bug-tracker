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
		return mapIngestError(err)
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
		return mapIngestError(err)
	}
	return c.JSON(fiber.Map{"id": id})
}

func mapIngestError(err error) error {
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
