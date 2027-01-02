package forum

import (
	"github.com/gin-gonic/gin"
	"github.com/leancodebox/GooseForum/app/http/page"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
)

func Sponsors(c *gin.Context) {
	renderPage(c, Page{
		Component: page.Sponsors,
		Props:     buildSponsorsPageProps(hotdataserve.SponsorsConfigCache(), requestLang(c)),
		Meta:      buildSponsorsMeta(c),
		ActiveKey: "sponsors",
	})
}
