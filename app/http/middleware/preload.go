package middleware

import (
    "fmt"
    "strings"

    "github.com/gin-gonic/gin"

	"github.com/leancodebox/GooseForum/app/bundles/preferences"
)
// PreloadDomain is a list of domains for preloading specified domains.
var PreloadDomain = preferences.GetStringSlice("app.preconnect_urls")
// PreloadMiddleware sets the Link header for preloading specified domains.
func PreloadMiddleware(c *gin.Context) {
	if len(PreloadDomain) == 0 || c.Request.Method != "GET" {
		return
	}

	parts := make([]string, 0, len(PreloadDomain))
	for _, domain := range PreloadDomain {
		parts = append(parts, fmt.Sprintf("<%s>; rel=preconnect; crossorigin", domain))
	}
	c.Writer.Header().Set("Link", strings.Join(parts, ", "))
	c.Status(103)
}	
	