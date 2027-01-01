package forum

import (
	"log/slog"
	"net/http"
	"strings"

	"github.com/gofiber/fiber/v3"
	"github.com/leancodebox/GooseForum/app/bundles/markdown2html"
	"github.com/leancodebox/GooseForum/app/http/httputil"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
)

func Agreement(c fiber.Ctx) {
	requested := requestLang(c)
	kind := strings.TrimPrefix(c.Route().Path, "/")
	doc, lang := hotdataserve.RegistrationAgreement(kind, requested)
	otherKind := "privacy"
	if kind == "privacy" {
		otherKind = "terms"
	}
	other, _ := hotdataserve.RegistrationAgreement(otherKind, requested)
	chrome := hotdataserve.GetSiteChromeConfigCache()
	c.Set("Content-Language", lang)
	c.Set("Cache-Control", "private, no-cache")
	registry := currentRegistry.Load()
	if registry == nil {
		c.Status(http.StatusInternalServerError)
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
	httputil.SetDocumentSecurityHeaders(c)
	c.Set("Content-Type", "text/html; charset=utf-8")
	if err := registry.render(c, "agreement.gohtml", data); err != nil {
		slog.Error("render registration agreement", "err", err)
		c.Status(http.StatusInternalServerError)
	}
}
