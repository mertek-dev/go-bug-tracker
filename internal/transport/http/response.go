package http

import "github.com/gofiber/fiber/v2"

// apiError is a domain-mapped HTTP error rendered into the standard error envelope.
type apiError struct {
	status  int
	code    string
	message string
}

func (e *apiError) Error() string { return e.message }

func apiErr(status int, code, message string) *apiError {
	return &apiError{status: status, code: code, message: message}
}

// ok writes { "data": <data> } with 200.
func ok(c *fiber.Ctx, data any) error {
	return c.JSON(fiber.Map{"data": data})
}

// created writes { "data": <data> } with 201.
func created(c *fiber.Ctx, data any) error {
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"data": data})
}
