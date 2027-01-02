package forum

import (
	"log/slog"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/leancodebox/GooseForum/app/http/controllers/component"
	"github.com/leancodebox/GooseForum/app/http/page"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
	"github.com/samber/lo"
)

const maxTopicListPage = 9999

func requestTopicListPage(c *gin.Context) (int, bool) {
	// ParseInt saturates on overflow, so oversized positive pages also hit the limit.
	pageNum, _ := strconv.ParseInt(c.Query("page"), 10, 64)
	if pageNum > maxTopicListPage {
		renderNotFound(c)
		return 0, false
	}
	return int(max(1, pageNum)), true
}

func Home(c *gin.Context) {
	sort, _ := lo.Coalesce(c.Query("sort"), "latest")
	pageNum, ok := requestTopicListPage(c)
	if !ok {
		return
	}

	snapshot, ok := requestAccessSnapshot(c)
	if !ok {
		return
	}
	// Capture before loading the list: a concurrent publication can then only
	// cause an extra refresh hint, never advance the baseline past unseen data.
	var publicMax *uint64
	if id, err := hotdataserve.PublicTopicMaxID(); err == nil {
		publicMax = &id
	}
	audience, cacheable := snapshot.ListCacheAudience()
	filter := questionFilter(c)
	topicPage, err := hotdataserve.GetLatestTopicsSimpleVoPaginatedForAudience(
		pageNum,
		sort,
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
	props := buildHomeProps(component.LoginUserId(c), pageNum, sort, topicPage.Topics, topicPage.HasNext)
	applyQuestionFilter(filter, props.Tabs, &props.Pagination)
	props.PublicMaxTopicID = publicMax
	renderPage(c, Page{
		Component: page.Home,
		Props:     props,
		Meta:      buildHomeMeta(c, pageNum, sort, props.Pagination.HasNext),
		ActiveKey: activeKeyForHome(sort),
	})
}
