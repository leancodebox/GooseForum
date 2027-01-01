package forum

import (
	"log/slog"
	"net/http"

	"github.com/gofiber/fiber/v3"
	"github.com/leancodebox/GooseForum/app/http/controllers/component"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
	"github.com/samber/lo"
	"github.com/spf13/cast"
)

func Category(c fiber.Ctx) {
	id := cast.ToUint64(c.Params("id"))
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

	sort, _ := lo.Coalesce(c.Params("sort"), "latest")
	page, ok := requestTopicListPage(c)
	if !ok {
		return
	}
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
		c.Status(http.StatusServiceUnavailable)
		return
	}

	props := buildCategoryPageProps(component.LoginUserId(c), category, page, sort, topicPage.Topics, topicPage.HasNext)
	applyQuestionFilter(filter, props.Tabs, &props.Pagination)
	payload := PagePayload{
		Component: PageComponentCategory,
		Props:     props,
		Meta:      buildCategoryMeta(c, category, page, sort, props.Pagination.HasNext),
		Layout:    buildLayout(c, "category_"+cast.ToString(category.Id)),
		URL:       buildPageURL(c),
		Version:   payloadVersion,
	}
	renderPage(c, "category.gohtml", payload)
}
