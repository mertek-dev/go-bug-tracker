package http

import "github.com/gofiber/fiber/v2"

// errorHandler converts errors into the App API error envelope:
//
//	{ "error": { "code": "...", "message": "..." } }
//
// As domain error types are introduced they are mapped here to stable codes and
// HTTP statuses (see docs/steering/api-conventions.md).
func errorHandler(c *fiber.Ctx, err error) error {
	code := fiber.StatusInternalServerError
	msg := "internal server error"
	errCode := "internal_error"

	var fe *fiber.Error
	if e, ok := err.(*fiber.Error); ok {
		fe = e
		code = e.Code
		msg = e.Message
		errCode = statusToCode(e.Code)
	}
	_ = fe

	return c.Status(code).JSON(fiber.Map{
		"error": fiber.Map{"code": errCode, "message": msg},
	})
}

func statusToCode(status int) string {
	switch status {
	case fiber.StatusBadRequest:
		return "bad_request"
	case fiber.StatusUnauthorized:
		return "unauthenticated"
	case fiber.StatusForbidden:
		return "forbidden"
	case fiber.StatusNotFound:
		return "not_found"
	case fiber.StatusConflict:
		return "conflict"
	case fiber.StatusUnprocessableEntity:
		return "validation_failed"
	case fiber.StatusTooManyRequests:
		return "rate_limited"
	default:
		return "internal_error"
	}
}
