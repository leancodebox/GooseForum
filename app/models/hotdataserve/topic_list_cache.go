package hotdataserve

import (
	"context"
	"log/slog"
	"strconv"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/sharedcache"
	"github.com/leancodebox/GooseForum/app/cacheconfig"
	"github.com/leancodebox/GooseForum/app/http/controllers/transform"
	"github.com/leancodebox/GooseForum/app/http/controllers/vo"
	"github.com/leancodebox/GooseForum/app/models/forum/category"
	"github.com/leancodebox/GooseForum/app/models/forum/solutions"
	"github.com/leancodebox/GooseForum/app/models/forum/topics"
)

const (
	maxCachedTopicPage = 32
	topicListCacheTTL  = 5 * time.Second
)

type TopicSimpleVoPage struct {
	Topics  []*vo.TopicsSimpleVo
	HasNext bool
}

var topicSimpleVoCache = sharedcache.New[TopicSimpleVoPage]("topic-simple-vo", cacheconfig.Current().TopicList)

func GetLatestTopicsSimpleVoPaginatedForAudience(
	page int,
	sort string,
	audience string,
	readableCategoryIDs []uint64,
	filterAudience bool,
	cacheable bool,
	filter string,
) (TopicSimpleVoPage, error) {
	page = normalizeTopicPage(page)
	sort = normalizeTopicSort(sort)
	key := "home:GetLatestTopics:" + audience + ":" + sort + ":" + strconv.Itoa(page) + ":qa:" + filter
	return getCachedTopicPage(cacheable, audience, page, key, func() (TopicSimpleVoPage, error) {
		return loadTopicPage(0, sort, page, readableCategoryIDs, filterAudience, filter)
	})
}

// GetTopicsByCategorySimpleVo lists a category page. The category being browsed
// may be an auxiliary tag on topics whose main category the viewer cannot read,
// so the audience filter still applies here — it is the one place where the
// tag being listed and the category deciding visibility differ.
func GetTopicsByCategorySimpleVo(
	categoryId uint64,
	sort string,
	page int,
	audience string,
	readableCategoryIDs []uint64,
	filterAudience bool,
	cacheable bool,
	filter string,
) (TopicSimpleVoPage, error) {
	page = normalizeTopicPage(page)
	sort = normalizeTopicSort(sort)
	key := "GetTopicsByCategory:" + audience + ":" + strconv.FormatUint(categoryId, 10) + ":" + sort + ":" + strconv.Itoa(page) + ":qa:" + filter
	return getCachedTopicPage(cacheable, audience, page, key, func() (TopicSimpleVoPage, error) {
		return loadTopicPage(categoryId, sort, page, readableCategoryIDs, filterAudience, filter)
	})
}

func getCachedTopicPage(cacheable bool, audience string, page int, key string, load func() (TopicSimpleVoPage, error)) (TopicSimpleVoPage, error) {
	if !cacheable || audience == "" || !shouldCacheTopicPage(page) {
		return load()
	}
	return topicSimpleVoCache.GetOrLoad(context.Background(), key, topicListCacheTTL, func(context.Context) (TopicSimpleVoPage, error) {
		return load()
	})
}

func normalizeTopicPage(page int) int {
	if page < 1 {
		return 1
	}
	return page
}

func normalizeTopicSort(sort string) string {
	switch sort {
	case "hot", "popular", "new":
		return sort
	default:
		return "latest"
	}
}

func shouldCacheTopicPage(page int) bool {
	return page <= maxCachedTopicPage
}

func loadTopicPage(categoryId uint64, sort string, page int, readableCategoryIDs []uint64, filterAudience bool, filter string) (TopicSimpleVoPage, error) {
	categories := CategoryMap()
	res, err := topics.ListPage(topics.PageQuery{
		Page:                page,
		PageSize:            20,
		CategoryId:          categoryId,
		FilterStatus:        true,
		QuestionFilter:      filter,
		FilterAudience:      filterAudience,
		ReadableCategoryIds: readableCategoryIDs,
		SparseAudience:      filterAudience && sparseAudience(categories, readableCategoryIDs),
		Sort:                sort,
	})
	if err != nil {
		return TopicSimpleVoPage{}, err
	}
	return buildTopicListPage(res, filter, categories)
}

func topicEntitiesToPointers(data []topics.Entity) []*topics.Entity {
	res := make([]*topics.Entity, 0, len(data))
	for i := range data {
		res = append(res, &data[i])
	}
	return res
}

func ClearTopicListCache() {
	ClearTopicListRows()
	ClearPublicTopicMaxCache()
}

// ClearTopicListRows refreshes displayed fields without invalidating publication state.
func ClearTopicListRows() {
	topicSimpleVoCache.Clear(context.Background())
}

// Counts include auxiliary tags and may lag writes. Only use them as a
// conservative hint for choosing a query plan, never to skip a query.
func sparseAudience(categories map[uint64]*category.Entity, readable []uint64) bool {
	// Readers who can see every category can use the global sort index.
	if len(readable) >= len(categories) {
		return false
	}
	var count uint64
	for _, id := range readable {
		c := categories[id]
		if c == nil || c.TopicCount > 256-count {
			return false
		}
		count += c.TopicCount
	}
	return count > 0
}

func buildTopicListPage(page topics.TopicPage, filter string, categories map[uint64]*category.Entity) (TopicSimpleVoPage, error) {
	rows := transform.Topics2Vo(topicEntitiesToPointers(page.Data), categories)
	if filter != "" {
		PopulateSolutionStatus(rows, filter)
	}
	return TopicSimpleVoPage{Topics: rows, HasNext: page.HasNext}, nil
}

func PopulateSolutionStatus(rows []*vo.TopicsSimpleVo, filter string) {
	var ids []uint64
	for _, row := range rows {
		if row.IsQuestion {
			if filter == "solved" || filter == "unsolved" {
				solved := filter == "solved"
				row.Solved = &solved
			} else {
				ids = append(ids, row.Id)
			}
		}
	}
	if len(ids) == 0 {
		return
	}
	solved, err := solutions.SolvedIDs(ids)
	if err != nil {
		slog.Error("load solved topics", "error", err)
		return
	}
	for _, row := range rows {
		if row.IsQuestion {
			value := solved[row.Id]
			row.Solved = &value
		}
	}
}
