package forum

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/leancodebox/GooseForum/app/http/controllers/component"
	"github.com/leancodebox/GooseForum/app/http/page"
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
	pageNum, ok := requestTopicListPage(c)
	if !ok {
		return
	}
	audience, cacheable := snapshot.ListCacheAudience()
	filter := questionFilter(c)
	topicPage, err := hotdataserve.GetTopicsByCategorySimpleVo(
		id,
		sort,
		pageNum,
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

	props := buildCategoryPageProps(component.LoginUserId(c), category, pageNum, sort, topicPage.Topics, topicPage.HasNext)
	applyQuestionFilter(filter, props.Tabs, &props.Pagination)
	renderPage(c, Page{
		Component: page.Category,
		Props:     props,
		Meta:      buildCategoryMeta(c, category, pageNum, sort, props.Pagination.HasNext),
		ActiveKey: "category_" + cast.ToString(category.Id),
	})
}
