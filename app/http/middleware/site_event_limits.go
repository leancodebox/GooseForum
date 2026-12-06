package middleware

import (
	"net/http"
	"sync/atomic"

	"github.com/gin-gonic/gin"
)

// LimitSiteEventRequests runs before session lookup. Saturated requests do not
// queue or retain authentication state while waiting for a slot.
func LimitSiteEventRequests(maxConcurrent func() int) gin.HandlerFunc {
	var active atomic.Int64
	return func(c *gin.Context) {
		c.Header("Cache-Control", "private, no-store")
		// The protocol accepts three scalar fields, including one uint64.
		if len(c.Request.URL.RawQuery) > 1024 {
			c.AbortWithStatus(http.StatusRequestURITooLong)
			return
		}
		// Limit the headers retained by each waiting request (including cookies).
		headerBytes := len(c.Request.Host)
		for name, values := range c.Request.Header {
			for _, value := range values {
				headerBytes += len(name) + len(value) + 4
			}
		}
		if headerBytes > 32<<10 {
			c.AbortWithStatus(http.StatusRequestHeaderFieldsTooLarge)
			return
		}
		limit := int64(maxConcurrent())
		for {
			current := active.Load()
			if current >= limit {
				c.Header("Retry-After", "2")
				c.AbortWithStatus(http.StatusServiceUnavailable)
				return
			}
			if active.CompareAndSwap(current, current+1) {
				break
			}
		}
		defer active.Add(-1)
		c.Next()
	}
}
