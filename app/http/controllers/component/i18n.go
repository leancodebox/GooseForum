package component

import (
	"github.com/gofiber/fiber/v3"
	"github.com/leancodebox/GooseForum/app/bundles/i18n"
	"github.com/leancodebox/GooseForum/app/bundles/webctx"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
	"golang.org/x/text/language"
)

const requestLangContextKey = "goose:request-lang"

// RequestLang resolves the request locale (?lang -> "lang" cookie ->
// Accept-Language) and normalizes it to a supported locale. It is the single
// source of truth shared by the server-rendered templates and the account
// activation page, mirroring the frontend detectLocale().
func RequestLang(c fiber.Ctx) string {
	if lang := fiber.Locals[string](c, requestLangContextKey); lang != "" {
		return lang
	}
	lang := i18n.Supported(c.Query("lang"))
	if lang == "" {
		cookie := webctx.CookieValue(c, "lang")
		lang = i18n.Supported(cookie)
	}
	if lang == "" {
		tags, _, _ := language.ParseAcceptLanguage(c.Get("Accept-Language"))
		for _, tag := range tags {
			if lang = i18n.Supported(tag.String()); lang != "" {
				break
			}
		}
	}
	if lang == "" {
		lang = i18n.Normalize(hotdataserve.GetSiteSettingsConfigCache().DefaultLocale)
	}
	c.Locals(requestLangContextKey, lang)
	return lang
}
