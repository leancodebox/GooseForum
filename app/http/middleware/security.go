package middleware

import "github.com/gin-gonic/gin"

// SecurityHeader prevents MIME sniffing across all response types.
func SecurityHeader(c *gin.Context) {
	c.Header("X-Content-Type-Options", "nosniff")
	c.Next()
}
