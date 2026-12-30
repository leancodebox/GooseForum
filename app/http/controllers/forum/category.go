package forum

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/leancodebox/GooseForum/app/http/controllers/component"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
	"github.com/samber/lo"
	"github.com/spf13/cast"
)

func Category(c *gin.Context) {
	id := cast.ToUint64(c.Param("id"))
	category := hotdataserve.GetCleanCategoryById(id)
	if category == nil {
		renderNotFoundWithMessage(c, component.MessagePageNotFound)
		return
	}
	snapshot, ok := requestAccessSnapshot(c)
	if !ok {
		return
	}
	if !snapshot.CanReadCategory(id) {
		if component.LoginUserId(c) == 0 {
			redirectGuestToLogin(c)
			return
		}
		renderNotFound(c)
		return
	}

	sort, _ := lo.Coalesce(c.Param("sort"), "latest")
	page := lo.Ternary(cast.ToInt(c.Query("page")) <= 0, 1, cast.ToInt(c.Query("page")))
	audience, cacheable := snapshot.ListCacheAudience()
	filter := questionFilter(c)
	topicPage, err := hotdataserve.GetTopicsByCategorySimpleVo(
		id,
		sort,
		page,
		audience,
		snapshot.ReadableCategoryIDs(),
		!snapshot.HasGlobalManage(),
		cacheable, filter,
	)
	if err != nil {
		slog.Error("load topic list", "err", err)
		c.AbortWithStatus(http.StatusServiceUnavailable)
		return
	}

	props := buildCategoryPageProps(component.LoginUserId(c), category, page, sort, topicPage.Topics, topicPage.HasNext)
	applyQuestionFilter(filter, props.Tabs, &props.Pagination)
	payload := PagePayload{
		Component: PageComponentCategory,
		Props:     props,
		Meta:      buildCategoryMeta(c, category, page, sort, topicPage.HasNext),
		Layout:    buildLayout(c, "category_"+cast.ToString(category.Id)),
		URL:       buildPageURL(c),
		Version:   payloadVersion,
	}
	renderPage(c, "category.gohtml", payload)
}
