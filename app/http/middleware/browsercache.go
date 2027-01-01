package middleware

import (
	"github.com/gofiber/fiber/v3"
	"github.com/leancodebox/GooseForum/app/bundles/setting"
	"github.com/leancodebox/GooseForum/app/http/httputil"
)

// BrowserCache applies long public cache headers in production.
func BrowserCache(c fiber.Ctx) error {
	if !setting.IsProduction() {
		return c.Next()
	}
	httputil.SetLongPublic(c)
	return c.Next()
}
