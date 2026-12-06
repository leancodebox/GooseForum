package hotdataserve

import (
	"context"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/clientbroadcast"
	"github.com/leancodebox/GooseForum/app/bundles/sharedcache"
	"github.com/leancodebox/GooseForum/app/models/forum/topics"
)

// Shared across all viewers. Concurrent misses can share the same query.
var publicTopicMaxCache = sharedcache.New[uint64]("public-topic-max", 1)

func init() { clientbroadcast.RegisterInvalidator("site", func(uint64) { ClearPublicTopicMaxCache() }) }

func PublicTopicMaxID() (uint64, error) {
	return loadPublicTopicMax(topics.PublicMaxID)
}
func ClearPublicTopicMaxCache() { publicTopicMaxCache.Clear(context.Background()) }

func loadPublicTopicMax(load func() (uint64, error)) (uint64, error) {
	return publicTopicMaxCache.GetOrLoad(context.Background(), "max", time.Minute, func(context.Context) (uint64, error) { return load() })
}
