package hotdataserve

import (
	"context"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/sharedcache"
	"github.com/leancodebox/GooseForum/app/cacheconfig"
	"github.com/leancodebox/GooseForum/app/http/controllers/transform"
	"github.com/leancodebox/GooseForum/app/http/controllers/vo"
	"github.com/leancodebox/GooseForum/app/models/forum/category"
	"github.com/leancodebox/GooseForum/app/models/forum/solutions"
	"github.com/leancodebox/GooseForum/app/models/forum/topics"
	"github.com/samber/lo"
)

const (
	maxCachedTopicPage = 32
	topicListCacheTTL  = 5 * time.Second
)

type TopicSimpleVoPage struct {
	Topics  []*vo.TopicsSimpleVo
	HasNext bool
}

var topicSimpleVoCache = sharedcache.NewRefreshing[TopicSimpleVoPage]("topic-simple-vo", cacheconfig.Current().TopicList, topicListCacheTTL)

// SEO XML is process-local, including in Redis deployments.
var seoXMLCache = sharedcache.NewLocalRefreshing[string]("seo-xml", cacheconfig.Current().SEOXML, 10*time.Second)

func CachedSEOXML(ctx context.Context, key string, readable []uint64, load func(context.Context) (string, error)) (string, error) {
	return seoXMLCache.GetOrLoad(ctx, audienceKey(key, readable, true), load)
}

func audienceKey(key string, ids []uint64, filtered bool) string {
	if !filtered {
		return key + ":global"
	}
	var b strings.Builder
	b.WriteString(key)
	b.WriteString(":read")
	for _, id := range ids {
		b.WriteByte(':')
		b.WriteString(strconv.FormatUint(id, 10))
	}
	return b.String()
}

// TopicListQuery always filters by the main category, even when browsing
// an auxiliary tag. Only a global manager may opt out of the filter.
type TopicListQuery struct {
	CategoryID uint64
	Sort       string
	Page       int
	Filter     string
	Audience   string // Empty disables caching.
	Readable   []uint64
	Global     bool
}

func (q TopicListQuery) Get(ctx context.Context) (TopicSimpleVoPage, error) {
	q.Page = max(1, q.Page)
	switch q.Sort {
	case "hot", "popular", "new":
	default:
		q.Sort = "latest"
	}
	if q.Audience == "" || q.Page > maxCachedTopicPage {
		return q.load(ctx)
	}
	// Background refresh must retain exactly the scope used to build the key.
	q.Readable = slices.Clone(q.Readable)
	return topicSimpleVoCache.GetOrLoad(ctx, q.key(), q.load)
}

func (q TopicListQuery) key() string {
	key := "list:" + strconv.FormatUint(q.CategoryID, 10) + ":" + q.Audience + ":" + q.Sort + ":" + strconv.Itoa(q.Page) + ":qa:" + q.Filter
	return audienceKey(key, q.Readable, !q.Global)
}

func (q TopicListQuery) load(ctx context.Context) (TopicSimpleVoPage, error) {
	categories := CategoryMap()
	res, err := topics.ListPage(ctx, topics.PageQuery{
		Page: q.Page, PageSize: 20, CategoryId: q.CategoryID, Sort: q.Sort,
		FilterStatus: true, QuestionFilter: q.Filter,
		FilterAudience: !q.Global, ReadableCategoryIds: q.Readable,
		SparseAudience: !q.Global && sparseAudience(categories, q.Readable),
	})
	if err != nil {
		return TopicSimpleVoPage{}, err
	}
	rows, err := transform.LoadTopicRows(ctx, lo.ToSlicePtr(res.Data), categories)
	if err == nil && q.Filter != "" {
		err = populateSolutionStatus(ctx, rows, q.Filter)
	}
	return TopicSimpleVoPage{Topics: rows, HasNext: res.HasNext}, err
}

func ClearTopicListCache() {
	ClearTopicListRows()
	ClearPublicTopicMaxCache()
}

// ClearTopicListRows refreshes displayed fields without invalidating publication state.
func ClearTopicListRows() {
	topicSimpleVoCache.Clear(context.Background())
	seoXMLCache.Clear(context.Background())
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

func PopulateSolutionStatus(rows []*vo.TopicsSimpleVo, filter string) {
	if err := populateSolutionStatus(context.Background(), rows, filter); err != nil {
		slog.Error("load solved topics", "error", err)
	}
}

func populateSolutionStatus(ctx context.Context, rows []*vo.TopicsSimpleVo, filter string) error {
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
		return nil
	}
	solved, err := solutions.SolvedIDs(ctx, ids)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if row.IsQuestion {
			value := solved[row.Id]
			row.Solved = &value
		}
	}
	return nil
}
