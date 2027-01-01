package forum

import (
	"net/http"

	"github.com/gofiber/fiber/v3"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
	"github.com/leancodebox/GooseForum/app/service/themeservice"
)

func WebManifest(c fiber.Ctx) {
	name := siteTitle()
	small, large := "/static/pic/icons/icon-192.png", "/static/pic/icons/icon-512.png"
	if icon := hotdataserve.GetSiteSettingsConfigCache().SiteIcon; icon != nil && icon.Small != "" && icon.Large != "" {
		small, large = icon.Small, icon.Large
	}
	color := themeColor(themeservice.Runtime().Colors.Payload(), themeservice.LightName)

	c.Set("Cache-Control", "no-cache")
	c.Status(http.StatusOK).JSON(fiber.Map{
		"id": "/", "start_url": "/", "scope": "/",
		"name": name, "short_name": name,
		"display": "standalone", "theme_color": color, "background_color": color,
		"icons": []fiber.Map{
			{"src": small, "sizes": "192x192", "type": "image/png"},
			{"src": large, "sizes": "512x512", "type": "image/png"},
		},
	}, "application/manifest+json")
}
