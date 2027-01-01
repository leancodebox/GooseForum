package controllers

import (
	_ "embed"
	"html/template"
	"net/http"
	"net/url"
	"strings"

	"github.com/gofiber/fiber/v3"
	"github.com/leancodebox/GooseForum/app/bundles/outbound"
	"github.com/leancodebox/GooseForum/app/models/forum/pageConfig"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
)

//go:embed templ/outbound.gohtml
var outboundHTML string
var outboundTemplate = template.Must(template.New("outbound").Parse(outboundHTML))

func Outbound(c fiber.Ctx) {
	site := hotdataserve.GetSiteSettingsConfigCache()
	config := hotdataserve.GetPostingSettingsConfigCache().ExternalLinks
	serveOutbound(c, config.Enabled, config.Whitelist, site.SiteUrl, site.SiteName, hotdataserve.GetSiteChromeConfigCache())
}

func serveOutbound(c fiber.Ctx, enabled bool, whitelist []string, siteURL, siteName string, chrome pageConfig.SiteChromeConfig) {
	c.Set("Cache-Control", "no-store")
	c.Set("Referrer-Policy", "no-referrer")
	c.Set("X-Robots-Tag", "noindex, nofollow")
	destination, err := outbound.Parse(c.Query("url"))
	if err != nil {
		c.Status(http.StatusBadRequest).SendString("Invalid external URL")
		return
	}
	base, _ := url.Parse(siteURL)
	internal := base != nil && base.Host != "" && strings.EqualFold(base.Host, destination.Host)
	if !enabled || internal || outbound.Allowed(destination, whitelist) {
		c.Redirect().Status(http.StatusFound).To(destination.String())
		return
	}
	c.Set("X-Frame-Options", "DENY")
	c.Set("Content-Security-Policy", "default-src 'none'; img-src 'self' https: http:; style-src 'unsafe-inline'; base-uri 'none'; frame-ancestors 'none'; form-action 'none'")
	c.Set("Content-Type", "text/html; charset=utf-8")
	c.Status(http.StatusOK)
	_ = outboundTemplate.Execute(c, struct {
		Site, URL, Host                  string
		BrandType, BrandText, BrandImage string
	}{siteName, destination.String(), destination.Host, chrome.BrandType, chrome.BrandText, chrome.BrandImage})
}
