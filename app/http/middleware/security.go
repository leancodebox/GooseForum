package middleware

import (
    "strings"

    "github.com/gin-gonic/gin"

	"github.com/leancodebox/GooseForum/app/bundles/preferences"
)
// SecurityCSP and SecurityCSPFrame is a list of domains for Content Security Policy (CSP) configuration.
var SecurityCSP = preferences.GetStringSlice("security.csp_domains")
var SecurityCSPFrame = preferences.GetStringSlice("security.cspframe_domains")

// SecurityHeader prevents MIME sniffing across all response types.
func SecurityHeader(c *gin.Context) {
	c.Header("X-Content-Type-Options", "nosniff")
	c.Next()
}