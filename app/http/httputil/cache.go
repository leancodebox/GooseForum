// Package httputil contains small HTTP response helpers.
package httputil

import (
	"github.com/gofiber/fiber/v3"
)

// SetLongPublic marks the response as publicly cacheable for static assets.
func SetLongPublic(c fiber.Ctx) {
	c.Set("Cache-Control", "public, max-age=18144000")
}
