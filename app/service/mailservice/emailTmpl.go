package mailservice

import (
	_ "embed"
	"html/template"
	"net/url"
	"strings"

	"github.com/leancodebox/GooseForum/app/bundles/i18n"
	"github.com/leancodebox/GooseForum/app/bundles/preferences"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
	"github.com/leancodebox/GooseForum/app/service/urlconfig"
)

//go:embed activation-email.gohtml
var emailTemplate string
var emailTmpl *template.Template

//go:embed password-reset-email.gohtml
var passwordResetTemplate string
var passwordResetTmpl *template.Template

//go:embed registration-invitation-email.gohtml
var registrationInvitationTemplate string
var registrationInvitationTmpl *template.Template

//go:embed interaction-email.gohtml
var interactionTemplate string
var interactionTmpl, digestTmpl *template.Template

//go:embed interaction-digest-email.gohtml
var digestTemplate string

//go:embed layout.gohtml
var layout string

//go:embed interaction-footer.gohtml
var interactionFooter string

// Inline the default theme's sRGB colors for mail clients without OKLCH support.
var mailColors = strings.NewReplacer(
	"{{primary}}", "#2563eb",
	"{{primaryTint}}", "#eff6ff",
)

// Expand the shared layout before registering so each override is standalone.
func builtinMail(id string, source *string, footer string) *template.Template {
	*source = strings.Replace(layout, "<!-- main -->", *source, 1)
	*source = strings.Replace(*source, "<!-- footer -->", footer, 1)
	*source = mailColors.Replace(*source)
	return template.Must(template.New(id).Option("missingkey=error").Parse(*source))
}

func init() {
	emailTmpl = builtinMail("activation", &emailTemplate, "{{.SiteName}}")
	passwordResetTmpl = builtinMail("passwordReset", &passwordResetTemplate, "{{.SiteName}}")
	registrationInvitationTmpl = builtinMail("registrationInvitation", &registrationInvitationTemplate, "{{.SiteName}}")
	interactionTmpl = builtinMail("interaction", &interactionTemplate, interactionFooter)
	digestTmpl = builtinMail("interactionDigest", &digestTemplate, interactionFooter)
}

func assetURL(base, asset string) string {
	if asset == "" {
		return ""
	}
	b, err := url.Parse(base)
	if err != nil {
		return ""
	}
	u, err := b.Parse(asset)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return ""
	}
	return u.String()
}

func generateActivationEmailBody(username, token string, locale ...string) (string, error) {
	siteConfig := hotdataserve.GetSiteSettingsConfigCache()
	lang := emailBodyLang(locale...)
	return renderMail("activation", map[string]any{
		"SiteName":       siteConfig.SiteName,
		"Username":       username,
		"ActivationLink": buildEmailActionURL(emailSiteBaseURL(siteConfig.SiteUrl), urlconfig.Activate(), token, locale...),
		"Lang":           lang,
		"T":              i18n.Func(lang),
	})
}

func generatePasswordResetEmailBody(username, token string, locale ...string) (string, error) {
	siteConfig := hotdataserve.GetSiteSettingsConfigCache()
	lang := emailBodyLang(locale...)
	return renderMail("passwordReset", map[string]any{
		"Username":  username,
		"SiteName":  siteConfig.SiteName,
		"ResetLink": buildEmailActionURL(emailSiteBaseURL(siteConfig.SiteUrl), urlconfig.ResetPassword(), token, locale...),
		"Lang":      lang,
		"T":         i18n.Func(lang),
	})
}

func generateRegistrationInvitationEmailBody(code string, locale ...string) (string, error) {
	siteConfig := hotdataserve.GetSiteSettingsConfigCache()
	lang := emailBodyLang(locale...)
	return renderMail("registrationInvitation", map[string]any{
		"SiteName":       siteConfig.SiteName,
		"InvitationLink": buildInvitationURL(emailSiteBaseURL(siteConfig.SiteUrl), code, locale...),
		"Lang":           lang,
		"T":              i18n.Func(lang),
	})
}

func emailSiteBaseURL(siteURL string) string {
	baseURL := strings.TrimSpace(siteURL)
	if baseURL == "" {
		baseURL = strings.TrimSpace(preferences.GetString("server.url", ""))
	}
	return strings.TrimRight(baseURL, "/")
}

func buildEmailActionURL(baseURL, actionPath, token string, locale ...string) string {
	cleanBaseURL := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	cleanPath := "/" + strings.TrimLeft(actionPath, "/")
	actionURL := cleanBaseURL + cleanPath
	query := url.Values{}
	if lang := normalizeEmailLocale(locale...); lang != "" {
		query.Set("lang", lang)
	}
	query.Set("token", token)
	return actionURL + "?" + query.Encode()
}

func buildInvitationURL(baseURL, code string, locale ...string) string {
	cleanBaseURL := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	actionURL := cleanBaseURL + urlconfig.Login()
	query := url.Values{}
	query.Set("register", "true")
	query.Set("invitation", code)
	if lang := normalizeEmailLocale(locale...); lang != "" {
		query.Set("lang", lang)
	}
	return actionURL + "?" + query.Encode()
}

func emailBodyLang(locale ...string) string {
	if lang := normalizeEmailLocale(locale...); lang != "" {
		return lang
	}
	return i18n.Fallback
}

func normalizeEmailLocale(locale ...string) string {
	if len(locale) == 0 || strings.TrimSpace(locale[0]) == "" {
		return ""
	}
	return i18n.Normalize(locale[0])
}
