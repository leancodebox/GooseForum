package forum

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/leancodebox/GooseForum/app/bundles/i18n"
	"github.com/leancodebox/GooseForum/app/http/controllers/component"
	"github.com/leancodebox/GooseForum/app/http/page"
	"github.com/leancodebox/GooseForum/app/models/forum/users"
	"github.com/spf13/cast"
)

func Notifications(c *gin.Context) {
	renderPage(c, Page{
		Component: page.Notifications,
		Props:     buildNotificationsPageProps(c),
		Meta:      buildSimpleMeta(c, "meta.notifications"),
		ActiveKey: "notifications",
	})
}

func Messages(c *gin.Context) {
	renderPage(c, Page{
		Component: page.Messages,
		Props:     buildMessagesPageProps(c),
		Meta:      buildSimpleMeta(c, "meta.messages"),
		ActiveKey: "messages",
	})
}

func Drafts(c *gin.Context) {
	renderPage(c, Page{
		Component: page.Drafts,
		Props:     buildDraftsPageProps(c),
		Meta:      buildSimpleMeta(c, "meta.drafts"),
		ActiveKey: "drafts",
	})
}

func Settings(c *gin.Context) {
	user, err := users.Get(component.LoginUserId(c))
	if err != nil || user.Id == 0 {
		c.String(http.StatusUnauthorized, "unauthorized")
		return
	}
	renderPage(c, Page{
		Component: page.Settings,
		Props:     buildSettingsPageProps(user),
		Meta:      buildSimpleMeta(c, "meta.settings"),
		ActiveKey: "settings",
	})
}

func AccessGroups(c *gin.Context) {
	renderPage(c, Page{
		Component: page.AccessGroups,
		Props:     struct{}{},
		Meta:      buildSimpleMeta(c, "accessGroups.title"),
		ActiveKey: "access-groups",
	})
}

func Publish(c *gin.Context) {
	topicID := cast.ToUint64(c.Query("id"))
	props, err := buildPublishPageProps(c, topicID)
	if err != nil {
		c.String(http.StatusNotFound, "not found")
		return
	}
	title := "meta.publish"
	if topicID > 0 {
		title = "meta.editTopic"
	}
	renderPage(c, Page{
		Component: page.Publish,
		Props:     props,
		Meta:      buildSimpleMeta(c, title),
		ActiveKey: "topics",
	})
}

func Login(c *gin.Context) {
	if component.LoginUserId(c) > 0 && c.Query("force") != "true" && loginInitialMode(c) != "forgot" {
		c.Redirect(http.StatusFound, "/")
		return
	}

	renderPage(c, Page{
		Component: page.Login,
		Props:     buildLoginPageProps(c),
		Meta:      buildSimpleMeta(c, "meta.loginRegister"),
	})
}

func ResetPassword(c *gin.Context) {
	renderPage(c, Page{
		Component: page.ResetPassword,
		Props:     page.ResetPasswordPageProps{Token: c.Query("token")},
		Meta:      buildSimpleMeta(c, "meta.resetPassword"),
	})
}

func OIDCConsent(c *gin.Context) {
	interaction := c.Query("interaction")
	if interaction == "" {
		c.String(http.StatusBadRequest, "invalid authorization interaction")
		return
	}
	renderPage(c, Page{
		Component: page.OIDCConsent,
		Props:     map[string]string{"interaction": interaction},
		Meta:      buildSimpleMeta(c, "meta.loginRegister"),
	})
}

// buildSimpleMeta builds page metadata whose title is a translation key
// resolved in the request locale.
func buildSimpleMeta(c *gin.Context, titleKey string) page.Meta {
	return page.Meta{
		Title:     pageTitle(i18n.T(requestLang(c), titleKey)),
		Canonical: buildPageURL(c),
	}
}
