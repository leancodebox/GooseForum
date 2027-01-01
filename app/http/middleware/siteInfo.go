package middleware

import (
	"github.com/gofiber/fiber/v3"
)

// SiteInfo writes a simple X-Powered-By response header.
func SiteInfo(context fiber.Ctx) error {
	context.Set("X-Powered-By", "GooseForum/0.0.1")
	return context.Next()
}
