package forum

import (
	"github.com/gin-gonic/gin"
	"github.com/leancodebox/GooseForum/app/bundles/i18n"
	"github.com/leancodebox/GooseForum/app/http/page"
)

func Manage(c *gin.Context) {
	renderPage(c, Page{
		Component: page.Admin,
		Props:     page.ManageHomeProps{},
		Meta: page.Meta{
			Title: pageTitle(i18n.T(requestLang(c), "meta.admin")),
		},
		ActiveKey: "manage",
	})
}
