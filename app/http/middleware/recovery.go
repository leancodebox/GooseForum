package middleware

import (
	"github.com/gofiber/fiber/v3"
	fiberrecover "github.com/gofiber/fiber/v3/middleware/recover"
	paniclog "github.com/leancodebox/GooseForum/app/bundles/recovery"
)

// Recovery logs request context for panics and returns HTTP 500.
func Recovery() fiber.Handler {
	return fiberrecover.New(fiberrecover.Config{PanicHandler: func(c fiber.Ctx, err any) error {
		attrs := []any{
			"method", c.Method(),
			"path", c.Path(),
			"query", string(c.Request().URI().QueryString()),
			"route", c.Route().Path,
			"ip", c.IP(),
			"user_agent", c.Get("User-Agent"),
		}
		if referer := c.Get("Referer"); referer != "" {
			attrs = append(attrs, "referer", referer)
		}
		paniclog.LogPanic("http_request", err, attrs...)
		c.Response().ResetBody()
		c.Status(fiber.StatusInternalServerError)
		return nil
	}})
}
