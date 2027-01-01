package forum

import (
	"github.com/gofiber/fiber/v3"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
)

func Links(c fiber.Ctx) {
	payload := PagePayload{
		Component: PageComponentLinks,
		Props:     buildLinksPageProps(hotdataserve.GetFriendLinksConfigCache()),
		Meta:      buildLinksMeta(c),
		Layout:    buildLayout(c, "links"),
		URL:       buildPageURL(c),
		Version:   payloadVersion,
	}
	renderPage(c, "links.gohtml", payload)
}
