package hotdataserve

import (
	"context"
	"log/slog"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/sharedcache"
	"github.com/leancodebox/GooseForum/app/cacheconfig"
	"github.com/leancodebox/GooseForum/app/models/forum/category"
	"github.com/samber/lo"
)

const (
	categoryCacheTTL = time.Minute
)

var categoryCache = sharedcache.New[categorySnapshot]("category", cacheconfig.Current().Category)

type categorySnapshot struct {
	List        []*category.Entity
	CategoryMap map[uint64]*category.Entity
}

func GetCategory() []*category.Entity {
	return loadCategorySnapshot().List
}

func CategoryMap() map[uint64]*category.Entity {
	return loadCategorySnapshot().CategoryMap
}

func loadCategorySnapshot() categorySnapshot {
	value, err := categoryCache.GetOrLoad(context.Background(), "categorySnapshot", categoryCacheTTL, func(context.Context) (categorySnapshot, error) {
		list := category.All()
		return categorySnapshot{
			List: list,
			CategoryMap: lo.KeyBy(list, func(v *category.Entity) uint64 {
				return v.Id
			}),
		}, nil
	})
	if err != nil {
		slog.Error("cache load failed", "cache", "categoryCache", "err", err)
	}
	return value
}

func GetCleanCategoryById(id uint64) *category.Entity {
	return CategoryMap()[id]
}

func ClearCategoryCache() {
	categoryCache.Clear(context.Background())
	ClearTopicListCache()
}

// ClearTopicWriteCaches always invalidates topic lists and only reloads the
// category snapshot when a write can have changed category topic counts.
func ClearTopicWriteCaches(categoryCountsChanged bool) {
	ClearTopicListCache()
	if categoryCountsChanged {
		categoryCache.Clear(context.Background())
	}
}

func ClearTopicCategoryCache() {
	ClearCategoryCache()
}
