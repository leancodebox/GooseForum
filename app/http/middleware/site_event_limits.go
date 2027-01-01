package middleware

import (
	"net/http"
	"sync/atomic"

	"github.com/gofiber/fiber/v3"
)

// LimitSiteEventRequests runs before session lookup. Saturated requests do not
// queue or retain authentication state while waiting for a slot.
func LimitSiteEventRequests(maxConcurrent func() int) fiber.Handler {
	var active atomic.Int64
	return func(c fiber.Ctx) error {
		c.Set("Cache-Control", "private, no-store")
		// The protocol accepts three scalar fields, including one uint64.
		if len(c.Request().URI().QueryString()) > 1024 {
			c.Status(http.StatusRequestURITooLong)
			return nil
		}
		// Limit the headers retained by each waiting request (including cookies).
		headerBytes := 0
		for name, value := range c.Request().Header.All() {
			headerBytes += len(name) + len(value) + 4
		}
		if headerBytes > 32<<10 {
			c.Status(http.StatusRequestHeaderFieldsTooLarge)
			return nil
		}
		limit := int64(maxConcurrent())
		for {
			current := active.Load()
			if current >= limit {
				c.Set("Retry-After", "2")
				c.Status(http.StatusServiceUnavailable)
				return nil
			}
			if active.CompareAndSwap(current, current+1) {
				break
			}
		}
		defer active.Add(-1)
		ctx, cancel := pollContext(c.Context(), c.RequestCtx().Conn())
		defer cancel()
		c.SetContext(ctx)
		return c.Next()
	}
}
