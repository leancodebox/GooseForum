package middleware

import (
	"log/slog"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/leancodebox/GooseForum/app/bundles/preferences"
)

func AccessLog(c fiber.Ctx) error {
	if !preferences.GetBool("server.accessLog", false) {
		return c.Next()
	}

	startTime := time.Now()
	path := c.Path()
	raw := string(c.Request().URI().QueryString())

	err := c.Next()

	latency := time.Since(startTime)
	statusCode := c.Response().StatusCode()

	if raw != "" {
		path = path + "?" + raw
	}

	fields := []any{
		"status", statusCode,
		"latency", latency.String(),
		"latency_ms", latency.Milliseconds(),
		"ip", c.IP(),
		"method", c.Method(),
		"path", path,
		"route", c.Route().Path,
	}

	slog.Info("access", fields...)
	return err
}
