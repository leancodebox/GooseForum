package middleware

import (
    "strings"

    "github.com/gin-gonic/gin"

	"github.com/leancodebox/GooseForum/app/bundles/preferences"
)
// SecurityCSP and SecurityCSPFrame is a list of domains for Content Security Policy (CSP) configuration.
var SecurityCSP = preferences.GetStringSlice("security.csp_domains")
var SecurityCSPFrame = preferences.GetStringSlice("security.cspframe_domains")

// SecurityHeader sets the default browser security headers.
func SecurityHeader(c *gin.Context) {
	// Set Content Security Policy (CSP) header if configured and the request is a GET request for HTML content.
	if c.Request.Method == "GET" && strings.Contains(c.GetHeader("Accept"), "text/html") {
		// Join the list of domains into a single string for the CSP header.
		framedomains := strings.Join(SecurityCSPFrame, " ")
		domains := strings.Join(SecurityCSP, " ")

    csp := "default-src 'self'; " +
        "script-src 'self' 'unsafe-inline' " + domains + "; " +
        "style-src 'self' 'unsafe-inline' " + domains + "; " +
        "worker-src 'self' blob:; " +
        "img-src * data: blob:; " +
        "font-src 'self' data: " + domains + "; " +
        "connect-src 'self' " + domains + "; " +
        "frame-src 'self' " + framedomains + "; " +
		"media-src 'self' " + domains + "; " +
        "object-src 'none'; " +
		"form-action 'self'; " +
        "base-uri 'none'"

		c.Header("Content-Security-Policy", csp)
	}
	// Set other security headers
	c.Header("X-Frame-Options", "SAMEORIGIN")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Referrer-Policy", "strict-origin-when-cross-origin")
	c.Next()
}