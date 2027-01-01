package forum

import (
	"github.com/gofiber/fiber/v3"
	"github.com/leancodebox/GooseForum/app/bundles/i18n"
)

type ManageHomeProps struct{}

func Manage(c fiber.Ctx) {
	payload := PagePayload{
		Component: PageComponentAdmin,
		Props:     ManageHomeProps{},
		Meta: PageMeta{
			Title: pageTitle(i18n.T(requestLang(c), "meta.admin")),
		},
		Layout:  buildLayout(c, "manage"),
		URL:     buildPageURL(c),
		Version: payloadVersion,
	}

	renderPage(c, "admin.gohtml", payload)
}
