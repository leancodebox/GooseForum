package forum

import (
	"log/slog"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/leancodebox/GooseForum/app/bundles/markdown2html"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
)

func Agreement(c *gin.Context) {
	requested := requestLang(c)
	kind := strings.TrimPrefix(c.FullPath(), "/")
	doc, lang := hotdataserve.RegistrationAgreement(kind, requested)
	otherKind := "privacy"
	if kind == "privacy" {
		otherKind = "terms"
	}
	other, _ := hotdataserve.RegistrationAgreement(otherKind, requested)
	chrome := hotdataserve.GetSiteChromeConfigCache()
	c.Header("Content-Language", lang)
	c.Header("Cache-Control", "private, no-cache")
	registry := currentRegistry.Load()
	if registry == nil {
		c.AbortWithStatus(http.StatusInternalServerError)
		return
	}
	data := struct {
		Site, Title, Body, Lang, Requested string
		BrandType, BrandText, BrandImage   string
		OtherTitle, OtherKind              string
		Theme                              ThemePayload
	}{
		Site: siteTitle(), Title: doc.Title, Body: markdown2html.PostMarkdownToHTML(doc.Body),
		Lang: lang, Requested: requested, Theme: buildThemePayload(c),
		BrandType: chrome.BrandType, BrandText: chrome.BrandText, BrandImage: chrome.BrandImage,
		OtherTitle: other.Title, OtherKind: otherKind,
	}
	if err := registry.render(c.Writer, "agreement.gohtml", data); err != nil {
		slog.Error("render registration agreement", "err", err)
		c.AbortWithStatus(http.StatusInternalServerError)
	}
}
