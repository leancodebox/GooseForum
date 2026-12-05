package middleware

import (
    "strings"

    "github.com/gin-gonic/gin"

	"github.com/leancodebox/GooseForum/app/bundles/preferences"
)
// SecurityCSP is a list of domains for Content Security Policy (CSP) configuration.
var SecurityCSP = preferences.GetStringSlice("security.csp_domains")

// SecurityHeader sets the default browser security headers.
func SecurityHeader(c *gin.Context) {
	// If the CSP configuration is not empty or the request method is GET, set the Content-Security-Policy header.
	if len(SecurityCSP) > 0 || c.Request.Method == "GET" {
		// Join the list of domains into a single string for the CSP header.
		domains := strings.Join(SecurityCSP, " ")

		csp := "default-src 'self'; " +
			"script-src 'self' 'unsafe-inline' " + domains + "; " +
			"style-src 'self' 'unsafe-inline'; " +
			"img-src * data: blob:; " +
			"font-src 'self' data: " + domains + "; " +
			"connect-src 'self' " + domains + "; " +
			"frame-src 'self'; " +
			"object-src 'none'; " +
			"base-uri 'self'"

		c.Header("Content-Security-Policy", csp)
	}
	// Set other security headers
	c.Header("X-Frame-Options", "SAMEORIGIN")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Referrer-Policy", "strict-origin-when-cross-origin")
	c.Next()
}