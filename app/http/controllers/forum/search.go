package forum

import (
	"math"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/leancodebox/GooseForum/app/bundles/i18n"
	"github.com/leancodebox/GooseForum/app/http/controllers/component"
	"github.com/leancodebox/GooseForum/app/http/page"
)

func Search(c *gin.Context) {
	query := strings.TrimSpace(c.Query("q"))
	pageNum := parsePositiveInt(c.DefaultQuery("page", "1"), 1)
	sort := c.Query("sort")
	if sort != "new" && sort != "updated" {
		sort = "relevance"
	}
	props := buildSearchPageProps(c, query, pageNum, sort)
	renderPage(c, Page{
		Component: page.Search,
		Props:     props,
		Meta:      buildSearchMeta(c, query),
		ActiveKey: "search",
	})
}

func buildSearchMeta(c *gin.Context, query string) page.Meta {
	lang := requestLang(c)
	title := i18n.T(lang, "search")
	if query != "" {
		title = query + " - " + title
	}
	return page.Meta{
		Title:       pageTitle(title),
		Description: i18n.T(lang, "meta.searchDesc", "site", siteTitle()),
		Canonical:   component.GetBaseUri(c) + buildSearchURL(query, 1, "relevance"),
		Robots:      "noindex,follow",
	}
}

func totalPages(total int64, pageSize int) int {
	if total <= 0 || pageSize <= 0 {
		return 0
	}
	return int(math.Ceil(float64(total) / float64(pageSize)))
}
