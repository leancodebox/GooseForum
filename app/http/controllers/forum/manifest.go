package forum

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
	"github.com/leancodebox/GooseForum/app/service/themeservice"
)

func WebManifest(c *gin.Context) {
	name := siteTitle()
	small, large := "/static/pic/icons/icon-192.png", "/static/pic/icons/icon-512.png"
	if icon := hotdataserve.GetSiteSettingsConfigCache().SiteIcon; icon != nil && icon.Small != "" && icon.Large != "" {
		small, large = icon.Small, icon.Large
	}
	color := themeColor(themeservice.Runtime().Colors.Payload(), themeservice.LightName)
	c.Header("Content-Type", "application/manifest+json")
	c.Header("Cache-Control", "no-cache")
	c.JSON(http.StatusOK, gin.H{
		"id": "/", "start_url": "/", "scope": "/",
		"name": name, "short_name": name,
		"display": "standalone", "theme_color": color, "background_color": color,
		"icons": []gin.H{
			{"src": small, "sizes": "192x192", "type": "image/png"},
			{"src": large, "sizes": "512x512", "type": "image/png"},
		},
	})
}
