package forum

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/leancodebox/GooseForum/app/http/page"
	"github.com/leancodebox/GooseForum/app/service/themeservice"
)

func ThemePreview(c *gin.Context) {
	renderPage(c, Page{
		Component: page.ThemePreview,
		Props: page.ThemePreviewProps{
			Theme:    themeservice.LoadConfig(),
			Defaults: themeservice.Defaults(),
		},
		Meta:      buildSimpleMeta(c, "meta.themePreview"),
		ActiveKey: "theme-preview",
	})
}

func SiteThemeCSS(c *gin.Context) {
	runtimeTheme := themeservice.Runtime()
	if !runtimeTheme.Enabled || runtimeTheme.CSS == "" {
		c.Status(http.StatusNotFound)
		return
	}

	c.Header("Content-Type", "text/css; charset=utf-8")
	c.Header("Cache-Control", "public, max-age=31536000, immutable")
	c.Header("ETag", runtimeTheme.ETag)
	if match := c.GetHeader("If-None-Match"); match != "" && match == runtimeTheme.ETag {
		c.Status(http.StatusNotModified)
		return
	}
	c.String(http.StatusOK, runtimeTheme.CSS)
}
