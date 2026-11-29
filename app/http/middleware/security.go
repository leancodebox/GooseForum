package middleware

import "github.com/gin-gonic/gin"

// SecurityHeader sets the default browser security headers.
func SecurityHeader(c *gin.Context) {
	c.Header("X-Frame-Options", "SAMEORIGIN")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Referrer-Policy", "strict-origin-when-cross-origin")
	c.Next()
}
