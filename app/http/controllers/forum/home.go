package forum

import (
	"log/slog"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/leancodebox/GooseForum/app/http/controllers/component"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
	"github.com/samber/lo"
)

const maxTopicListPage = 9999

func requestTopicListPage(c *gin.Context) (int, bool) {
	// ParseInt saturates on overflow, so oversized positive pages also hit the limit.
	page, _ := strconv.ParseInt(c.Query("page"), 10, 64)
	if page > maxTopicListPage {
		renderNotFound(c)
		return 0, false
	}
	return int(max(1, page)), true
}

func Home(c *gin.Context) {
	sort, _ := lo.Coalesce(c.Query("sort"), "latest")
	page, ok := requestTopicListPage(c)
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
		page,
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
	props := buildHomeProps(component.LoginUserId(c), page, sort, topicPage.Topics, topicPage.HasNext)
	applyQuestionFilter(filter, props.Tabs, &props.Pagination)
	props.PublicMaxTopicID = publicMax
	payload := PagePayload{
		Component: PageComponentHome,
		Props:     props,
		Meta:      buildHomeMeta(c, page, sort, props.Pagination.HasNext),
		Layout:    buildLayout(c, activeKeyForHome(sort)),
		URL:       buildPageURL(c),
		Version:   payloadVersion,
	}

	renderPage(c, "home.gohtml", payload)
}
