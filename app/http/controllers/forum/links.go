package forum

import (
	"github.com/gin-gonic/gin"
	"github.com/leancodebox/GooseForum/app/http/page"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
)

func Links(c *gin.Context) {
	renderPage(c, Page{
		Component: page.Links,
		Props:     buildLinksPageProps(hotdataserve.GetFriendLinksConfigCache()),
		Meta:      buildLinksMeta(c),
		ActiveKey: "links",
	})
}
