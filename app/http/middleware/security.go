package middleware

import "github.com/gofiber/fiber/v3"

// SecurityHeader prevents MIME sniffing across all response types.
func SecurityHeader(c fiber.Ctx) error {
	c.Set("X-Content-Type-Options", "nosniff")
	return c.Next()
}
