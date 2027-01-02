package controllers

import (
	_ "embed"
	"html/template"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/leancodebox/GooseForum/app/bundles/outbound"
	"github.com/leancodebox/GooseForum/app/http/httputil"
	"github.com/leancodebox/GooseForum/app/models/forum/pageConfig"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
)

//go:embed templ/outbound.gohtml
var outboundHTML string
var outboundTemplate = template.Must(template.New("outbound").Parse(outboundHTML))

func Outbound(c *gin.Context) {
	site := hotdataserve.GetSiteSettingsConfigCache()
	config := hotdataserve.GetPostingSettingsConfigCache().ExternalLinks
	serveOutbound(c, config.Enabled, config.Whitelist, site.SiteUrl, site.SiteName, hotdataserve.GetSiteChromeConfigCache())
}

func serveOutbound(c *gin.Context, enabled bool, whitelist []string, siteURL, siteName string, chrome pageConfig.SiteChromeConfig) {
	destination, err := outbound.Parse(c.Query("url"))
	if err != nil {
		httputil.SetOutboundHeaders(c.Writer.Header())
		c.String(http.StatusBadRequest, "Invalid external URL")
		return
	}
	base, _ := url.Parse(siteURL)
	internal := base != nil && base.Host != "" && strings.EqualFold(base.Host, destination.Host)
	if !enabled || internal || outbound.Allowed(destination, whitelist) {
		httputil.SetOutboundHeaders(c.Writer.Header())
		c.Redirect(http.StatusFound, destination.String())
		return
	}
	data := struct {
		Site, URL, Host                  string
		BrandType, BrandText, BrandImage string
	}{siteName, destination.String(), destination.Host, chrome.BrandType, chrome.BrandText, chrome.BrandImage}
	doc := httputil.Document{Policy: httputil.DocumentOutbound}
	if err := httputil.WriteDocument(c.Writer, doc, func(w io.Writer) error { return outboundTemplate.Execute(w, data) }); err != nil {
		httputil.DocumentError(c, "outbound.gohtml", err)
	}
}
