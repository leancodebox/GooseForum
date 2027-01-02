package forum

import (
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/leancodebox/GooseForum/app/bundles/markdown2html"
	"github.com/leancodebox/GooseForum/app/http/views"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
)

func Agreement(c *gin.Context) {
	requested := requestLang(c)
	kind := strings.TrimPrefix(c.FullPath(), "/")
	agreement, lang := hotdataserve.RegistrationAgreement(kind, requested)
	otherKind := "privacy"
	if kind == "privacy" {
		otherKind = "terms"
	}
	other, _ := hotdataserve.RegistrationAgreement(otherKind, requested)
	chrome := hotdataserve.GetSiteChromeConfigCache()
	data := views.AgreementData{
		Site: siteTitle(), Title: agreement.Title, Body: markdown2html.PostMarkdownToHTML(agreement.Body),
		Lang: lang, Requested: requested, Theme: buildThemePayload(c),
		BrandType: chrome.BrandType, BrandText: chrome.BrandText, BrandImage: chrome.BrandImage,
		OtherTitle: other.Title, OtherKind: otherKind,
	}
	views.RenderAgreement(c, data)
}
