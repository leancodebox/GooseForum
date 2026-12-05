package middleware

import (
    "fmt"
    "strings"

    "github.com/gin-gonic/gin"

	"github.com/leancodebox/GooseForum/app/bundles/preferences"
)
// PreloadDomain 预加载域名列表
var PreloadDomain = preferences.GetStringSlice("app.preconnect_urls")
// PreloadMiddleware 预加载中间件
func PreloadMiddleware(c *gin.Context) {
	if len(PreloadDomain) == 0 {
		return
	}

	parts := make([]string, 0, len(PreloadDomain))
	for _, domain := range PreloadDomain {
		parts = append(parts, fmt.Sprintf("<%s>; rel=preconnect; crossorigin", domain))
	}
	c.Writer.Header().Set("Link", strings.Join(parts, ", "))
	c.Status(103)
}	
	