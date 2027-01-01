package forum

import (
	"net/http"

	"github.com/gofiber/fiber/v3"
	"github.com/leancodebox/GooseForum/app/bundles/i18n"
	"github.com/leancodebox/GooseForum/app/http/controllers/component"
	"github.com/leancodebox/GooseForum/app/models/forum/users"
	"github.com/spf13/cast"
)

func Notifications(c fiber.Ctx) {
	payload := PagePayload{
		Component: PageComponentNotifications,
		Props:     buildNotificationsPageProps(c),
		Meta:      buildSimpleMeta(c, "meta.notifications"),
		Layout:    buildLayout(c, "notifications"),
		URL:       buildPageURL(c),
		Version:   payloadVersion,
	}
	renderAppShell(c, payload)
}

func Messages(c fiber.Ctx) {
	payload := PagePayload{
		Component: PageComponentMessages,
		Props:     buildMessagesPageProps(c),
		Meta:      buildSimpleMeta(c, "meta.messages"),
		Layout:    buildLayout(c, "messages"),
		URL:       buildPageURL(c),
		Version:   payloadVersion,
	}
	renderAppShell(c, payload)
}

func Drafts(c fiber.Ctx) {
	payload := PagePayload{
		Component: PageComponentDrafts,
		Props:     buildDraftsPageProps(c),
		Meta:      buildSimpleMeta(c, "meta.drafts"),
		Layout:    buildLayout(c, "drafts"),
		URL:       buildPageURL(c),
		Version:   payloadVersion,
	}
	renderAppShell(c, payload)
}

func Settings(c fiber.Ctx) {
	user, err := users.Get(component.LoginUserId(c))
	if err != nil || user.Id == 0 {
		c.Status(http.StatusUnauthorized).SendString("unauthorized")
		return
	}
	payload := PagePayload{
		Component: PageComponentSettings,
		Props:     buildSettingsPageProps(user),
		Meta:      buildSimpleMeta(c, "meta.settings"),
		Layout:    buildLayout(c, "settings"),
		URL:       buildPageURL(c),
		Version:   payloadVersion,
	}
	renderAppShell(c, payload)
}

func AccessGroups(c fiber.Ctx) {
	payload := PagePayload{
		Component: PageComponentAccessGroups,
		Props:     struct{}{},
		Meta:      buildSimpleMeta(c, "accessGroups.title"),
		Layout:    buildLayout(c, "access-groups"),
		URL:       buildPageURL(c),
		Version:   payloadVersion,
	}
	renderAppShell(c, payload)
}

func Publish(c fiber.Ctx) {
	topicID := cast.ToUint64(c.Query("id"))
	props, err := buildPublishPageProps(c, topicID)
	if err != nil {
		c.Status(http.StatusNotFound).SendString("not found")
		return
	}
	title := "meta.publish"
	if topicID > 0 {
		title = "meta.editTopic"
	}
	payload := PagePayload{
		Component: PageComponentPublish,
		Props:     props,
		Meta:      buildSimpleMeta(c, title),
		Layout:    buildLayout(c, "topics"),
		URL:       buildPageURL(c),
		Version:   payloadVersion,
	}
	renderAppShell(c, payload)
}

func Login(c fiber.Ctx) {
	if component.LoginUserId(c) > 0 && c.Query("force") != "true" && loginInitialMode(c) != "forgot" {
		c.Redirect().Status(http.StatusFound).To("/")
		return
	}

	payload := PagePayload{
		Component: PageComponentLogin,
		Props:     buildLoginPageProps(c),
		Meta:      buildSimpleMeta(c, "meta.loginRegister"),
		Layout:    buildLayout(c, ""),
		URL:       buildPageURL(c),
		Version:   payloadVersion,
	}
	renderAppShell(c, payload)
}

func ResetPassword(c fiber.Ctx) {
	payload := PagePayload{
		Component: PageComponentResetPassword,
		Props:     ResetPasswordPageProps{Token: c.Query("token")},
		Meta:      buildSimpleMeta(c, "meta.resetPassword"),
		Layout:    buildLayout(c, ""),
		URL:       buildPageURL(c),
		Version:   payloadVersion,
	}
	renderAppShell(c, payload)
}

func OIDCConsent(c fiber.Ctx) {
	interaction := c.Query("interaction")
	if interaction == "" {
		c.Status(http.StatusBadRequest).SendString("invalid authorization interaction")
		return
	}
	payload := PagePayload{Component: PageComponentOIDCConsent, Props: map[string]string{"interaction": interaction}, Meta: buildSimpleMeta(c, "meta.loginRegister"), Layout: buildLayout(c, ""), URL: buildPageURL(c), Version: payloadVersion}
	renderAppShell(c, payload)
}

// buildSimpleMeta builds page metadata whose title is a translation key
// resolved in the request locale.
func buildSimpleMeta(c fiber.Ctx, titleKey string) PageMeta {
	return PageMeta{
		Title:     pageTitle(i18n.T(requestLang(c), titleKey)),
		Canonical: buildPageURL(c),
	}
}
