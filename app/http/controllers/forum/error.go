package forum

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/leancodebox/GooseForum/app/bundles/i18n"
	"github.com/leancodebox/GooseForum/app/http/controllers/component"
	"github.com/leancodebox/GooseForum/app/http/page"
)

// RenderErrorPage renders the shared site error page for browser-facing flows
// that live outside the forum package, such as OAuth callbacks.
func RenderErrorPage(c *gin.Context, status int, title string, messageCode component.MessageCode, params component.MessageParams) {
	renderError(c, status, title, messageCode, params, "")
}

func renderError(c *gin.Context, status int, title string, messageCode component.MessageCode, params component.MessageParams, activeKey string) {
	renderPage(c, Page{
		Status:    status,
		Component: page.Error,
		Props: page.ErrorPageProps{
			Code:        strconv.Itoa(status),
			Title:       title,
			MessageCode: messageCode,
			Params:      params,
		},
		Meta: page.Meta{
			Title: pageTitle(title),
		},
		ActiveKey: activeKey,
	})
}

func RenderOAuthErrorPage(c *gin.Context, status int, messageCode component.MessageCode) {
	RenderErrorPage(c, status, "OAuth", messageCode, nil)
}

func RenderInternalOAuthErrorPage(c *gin.Context, messageCode component.MessageCode) {
	RenderOAuthErrorPage(c, http.StatusInternalServerError, messageCode)
}

func RenderNotFoundPage(c *gin.Context, messageCode component.MessageCode) {
	renderError(c, http.StatusNotFound, i18n.T(requestLang(c), "meta.notFound"), messageCode, nil, "")
}

func renderNotFound(c *gin.Context) {
	renderNotFoundWithMessage(c, component.MessagePageNotFound)
}

func renderNotFoundWithMessage(c *gin.Context, messageCode component.MessageCode) {
	renderError(c, http.StatusNotFound, i18n.T(requestLang(c), "meta.notFound"), messageCode, nil, "topics")
}
