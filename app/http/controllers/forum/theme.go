package forum

import (
	"net/http"

	"github.com/gofiber/fiber/v3"
	"github.com/leancodebox/GooseForum/app/models/forum/pageConfig"
	"github.com/leancodebox/GooseForum/app/service/themeservice"
)

type ThemePreviewProps struct {
	Theme    pageConfig.SiteThemeConfig `json:"theme"`
	Defaults pageConfig.SiteThemeConfig `json:"defaults"`
}

func ThemePreview(c fiber.Ctx) {
	payload := PagePayload{
		Component: PageComponentThemePreview,
		Props: ThemePreviewProps{
			Theme:    themeservice.LoadConfig(),
			Defaults: themeservice.Defaults(),
		},
		Meta:    buildSimpleMeta(c, "meta.themePreview"),
		Layout:  buildLayout(c, "theme-preview"),
		URL:     buildPageURL(c),
		Version: payloadVersion,
	}
	renderAppShell(c, payload)
}

func SiteThemeCSS(c fiber.Ctx) {
	runtimeTheme := themeservice.Runtime()
	if !runtimeTheme.Enabled || runtimeTheme.CSS == "" {
		c.Status(http.StatusNotFound)
		return
	}

	c.Set("Content-Type", "text/css; charset=utf-8")
	c.Set("Cache-Control", "public, max-age=31536000, immutable")
	c.Set("ETag", runtimeTheme.ETag)
	if match := c.Get("If-None-Match"); match != "" && match == runtimeTheme.ETag {
		c.Status(http.StatusNotModified)
		return
	}
	c.Status(http.StatusOK).SendString(runtimeTheme.CSS)
}
